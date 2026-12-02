package testenv

import (
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/session"
)

// LoginProvider is the one login provider of a stack with StackOptions.SignIn. A browser session is a session of a provider the
// replica lists, as a sign-in leaves it: a replica refuses a session of a provider it does not list (R-AUTH-009).
const LoginProvider = "it-sso"

// BrowserOrigin is the origin of the default endpoint's base URL on a stack with StackOptions.SignIn, which a session's unsafe
// request must send (R-AUTH-012).
const BrowserOrigin = "https://" + DefaultHost

// signInEnv lists the login provider and sets the https base URL a provider needs (R-AUTH-003). The provider's issuer is in the
// reserved domain .invalid (RFC 6761): its discovery fails at once in the background and holds neither the start nor the readiness
// back (R-AUTH-004), so the stack needs no network for it. Its client secret is a file in the stack's directory.
func signInEnv(tb testing.TB, dir string) []string {
	secret := WriteFile(tb, dir, "it-sso-client-secret", "it-sso-secret")
	return []string{
		"QUADER_SERVER_BASE_URL=" + BrowserOrigin,
		`QUADER_AUTH_OIDC_PROVIDERS={"` + LoginProvider + `":{"display_name":"Integration SSO","issuer":"https://sso.invalid","client_id":"quader","client_secret_file":` +
			strconv.Quote(secret) + `}}`,
	}
}

// Browser is a person's browser with a live session: the session's ID, its cookie and its CSRF token.
type Browser struct {
	ID, Cookie, CSRF string
}

// Headers are the headers of a request of that browser: the session cookie, the CSRF token and the origin.
func (b Browser) Headers() []string {
	return []string{"Cookie", b.Cookie, "X-CSRF-Token", b.CSRF, "Origin", BrowserOrigin}
}

// BrowserSession inserts a live session of the person through LoginProvider as a sign-in leaves it, and returns its browser. The
// stack must be made with StackOptions.SignIn.
func (s *Stack) BrowserSession(p Person) Browser {
	s.tb.Helper()
	if !s.signIn {
		s.tb.Fatal("BrowserSession needs a stack with StackOptions.SignIn: a replica refuses a session of a provider it does not list")
	}
	id, secret, csrf := session.NewID(), session.NewSecret(), session.NewSecret()
	s.Exec(`INSERT INTO ui_session (id, secret_sha256, csrf_sha256, principal_id, auth_method, provider_id, authenticated_at, idle_timeout,
	                                absolute_expires_at, created_addr, user_agent)
	        VALUES ($1::uuid, $2, $3, $4::uuid, 'oidc', $5, now(), interval '1 hour', now() + interval '12 hours', '192.0.2.7', 'it-browser')`,
		id, session.Hash(secret), session.Hash(csrf), p.ID, LoginProvider)
	return Browser{ID: id, Cookie: session.CookieSession + "=" + secret, CSRF: csrf}
}
