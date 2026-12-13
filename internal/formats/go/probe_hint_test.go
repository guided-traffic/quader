package gomod

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_GO_013_TheHintNamesTheProxyURL: a web site's page gives the hint that GOPROXY takes a module proxy's URL, a module proxy's
// plain-text 404 the hint that a proxy of private modules holds no golang.org/x/mod; a list, a refusal and a server's failure give none
// (R-GO-013, ADR-329). Microseconds; bodies of a few dozen bytes.
func TestR_GO_013_TheHintNamesTheProxyURL(t *testing.T) {
	const probe = "https://example.com/golang.org/x/mod/@v/list"
	page := []byte("<!DOCTYPE html><html><body>Our company</body></html>")
	cases := []struct {
		name string
		a    formats.ProbeAnswer
		code string
	}{
		{"a web site", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "text/html; charset=utf-8", Body: page}, HintProxyExpected},
		{"a web site's 404 page", formats.ProbeAnswer{Address: probe, Status: http.StatusNotFound, ContentType: "text/html", Body: page}, HintProxyExpected},
		{"a page without a media type", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, Body: page}, HintProxyExpected},
		{"a proxy of private modules", formats.ProbeAnswer{
			Address: probe, Status: http.StatusNotFound, ContentType: "text/plain; charset=utf-8", Body: []byte("not found: unknown module"),
		}, HintPrivateProxy},
		{"a proxy's 410", formats.ProbeAnswer{Address: probe, Status: http.StatusGone, ContentType: "text/plain", Body: []byte("gone")}, HintPrivateProxy},
		{"the list", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "text/plain; charset=utf-8", Body: []byte("v0.30.0\nv0.31.0\n")}, ""},
		{"a refusal", formats.ProbeAnswer{Address: probe, Status: http.StatusUnauthorized, ContentType: "text/html", Body: page}, ""},
		{"a server's failure", formats.ProbeAnswer{Address: probe, Status: http.StatusBadGateway, ContentType: "text/plain", Body: []byte("bad gateway")}, ""},
	}
	for _, c := range cases {
		h, ok := remoteAdapter{}.ProbeHint(c.a)
		switch {
		case c.code == "" && ok:
			t.Errorf("%s: hint %+v, want none", c.name, h)
		case c.code != "" && (!ok || h.Code != c.code || len(h.Message) <= len(probe) || h.Message[:len(probe)] != probe):
			t.Errorf("%s: hint %+v %v, want %s with a sentence that names the address", c.name, h, ok, c.code)
		}
	}
}
