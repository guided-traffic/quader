package engine

import (
	"encoding/base64"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_BAS_019_ATokenInTheHubsSpellingIsReadOnTheRoutesThatDeclareIt: on /api/huggingface/… a Bearer token or Basic password in the
// Hub's spelling (R-AUTH-022, ADR-368) is the token it spells, with the key that token has in the same header, so its answers are the
// token's; on another format's path, below /v2/ and with a wrong checksum it fails the syntax step, as at the main installation. The
// format the Bastion names is the one whose routes declare the spelling.
func TestR_BAS_019_ATokenInTheHubsSpellingIsReadOnTheRoutesThatDeclareIt(t *testing.T) {
	var declaring []string
	for _, f := range formats.List() {
		if slices.ContainsFunc(f.Routes(), func(r formats.Route) bool { return r.HubTokenSpelling }) {
			declaring = append(declaring, string(f.Descriptor().ID))
		}
	}
	if !slices.Equal(declaring, []string{hubSpellingFormat}) {
		t.Fatalf("the formats whose routes declare the Hub spelling are %v, the Bastion names %q", declaring, hubSpellingFormat)
	}
	raw := newToken(t, token.TypePAT)
	hub := token.HubSpelling(raw)
	header := func(v string) http.Header { return http.Header{"Authorization": {v}} }
	basicOf := func(pw string) string { return "Basic " + base64.StdEncoding.EncodeToString([]byte("hf:"+pw)) }
	for v, key := range map[string]string{"Bearer " + hub: credentialKey(raw), basicOf(hub): credentialKey("Basic " + raw)} {
		c, ok := parseCredential(header(v), forwardable.FamilyAPI, hubSpellingFormat)
		if !ok || c.token != raw || c.key != key || c.hint != raw[:hintLength] {
			t.Errorf("%s on the format's path: %+v %v, want the token %s", v[:6], c, ok, raw[:hintLength])
		}
	}
	bad := hub[:len(hub)-1] + map[bool]string{true: "1", false: "0"}[hub[len(hub)-1] == '0']
	for _, tc := range []struct {
		name   string
		v      string
		fam    forwardable.Family
		format string
	}{
		{"another format's path", "Bearer " + hub, forwardable.FamilyAPI, "npm"},
		{"the registry root", "Bearer " + hub, forwardable.FamilyRegistry, ""},
		{"a wrong checksum", "Bearer " + bad, forwardable.FamilyAPI, hubSpellingFormat},
		{"the scheme Token", "Token " + hub, forwardable.FamilyAPI, hubSpellingFormat},
	} {
		if c, ok := parseCredential(header(tc.v), tc.fam, tc.format); ok {
			t.Errorf("%s: %+v read as a credential", tc.name, c)
		}
	}
}
