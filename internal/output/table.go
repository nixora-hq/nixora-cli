package output

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/term"
)

// ── DataTable (02.05) ──────────────────────────────────────────────────────
// Uppercase muted headers, two-space gutters, status badges, relative ages,
// and truncation with "…" so a row never wraps.

// Table prints rows of objects. With no columns, every key is shown.
func Table(rows []any, columns ...string) {
	TableWithEmpty(rows, "No results found.", columns...)
}

// TableWithEmpty is Table with a custom empty-state message.
func TableWithEmpty(rows []any, empty string, columns ...string) {
	f := os.Stdout
	if len(rows) == 0 {
		fmt.Fprintln(f, paint(f, tokMuted, empty))
		return
	}
	if len(columns) == 0 {
		keySet := map[string]bool{}
		for _, row := range rows {
			for k := range asMap(row) {
				keySet[k] = true
			}
		}
		for k := range keySet {
			columns = append(columns, k)
		}
		sort.Strings(columns)
	}
	if len(columns) == 0 {
		fmt.Fprintln(f, paint(f, tokMuted, "No result fields to display."))
		return
	}
	headers := make([]string, len(columns))
	widths := make([]int, len(columns))
	for i, c := range columns {
		headers[i] = columnHeader(c)
		widths[i] = utf8.RuneCountInString(headers[i])
	}
	cells := make([][]string, len(rows))
	for ri, row := range rows {
		m := asMap(row)
		cells[ri] = make([]string, len(columns))
		for ci, c := range columns {
			value := "—"
			if v, ok := m[c]; ok && v != nil && fmt.Sprint(v) != "" {
				value = oneLine(Scrub(fmt.Sprint(v)))
				if c == "created_at" || c == "updated_at" {
					value = Age(value)
				}
			}
			cells[ri][ci] = value
			w := utf8.RuneCountInString(value)
			if isStatusColumn(c) {
				w = statusWidth(f, value)
			}
			widths[ci] = max(widths[ci], w)
		}
	}
	// Fit the terminal: cap wide columns, then shrink evenly if still too wide.
	for i := range widths {
		widths[i] = min(widths[i], 36)
	}
	available := terminalWidth(f) - 2*(len(columns)-1)
	for total(widths) > available {
		widest := 0
		for i := range widths {
			if widths[i] > widths[widest] {
				widest = i
			}
		}
		if widths[widest] <= 8 {
			break
		}
		widths[widest]--
	}
	var b strings.Builder
	for i, h := range headers {
		if i > 0 {
			b.WriteString("  ")
		}
		cell := truncate(h, widths[i])
		if i < len(headers)-1 {
			cell = padRight(cell, widths[i])
		}
		b.WriteString(paint(f, tokMuted, cell))
	}
	fmt.Fprintln(f, strings.TrimRight(b.String(), " "))
	for _, row := range cells {
		b.Reset()
		for i, value := range row {
			if i > 0 {
				b.WriteString("  ")
			}
			last := i == len(row)-1
			if isStatusColumn(columns[i]) && value != "—" {
				b.WriteString(StatusOn(f, value))
				if !last {
					b.WriteString(strings.Repeat(" ", max(0, widths[i]-statusWidth(f, value))))
				}
				continue
			}
			cell := truncate(value, widths[i])
			if value == "—" {
				cell = paint(f, tokDim, value)
				if !last {
					cell += strings.Repeat(" ", widths[i]-1)
				}
			} else if !last {
				cell = padRight(cell, widths[i])
			}
			b.WriteString(cell)
		}
		fmt.Fprintln(f, strings.TrimRight(b.String(), " "))
	}
}

// Footer prints a muted line under a table ("Showing 20 · more available").
func Footer(text string) { fmt.Println(paint(os.Stdout, tokMuted, text)) }

func isStatusColumn(c string) bool {
	return strings.EqualFold(c, "status") || strings.HasSuffix(c, "_status")
}

func columnHeader(c string) string {
	switch c {
	case "created_at":
		return "AGE"
	case "workload_id":
		return "WORKLOAD"
	case "deployment_id":
		return "DEPLOYMENT"
	case "config_revision":
		return "REV"
	case "deadline_at":
		return "DEADLINE"
	}
	return strings.ToUpper(strings.ReplaceAll(c, "_", " "))
}

// Age renders an RFC 3339 timestamp as "2h", "1d" — or the input unchanged.
func Age(ts string) string {
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return ts
	}
	d := time.Since(t)
	prefix := ""
	if d < 0 {
		d, prefix = -d, "in "
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%s%ds", prefix, int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%s%dm", prefix, int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%s%dh", prefix, int(d.Hours()))
	}
	return fmt.Sprintf("%s%dd", prefix, int(d.Hours()/24))
}

