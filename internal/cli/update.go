package cli

import (
	"context"
	"flag"
	"io"
	"os"

	"github.com/nixora-hq/nixora-cli/internal/output"
	"github.com/nixora-hq/nixora-cli/internal/update"
)

// updateCommand runs before the config is loaded, so an update can still fix a
// CLI that is too old to read its config file.
func updateCommand(ctx context.Context, rawGlobals, args []string) error {
	s, pre, err := globals(rawGlobals)
	if err != nil {
		return &ExitError{2, err.Error()}
	}
	// --check is not a global flag, so take it out before parsing those.
	check := false
	var others []string
	for _, a := range args {
		if a == "--check" {
			check = true
			continue
		}
		others = append(others, a)
	}
	tail, rest, err := globals(others)
	if err != nil {
		return &ExitError{2, err.Error()}
	}
	s = mergeSettings(s, tail)
	if s.noColor {
		_ = os.Setenv("NO_COLOR", "1")
	}
	f := flag.NewFlagSet("update", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	if err := f.Parse(append(pre, rest...)); err != nil || f.NArg() > 0 {
		return &ExitError{2, "usage: `nixora update [--check]`"}
	}
	if Commit == "dev" && !check {
		return &ExitError{2, "this is a development build; `nixora update` only updates published releases. Download one from " + update.RepoURL + "/releases"}
	}

	human := s.format == "human"
	spin := func(message string) func(kind, final string) {
		if human {
			return output.StartSpinner(message)
		}
		return func(string, string) {}
	}

	finish := spin("Checking for updates…")
	latest, err := update.Latest(ctx)
	finish("info", "")
	if err != nil {
		return err
	}
	available, err := update.Newer(latest, Version)
	if err != nil {
		return err
	}
	result := map[string]any{"current_version": Version, "latest_version": latest, "update_available": available, "updated": false}
	if !available {
		if human {
			output.Notice("success", "nixora "+Version+" is up to date.")
			return nil
		}
		return emit(s, result)
	}
	if check {
		if human {
			output.Notice("info", "nixora "+latest+" is available (you have "+Version+"). Run `nixora update` to install it.")
			return nil
		}
		return emit(s, result)
	}

	finish = spin("Installing nixora " + latest + "…")
	path, err := update.Install(ctx, latest)
	if err != nil {
		finish("info", "")
		return err
	}
	finish("success", "Updated nixora "+Version+" → "+latest+" ("+path+")")
	if human {
		return nil
	}
	result["updated"] = true
	result["path"] = path
	return emit(s, result)
}
