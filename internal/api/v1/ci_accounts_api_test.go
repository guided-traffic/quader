package v1

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/errs"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
)

// TestR_AUTH_047_OnlyAUISessionReachesAConnectedAccount: the caller of a connected-account operation is the request's UI session
// with its cookie; a personal access token, a service account's token and a CI token are refused with session_required before any
// read, also when the request happens to carry a session cookie (R-AUTH-047). The PAT and the service account's token are proven over
// HTTP at the integration tier; a CI token here, where it costs no CI exchange.
func TestR_AUTH_047_OnlyAUISessionReachesAConnectedAccount(t *testing.T) {
	cookie := session.NewSecret()
	request := func(p httpcaller.Principal, withCookie bool) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/users/me/ci-accounts", nil)
		if withCookie {
			r.AddCookie(&http.Cookie{Name: session.CookieSession, Value: cookie})
		}
		return r.WithContext(httpcaller.WithPrincipal(r.Context(), p))
	}
	user := httpcaller.Principal{Kind: httpcaller.KindUser, ID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10", Name: "alice"}
	sess := user
	sess.Credential = httpcaller.Credential{Method: httpcaller.MethodSession, SessionID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20"}
	c, err := accountCaller(request(sess, true))
	if err != nil || c.Cookie != cookie || c.SessionID != sess.Credential.SessionID || c.PrincipalID != user.ID {
		t.Fatalf("a session's caller = %+v, %v", c, err)
	}
	refused := map[string]httpcaller.Principal{}
	for name, cred := range map[string]httpcaller.Credential{
		"personal access token": {Method: httpcaller.MethodBearer, TokenID: "t1", TokenType: httpcaller.TokenPAT},
		"CI token":              {Method: httpcaller.MethodBearer, TokenID: "t2", TokenType: httpcaller.TokenCIT},
		"basic":                 {Method: httpcaller.MethodBasic, TokenID: "t3", TokenType: httpcaller.TokenPAT},
	} {
		p := user
		p.Credential = cred
		refused[name] = p
	}
	sa := httpcaller.Principal{
		Kind: httpcaller.KindServiceAccount, ID: "sa", Name: "deployer",
		Credential: httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: "t4", TokenType: httpcaller.TokenSAT},
	}
	refused["service account's token"] = sa
	refused["session without its cookie"] = sess
	for name, p := range refused {
		_, err := accountCaller(request(p, name != "session without its cookie"))
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeSessionRequired || e.Kind != errs.Forbidden {
			t.Errorf("%s: %v, want 403 session_required", name, err)
		}
	}
	if _, err := accountCaller(request(sess, true)); err != nil && strings.Contains(err.Error(), cookie) {
		t.Error("an error names the cookie")
	}
}
