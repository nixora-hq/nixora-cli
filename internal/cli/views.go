package cli

// Human-readable screens from the "Nixora CLI — Terminal UX" Figma design.
// JSON and YAML output never pass through these views.

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nixora-hq/nixora-cli/internal/output"
	"github.com/nixora-hq/nixora-cli/internal/source"
)

// Build metadata, set with -ldflags "-X github.com/nixora-hq/nixora-cli/internal/cli.Commit=…".
var (
	Version   = "0.1.0"
	Commit    = "dev"
	BuildDate = ""
)

// str returns a value as text, or "" when it is missing.
func str(v any) string {
	if v == nil {
		return ""
	}
	s := strings.TrimSpace(fmt.Sprint(v))
	if s == "<nil>" {
		return ""
	}
	return output.Scrub(s)
}

func firstStr(vs ...any) string {
	for _, v := range vs {
		if s := str(v); s != "" {
			return s
		}
	}
	return ""
}

// ── 03.03 nixora --help ────────────────────────────────────────────────────

type helpEntry struct{ cmd, desc string }

var helpGroups = []struct {
	title   string
	entries []helpEntry
}{
	{"Account", []helpEntry{
		{"signup", "Create an account (email verification required)"},
		{"verify-email", "Confirm your email with the token you received"},
		{"login · logout", "Sign in on this device · sign out"},
		{"whoami · org", "Show identity · list organizations"},
	}},
	{"Project", []helpEntry{
		{"init", "Set up nixora.yaml for this project"},
		{"workload", "List, show, configure, (un)archive or delete workloads"},
	}},
	{"Deploy", []helpEntry{
		{"deploy", "Package, upload, verify and deploy (--dry-run previews)"},
		{"preflight", "Run advisory checks for supported workloads"},
		{"source status", "Check a source bundle’s verification"},
	}},
	{"Operate", []helpEntry{
		{"deployment", "List, show or read a step’s output"},
		{"status · logs", "Follow a deployment (--watch · --follow)"},
		{"explain", "Explain a failed deployment (--for-ai to paste)"},
		{"rollback", "Roll back to an earlier release"},
		{"approval", "List or decide production approvals"},
	}},
	{"Tools", []helpEntry{
		{"update", "Update the CLI to the latest release (--check only looks)"},
		{"doctor · version · completion", ""},
	}},
}

func help() {
	b := output.Bold
	fmt.Println("Deploy and operate Nixora workloads from your terminal.")
	fmt.Println()
	fmt.Println(b("Usage") + "  nixora <command> [flags]")
	fmt.Println()
	narrow := output.Width() < 70
	for _, g := range helpGroups {
		fmt.Println(b(g.title))
		for _, e := range g.entries {
			switch {
			case e.desc == "":
				fmt.Println("  " + e.cmd)
			case narrow:
				fmt.Println("  " + e.cmd)
				fmt.Println("      " + output.Muted(e.desc))
			default:
				pad := max(1, 18-utf8.RuneCountInString(e.cmd))
				fmt.Println("  " + e.cmd + strings.Repeat(" ", pad) + e.desc)
			}
		}
	}
	fmt.Println()
	fmt.Println(b("Flags") + "  --org --output --no-input --no-color --api-url --config")
	fmt.Println()
	fmt.Println("Run " + b("nixora <command> --help") + " for details.")
}

// ── 03.06 nixora version ───────────────────────────────────────────────────

func versionCommand(rawGlobals []string) error {
	s, _, _ := globals(rawGlobals)
	if s.format == "json" || s.format == "yaml" {
		v := map[string]any{"version": Version, "commit": Commit, "built": BuildDate, "go": runtime.Version(), "platform": runtime.GOOS + "/" + runtime.GOARCH}
		if s.format == "json" {
			return output.JSON(v)
		}
		return output.YAML(v)
	}
	build := "commit " + Commit
	if BuildDate != "" {
		build += ", built " + BuildDate
	}
	fmt.Println(output.Bold("nixora "+Version) + " " + output.Muted("("+build+")"))
	fmt.Println(output.Muted(runtime.Version() + " · " + runtime.GOOS + "/" + runtime.GOARCH))
	return nil
}

