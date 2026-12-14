package output

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// ── Glyphs (02.01) ─────────────────────────────────────────────────────────

type Glyph int

const (
	GlyphOK        Glyph = iota // ✓ done / success
	GlyphFail                   // ✗ failed / blocking
	GlyphWarn                   // ! warning
	GlyphActive                 // ● active
	GlyphPending                // ○ pending / queued
	GlyphAwaiting               // ◐ awaiting approval
	GlyphCancelled              // ⊘ cancelled
	GlyphQuestion               // ? question
	GlyphPointer                // › focused option / next step
	GlyphRetry                  // ↻ reconnecting / retrying
)

var glyphs = map[Glyph][2]string{
	GlyphOK: {"✓", "[ok]"}, GlyphFail: {"✗", "[x]"}, GlyphWarn: {"!", "[!]"},
	GlyphActive: {"●", "(*)"}, GlyphPending: {"○", "(o)"}, GlyphAwaiting: {"◐", "(~)"},
	GlyphCancelled: {"⊘", "[-]"}, GlyphQuestion: {"?", "?"}, GlyphPointer: {"›", ">"},
	GlyphRetry: {"↻", "(r)"},
}

var glyphTokens = map[Glyph]token{
	GlyphOK: tokSuccess, GlyphFail: tokDanger, GlyphWarn: tokWarning, GlyphActive: tokInfo,
	GlyphPending: tokMuted, GlyphAwaiting: tokWarning, GlyphCancelled: tokMuted,
	GlyphQuestion: tokAccent, GlyphPointer: tokAccent, GlyphRetry: tokWarning,
}

func glyphText(file *os.File, g Glyph) string {
	if unicodeEnabled(file) {
		return glyphs[g][0]
	}
	return glyphs[g][1]
}

func glyph(file *os.File, g Glyph) string { return paint(file, glyphTokens[g], glyphText(file, g)) }

// Kind maps message kinds used across the CLI onto glyphs.
func kindGlyph(kind string) Glyph {
	switch strings.ToLower(kind) {
	case "success", "ok":
		return GlyphOK
	case "warning", "warn":
		return GlyphWarn
	case "error", "fail":
		return GlyphFail
	case "retry":
		return GlyphRetry
	case "pending":
		return GlyphPending
	case "question":
		return GlyphQuestion
	}
	return GlyphActive
}

// ── StatusBadge (02.03) ────────────────────────────────────────────────────

func statusGlyph(status string) Glyph {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "succeeded", "success", "verified", "ready", "approved", "active", "healthy", "passed", "completed", "ok", "true":
		return GlyphOK
	case "failed", "failure", "rejected", "quarantined", "error", "blocking", "false":
		return GlyphFail
	case "cancelled", "canceled", "archived", "skipped", "not_run", "superseded", "expired":
		return GlyphCancelled
	case "awaiting_approval", "pending_approval":
		return GlyphAwaiting
	case "warning", "warnings", "stale":
		return GlyphWarn
	case "retrying", "reconnecting":
		return GlyphRetry
	case "queued", "pending", "waiting", "created", "uploaded", "draft":
		return GlyphPending
	}
	return GlyphActive
}

func statusLabel(status string) string {
	return strings.ReplaceAll(strings.TrimSpace(status), "_", " ")
}

// Status renders a status badge for stdout.
func Status(value any) string { return StatusOn(os.Stdout, value) }

// StatusOn renders "✓ succeeded", "● building", "◐ awaiting approval"…; glyph
// and word share the status colour, so meaning survives without colour.
func StatusOn(file *os.File, value any) string {
	s := fmt.Sprint(value)
	g := statusGlyph(s)
	t := glyphTokens[g]
	return paint(file, t, glyphText(file, g)+" "+statusLabel(s))
}

func statusWidth(file *os.File, value any) int {
	s := fmt.Sprint(value)
	return utf8.RuneCountInString(glyphText(file, statusGlyph(s))) + 1 + utf8.RuneCountInString(statusLabel(s))
}

// IsTerminalStatus reports a final deployment state.
func IsTerminalStatus(s string) bool {
	return s == "succeeded" || s == "failed" || s == "cancelled"
}

// ── Inline emphasis ────────────────────────────────────────────────────────

var backticks = regexp.MustCompile("`([^`]+)`")

// Inline bolds `commands` inside prose; without colour the backticks stay so
// the command is still visually delimited.
func Inline(file *os.File, text string) string {
	text = Scrub(text)
	if !colorEnabled(file) {
		return text
	}
	return backticks.ReplaceAllStringFunc(text, func(m string) string { return bold(file, strings.Trim(m, "`")) })
}

// Cmd renders a command to run (bold).
func Cmd(text string) string { return bold(os.Stdout, text) }

// CmdErr renders a command to run on stderr.
func CmdErr(text string) string { return bold(os.Stderr, text) }

