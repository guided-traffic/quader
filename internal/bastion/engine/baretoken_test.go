package engine

import (
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_BAS_019_ABareTokenIsReadOnCargosPathsOnly: "Authorization: <token>" without a scheme, as Cargo sends it (R-CARGO-009, ADR-693),
// is the token on /api/cargo/… only, checked by its syntax and checksum before any request and keyed apart from the same token under
// Bearer; on another format's path, below /files/ and below /v2/ it is refused without a request, as the main installation refuses it
// without a lookup. Every format whose routes declare the bare token is the one the Bastion names.
func TestR_BAS_019_ABareTokenIsReadOnCargosPathsOnly(t *testing.T) {
	var declaring []string
	for _, f := range formats.List() {
		if slices.ContainsFunc(f.Routes(), func(r formats.Route) bool { return r.AuthScheme == formats.AuthSchemeBare }) {
			declaring = append(declaring, string(f.Descriptor().ID))
		}
	}
	if !slices.Equal(declaring, []string{bareTokenFormat}) {
		t.Fatalf("the formats whose routes declare the bare token are %v, the Bastion reads it on /api/%s/ only", declaring, bareTokenFormat)
	}
	raw := newToken(t, token.TypePAT)
	header := func(v string) http.Header { return http.Header{"Authorization": {v}} }
	c, ok := parseCredential(header(raw), familyAPI, bareTokenFormat)
	if !ok || c.token != raw || c.key != credentialKey("Bare "+raw) || c.hint != raw[:hintLength] || c.method != "cargo_token" {
		t.Fatalf("a bare token on Cargo's path: %+v %v", c, ok)
	}
	for _, v := range []string{"Bearer " + raw, "Token " + raw} {
		if o, ok := parseCredential(header(v), familyAPI, bareTokenFormat); !ok || o.key == c.key {
			t.Fatalf("%s: %+v %v, shares the bare token's answers", v[:6], o, ok)
		}
	}
	bad := raw[:len(raw)-1] + map[bool]string{true: "1", false: "0"}[raw[len(raw)-1] == '0']
	for _, tc := range []struct {
		name   string
		v      string
		fam    family
		format string
	}{
		{"another format's path", raw, familyAPI, "npm"},
		{"a Galaxy path", raw, familyAPI, "ansible"},
		{"the files family", raw, familyFiles, ""},
		{"the registry root", raw, familyRegistry, ""},
		{"a wrong checksum", bad, familyAPI, bareTokenFormat},
		{"no Quader token", "eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJ4In0.c2ln", familyAPI, bareTokenFormat},
		{"a Bastion token", newToken(t, token.TypeBST), familyAPI, bareTokenFormat},
	} {
		if got, ok := parseCredential(header(tc.v), tc.fam, tc.format); ok {
			t.Errorf("%s: %+v read as a credential", tc.name, got)
		}
	}
	// Through the site: refused at the Bastion on npm's path, with no request to the main installation.
	s := newSiteHarness(t, options{})
	before := s.main.count()
	if w := s.get("/api/npm/web/npm-all/lodash", "Authorization", s.full); w.Code != http.StatusUnauthorized || s.main.count() != before {
		t.Fatalf("a bare token on npm's path: %d, %d requests", w.Code, s.main.count()-before)
	}
}