// ── 04.10 Login · session stored securely ──────────────────────────────────

func credentialStoreName() string {
	switch runtime.GOOS {
	case "windows":
		return "Windows Credential Manager"
	case "darwin":
		return "macOS Keychain"
	}
	return "the system keyring"
}

func loginSuccess(d map[string]any, orgID string) {
	user := mapValue(d["user"])
	org := mapValue(d["organization"])
	orgName := firstStr(org["name"], d["organization_name"])
	if orgName != "" || orgID != "" {
		label := orgName
		if label == "" {
			label = orgID
		} else if orgID != "" {
			label += output.MutedErr(" (" + orgID + ")")
		}
		output.Step("success", "Organization · "+label)
	}
	output.Step("success", "Session stored in "+credentialStoreName())
	who := firstStr(user["email"], user["name"])
	if who != "" {
		line := "Signed in as " + output.Bold(who)
		if orgName != "" {
			line += output.Muted(" · " + orgName)
		}
		fmt.Println(line)
	}
	fmt.Println()
	output.Next(
		output.NextStep{Command: "nixora init", Description: "set up this project"},
		output.NextStep{Command: "nixora deployment list", Description: "see recent deployments"},
	)
}

// ── 05.05 deploy --dry-run · local package preview ─────────────────────────

func packagePreview(root string, m source.Manifest, dry bool) {
	f := os.Stderr
	if dry {
		fmt.Fprintln(f, output.MutedErr("Local package preview — nothing is uploaded."))
		fmt.Fprintln(f)
	}
	sha := m.ChecksumSHA256
	if len(sha) > 12 {
		sha = sha[:8] + "…" + sha[len(sha)-4:]
	}
	arrow := " → "
	rows := []output.KV{
		{Label: "Project root", Value: root},
		{Label: "Included", Value: plural(m.FilesCount, "file", "files")},
		{Label: "Excluded", Value: plural(m.ExcludedCount, "path", "paths") + " by ignore rules"},
		{Label: "Archive", Value: output.Bytes(m.BundleSizeBytes) + " compressed"},
		{Label: "SHA-256", Value: sha},
		{Label: "Ignore sources", Value: strings.Join(m.IgnoreSources, arrow)},
	}
	width := 0
	for _, r := range rows {
		width = max(width, utf8.RuneCountInString(r.Label))
	}
	for _, r := range rows {
		fmt.Fprintln(f, output.MutedErr(r.Label+strings.Repeat(" ", width-utf8.RuneCountInString(r.Label)))+"  "+r.Value)
	}
	if len(m.Warnings) > 0 {
		fmt.Fprintln(f)
		for _, w := range m.Warnings {
			output.Notice("warning", w)
		}
	}
	if dry {
		fmt.Fprintln(f)
		output.Step("success", "Ready to deploy. Run `nixora deploy`")
	}
}

// ── 06.09 / 06.10 deployment succeeded / failed ────────────────────────────

func deploymentTrace(d map[string]any) string {
	dep := mapValue(d["deployment"])
	return firstStr(mapValue(d["_meta"])["trace_id"], dep["trace_id"])
}

func deploymentURL(dep map[string]any) string {
	result := mapValue(dep["result"])
	return firstStr(dep["url"], result["url"], result["deployment_url"], result["preview_url"], result["public_url"])
}

func elapsed(dep map[string]any) string {
	start, err1 := time.Parse(time.RFC3339Nano, str(dep["created_at"]))
	end, err2 := time.Parse(time.RFC3339Nano, str(dep["updated_at"]))
	if err1 != nil || err2 != nil || end.Before(start) {
		return ""
	}
	return output.Duration(end.Sub(start))
}

func failureOf(dep map[string]any) (step, code, message string) {
	result := mapValue(dep["result"])
	errMap := mapValue(dep["error"])
	step = firstStr(errMap["step"], result["failed_step"], result["step"], dep["failed_step"])
	code = firstStr(dep["failure_code"], errMap["code"], result["code"], result["failure_code"])
	message = firstStr(errMap["message"], result["message"], dep["failure_message"])
	return
}

