package oci

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_OCI_021_TheUpstreamTestHintsAtAWebsite: a /v2/ that answers a web page below 500 (docker.io answers a page with 200,
// hub.docker.com with 404) gets the hint that a registry's address is the host of its API, naming the address (ADR-329); a
// registry's answer, its Bearer challenge and a proxy's error page get none.
func TestR_OCI_021_TheUpstreamTestHintsAtAWebsite(t *testing.T) {
	const addr = "https://www.example.io/v2/"
	for name, a := range map[string]formats.ProbeAnswer{
		"a 200 page": {Address: addr, Status: 200, ContentType: "text/html; charset=UTF-8", Body: []byte("<!doctype html>")},
		"a 404 page": {Address: addr, Status: 404, ContentType: "text/html", Body: []byte("<html><body>Page not found</body></html>")},
	} {
		h, ok := remoteAdapter{}.ProbeHint(a)
		if !ok || h.Code != HintRegistryExpected || !strings.HasPrefix(h.Message, addr+" answered") || !strings.Contains(h.Message, "https://registry-1.docker.io/") {
			t.Errorf("%s: %v %+v", name, ok, h)
		}
	}
	for name, a := range map[string]formats.ProbeAnswer{
		"a registry's 200":    {Status: 200, ContentType: "application/json", Body: []byte("{}")},
		"an empty 200":        {Status: 200},
		"a Bearer challenge":  {Status: 401, ContentType: "application/json", Body: []byte(`{"errors":[{"code":"UNAUTHORIZED"}]}`)},
		"a proxy's 503 page":  {Status: 503, ContentType: "text/html", Body: []byte("<h1>Service unavailable</h1>")},
		"an unparsable media": {Status: 200, ContentType: "text/html;;", Body: []byte("<html>")},
	} {
		if h, ok := (remoteAdapter{}).ProbeHint(a); ok {
			t.Errorf("%s: hint %+v", name, h)
		}
	}
}
