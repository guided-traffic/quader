package v1

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// TestR_AUTH_047_OnlyAUISessionReachesAConnectedAccount: the caller of a connected-account operation is the request's UI session
// with its cookie; a personal access token, a service account's token and a CI token are refused with session_required before any
// read, also when the request happens to carry a session cookie (R-AUTH-047). The PAT and the service account's token are proven over
// HTTP at the integration tier; a CI token here, where it costs no CI exchange.
func TestR_AUTH_047_OnlyAUISessionReachesAConnectedAccount(t *testing.T) {
	cookie := session.NewSecret()
	request := func(p httpserver.Principal, withCookie bool) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/users/me/ci-accounts", nil)
		if withCookie {
			r.AddCookie(&http.Cookie{Name: session.CookieSession, Value: cookie})
		}
		return r.WithContext(httpserver.WithPrincipal(r.Context(), p))
	}
	user := httpserver.Principal{Kind: httpserver.KindUser, ID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10", Name: "alice"}
	sess := user
	sess.Credential = httpserver.Credential{Method: httpserver.MethodSession, SessionID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20"}
	c, err := accountCaller(request(sess, true))
	if err != nil || c.Cookie != cookie || c.SessionID != sess.Credential.SessionID || c.PrincipalID != user.ID {
		t.Fatalf("a session's caller = %+v, %v", c, err)
	}
	refused := map[string]httpserver.Principal{}
	for name, cred := range map[string]httpserver.Credential{
		"personal access token": {Method: httpserver.MethodBearer, TokenID: "t1", TokenType: httpserver.TokenPAT},
		"CI token":              {Method: httpserver.MethodBearer, TokenID: "t2", TokenType: httpserver.TokenCIT},
		"basic":                 {Method: httpserver.MethodBasic, TokenID: "t3", TokenType: httpserver.TokenPAT},
	} {
		p := user
		p.Credential = cred
		refused[name] = p
	}
	sa := httpserver.Principal{
		Kind: httpserver.KindServiceAccount, ID: "sa", Name: "deployer",
		Credential: httpserver.Credential{Method: httpserver.MethodBearer, TokenID: "t4", TokenType: httpserver.TokenSAT},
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
