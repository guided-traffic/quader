package auth

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_AUTH_001_ACredentialInTheQueryIsRefusedBeforeAnyIsRead: on an endpoint that admits anonymous requests, a request the composition
// root names as carrying a format's query credential (EndpointRules.QueryCredentialRefused, ovsx's ?token=, formats/vsx.md Q-VSX-112)
// is the 401 of a missing credential with the challenge, whatever its header holds: a valid token in the header is not looked up, and the
// value in the query authenticates nothing. The same request without the parameter authenticates by its header. On a closed endpoint,
// where ovsx's api/version is a 401 and ovsx adds the parameter whatever it is told, the request is decided by its header (H-4685). Unit:
// in memory.
func TestR_AUTH_001_ACredentialInTheQueryIsRefusedBeforeAnyIsRead(t *testing.T) {
	pat := newToken(t, token.TypePAT)
	ft := &fakeTokens{known: map[string]token.Info{pat: {ID: "t1", Type: token.TypePAT, Scope: token.Scope{Inherit: true}, Owner: alice}}}
	s := newStage(ft, Options{})
	refused := func(r *http.Request) bool { return strings.Contains(r.URL.RawQuery, "token=") }
	const publish = "/api/vsx/it/vsx-own/api/-/publish"
	open := defaultRules()
	open.QueryCredentialRefused = refused
	for _, hdr := range [][]string{nil, {"Authorization", "Bearer " + pat}, {"Authorization", "Basic YTpi"}} {
		res, err := s.Authenticate(req(http.MethodPost, publish+"?token="+pat, hdr...), open)
		e := wantErr(t, err, http.StatusUnauthorized, errs.CodeCredentialsRequired)
		if res.Principal.ID != "" || e.Challenge == "" || strings.Contains(e.Error(), pat) {
			t.Errorf("%v: %+v, challenge %q, %v", hdr, res, e.Challenge, e)
		}
	}
	if n := ft.calls.Load(); n != 0 {
		t.Errorf("%d token lookups for the refused requests", n)
	}
	if res, err := s.Authenticate(req(http.MethodPost, publish, "Authorization", "Bearer "+pat), open); err != nil || res.Principal.ID != alice.ID {
		t.Errorf("the header alone: %+v %v", res, err)
	}
	closed := closedRules()
	closed.QueryCredentialRefused = refused
	if res, err := s.Authenticate(req(http.MethodPost, publish+"?token="+pat, "Authorization", "Bearer "+pat), closed); err != nil || res.Principal.ID != alice.ID {
		t.Errorf("a closed endpoint: %+v %v", res, err)
	}
}
