package output

// Design tokens from the "Nixora CLI — Terminal UX" Figma file (02.01 Tokens).
// Every colour exists in a dark and a light variant; meaning never relies on
// colour alone because each status also carries a glyph and a word.

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/term"
)

type token int

const (
	tokFG token = iota
	tokMuted
	tokDim
	tokAccent
	tokSuccess
	tokWarning
	tokDanger
	tokInfo
)

type rgb struct{ r, g, b uint8 }

func hex(s string) rgb {
	v, _ := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	return rgb{uint8(v >> 16), uint8(v >> 8), uint8(v)}
}

var palettes = map[bool]map[token]rgb{
	false: { // dark
		tokFG: hex("#E6EDF3"), tokMuted: hex("#9DA7B3"), tokDim: hex("#7D8590"),
		tokAccent: hex("#8B98FF"), tokSuccess: hex("#3FB950"), tokWarning: hex("#D29922"),
		tokDanger: hex("#F85149"), tokInfo: hex("#56C7D9"),
	},
	true: { // light
		tokFG: hex("#1F2328"), tokMuted: hex("#57606A"), tokDim: hex("#6E7781"),
		tokAccent: hex("#4F5BD5"), tokSuccess: hex("#1A7F37"), tokWarning: hex("#9A6700"),
		tokDanger: hex("#CF222E"), tokInfo: hex("#0E7490"),
	},
}

// Fallback for terminals without 24-bit colour: the nearest of the 16 ANSI
// colours, which every terminal theme already tunes for legibility.
var ansi16 = map[token]string{
	tokFG: "39", tokMuted: "90", tokDim: "90", tokAccent: "94",
	tokSuccess: "32", tokWarning: "33", tokDanger: "31", tokInfo: "36",
}

const reset = "\x1b[0m"

var (
	setupOnce sync.Once
	lightMode bool
	trueColor bool
	asciiOnly bool
)

func setup() {
	setupOnce.Do(func() {
		enableVirtualTerminal()
		switch strings.ToLower(os.Getenv("NIXORA_THEME")) {
		case "light":
			lightMode = true
		case "dark":
			lightMode = false
		default:
			// COLORFGBG="fg;bg" — a light background is 7 or 15.
			parts := strings.Split(os.Getenv("COLORFGBG"), ";")
			bg := parts[len(parts)-1]
			lightMode = bg == "7" || bg == "15"
		}
		ct := strings.ToLower(os.Getenv("COLORTERM"))
		trueColor = ct == "truecolor" || ct == "24bit" || os.Getenv("WT_SESSION") != "" ||
			os.Getenv("TERM_PROGRAM") == "vscode" || os.Getenv("TERM_PROGRAM") == "iTerm.app" ||
			os.Getenv("TERM_PROGRAM") == "WezTerm"
		asciiOnly = os.Getenv("NIXORA_ASCII") != "" || os.Getenv("TERM") == "dumb"
	})
}

func interactive(file *os.File) bool { return file != nil && term.IsTerminal(int(file.Fd())) }

// forced honours the CLICOLOR_FORCE / FORCE_COLOR conventions, e.g. for CI
// systems that render ANSI colour in their logs.
func forced() bool {
	return os.Getenv("CLICOLOR_FORCE") != "" && os.Getenv("CLICOLOR_FORCE") != "0" ||
		os.Getenv("FORCE_COLOR") != "" && os.Getenv("FORCE_COLOR") != "0"
}

func colorEnabled(file *os.File) bool {
	setup()
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	return forced() || interactive(file) && os.Getenv("TERM") != "dumb"
}

// unicodeEnabled decides between the glyph and its ASCII twin. Non-TTY output
// (CI logs, pipes) always uses ASCII so it survives any encoding.
func unicodeEnabled(file *os.File) bool {
	setup()
	return !asciiOnly && (interactive(file) || forced())
}

func fgCode(t token) string {
	if trueColor {
		c := palettes[lightMode][t]
		return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", c.r, c.g, c.b)
	}
	return "\x1b[" + ansi16[t] + "m"
}

// paint colours text with a design token when colour is enabled on file.
func paint(file *os.File, t token, text string) string {
	if text == "" || !colorEnabled(file) {
		return text
	}
	return fgCode(t) + text + reset
}

// bold renders "CLI / Mono 13 Bold": names and commands to run.
func bold(file *os.File, text string) string {
	if text == "" || !colorEnabled(file) {
		return text
	}
	return "\x1b[1m" + text + "\x1b[22m"
}
