package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"strings"

	"github.com/nixora-hq/nixora-cli/internal/api"
	"github.com/nixora-hq/nixora-cli/internal/cli"
	"github.com/nixora-hq/nixora-cli/internal/output"
)

// Next actions for well-known API error codes (02.04 ApiError, 09.06–09.07).
var nextForCode = map[string]string{
	"EMAIL_VERIFICATION_REQUIRED": "nixora verify-email",
	"VERIFICATION_TOKEN_INVALID":  "nixora resend-verification",
	"INVALID_CREDENTIALS":         "nixora login",
	"DEVICE_REGISTRATION_INVALID": "nixora login",
	"PREFLIGHT_BLOCKING":          "nixora preflight <source-bundle-id>",
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := cli.Execute(ctx); err != nil {
		var exit *cli.ExitError
		if errors.As(err, &exit) {
			output.Notice("error", exit.Message)
			os.Exit(exit.Code)
		}
		var apiErr *api.APIError
		if errors.As(err, &apiErr) {
			code := 5
			if apiErr.Status == 401 || apiErr.Status == 403 {
				code = 3
			}
			if apiErr.Status == 400 || apiErr.Status == 422 {
				code = 2
			}
			renderAPIError(apiErr)
			os.Exit(code)
		}
		if errors.Is(err, context.Canceled) {
			output.Notice("warning", "Operation interrupted — nothing else was changed.")
			os.Exit(6)
		}
		output.Notice("error", strings.TrimSpace(err.Error()))
		os.Exit(1)
	}
}

func renderAPIError(e *api.APIError) {
	title := "The request failed"
	switch {
	case e.Status == 401:
		title = "You're not signed in"
	case e.Status == 403:
		title = "You don't have permission for this"
	case e.Status == 404:
		title = "Not found"
	case e.Status == 409:
		title = "Conflict with the current state"
	case e.Status == 429:
		title = "Too many requests — try again shortly"
	case e.Status >= 500:
		title = "The Nixora gateway is unavailable"
	case e.Status == 400 || e.Status == 422:
		title = "The request was rejected"
	}
	// Error() carries the friendly text for known codes; strip the trace
	// suffix because the trace gets its own line.
	message := e.Error()
	if e.TraceID != "" {
		message = strings.TrimSuffix(message, " (trace "+api.RedactText(e.TraceID)+")")
	}
	message = strings.TrimPrefix(message, e.Code+": ")
	if message == e.Code {
		message = ""
	}
	next := nextForCode[e.Code]
	if next == "" && e.Status == 401 {
		next = "nixora login"
	}
	var details []string
	if e.Retryable {
		details = append(details, "This is safe to retry.")
	}
	output.Error(output.ErrorView{
		Title:   title,
		Code:    e.Code,
		Message: message,
		Next:    next,
		Trace:   api.RedactText(e.TraceID),
		Details: details,
	})
}
