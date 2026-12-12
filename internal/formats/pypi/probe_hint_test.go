package pypi

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_PYPI_014_TheHintNamesTheIndexURL: the website of an index gives the hint with the address below /simple/; a simple index's
// project list, HTML or JSON, gives none, and neither does a refusal or a server's failure (R-PYPI-014, ADR-329). Microseconds; bodies
// of a few hundred bytes.
func TestR_PYPI_014_TheHintNamesTheIndexURL(t *testing.T) {
	site := `<!DOCTYPE html><html><head><title>PyPI</title><script src="/static/js/app.js"></script></head>` +
		`<body><form action="/search/"><input name="q"></form><a href="/help/">Help</a></body></html>`
	index := `<!DOCTYPE html><html><head><meta name="pypi:repository-version" content="1.1"><title>Simple index</title></head>` +
		`<body><a href="/simple/six/">six</a></body></html>`
	bare := `<html><body><a href="six/">six</a><a href="requests/">requests</a></body></html>`
	cases := []struct {
		name string
		a    formats.ProbeAnswer
		want string
	}{
		{
			"the website",
			formats.ProbeAnswer{Address: "https://pypi.org/", Status: 200, ContentType: "text/html; charset=utf-8", Body: []byte(site)},
			"https://pypi.org/ answered, but not with a simple index; index URLs usually end in /simple/ (try https://pypi.org/simple/).",
		},
		{
			"a page below /simple/",
			formats.ProbeAnswer{Address: "https://example.com/simple/", Status: 404, ContentType: "text/html", Body: []byte(site)},
			"https://example.com/simple/ answered, but not with a simple index; index URLs usually end in /simple/.",
		},
		{
			"JSON without projects",
			formats.ProbeAnswer{Address: "https://example.com/pypi", Status: 200, ContentType: "application/json", Body: []byte(`{"info":{}}`)},
			"https://example.com/pypi answered, but not with a simple index; index URLs usually end in /simple/ (try https://example.com/pypi/simple/).",
		},
		{"the project list", formats.ProbeAnswer{Address: "https://pypi.org/simple/", Status: 200, ContentType: "text/html", Body: []byte(index)}, ""},
		{"a list without a version", formats.ProbeAnswer{Address: "https://example.com/simple/", Status: 200, ContentType: "text/html", Body: []byte(bare)}, ""},
		{"the JSON list", formats.ProbeAnswer{
			Address: "https://pypi.org/simple/", Status: 200, ContentType: "application/vnd.pypi.simple.v1+json",
			Body: []byte(`{"meta":{"api-version":"1.1"},"projects":[{"name":"six"}]}`),
		}, ""},
		{"a refusal", formats.ProbeAnswer{Address: "https://pypi.org/", Status: http.StatusUnauthorized, ContentType: "text/html", Body: []byte(site)}, ""},
		{"a server's failure", formats.ProbeAnswer{Address: "https://pypi.org/", Status: http.StatusBadGateway, ContentType: "text/html", Body: []byte(site)}, ""},
	}
	for _, c := range cases {
		h, ok := remoteAdapter{}.ProbeHint(c.a)
		switch {
		case c.want == "" && ok:
			t.Errorf("%s: hint %+v, want none", c.name, h)
		case c.want != "" && (!ok || h.Code != HintSimpleIndexExpected || h.Message != c.want):
			t.Errorf("%s: hint %+v %v, want %q", c.name, h, ok, c.want)
		}
	}
}