// deploymentSummary prints the terminal state after a deploy or watch.
func deploymentSummary(d map[string]any) {
	dep := mapValue(d["deployment"])
	id := str(dep["id"])
	status := str(dep["status"])
	trace := deploymentTrace(d)
	took := elapsed(dep)
	fmt.Println()
	switch status {
	case "succeeded":
		line := output.Status(status)
		if took != "" {
			line += " " + output.Muted("in "+took)
		}
		fmt.Println(line)
		rows := []output.KV{{Label: "URL", Value: output.Link(deploymentURL(dep))}, {Label: "ID", Value: id}}
		if trace != "" {
			rows = append(rows, output.KV{Label: "Trace", Value: output.Trace(trace)})
		}
		output.KVs(2, rows...)
		fmt.Println()
		output.Next(output.NextStep{Command: "nixora logs " + id})
	case "failed":
		step, code, message := failureOf(dep)
		line := output.Status(status)
		if step != "" {
			line += " at " + step
		}
		if took != "" {
			line += " " + output.Muted("after "+took)
		}
		fmt.Println(line)
		if code != "" || message != "" {
			text := output.Bold(code)
			if code != "" && message != "" {
				text += output.Muted(" · ")
			}
			fmt.Println("  " + text + message)
		}
		if trace != "" {
			fmt.Println("  Trace " + output.Trace(trace))
		}
		fmt.Println()
		output.Next(
			output.NextStep{Command: "nixora explain " + id, Description: "what went wrong and how to fix it"},
			output.NextStep{Command: logsCommand(id, step), Description: "read the full log"},
		)
	default:
		fmt.Println(output.Status(status) + "  " + id)
		output.Next(output.NextStep{Command: "nixora status " + id + " --watch"})
	}
}

// ── 07.03 deployment show ──────────────────────────────────────────────────

func deploymentView(d map[string]any) {
	dep := mapValue(d["deployment"])
	snap := mapValue(dep["snapshot"])
	id := str(dep["id"])
	head := output.Status(str(dep["status"])) + "  " + output.Bold(id)
	where := []string{}
	for _, v := range []string{firstStr(dep["workload_name"], dep["workload_id"]), str(snap["environment"])} {
		if v != "" {
			where = append(where, v)
		}
	}
	if len(where) > 0 {
		head += "  " + output.Muted(strings.Join(where, " · "))
	}
	fmt.Println(head)
	fmt.Println()
	target := strings.Join(nonEmpty(str(snap["provider"]), str(snap["runtime"])), " · ")
	created := str(dep["created_at"])
	if a := output.Age(created); a != created {
		created += output.Muted("  (" + a + " ago)")
	}
	duration := elapsed(dep)
	rows := []output.KV{
		{Label: "Requested", Value: strings.Join(nonEmpty(str(dep["requested_by"]), created), " · ")},
		{Label: "Source", Value: strings.Join(nonEmpty(str(dep["source_bundle_id"]), short(str(dep["source_fingerprint"]))), " · ")},
		{Label: "Config", Value: prefixed("revision ", str(dep["config_revision"]))},
		{Label: "Target", Value: target},
		{Label: "Duration", Value: duration},
		{Label: "URL", Value: output.Link(deploymentURL(dep))},
	}
	if step, code, message := failureOf(dep); code != "" || message != "" {
		rows = append(rows,
			output.KV{Label: "Failed step", Value: step},
			output.KV{Label: "Code", Value: output.Bold(code)},
			output.KV{Label: "Message", Value: message})
	}
	output.KVs(0, rows...)
	if events, ok := d["events"].([]any); ok && len(events) > 0 {
		fmt.Println()
		fmt.Println(output.Bold("Events"))
		for _, e := range events {
			ev := mapValue(e)
			status := firstStr(ev["to_status"], ev["status"])
			fmt.Printf("  %s  %s\n", output.Dim(output.ClockTime(firstStr(ev["created_at"], ev["timestamp"], ev["occurred_at"]))), output.Status(status))
		}
	}
	if trace := deploymentTrace(d); trace != "" {
		fmt.Println()
		output.KVs(0, output.KV{Label: "Trace", Value: output.Trace(trace)})
	}
	if s := str(dep["status"]); !output.IsTerminalStatus(s) {
		fmt.Println()
		output.Next(output.NextStep{Command: "nixora status " + id + " --watch"})
	} else if s == "failed" {
		fmt.Println()
		output.Next(output.NextStep{Command: "nixora explain " + id})
	}
}

