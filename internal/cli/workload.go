package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/nixora-hq/nixora-cli/internal/output"
)

// explicitWorkloadID reads the target of a destructive workload command. It
// never falls back to the workload in nixora.yaml: archive and delete must
// name the workload they act on, as `--workload-id <id>` (or positionally).
func explicitWorkloadID(command string, args []string, extra func(*flag.FlagSet)) (string, error) {
	positional := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		positional, args = args[0], args[1:]
	}
	f := flag.NewFlagSet("workload "+command, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	id := f.String("workload-id", "", "")
	extra(f)
	if e := f.Parse(args); e != nil {
		return "", &ExitError{2, e.Error()}
	}
	if f.NArg() > 0 {
		return "", &ExitError{2, fmt.Sprintf("unexpected argument %q; usage: `%s`", f.Arg(0), workloadUsage(command))}
	}
	flagID := strings.TrimSpace(*id)
	switch {
	case flagID != "" && positional != "" && flagID != positional:
		return "", &ExitError{2, fmt.Sprintf("conflicting workload IDs %q and %q; pass only `--workload-id <id>`", positional, flagID)}
	case flagID != "":
		return flagID, nil
	case positional != "":
		return positional, nil
	}
	return "", &ExitError{2, fmt.Sprintf("missing required value: --workload-id. Find it with `nixora workload list`, then run `%s`", workloadUsage(command))}
}

func archiveWorkload(ctx context.Context, args []string, s settings) error {
	var reason *string
	var confirm *bool
	id, e := explicitWorkloadID("archive", args, func(f *flag.FlagSet) {
		reason = f.String("reason", "", "")
		confirm = f.Bool("confirm", false, "")
	})
	if e != nil {
		return e
	}
	if !*confirm {
		return &ExitError{2, "archiving workload " + id + " requires --confirm"}
	}
	c, e := client(s)
	if e != nil {
		return e
	}
	d, e := c.Post(ctx, "/v1/workloads/"+id+"/archive", map[string]any{"reason": *reason}, newID())
	if e != nil {
		return e
	}
	if s.format == "human" {
		output.Notice("success", "Archived workload "+id)
	}
	return emit(s, d)
}

// unarchiveWorkload restores an archived workload so it can deploy again.
// Like archive, it acts only on the workload named on the command line.
func unarchiveWorkload(ctx context.Context, args []string, s settings) error {
	var reason *string
	id, e := explicitWorkloadID("unarchive", args, func(f *flag.FlagSet) {
		reason = f.String("reason", "", "")
	})
	if e != nil {
		return e
	}
	c, e := client(s)
	if e != nil {
		return e
	}
	body := map[string]any{}
	if *reason != "" {
		body["reason"] = *reason
	}
	d, e := c.Post(ctx, "/v1/workloads/"+id+"/unarchive", body, newID())
	if e != nil {
		return e
	}
	if s.format == "human" {
		output.Notice("success", "Unarchived workload "+id+" — it can be deployed again")
	}
	return emit(s, d)
}

func deleteWorkload(ctx context.Context, args []string, s settings) error {
	var confirm *bool
	id, e := explicitWorkloadID("delete", args, func(f *flag.FlagSet) {
		confirm = f.Bool("confirm", false, "")
	})
	if e != nil {
		return e
	}
	if !*confirm {
		return &ExitError{2, "permanently deleting workload " + id + " requires --confirm"}
	}
	c, e := client(s)
	if e != nil {
		return e
	}
	d, e := c.Do(ctx, http.MethodDelete, "/v1/workloads/"+id, nil, nil, map[string]string{"Idempotency-Key": newID()})
	if e != nil {
		return e
	}
	if s.format == "human" {
		output.Notice("success", "Deleted workload "+id)
	}
	return emit(s, d)
}

func workloadUsage(command string) string {
	if command == "unarchive" {
		return "nixora workload unarchive --workload-id <id>"
	}
	return "nixora workload " + command + " --workload-id <id> --confirm"
}
