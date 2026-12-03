package npm

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_NPM_023_TheUpstreamTestHintsAtAWebsite: a ping that answers a web page below 500 (npm's site answers its 403 page) gets the
// hint that a registry's address is not a website, naming the address (ADR-329); a registry's JSON and a proxy's error page get none.
func TestR_NPM_023_TheUpstreamTestHintsAtAWebsite(t *testing.T) {
	const addr = "https://www.example.com/-/ping"
	for name, a := range map[string]formats.ProbeAnswer{
		"a 200 page":      {Address: addr, Status: 200, ContentType: "text/html; charset=utf-8", Body: []byte("<!doctype html>")},
		"a 403 page":      {Address: addr, Status: 403, ContentType: "text/html; charset=UTF-8", Body: []byte("<html><body>Just a moment</body></html>")},
		"an untyped page": {Address: addr, Status: 200, Body: []byte("<!DOCTYPE html><html></html>")},
	} {
		h, ok := remoteAdapter{}.ProbeHint(a)
		if !ok || h.Code != HintRegistryExpected || !strings.HasPrefix(h.Message, addr+" answered") || !strings.Contains(h.Message, "https://registry.npmjs.org/") {
			t.Errorf("%s: %v %+v", name, ok, h)
		}
	}
	for name, a := range map[string]formats.ProbeAnswer{
		"a registry's ping":   {Status: 200, ContentType: "application/json", Body: []byte("{}")},
		"a registry's 401":    {Status: 401, ContentType: "application/json", Body: []byte(`{"error":"unauthorized"}`)},
		"a proxy's 502 page":  {Status: 502, ContentType: "text/html", Body: []byte("<h1>Bad gateway</h1>")},
		"an untyped JSON 200": {Status: 200, Body: []byte("{}")},
	} {
		if h, ok := (remoteAdapter{}).ProbeHint(a); ok {
			t.Errorf("%s: hint %+v", name, h)
		}
	}
}
