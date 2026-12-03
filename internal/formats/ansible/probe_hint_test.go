package ansible

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_ANS_016_TheUpstreamTestHintsAtTheAPIRoot: an address that answers with the Galaxy's site, or with a document that is no API
// root (an API's v3 root), gets the hint that the API root usually ends in /api/, naming the address (H-860, ADR-329); an API root,
// a refusal and a server's failure get none.
func TestR_ANS_016_TheUpstreamTestHintsAtTheAPIRoot(t *testing.T) {
	const site = "https://galaxy.example.com/"
	page := formats.ProbeAnswer{Address: site, Status: 200, ContentType: "text/html", Body: []byte("<!doctype html><title>Galaxy</title>")}
	h, ok := remoteAdapter{}.ProbeHint(page)
	if !ok || h.Code != HintAPIRootExpected || !strings.HasPrefix(h.Message, site+" answered") || !strings.Contains(h.Message, "usually ends in /api/") {
		t.Fatalf("the site: %v %+v", ok, h)
	}
	for name, a := range map[string]formats.ProbeAnswer{
		"a v3 root":     {Status: 200, ContentType: "application/json", Body: []byte(`{"collections":"/api/v3/collections/"}`)},
		"a 404 page":    {Status: 404, ContentType: "text/html", Body: []byte("<h1>Not found</h1>")},
		"a long answer": {Status: 200, ContentType: "application/json", Body: []byte(`{"available_versions": {"v3"`), Cut: true},
	} {
		if _, ok := (remoteAdapter{}).ProbeHint(a); !ok {
			t.Errorf("%s: no hint", name)
		}
	}
	for name, a := range map[string]formats.ProbeAnswer{
		"an API root":    {Status: 200, ContentType: "application/json", Body: []byte(` {"available_versions": {"v3": "v3/", "v1": "v1/"}}`)},
		"a refusal":      {Status: 401, ContentType: "text/html", Body: []byte("<h1>Login</h1>")},
		"a failure":      {Status: 502, ContentType: "text/html", Body: []byte("<h1>Bad gateway</h1>")},
		"a rate limit":   {Status: 429, ContentType: "text/html", Body: []byte("<h1>Slow down</h1>")},
		"a root without": {Status: 200, ContentType: "application/json", Body: []byte(`{"available_versions": {"v1": "v1/"}}`)},
	} {
		if h, ok := (remoteAdapter{}).ProbeHint(a); ok {
			t.Errorf("%s: hint %+v", name, h)
		}
	}
}
