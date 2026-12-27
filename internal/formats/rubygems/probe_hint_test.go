package rubygems

import (
	"context"
	"errors"
	"net/http"
	"net/url"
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

// TestR_GEMS_018_TheConnectionTestNamesWhereTheIndexAndTheSearchAre: the stage Format of a versions the hint passed names the search API
// below the source. The stage index names the compact index the remote reads and the time created_at names, where it names one: for
// rubygems.org from the versions asked on index.rubygems.org (Q-GEMS-17), for any other source from the answer the test has, with nothing
// asked. It fails for an answer that is no versions, and hands a request that failed to the test to word (R-GEMS-018, Q-GEMS-49,
// Q-GEMS-12790). Unit, microseconds.
func TestR_GEMS_018_TheConnectionTestNamesWhereTheIndexAndTheSearchAre(t *testing.T) {
	const own, central = "https://gems.example.com:8443/private/versions", "https://rubygems.org/versions"
	read := func(address, body string) formats.ProbeAnswer {
		return formats.ProbeAnswer{Address: address, Status: http.StatusOK, ContentType: "text/plain", Body: []byte(body)}
	}
	names := func(facts []formats.ProbeFact) []string {
		var out []string
		for _, f := range facts {
			out = append(out, f.Name+"="+f.Value)
		}
		return out
	}
	for address, want := range map[string][]string{
		central:                     {"searchUrl=https://rubygems.org/api/v1/search.json"},
		own:                         {"searchUrl=https://gems.example.com:8443/private/api/v1/search.json"},
		"https://gems.example.com/": nil,
	} {
		if got := names(remoteAdapter{}.ProbeFacts(read(address, "---\n"))); !slices.Equal(got, want) {
			t.Errorf("%s: facts %q, want %q", address, got, want)
		}
	}

	const onIndex = "https://index.rubygems.org/versions"
	refused := errors.New("refused")
	cases := []struct {
		name, address, body string
		index               formats.ProbeAnswer
		err                 error
		asked               bool
		code                string
		facts               []string
	}{
		{
			name: "rubygems.org", address: central, body: "created_at: 2026-11-01T00:00:04Z\n---\n", asked: true,
			index: read(onIndex, "created_at: 2026-12-01T00:00:04Z\n---\n"),
			facts: []string{"indexUrl=https://index.rubygems.org/", "created=2026-12-01T00:00:04Z"},
		},
		{
			name: "a source with its own index", address: own, body: "created_at: 2026-12-01T00:00:04Z\n---\n",
			facts: []string{"indexUrl=https://gems.example.com:8443/private/", "created=2026-12-01T00:00:04Z"},
		},
		{
			name: "a created_at that is no time", address: own, body: "created_at: not a time\n---\n",
			facts: []string{"indexUrl=https://gems.example.com:8443/private/"},
		},
		{
			name: "an index host that refuses", address: central, body: "---\n", asked: true, code: ReasonIndexHostUnreadable,
			index: formats.ProbeAnswer{Address: onIndex, Status: http.StatusForbidden, Body: []byte("---\n")},
			facts: []string{"indexUrl=https://index.rubygems.org/"},
		},
		{
			name: "an index host's web page", address: central, body: "---\n", asked: true, code: ReasonIndexHostUnreadable,
			index: formats.ProbeAnswer{Address: onIndex, Status: http.StatusOK, ContentType: "text/html", Body: []byte("---\n")},
			facts: []string{"indexUrl=https://index.rubygems.org/"},
		},
		{
			name: "an index host's other file", address: central, body: "---\n", asked: true, code: ReasonIndexHostUnreadable,
			index: read(onIndex, "ok\n"), facts: []string{"indexUrl=https://index.rubygems.org/"},
		},
		{
			name: "an index host without an answer", address: central, body: "---\n", asked: true, err: refused,
			facts: []string{"indexUrl=https://index.rubygems.org/"},
		},
	}
	for _, c := range cases {
		var asked []string
		v := remoteAdapter{}.ProbeStage(context.Background(), StageIndex, formats.ProbeRun{
			Answer: read(c.address, c.body),
			Ask: func(_ context.Context, u *url.URL) (formats.ProbeAnswer, error) {
				asked = append(asked, u.String())
				return c.index, c.err
			},
		})
		if v.Code != c.code || (v.Code != "") != strings.HasPrefix(v.Message, onIndex+" answered ") || !errors.Is(v.Err, c.err) ||
			!slices.Equal(names(v.Facts), c.facts) {
			t.Errorf("%s: %+v, want %q, %v and %q", c.name, v, c.code, c.err, c.facts)
		}
		if want := []string{onIndex}; c.asked != slices.Equal(asked, want) || len(asked) > 1 {
			t.Errorf("%s: asked %v", c.name, asked)
		}
	}
}
