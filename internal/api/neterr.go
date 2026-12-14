package api

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strings"
	"syscall"
)

// NetworkError turns a transport failure into a message that never contains
// the gateway address. Go's *url.Error embeds the full request URL and dial
// errors embed host:port, so neither is passed through.
func NetworkError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	reason := ""
	var dnsErr *net.DNSError
	var netErr net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &netErr) && netErr.Timeout():
		return errors.New("the Nixora gateway didn't respond in time; try again")
	case errors.Is(err, syscall.ECONNREFUSED) || strings.Contains(strings.ToLower(err.Error()), "refused"):
		reason = "(connection refused)"
	case errors.As(err, &dnsErr):
		reason = "(name lookup failed)"
	case errors.Is(err, syscall.ECONNRESET):
		reason = "(connection reset)"
	case strings.Contains(strings.ToLower(err.Error()), "certificate") || strings.Contains(strings.ToLower(err.Error()), "tls"):
		reason = "(TLS handshake failed)"
	}
	var urlErr *url.Error
	if reason == "" && !errors.As(err, &urlErr) && !errors.As(err, &netErr) {
		return err // not a transport error; keep its own message
	}
	return errors.New(strings.TrimSpace("can't reach the Nixora gateway " + reason))
}
