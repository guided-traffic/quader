package engine

import (
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_BAS_019_ABareTokenIsReadOnThePathsOfTheFormatsThatDeclareIt: "Authorization: <token>" without a scheme, as Cargo, RubyGems
// and Hex send it (R-CARGO-009, R-GEMS-008, R-HEX-007, ADR-740), is the token on /api/cargo/…, /api/rubygems/… and /api/hex/… only, with the method bare_token, checked
// by its syntax and checksum before any request and keyed apart from the same token under Bearer; on another format's path, below
// /files/ and below /v2/ it is refused without a request, as the main installation refuses it without a lookup. Every format whose
// routes declare the bare token is one the Bastion names, and every one it names that is registered declares it.
func TestR_BAS_019_ABareTokenIsReadOnThePathsOfTheFormatsThatDeclareIt(t *testing.T) {
	declares := map[string]bool{}
	for _, f := range formats.List() {
		declares[string(f.Descriptor().ID)] = slices.ContainsFunc(f.Routes(), func(r formats.Route) bool { return r.AuthScheme == formats.AuthSchemeBare })
	}
	for id, d := range declares {
		if d && !slices.Contains(bareTokenFormats(), id) {
			t.Fatalf("the routes of %s declare the bare token, the Bastion reads it on %v only", id, bareTokenFormats())
		}
	}
	for _, id := range bareTokenFormats() {
		if d, registered := declares[id]; registered && !d {
			t.Fatalf("the Bastion reads a bare token on /api/%s/, whose routes do not declare it", id)
		}
	}
	raw := newToken(t, token.TypePAT)
	header := func(v string) http.Header { return http.Header{"Authorization": {v}} }
	var c credential
	for _, format := range bareTokenFormats() {
		got, ok := parseCredential(header(raw), forwardable.FamilyAPI, format)
		if !ok || got.token != raw || got.key != credentialKey("Bare "+raw) || got.hint != raw[:hintLength] || got.method != "bare_token" {
			t.Fatalf("a bare token on the path of %s: %+v %v", format, got, ok)
		}
		c = got
	}
	for _, v := range []string{"Bearer " + raw, "Token " + raw} {
		if o, ok := parseCredential(header(v), forwardable.FamilyAPI, "cargo"); !ok || o.key == c.key {
			t.Fatalf("%s: %+v %v, shares the bare token's answers", v[:6], o, ok)
		}
	}
	bad := raw[:len(raw)-1] + map[bool]string{true: "1", false: "0"}[raw[len(raw)-1] == '0']
	for _, tc := range []struct {
		name   string
		v      string
		fam    forwardable.Family
		format string
	}{
		{"another format's path", raw, forwardable.FamilyAPI, "npm"},
		{"a Galaxy path", raw, forwardable.FamilyAPI, "ansible"},
		{"the files family", raw, forwardable.FamilyFiles, ""},
		{"the registry root", raw, forwardable.FamilyRegistry, ""},
		{"a wrong checksum", bad, forwardable.FamilyAPI, "rubygems"},
		{"no Quader token", "eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJ4In0.c2ln", forwardable.FamilyAPI, "cargo"},
		{"a Bastion token", newToken(t, token.TypeBST), forwardable.FamilyAPI, "rubygems"},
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
