package output

import (
	"net/url"
	"regexp"
	"strings"
	"sync"
)

// The API gateway address is never shown to users. HideGateway registers it
// once the config is loaded; Scrub then replaces it — with or without a path,
// or as a bare host:port inside network errors — wherever text is printed.

const gatewayLabel = "the Nixora gateway"

var (
	hiddenMu sync.RWMutex
	hidden   []*regexp.Regexp
)

func HideGateway(raw string) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		return
	}
	patterns := []string{regexp.QuoteMeta(raw) + `[^\s"'<>]*`}
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		host := regexp.QuoteMeta(u.Host)
		patterns = append(patterns, `(?i)https?://`+host+`[^\s"'<>]*`, `(?i)\b`+host+`\b`)
		// A bare hostname is only distinctive when it is a real domain.
		if h := u.Hostname(); strings.Contains(h, ".") && h != "127.0.0.1" {
			patterns = append(patterns, `(?i)\b`+regexp.QuoteMeta(h)+`(:\d+)?\b`)
		}
	}
	hiddenMu.Lock()
	defer hiddenMu.Unlock()
	for _, p := range patterns {
		hidden = append(hidden, regexp.MustCompile(p))
	}
}

// Scrub removes the registered gateway address from text.
func Scrub(s string) string {
	hiddenMu.RLock()
	defer hiddenMu.RUnlock()
	for _, re := range hidden {
		s = re.ReplaceAllString(s, gatewayLabel)
	}
	return s
}