// ── Key/value objects ──────────────────────────────────────────────────────

// Map renders an API object: scalars as aligned muted-label rows, nested
// objects as bold sections indented by two, and arrays of objects as tables.
func Map(m map[string]any) error {
	mapAt(m, 0)
	return nil
}

func mapAt(m map[string]any, indent int) {
	if len(m) == 0 {
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		if k != "_meta" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	pad := strings.Repeat(" ", indent)
	var scalars, sections []string
	for _, k := range keys {
		switch v := m[k].(type) {
		case map[string]any:
			if len(v) > 0 {
				sections = append(sections, k)
			}
		case []any:
			if len(v) > 0 {
				if _, objects := v[0].(map[string]any); objects {
					sections = append(sections, k)
					continue
				}
			}
			scalars = append(scalars, k)
		default:
			scalars = append(scalars, k)
		}
	}
	// Status first, then the rest alphabetically.
	sort.SliceStable(scalars, func(i, j int) bool { return scalars[i] == "status" && scalars[j] != "status" })
	width := 0
	for _, k := range scalars {
		width = max(width, utf8.RuneCountInString(title(k)))
	}
	f := os.Stdout
	for _, k := range scalars {
		fmt.Println(pad + paint(f, tokMuted, padRight(title(k), width)) + "  " + scalarValue(k, m[k]))
	}
	for _, k := range sections {
		if indent == 0 && len(scalars) == 0 && len(sections) == 1 {
			// A lone wrapper object ({"workload": {...}}) needs no heading.
			if obj, ok := m[k].(map[string]any); ok {
				mapAt(obj, 0)
				continue
			}
		}
		if len(scalars) > 0 || k != sections[0] {
			fmt.Println()
		}
		fmt.Println(pad + bold(f, title(k)))
		switch v := m[k].(type) {
		case map[string]any:
			mapAt(v, indent+2)
		case []any:
			Table(v)
		}
	}
}

func scalarValue(k string, v any) string {
	f := os.Stdout
	if v == nil {
		return paint(f, tokDim, "—")
	}
	switch x := v.(type) {
	case bool:
		if x {
			return paint(f, tokSuccess, glyphText(f, GlyphOK)+" yes")
		}
		return paint(f, tokMuted, glyphText(f, GlyphCancelled)+" no")
	case []any:
		parts := make([]string, len(x))
		for i, p := range x {
			parts[i] = fmt.Sprint(p)
		}
		if len(parts) == 0 {
			return paint(f, tokDim, "—")
		}
		return Scrub(strings.Join(parts, paint(f, tokMuted, " · ")))
	case float64:
		if x == float64(int64(x)) {
			return fmt.Sprintf("%d", int64(x))
		}
	}
	s := Scrub(fmt.Sprint(v))
	switch {
	case isStatusColumn(k):
		return StatusOn(f, s)
	case k == "trace_id":
		return paint(f, tokInfo, s)
	case strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://"):
		return paint(f, tokInfo, s)
	case strings.HasSuffix(k, "_at"):
		if a := Age(s); a != s {
			return s + paint(f, tokMuted, "  ("+a+" ago)")
		}
	}
	return s
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	if m == nil {
		return map[string]any{}
	}
	return m
}

func terminalWidth(f *os.File) int {
	if f != nil && term.IsTerminal(int(f.Fd())) {
		if w, _, err := term.GetSize(int(f.Fd())); err == nil && w > 40 {
			return w
		}
	}
	return 100
}

// Width reports the stdout terminal width (100 when not a terminal).
func Width() int { return terminalWidth(os.Stdout) }

func title(s string) string {
	s = strings.ReplaceAll(s, "_", " ")
	if s == "" {
		return s
	}
	words := strings.Fields(s)
	for i, w := range words {
		switch w {
		case "id":
			words[i] = "ID"
		case "api", "url", "sha256", "tls", "ttl":
			words[i] = strings.ToUpper(w)
		}
	}
	s = strings.Join(words, " ")
	r := []rune(s)
	r[0] = []rune(strings.ToUpper(string(r[0])))[0]
	return string(r)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func truncate(s string, width int) string {
	if width < 1 || utf8.RuneCountInString(s) <= width {
		return s
	}
	if width <= 1 {
		return "…"
	}
	r := []rune(s)
	return string(r[:width-1]) + "…"
}

func total(ws []int) int {
	t := 0
	for _, w := range ws {
		t += w
	}
	return t
}
