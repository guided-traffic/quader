package rubygems

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_GEMS_018_TheHintNamesAGemSourcesURL: a site's page gives the hint that a gem source's URL is the one a Gemfile names, a 404 of
// versions that the source serves no compact index, a versions without --- that it is no compact index; rubygems.org's versions (its
// line created_at first [V-live]), one cut after 64 KiB, a refusal and a server's failure give none (R-GEMS-018, Q-GEMS-49). Unit,
// microseconds; bodies of a few dozen bytes.
func TestR_GEMS_018_TheHintNamesAGemSourcesURL(t *testing.T) {
	const probe = "https://gems.example.com/versions"
	page := []byte("<!DOCTYPE html><html><body>Our gems</body></html>")
	versions := []byte("created_at: 2026-12-01T00:00:04Z\n---\nrails 8.1.1 7a5d0e8f4b0a6c3e2d1f0e9d8c7b6a59\n")
	cases := []struct {
		name string
		a    formats.ProbeAnswer
		code string
	}{
		{"a gem's page on rubygems.org", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "text/html; charset=utf-8", Body: page}, HintWebPage},
		{"a site's 404 page", formats.ProbeAnswer{Address: probe, Status: http.StatusNotFound, ContentType: "text/html", Body: page}, HintWebPage},
		{"a page without a media type", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, Body: page}, HintWebPage},
		{"a source without a compact index", formats.ProbeAnswer{Address: probe, Status: http.StatusNotFound, ContentType: "text/plain", Body: []byte("Not Found")}, HintNoCompactIndex},
		{"a 410", formats.ProbeAnswer{Address: probe, Status: http.StatusGone}, HintNoCompactIndex},
		{"a file without ---", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "text/plain", Body: []byte("rails 8.1.1 abc\n")}, HintIndexUnreadable},
		{"JSON", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "application/json", Body: []byte(`{"versions":[]}`)}, HintIndexUnreadable},
		{"rubygems.org's versions", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "text/plain; charset=utf-8", Body: versions, Cut: true}, ""},
		{"a versions without created_at", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "text/plain", Body: []byte("---\nrack 3.2.9 abc\n")}, ""},
		{"a refusal", formats.ProbeAnswer{Address: probe, Status: http.StatusUnauthorized, ContentType: "text/html", Body: page}, ""},
		{"a server's failure", formats.ProbeAnswer{Address: probe, Status: http.StatusBadGateway, ContentType: "text/html", Body: page}, ""},
	}
	for _, c := range cases {
		h, ok := remoteAdapter{}.ProbeHint(c.a)
		switch {
		case c.code == "" && ok:
			t.Errorf("%s: hint %+v, want none", c.name, h)
		case c.code != "" && (!ok || h.Code != c.code || !strings.HasPrefix(h.Message, c.a.Address+" ")):
			t.Errorf("%s: hint %+v %v, want %s with a sentence that names the address", c.name, h, ok, c.code)
		}
	}
}

// TestR_GEMS_018_TheConnectionTestNamesWhereTheIndexAndTheSearchAre: the facts of a versions the hint passed name the compact index the
// remote reads, index.rubygems.org for rubygems.org (Q-GEMS-17) and the source for any other, the time created_at names where it names
// one, and the search API (R-GEMS-018, Q-GEMS-49). Unit, microseconds.
func TestR_GEMS_018_TheConnectionTestNamesWhereTheIndexAndTheSearchAre(t *testing.T) {
	facts := func(address, body string) []string {
		var out []string
		for _, f := range (remoteAdapter{}).ProbeFacts(formats.ProbeAnswer{Address: address, Status: http.StatusOK, Body: []byte(body)}) {
			out = append(out, f.Name+"="+f.Value)
		}
		return out
	}
	cases := []struct {
		address, body string
		want          []string
	}{
		{"https://rubygems.org/versions", "created_at: 2026-12-01T00:00:04Z\n---\n", []string{
			"indexUrl=https://index.rubygems.org/", "created=2026-12-01T00:00:04Z", "searchUrl=https://rubygems.org/api/v1/search.json",
		}},
		{"https://gems.example.com:8443/private/versions", "created_at: not a time\n---\n", []string{
			"indexUrl=https://gems.example.com:8443/private/", "searchUrl=https://gems.example.com:8443/private/api/v1/search.json",
		}},
		{"https://gems.example.com/", "---\n", nil},
	}
	for _, c := range cases {
		if got := facts(c.address, c.body); !slices.Equal(got, c.want) {
			t.Errorf("%s: facts %q, want %q", c.address, got, c.want)
		}
	}
}