func nonEmpty(vs ...string) []string {
	out := []string{}
	for _, v := range vs {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func prefixed(prefix, v string) string {
	if v == "" {
		return ""
	}
	return prefix + v
}

func short(s string) string {
	if len(s) > 12 {
		return s[:7]
	}
	return s
}

// ── 08.01 explain · structured advice ──────────────────────────────────────

func adviceList(v any) []string {
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, it := range x {
			if s := str(it); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if x != "" {
			return []string{x}
		}
	}
	return nil
}

func explainView(id string, ctx map[string]any, advice map[string]any) {
	status := str(ctx["status"])
	head := output.Status(status) + "  " + output.Bold(id)
	if env := str(ctx["environment"]); env != "" {
		head += "  " + output.Muted(strings.Join(nonEmpty(str(ctx["workload_id"]), env), " · "))
	}
	fmt.Println(head)
	output.KVs(0,
		output.KV{Label: "Failed step", Value: str(ctx["failed_step"])},
		output.KV{Label: "Code", Value: output.Bold(str(ctx["error_code"]))},
		output.KV{Label: "Message", Value: str(ctx["message"])},
	)
	fmt.Println()
	if len(advice) == 0 {
		output.Message("warning", "No catalogued advice for this code — generic guidance")
		output.Numbered([]string{
			"Read the failed step: `nixora deployment step " + id + " " + firstStr(ctx["failed_step"], "<step>") + "`",
			"Check the logs: `nixora logs " + id + "`",
			"Contact support with the trace ID",
		})
	} else {
		if t := str(advice["title"]); t != "" {
			fmt.Println(output.Bold(t))
		}
		if x := str(advice["explanation"]); x != "" {
			fmt.Println(x)
		}
		if items := adviceList(advice["likely_causes"]); len(items) > 0 {
			fmt.Println()
			fmt.Println(output.Bold("Likely causes"))
			output.Bullets(items)
		}
		if items := adviceList(advice["fix_steps"]); len(items) > 0 {
			fmt.Println()
			fmt.Println(output.Bold("Fix steps"))
			output.Numbered(items)
		}
		fmt.Println()
		output.KVs(0,
			output.KV{Label: "Retry", Value: strings.Join(adviceList(advice["retry_guidance"]), " ")},
			output.KV{Label: "Support", Value: strings.Join(adviceList(advice["support_guidance"]), " ")},
		)
	}
	if trace := str(ctx["trace_id"]); trace != "" {
		output.KVs(0, output.KV{Label: "Trace", Value: output.Trace(trace)})
	}
	fmt.Println()
	output.Next(
		output.NextStep{Command: "nixora logs " + id, Description: "read the full log"},
		output.NextStep{Command: "nixora explain " + id + " --for-ai", Description: "copy context for an AI assistant"},
	)
}

// ── 09.08 doctor ───────────────────────────────────────────────────────────

type check struct {
	ok            bool
	warn          bool
	label, detail string
}

func doctorView(checks []check) {
	problems := 0
	for _, c := range checks {
		kind := "success"
		switch {
		case c.warn:
			kind = "warning"
		case !c.ok:
			kind = "error"
			problems++
		}
		output.Check(kind, c.label, c.detail)
	}
	fmt.Println()
	if problems == 0 {
		fmt.Printf("All %d checks passed.\n", len(checks))
		return
	}
	noun := "problems"
	if problems == 1 {
		noun = "problem"
	}
	fmt.Printf("%d %s found.\n", problems, noun)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// logsCommand points at the builder's build logs when the build failed.
func logsCommand(id, failedStep string) string {
	if failedStep == buildStep {
		return "nixora logs " + id + " --step " + buildStep
	}
	return "nixora logs " + id
}