// Muted and Dim render secondary text on stdout.
func Muted(text string) string    { return paint(os.Stdout, tokMuted, text) }
func Dim(text string) string      { return paint(os.Stdout, tokDim, text) }
func MutedErr(text string) string { return paint(os.Stderr, tokMuted, text) }

// Trace renders a trace ID in the info colour.
func Trace(id string) string    { return paint(os.Stdout, tokInfo, id) }
func TraceErr(id string) string { return paint(os.Stderr, tokInfo, id) }

// Link renders a URL in the info colour.
func Link(url string) string { return paint(os.Stdout, tokInfo, url) }

// Bold renders emphasis on stdout.
func Bold(text string) string { return bold(os.Stdout, text) }

// ── Message (02.06) ────────────────────────────────────────────────────────

// Notice writes a one-line message to stderr: "✓ Signed out." For warnings
// and errors the whole line takes the status colour.
func Notice(kind, message string) {
	g := kindGlyph(kind)
	message = Scrub(message)
	text := Inline(os.Stderr, message)
	if g == GlyphWarn || g == GlyphFail {
		text = paint(os.Stderr, glyphTokens[g], text)
	}
	fmt.Fprintln(os.Stderr, glyph(os.Stderr, g)+" "+text)
}

// Message writes a titled message to stderr; body lines are indented two
// characters beneath the coloured title.
func Message(kind, title string, body ...string) {
	g := kindGlyph(kind)
	fmt.Fprintln(os.Stderr, glyph(os.Stderr, g)+" "+paint(os.Stderr, glyphTokens[g], Scrub(title)))
	for _, line := range body {
		if line == "" {
			continue
		}
		fmt.Fprintln(os.Stderr, "  "+Inline(os.Stderr, line))
	}
}

// Step writes a completed-step line to stderr: "✓ Packaged 412 files · 1.1 MB".
func Step(kind, text string) {
	fmt.Fprintln(os.Stderr, glyph(os.Stderr, kindGlyph(kind))+" "+Inline(os.Stderr, text))
}

// Blank writes an empty separator line to stderr.
func Blank() { fmt.Fprintln(os.Stderr) }

// ── ApiError (02.04) ───────────────────────────────────────────────────────

type ErrorView struct {
	Title   string   // "Couldn't create the deployment"
	Code    string   // "PREFLIGHT_BLOCKING"
	Message string   // safe, human message
	Next    string   // command to run next
	Trace   string   // trace ID
	Details []string // extra safe lines
}

func Error(v ErrorView) {
	f := os.Stderr
	v.Title, v.Code, v.Message = Scrub(v.Title), Scrub(v.Code), Scrub(v.Message)
	fmt.Fprintln(f, glyph(f, GlyphFail)+" "+paint(f, tokDanger, v.Title))
	switch {
	case v.Code != "" && v.Message != "":
		fmt.Fprintln(f, "  "+bold(f, v.Code)+" "+paint(f, tokMuted, "·")+" "+Inline(f, v.Message))
	case v.Code != "":
		fmt.Fprintln(f, "  "+bold(f, v.Code))
	case v.Message != "":
		fmt.Fprintln(f, "  "+Inline(f, v.Message))
	}
	for _, d := range v.Details {
		fmt.Fprintln(f, "  "+Inline(f, d))
	}
	if v.Next != "" {
		fmt.Fprintln(f, "  Next: "+bold(f, v.Next))
	}
	if v.Trace != "" {
		fmt.Fprintln(f, "  Trace "+paint(f, tokInfo, v.Trace))
	}
}

// ── CommandBlock / next steps ──────────────────────────────────────────────

// NextStep is a command with an optional muted description.
type NextStep struct{ Command, Description string }

// Next prints "Next: nixora logs dep_…" or, for several commands, a list with
// aligned descriptions (06.10).
func Next(steps ...NextStep) {
	f := os.Stdout
	if len(steps) == 0 {
		return
	}
	if len(steps) == 1 {
		line := "Next: " + bold(f, steps[0].Command)
		if steps[0].Description != "" {
			line += "  " + paint(f, tokMuted, steps[0].Description)
		}
		fmt.Fprintln(f, line)
		return
	}
	width := 0
	for _, s := range steps {
		width = max(width, utf8.RuneCountInString(s.Command))
	}
	fmt.Fprintln(f, "Next:")
	narrow := terminalWidth(f) < 70
	for _, s := range steps {
		if s.Description == "" {
			fmt.Fprintln(f, "  "+bold(f, s.Command))
			continue
		}
		if narrow {
			fmt.Fprintln(f, "  "+bold(f, s.Command))
			fmt.Fprintln(f, "    "+paint(f, tokMuted, s.Description))
			continue
		}
		fmt.Fprintln(f, "  "+bold(f, padRight(s.Command, width))+"   "+paint(f, tokMuted, s.Description))
	}
}

// ── Sections, key/value, lists ─────────────────────────────────────────────

