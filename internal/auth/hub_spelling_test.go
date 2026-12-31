package auth

import (
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
)

// The Hub spelling of a Quader token (R-AUTH-022, ADR-368): on a route that declares it (every route of the Hugging Face format,
// R-HF-009) "hf_qdr<type><rest>" is the token "qdr_<type>_<rest>"; the tests stand the dispatcher's answer in with a path list.

const hubRefs = "/api/huggingface/web/hf-remote/api/models/acme/tiny/refs"

// hubRules are the default endpoint's rules with the route above declaring the Hub spelling, counting how often the stage asked.
func hubRules(asked *atomic.Int64) EndpointRules {
	ep := defaultRules()
	ep.HubTokenSpellingRoute = func(r *http.Request) bool {
		if asked != nil {
			asked.Add(1)
		}
		return r.URL.Path == hubRefs
	}
	return ep
}

func TestR_HF_009_TheHubSpellingIsAQuaderTokenOnlyOnARouteThatDeclaresIt(t *testing.T) {
	c := newAPIKeyCast(t)
	hub := token.HubSpelling(c.pat)
	last := byte('0')
	if hub[len(hub)-1] == last {
		last = '1'
	}
	badSum := hub[:len(hub)-1] + string(last)
	for _, tc := range []struct {
		name       string
		path       string
		header     string
		rules      EndpointRules
		wantCode   string // "" authenticated as alice
		wantMethod Method
		wantLookup bool
	}{
		{"a PAT as Bearer on a declared route", hubRefs, "Bearer " + hub, hubRules(nil), "", MethodBearer, true},
		{"a SAT as Bearer on a declared route", hubRefs, "Bearer " + token.HubSpelling(c.sat), hubRules(nil), "", MethodBearer, true},
		{"a PAT as the Basic password on a declared route", hubRefs, basic("hf", hub), hubRules(nil), "", MethodBasic, true},
		{"the token itself keeps working on a declared route", hubRefs, "Bearer " + c.pat, hubRules(nil), "", MethodBearer, true},
		{"on a route of another format it is no quader token", otherFormat, "Bearer " + hub, hubRules(nil), errs.CodeInvalidToken, "", false},
		{"on the management API it is no quader token", "/api/v1/users/me", "Bearer " + hub, hubRules(nil), errs.CodeInvalidToken, "", false},
		{"without the declaration anywhere it is no quader token", hubRefs, "Bearer " + hub, defaultRules(), errs.CodeInvalidToken, "", false},
		{"a wrong checksum is refused without a lookup", hubRefs, "Bearer " + badSum, hubRules(nil), errs.CodeInvalidToken, "", false},
		{"a wrong length is refused without a lookup", hubRefs, "Bearer " + hub + "0", hubRules(nil), errs.CodeInvalidToken, "", false},
		{"a token of the Hub is refused without a lookup", hubRefs, "Bearer hf_" + "abcdefghijklmnopqrstuvwxyzABCDEFGH", hubRules(nil), errs.CodeInvalidToken, "", false},
		{"a revoked token is refused in either spelling", hubRefs, "Bearer " + token.HubSpelling(c.revoked), hubRules(nil), errs.CodeInvalidToken, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStage(c.ft, Options{})
			before := c.ft.calls.Load()
			res, err := s.Authenticate(req("GET", tc.path, "Authorization", tc.header), tc.rules)
			if looked := c.ft.calls.Load() != before; looked != tc.wantLookup {
				t.Errorf("a token lookup: %v, want %v", looked, tc.wantLookup)
			}
			if tc.wantCode != "" {
				wantErr(t, err, 401, tc.wantCode)
				return
			}
			if err != nil || res.Principal.Name != "alice" || res.Credential.Method != tc.wantMethod || res.Credential.TokenID == "" {
				t.Fatalf("%+v %v", res, err)
			}
			// What a Xet token and a download grant are bound to is the hash the token's row holds, whichever spelling was presented (R-HF-029).
			if want := map[token.Type]string{token.TypePAT: c.pat, token.TypeSAT: c.sat}[res.Credential.TokenType]; res.Credential.SecretSHA256 != token.Hash(want) {
				t.Errorf("the credential carries another hash than the %s's", res.Credential.TokenType)
			}
		})
	}
}

// TestR_HF_009_TheRouteIsAskedOnlyForTheHubSpelling: the stage asks the dispatcher's match only for a secret in the Hub spelling, so
// every other request costs no route match.
func TestR_HF_009_TheRouteIsAskedOnlyForTheHubSpelling(t *testing.T) {
	c := newAPIKeyCast(t)
	var asked atomic.Int64
	s := newStage(c.ft, Options{})
	for _, h := range []string{"Bearer " + c.pat, "Bearer hf_" + "abcdefghijklmnopqrstuvwxyzABCDEFGH", ""} {
		r := req("GET", hubRefs)
		if h != "" {
			r.Header.Set("Authorization", h)
		}
		_, _ = s.Authenticate(r, hubRules(&asked))
	}
	if asked.Load() != 0 {
		t.Fatalf("asked %d times for requests without the Hub spelling", asked.Load())
	}
	if _, err := s.Authenticate(req("GET", hubRefs, "Authorization", "Bearer "+token.HubSpelling(c.pat)), hubRules(&asked)); err != nil || asked.Load() != 1 {
		t.Fatalf("asked %d times, %v", asked.Load(), err)
	}
}
