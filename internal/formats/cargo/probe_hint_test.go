package cargo

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_CARGO_018_TheHintNamesTheSparseIndex: a web site's page gives the hint that Cargo's index takes a sparse index's URL, the address
// of a git index the hint that Quader reads sparse indexes only, an answer that is no config.json the hint that it names no dl; a
// config.json, a refusal, a plain 404 and a server's failure give none, as the stages Credential and Format say those (R-CARGO-018,
// Q-CARGO-50). Microseconds; bodies of a few dozen bytes.
func TestR_CARGO_018_TheHintNamesTheSparseIndex(t *testing.T) {
	const (
		probe = "https://example.com/config.json"
		git   = "https://github.com/rust-lang/crates.io-index/config.json"
	)
	page := []byte("<!DOCTYPE html><html><body>Our company</body></html>")
	config := []byte(`{"dl":"https://static.crates.io/crates","api":"https://crates.io"}`)
	cases := []struct {
		name string
		a    formats.ProbeAnswer
		code string
	}{
		{"a web site", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "text/html; charset=utf-8", Body: page}, HintSparseIndexExpected},
		{"a web site's 404 page", formats.ProbeAnswer{Address: probe, Status: http.StatusNotFound, ContentType: "text/html", Body: page}, HintSparseIndexExpected},
		{"crates.io's git index on GitHub", formats.ProbeAnswer{Address: git, Status: http.StatusNotFound, ContentType: "text/html", Body: page}, HintGitIndex},
		{"a .git repository", formats.ProbeAnswer{
			Address: "https://git.example.com/registry/index.git/config.json", Status: http.StatusOK, ContentType: "text/plain", Body: []byte("[core]"),
		}, HintGitIndex},
		{"JSON without dl", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "application/json", Body: []byte(`{"api":"https://crates.io"}`)}, HintConfigUnreadable},
		{"config.json", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "application/json", Body: config}, ""},
		{"config.json at an address named like the git index", formats.ProbeAnswer{Address: git, Status: http.StatusOK, ContentType: "application/json", Body: config}, ""},
		{"a refusal of a registry with auth-required", formats.ProbeAnswer{
			Address: probe, Status: http.StatusUnauthorized, ContentType: "application/json", Body: []byte(`{"errors":[{"detail":"token"}]}`),
		}, ""},
		{"a plain 404", formats.ProbeAnswer{Address: probe, Status: http.StatusNotFound, ContentType: "text/plain", Body: []byte("not found")}, ""},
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
