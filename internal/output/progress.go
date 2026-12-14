package output

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Progress (02.03). Spinners and bars draw on stderr only in a TTY; elsewhere
// a single line is printed when the work finishes, so CI logs stay readable.

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
var asciiFrames = []string{"|", "/", "-", "\\"}

// StartSpinner shows "● Verifying bundle bnd_0051…  12s" while work runs.
// The returned function stops it and prints the final status line; an empty
// final message just clears the spinner.
func StartSpinner(message string) func(kind, final string) {
	f := os.Stderr
	message = Scrub(message)
	start := time.Now()
	if !interactive(f) {
		return func(kind, final string) {
			if final != "" {
				fmt.Fprintln(f, glyph(f, kindGlyph(kind))+" "+Inline(f, final))
			}
		}
	}
	frames := spinnerFrames
	if !unicodeEnabled(f) {
		frames = asciiFrames
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	var once sync.Once
	go func() {
		defer close(done)
		ticker := time.NewTicker(90 * time.Millisecond)
		defer ticker.Stop()
		for i := 0; ; i++ {
			elapsed := ""
			if s := time.Since(start); s >= 2*time.Second {
				elapsed = "  " + paint(f, tokDim, Duration(s))
			}
			fmt.Fprintf(f, "\r\x1b[2K%s %s%s", paint(f, tokInfo, frames[i%len(frames)]), Inline(f, message), elapsed)
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
		}
	}()
	return func(kind, final string) {
		once.Do(func() {
			close(stop)
			<-done
			elapsed := ""
			if s := time.Since(start); s >= 2*time.Second {
				elapsed = "  " + paint(f, tokDim, Duration(s))
			}
			if final == "" { // just clear the spinner line
				fmt.Fprint(f, "\r\x1b[2K")
				return
			}
			fmt.Fprintf(f, "\r\x1b[2K%s %s%s\n", glyph(f, kindGlyph(kind)), Inline(f, final), elapsed)
		})
	}
}

// ProgressReader wraps r and draws "● Uploading ███████░░░░  58%  640 KB / 1.1 MB".
type ProgressReader struct {
	r      io.Reader
	label  string
	total  int64
	read   atomic.Int64
	last   time.Time
	drawn  bool
	active bool
}

func NewProgressReader(r io.Reader, label string, total int64) *ProgressReader {
	return &ProgressReader{r: r, label: label, total: total, active: interactive(os.Stderr)}
}

func (p *ProgressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.read.Add(int64(n))
	if p.active && (time.Since(p.last) > 80*time.Millisecond || err == io.EOF) {
		p.last = time.Now()
		p.draw()
	}
	return n, err
}

func (p *ProgressReader) bar(width int) string {
	f := os.Stderr
	done := p.read.Load()
	ratio := 0.0
	if p.total > 0 {
		ratio = min(1, float64(done)/float64(p.total))
	}
	fill := int(ratio * float64(width))
	full, rest := "█", "░"
	if !unicodeEnabled(f) {
		full, rest = "#", "."
	}
	return paint(f, tokInfo, strings.Repeat(full, fill)) + paint(f, tokDim, strings.Repeat(rest, width-fill)) +
		fmt.Sprintf("  %3d%%  ", int(ratio*100)) + paint(f, tokMuted, Bytes(done)+" / "+Bytes(p.total))
}

func (p *ProgressReader) draw() {
	f := os.Stderr
	width := 20
	if terminalWidth(f) < 70 {
		width = 10
	}
	fmt.Fprintf(f, "\r\x1b[2K%s %s  %s", glyph(f, GlyphActive), p.label, p.bar(width))
	p.drawn = true
}

// Finish replaces the bar with a final status line.
func (p *ProgressReader) Finish(kind, final string) {
	f := os.Stderr
	if p.drawn {
		fmt.Fprint(f, "\r\x1b[2K")
	}
	fmt.Fprintln(f, glyph(f, kindGlyph(kind))+" "+Inline(f, final))
}
