package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nixora-hq/nixora-cli/internal/output"
)

// supportedEnvironments lists the only environments a workload can be created in.
var supportedEnvironments = []string{"preview", "dev", "staging", "qa", "prod", "uat"}

func environmentOptions() string { return strings.Join(supportedEnvironments, ", ") }

// parseEnvironment normalizes case and surrounding space, and rejects anything
// outside supportedEnvironments.
func parseEnvironment(v string) (string, error) {
	env := strings.ToLower(strings.TrimSpace(v))
	if slices.Contains(supportedEnvironments, env) {
		return env, nil
	}
	return "", &ExitError{2, fmt.Sprintf("unsupported environment %q; supported environments: %s", v, environmentOptions())}
}

// requireEnvironment returns a supported environment from the flag or an
// interactive prompt. A bad flag value fails; a bad answer is asked again.
func requireEnvironment(v string, noInput bool) (string, error) {
	if strings.TrimSpace(v) != "" {
		return parseEnvironment(v)
	}
	for {
		answer, err := requireField("", "environment", "Environment ("+environmentOptions()+")", noInput)
		if err != nil {
			return "", err
		}
		env, err := parseEnvironment(answer)
		if err == nil {
			return env, nil
		}
		output.PromptError(err.Error())
	}
}
