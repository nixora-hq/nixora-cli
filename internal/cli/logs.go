package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/nixora-hq/nixora-cli/internal/api"
	"github.com/nixora-hq/nixora-cli/internal/output"
)

// buildStep is the step whose output lives in details.build_logs of
// GET /v1/deployments/{id}/steps/{step} rather than in the deployment log.
const buildStep = "builder"

// logs prints a deployment's logs. The builder step's output comes from the
// step API's details.build_logs; `--step builder` prints only that.
func logs(ctx context.Context, args []string, s settings) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return &ExitError{2, "usage: nixora logs <deployment> [--step builder] [--follow]"}
	}
	id := args[0]
	f := flag.NewFlagSet("logs", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	follow := f.Bool("follow", false, "")
	step := f.String("step", "", "")
	if e := f.Parse(args[1:]); e != nil {
		return &ExitError{2, e.Error()}
	}
	if *step != "" && *step != buildStep {
		return &ExitError{2, fmt.Sprintf("--step supports %q only; use `nixora deployment step %s %s` for other steps", buildStep, id, *step)}
	}
	if *follow && s.format != "human" {
		return errors.New("--follow currently supports human output only; omit --follow for JSON or YAML logs")
	}
	if *follow && *step != "" {
		return &ExitError{2, "--follow cannot be combined with --step; build logs are fetched once the builder step reports them"}
	}
	c, e := client(s)
	if e != nil {
		return e
	}

	// Builder output: details.build_logs from the step API. A step that has
	// not run yet (or has no build logs) is not an error.
	var buildLines []any
	buildFound := false
	stepData, stepErr := c.Get(ctx, "/v1/deployments/"+url.PathEscape(id)+"/steps/"+buildStep, nil)
	if stepErr == nil {
		if raw, ok := mapValue(mapValue(stepData["step"])["details"])["build_logs"]; ok {
			buildLines, buildFound = normalizeBuildLogs(raw), true
		} else if raw, ok := mapValue(stepData["details"])["build_logs"]; ok {
			buildLines, buildFound = normalizeBuildLogs(raw), true
		}
	}

	if *step == buildStep {
		var apiErr *api.APIError
		if errors.As(stepErr, &apiErr) && apiErr.Status == 404 {
			return &ExitError{5, "the builder step hasn't run yet for deployment " + id + "; try `nixora status " + id + " --watch`"}
		}
		if stepErr != nil {
			return stepErr
		}
		if s.format != "human" {
			return emit(s, map[string]any{"deployment_id": id, "step": buildStep, "build_logs": buildLines})
		}
		if !buildFound || len(buildLines) == 0 {
			output.Notice("info", "No build logs yet for deployment "+id+".")
			return nil
		}
		printBuildLogs(buildLines)
		return nil
	}

	d, e := c.Get(ctx, "/v1/deployments/"+url.PathEscape(id)+"/logs", nil)
	if e != nil {
		return e
	}
	rows, ok := d["logs"].([]any)
	if s.format != "human" || !ok {
		if buildFound {
			d["build_logs"] = buildLines
		}
		return emit(s, d)
	}
	cursor := "log-0"
	for _, row := range rows {
		m := mapValue(row)
		if m["sequence"] != nil {
			cursor = "log-" + fmt.Sprint(m["sequence"])
		}
		// The builder's lines are shown from build_logs instead.
		if buildFound && strings.EqualFold(str(m["step"]), buildStep) {
			continue
		}
		output.LogLine(fmt.Sprint(m["timestamp"]), fmt.Sprint(m["level"]), fmt.Sprint(m["message"]))
	}
	if buildFound && len(buildLines) > 0 {
		if len(rows) > 0 {
			fmt.Println()
		}
		printBuildLogs(buildLines)
	}
	if *follow {
		return stream(ctx, c, "/v1/deployments/"+id+"/logs/stream", true, cursor)
	}
	return nil
}

// normalizeBuildLogs accepts build_logs as a multi-line string, a list of
// strings, or a list of {timestamp, level, message} objects.
func normalizeBuildLogs(raw any) []any {
	switch v := raw.(type) {
	case nil:
		return []any{}
	case string:
		text := strings.TrimRight(strings.ReplaceAll(v, "\r\n", "\n"), "\n")
		if text == "" {
			return []any{}
		}
		out := []any{}
		for _, line := range strings.Split(text, "\n") {
			out = append(out, line)
		}
		return out
	case []any:
		return v
	}
	return []any{fmt.Sprint(raw)}
}

// printBuildLogs renders the builder section: a heading, then each line —
// structured entries as timestamped log lines, plain text as-is.
func printBuildLogs(lines []any) {
	fmt.Println(output.Bold(buildStep) + output.Muted(fmt.Sprintf("  build logs · %d lines", len(lines))))
	for _, l := range lines {
		if m, ok := l.(map[string]any); ok {
			output.LogLine(firstStr(m["timestamp"], m["time"]), firstStr(m["level"], "info"), firstStr(m["message"], m["line"], m["text"]))
			continue
		}
		fmt.Println("  " + output.Scrub(fmt.Sprint(l)))
	}
}
