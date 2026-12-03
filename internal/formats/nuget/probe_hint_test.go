package nuget

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_NUGET_014_TheUpstreamTestHintsAtTheServiceIndex: an address that answers with nuget.org's site, a v2 feed's XML or a storage
// account's 400 gets the hint that a feed's address is its service index, naming the address (ADR-329); a service index that lacks a
// resource Quader needs is named as its first request names it (Q-NUGET-14); a usable service index, a refusal and a failure get none.
func TestR_NUGET_014_TheUpstreamTestHintsAtTheServiceIndex(t *testing.T) {
	const addr = "https://www.example.org/"
	for name, a := range map[string]formats.ProbeAnswer{
		"the site":      {Address: addr, Status: 200, ContentType: "text/html", Body: []byte("<!doctype html><title>NuGet Gallery</title>")},
		"a v2 feed":     {Address: addr, Status: 200, ContentType: "application/xml", Body: []byte(`<service xml:base="https://www.example.org/api/v2"/>`)},
		"a storage 400": {Address: addr, Status: 400, ContentType: "application/xml", Body: []byte(`<Error><Code>InvalidUri</Code></Error>`)},
		"a 404":         {Address: addr, Status: 404, ContentType: "application/json", Body: []byte(`{"resources":[{"@id":"x"}]}`)},
	} {
		h, ok := remoteAdapter{}.ProbeHint(a)
		if !ok || h.Code != HintServiceIndexExpected || !strings.HasPrefix(h.Message, addr+" answered") || !strings.Contains(h.Message, "/v3/index.json") {
			t.Errorf("%s: %v %+v", name, ok, h)
		}
	}

	incomplete := formats.ProbeAnswer{
		Address: addr, Status: 200, ContentType: "application/json",
		Body: []byte(`{"version":"3.0.0","resources":[{"@id":"https://www.example.org/reg/","@type":"RegistrationsBaseUrl/3.6.0"}]}`),
	}
	h, ok := remoteAdapter{}.ProbeHint(incomplete)
	if !ok || h.Code != HintServiceIndexIncomplete || !strings.Contains(h.Message, "PackageBaseAddress/3.0.0") {
		t.Fatalf("an index without the content resource: %v %+v", ok, h)
	}

	usable := `{"version":"3.0.0","resources":[` +
		`{"@id":"https://www.example.org/flat/","@type":"PackageBaseAddress/3.0.0"},` +
		`{"@id":"https://www.example.org/reg/","@type":"RegistrationsBaseUrl/3.6.0"}]}`
	for name, a := range map[string]formats.ProbeAnswer{
		"a service index":  {Status: 200, ContentType: "application/json", Body: []byte(usable)},
		"a long object":    {Status: 200, ContentType: "application/json", Body: []byte(`{"version":"3.0.0","resources":[`), Cut: true},
		"a refusal":        {Status: 401, ContentType: "text/html", Body: []byte("<h1>Login</h1>")},
		"a server failure": {Status: 503, ContentType: "text/html", Body: []byte("<h1>Unavailable</h1>")},
	} {
		if h, ok := (remoteAdapter{}).ProbeHint(a); ok {
			t.Errorf("%s: hint %+v", name, h)
		}
	}
}