// Heading renders a bold section title on stdout.
func Heading(text string) { fmt.Println(bold(os.Stdout, text)) }

// KV prints aligned "Label   value" rows; labels are muted.
type KV struct{ Label, Value string }

func KVs(indent int, rows ...KV) {
	width := 0
	for _, r := range rows {
		width = max(width, utf8.RuneCountInString(r.Label))
	}
	pad := strings.Repeat(" ", indent)
	for _, r := range rows {
		if r.Value == "" {
			continue
		}
		fmt.Println(pad + paint(os.Stdout, tokMuted, padRight(r.Label, width)) + "  " + Scrub(r.Value))
	}
}

// Bullets prints "• item" lines indented by two.
func Bullets(items []string) {
	b := "•"
	if !unicodeEnabled(os.Stdout) {
		b = "-"
	}
	for _, it := range items {
		fmt.Println("  " + paint(os.Stdout, tokMuted, b) + " " + Inline(os.Stdout, it))
	}
}

// Numbered prints "1. item" lines indented by two.
func Numbered(items []string) {
	for i, it := range items {
		fmt.Printf("  %d. %s\n", i+1, Inline(os.Stdout, it))
	}
}

// Check prints one doctor-style checklist line: "✓ label · detail".
func Check(kind, label, detail string) {
	g := kindGlyph(kind)
	line := glyph(os.Stdout, g) + " " + Scrub(label)
	if detail != "" {
		line += paint(os.Stdout, tokMuted, " · "+Scrub(detail))
	}
	fmt.Println(line)
}

// ── Logs and live events ───────────────────────────────────────────────────

// ClockTime shortens an RFC 3339 timestamp to local HH:MM:SS.
func ClockTime(ts string) string {
	ts = strings.TrimSpace(ts)
	if ts == "" || ts == "<nil>" {
		return time.Now().Format("15:04:05")
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, ts); err == nil {
			return t.Local().Format("15:04:05")
		}
	}
	return ts
}

// LogLine prints "09:31:05  ERROR  message" with the level in its colour.
func LogLine(timestamp, level, message string) {
	badge := strings.ToUpper(strings.TrimSpace(level))
	if badge == "" || badge == "<NIL>" {
		badge = "INFO"
	}
	t := tokInfo
	switch badge {
	case "ERROR", "FATAL", "CRITICAL":
		t = tokDanger
	case "WARN", "WARNING":
		t = tokWarning
	case "DEBUG", "TRACE":
		t = tokDim
	}
	f := os.Stdout
	fmt.Fprintf(f, "%s  %s  %s\n", paint(f, tokDim, ClockTime(timestamp)), paint(f, t, padRight(badge, 5)), Scrub(message))
}

// EventHeader prints the live-event table header (06.05).
func EventHeader() {
	f := os.Stderr
	fmt.Fprintln(f, paint(f, tokMuted, padRight("TIME", 10)+padRight("STEP", 12)+"STATUS"))
}

// EventLine prints "09:31:19  builder     ● installing dependencies".
func EventLine(timestamp, step, status, message string) {
	f := os.Stderr
	g := statusGlyph(status)
	text := Scrub(message)
	if text == "" {
		text = statusLabel(status)
	}
	clock := padRight(ClockTime(timestamp), 10)
	if timestamp == "-" {
		clock = strings.Repeat(" ", 10)
	}
	fmt.Fprintln(f, paint(f, tokDim, clock)+padRight(step, 12)+glyph(f, g)+" "+text)
}

// Duration formats "3m 48s".
func Duration(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm %02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh %02dm", int(d.Hours()), int(d.Minutes())%60)
}

// Bytes formats "1.1 MB".
func Bytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// ── Prompt (02.02) ─────────────────────────────────────────────────────────

// Prompt renders "? Label › " on stderr. Secret prompts add "(input hidden)".
func Prompt(label string) { PromptWith(label, false) }

func PromptWith(label string, secret bool) {
	f := os.Stderr
	line := glyph(f, GlyphQuestion) + " " + label + " " + paint(f, tokMuted, glyphText(f, GlyphPointer)) + " "
	if secret {
		line += paint(f, tokDim, "(input hidden) ")
	}
	fmt.Fprint(f, line)
}

// Confirm renders "? Archive workload storefront? (y/N) ".
func Confirm(question string) {
	f := os.Stderr
	fmt.Fprint(f, glyph(f, GlyphQuestion)+" "+question+" "+paint(f, tokMuted, "(y/N)")+" ")
}

// PromptError renders a validation message under the prompt.
func PromptError(message string) {
	f := os.Stderr
	fmt.Fprintln(f, "  "+paint(f, tokDanger, glyphText(f, GlyphFail)+" "+message))
}

func padRight(s string, width int) string {
	n := utf8.RuneCountInString(s)
	if n >= width {
		return s
	}
	return s + strings.Repeat(" ", width-n)
}
