package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nixora-hq/nixora-cli/internal/api"
	"github.com/nixora-hq/nixora-cli/internal/auth"
	"github.com/nixora-hq/nixora-cli/internal/output"
	"github.com/nixora-hq/nixora-cli/internal/source"
)

// deployV2 follows screens 05.05 and 06.01–06.10: package → bundle → upload →
// verify → create → live events → final summary.
func deployV2(ctx context.Context, args []string, s settings) error {
	f := flag.NewFlagSet("deploy", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	rootArg := f.String("project-root", "", "")
	dry := f.Bool("dry-run", false, "")
	preflightID := f.String("preflight-id", "", "")
	exclude := f.String("exclude", "", "")
	if e := f.Parse(args); e != nil {
		return e
	}
	if s.cfg.WorkloadID == "" {
		return errors.New("no workload configured; run `nixora init`")
	}
	human := s.format == "human"
	root, e := detectProjectRoot(ctx, *rootArg)
	if e != nil {
		return e
	}
	extra := []string{}
	if *exclude != "" {
		extra = strings.Split(*exclude, ",")
	}
	if human {
		workloadHeader(s)
	}
	finish := func(string, string) {}
	if human && !*dry {
		finish = output.StartSpinner("Packaging " + root + "…")
	}
	bundle, e := source.Build(root, extra)
	if e != nil {
		finish("error", "Packaging failed")
		return &ExitError{4, e.Error()}
	}
	defer os.Remove(bundle.Path)
	m := bundle.Manifest
	switch {
	case human && *dry:
		packagePreview(root, m, true)
		return nil
	case human:
		finish("success", fmt.Sprintf("Packaged %s · %s · sha256 %s", plural(m.FilesCount, "file", "files"), output.Bytes(m.BundleSizeBytes), short(m.ChecksumSHA256)))
		for _, w := range m.Warnings {
			output.Notice("warning", w)
		}
	default:
		fmt.Fprintln(os.Stderr, source.Explain(m))
		for _, w := range m.Warnings {
			fmt.Fprintln(os.Stderr, "warning: "+w)
		}
		if *dry {
			return nil
		}
	}

	c, e := client(s)
	if e != nil {
		return e
	}
	st, e := os.Stat(bundle.Path)
	if e != nil {
		return e
	}
	payload := map[string]any{
		"workload_id": s.cfg.WorkloadID, "filename": filepath.Base(bundle.Path), "content_type": "application/gzip",
		"size_bytes": st.Size(), "checksum_sha256": m.ChecksumSHA256, "project_root": ".",
		"manifest": map[string]any{"project_root": ".", "files_count": m.FilesCount, "bundle_size_bytes": m.BundleSizeBytes,
			"excluded_count": m.ExcludedCount, "checksum_sha256": m.ChecksumSHA256, "ignore_sources": m.IgnoreSources},
		"cli": map[string]string{"version": Version, "project_root": "."},
	}
	created, e := c.Post(ctx, "/v1/source-bundles", payload, newID())
	if e != nil {
		return e
	}
	bundleID := fmt.Sprint(created["source_bundle_id"])
	if human {
		output.Step("success", "Created source bundle "+bundleID)
	}
	if e = uploadBundle(ctx, c.BaseURL, bundleID, bundle.Path, s.org); e != nil {
		return e
	}
	if _, e = c.Post(ctx, "/v1/source-bundles/"+bundleID+"/complete", map[string]any{}, newID()); e != nil {
		return e
	}

	finish = func(string, string) {}
	if human {
		finish = output.StartSpinner("Verifying bundle " + bundleID + "…")
	}
	var status map[string]any
	for i := 0; i < 60; i++ {
		status, e = c.Get(ctx, "/v1/source-bundles/"+bundleID, nil)
		if e != nil {
			finish("error", "Couldn't check bundle "+bundleID)
			return e
		}
		sb := mapValue(status["source_bundle"])
		stt := fmt.Sprint(sb["status"])
		if stt == "verified" {
			break
		}
		if stt == "rejected" || stt == "quarantined" || stt == "cancelled" {
			finish("error", "Bundle "+bundleID+" "+stt)
			return fmt.Errorf("source verification %s (%v)", stt, sb["failure_code"])
		}
		select {
		case <-ctx.Done():
			finish("warning", "Verification interrupted")
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	if mapValue(status["source_bundle"])["status"] != "verified" {
		finish("warning", "Bundle "+bundleID+" is still verifying")
		return fmt.Errorf("source verification pending; run `nixora source status %s`", bundleID)
	}
	finish("success", "Verified bundle "+bundleID)

	if s.cfg.Type == "frontend_app" && s.cfg.Provider == "cloudflare" && *preflightID == "" {
		return fmt.Errorf("preflight required; run `nixora preflight %s`, then retry with `--preflight-id <id>` (source bundle %s)", bundleID, bundleID)
	}
	request := map[string]any{"workload_id": s.cfg.WorkloadID, "source_bundle_id": bundleID, "options": map[string]any{}}
	if *preflightID != "" {
		request["preflight_id"] = *preflightID
	}
	finish = func(string, string) {}
	if human {
		finish = output.StartSpinner("Creating deployment…")
	}
	result, e := c.Post(ctx, "/v1/deployments", request, newID())
	if e != nil {
		finish("error", "Couldn't create the deployment")
		return e
	}
	deploymentID := str(mapValue(result["deployment"])["id"])
	if deploymentID == "" {
		finish("warning", "Deployment request accepted without an ID")
		return emit(s, result)
	}
	finish("success", "Deployment "+deploymentID+" accepted")
	if human {
		output.Blank()
		output.EventHeader()
	}
	if e = stream(ctx, c, "/v1/deployments/"+deploymentID+"/stream", false); e != nil {
		return e
	}
	final, e := c.Get(ctx, "/v1/deployments/"+deploymentID, nil)
	if e != nil {
		return e
	}
	dep := mapValue(final["deployment"])
	if human {
		deploymentSummary(final)
	} else if e = emit(s, final); e != nil {
		return e
	}
	if dep["status"] != "succeeded" {
		return &ExitError{5, fmt.Sprintf("deployment %s finished with status %v", deploymentID, dep["status"])}
	}
	return nil
}

// workloadHeader prints "Workload  storefront (wl_2c91) · production".
func workloadHeader(s settings) {
	name := firstStr(s.cfg.WorkloadName, s.cfg.WorkloadID)
	line := output.MutedErr("Workload  ") + output.CmdErr(name)
	if s.cfg.WorkloadName != "" && s.cfg.WorkloadID != "" {
		line += output.MutedErr(" (" + s.cfg.WorkloadID + ")")
	}
	if s.cfg.Environment != "" {
		line += output.MutedErr(" · " + s.cfg.Environment)
	}
	fmt.Fprintln(os.Stderr, line)
	fmt.Fprintln(os.Stderr)
}

// uploadBundle streams the archive with the design's upload progress bar.
func uploadBundle(ctx context.Context, base, id, path, org string) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return e
	}
	progress := output.NewProgressReader(f, "Uploading", st.Size())
	completed := false
	defer func() {
		if !completed {
			progress.Finish("error", "Source bundle upload stopped")
		}
	}()
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		part, x := mw.CreateFormFile("file", filepath.Base(path))
		if x == nil {
			_, x = io.Copy(part, progress)
		}
		if x == nil {
			x = mw.Close()
		}
		pw.CloseWithError(x)
	}()
	creds, e := auth.Get()
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/v1/source-bundles/"+id+"/upload", pr)
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+creds.AccessToken)
	if org != "" {
		req.Header.Set("X-Organization-ID", org)
	}
	resp, e := (&http.Client{Timeout: 10 * time.Minute}).Do(req)
	if e != nil {
		return api.NetworkError(e)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return fmt.Errorf("source upload failed: %s", api.RedactText(strings.TrimSpace(string(b))))
	}
	completed = true
	progress.Finish("success", "Uploaded "+output.Bytes(st.Size()))
	return nil
}

// humanView renders any API response for the table output mode.
func humanView(m map[string]any) error {
	type list struct {
		key, empty string
		columns    []string
	}
	for _, l := range []list{
		{"deployments", "No deployments yet. Create one: `nixora deploy`", []string{"id", "status", "workload_id", "config_revision", "created_at"}},
		{"workloads", "No workloads yet. Create one: `nixora init`", []string{"id", "name", "type", "environment", "status"}},
		{"approvals", "No approvals for this deployment.", []string{"id", "deployment_id", "status", "deadline_at"}},
	} {
		rows, ok := m[l.key].([]any)
		if !ok {
			continue
		}
		output.TableWithEmpty(rows, output.Inline(os.Stdout, l.empty), l.columns...)
		meta := mapValue(m["_meta"])
		if cursor := firstStr(meta["next_cursor"], m["next_cursor"]); cursor != "" && len(rows) > 0 {
			output.Footer(fmt.Sprintf("Showing %d · more available (cursor %s)", len(rows), cursor))
		}
		return nil
	}
	if dep, ok := m["deployment"].(map[string]any); ok && len(dep) > 0 {
		deploymentView(m)
		return nil
	}
	return output.Map(m)
}
