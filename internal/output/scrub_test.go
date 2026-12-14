package output

import (
	"strings"
	"testing"
)

func TestScrubHidesGateway(t *testing.T) {
	hidden = nil
	HideGateway("http://localhost:8000/")
	HideGateway("https://api.staging.nixora.dev")
	cases := []string{
		`Get "http://localhost:8000/v1/deployments": dial tcp localhost:8000: connectex: refused`,
		`see https://api.staging.nixora.dev/v1/readyz?x=1 for status`,
		`dial tcp: lookup api.staging.nixora.dev: no such host`,
		`{"api_url": "https://api.staging.nixora.dev"}`,
	}
	for _, c := range cases {
		got := Scrub(c)
		for _, leak := range []string{"localhost:8000", "api.staging.nixora.dev"} {
			if strings.Contains(got, leak) {
				t.Errorf("Scrub(%q) = %q still contains %q", c, got, leak)
			}
		}
	}
	if got := Scrub("deployed to https://storefront.pages.dev"); got != "deployed to https://storefront.pages.dev" {
		t.Errorf("non-gateway URL was changed: %q", got)
	}
}
