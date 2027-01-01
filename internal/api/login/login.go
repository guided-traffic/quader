// Package login is the edge of the browser login: the routes under /auth/ that
// parse the request (provider ID, state, code, the cookies, the form of the local
// login), call the login domain (internal/auth/oidc) with plain inputs, and write
// what comes back as cookies, redirects, problems and the error page (R-AUTH-005,
// R-AUTH-006, R-AUTH-013, R-AUTH-014). The CSRF and origin checks of R-AUTH-012
// that need the request are made here. It imports httpserver, session and oidc and
// not the management API (internal/api/v1); the architecture test keeps it that way.
package login

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/clilogin"
	"github.com/guided-traffic/quader/internal/auth/oidc"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/ci/account"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
)

// The browser routes of the login (R-AUTH-005, R-AUTH-006, R-AUTH-013,
// R-AUTH-014, R-AUTH-048). They lie outside /api/v1/ in the ui family of R-EP-005; the
// composition root registers them through [Handler.Register].
const (
	RouteStart          = "GET /auth/oidc/{providerId}/start"
	RouteCallback       = "GET /auth/oidc/{providerId}/callback"
	RouteLogout         = "POST /auth/logout"
	RouteLocalLogin     = "POST /auth/local/login"
	RouteLocalChallenge = "POST /auth/local/challenge"
)

// maxLoginBody bounds the local-login request: a username, a password and a security key's assertion, whose credential ID alone
// may be 1023 bytes and whose RSA signature 1024 (R-AUTH-048).
const maxLoginBody = 16 << 10

// Options configure a [Handler]. Every field is optional: the defaults read what
// the endpoint's chain stored in the request context, which is what the
// composition root wants; a test without the chain passes its own.
type Options struct {
	// ClientAddr is the client address after the trusted-proxy rule (R-ARCH-006),
	// "" when there is none.
	ClientAddr func(*http.Request) string
	// Source is the source of the audit events of the request (R-AUTH-041).
	Source session.SourceFunc
	// Origin is the origin of the base URL the request's endpoint resolved, the
	// one the local login's origin check compares with (R-AUTH-012).
	Origin func(*http.Request) string
	// Accounts is the connected accounts at CI providers (R-AUTH-047): the connect routes and the revocation at logout. Nil: the
	// connect routes return to the UI with connect=failed and a logout revokes nothing.
	Accounts *account.Service
	// Log receives what the revocation after a logout reports; nil discards it.
	Log *slog.Logger
	// CLILogins returns the command-line login whose npm poll RouteCLIPoll serves (R-AUTH-034); nil, or a nil answer, answers every
	// poll 404, as for a login that does not exist.
	CLILogins func() *clilogin.Service
	// DefaultLocale is the installation's language (ui.default_locale), which the error page takes when the browser names no served one
	// (R-UI-001); "" is English.
	DefaultLocale string
}

// Handler serves the browser routes of the login.
type Handler struct {
	svc      *oidc.Service
	sessions *session.Store
	o        Options
}

// New builds the handler over the login domain and the session store that
// ends a session on logout.
func New(svc *oidc.Service, sessions *session.Store, o Options) *Handler {
	if o.ClientAddr == nil {
		o.ClientAddr = func(r *http.Request) string {
			if c := httpserver.InfoFrom(r.Context()).Client; c.IsValid() {
				return c.String()
			}
			return ""
		}
	}
	if o.Source == nil {
		o.Source = func(r *http.Request) audit.Source { return caller.SourceFrom(r.Context()) }
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Origin == nil {
		o.Origin = func(r *http.Request) string {
			return session.NormalizeOrigin(httpserver.InfoFrom(r.Context()).BaseURL)
		}
	}
	return &Handler{svc: svc, sessions: sessions, o: o}
}

// Register puts the eight routes on an endpoint's router. They belong to the ui
// family, so an endpoint whose surface lacks ui drops them (R-EP-005).
func (h *Handler) Register(router *httpserver.Router) {
	router.HandleFunc(RouteCLIPoll, h.HandleCLIPoll)
	router.HandleFunc(RouteStart, h.HandleStart)
	router.HandleFunc(RouteCallback, h.HandleCallback)
	router.HandleFunc(RouteLogout, h.HandleLogout)
	router.HandleFunc(RouteLocalLogin, h.HandleLocalLogin)
	router.HandleFunc(RouteLocalChallenge, h.HandleLocalChallenge)
	router.HandleFunc(RouteConnectStart, h.HandleConnectStart)
	router.HandleFunc(RouteConnectCallback, h.HandleConnectCallback)
}

// HandleStart is GET /auth/oidc/{providerId}/start (R-AUTH-005): it redirects to
// the provider's authorization endpoint with the binding cookie and the flow's
// sealed cookie. No credential is needed; purpose=reauth needs a live session
// (R-AUTH-011).
func (h *Handler) HandleStart(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := h.svc.StartFlow(r.Context(), oidc.StartInput{
		ProviderID:    r.PathValue("providerId"),
		Reauth:        q.Get("purpose") == "reauth",
		SessionCookie: session.CookieValue(r, session.CookieSession),
		ReturnTo:      q.Get("return_to"),
		Binding:       session.CookieValue(r, session.CookieBinding),
		ClientAddr:    h.o.ClientAddr(r),
	})
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	session.SetBindingCookie(w, out.Binding, out.BindingTTL)
	http.SetCookie(w, out.Flow)
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, out.AuthorizationURL, http.StatusFound)
}

// HandleCallback is GET /auth/oidc/{providerId}/callback (R-AUTH-006). Any
// failure ends the login with an error page (400, or 502 when the provider is at
// fault) and auth.login.failed with the reason; no session is created. A login
// that ends, either way, removes its flow cookie, so a reload finds no flow.
func (h *Handler) HandleCallback(w http.ResponseWriter, r *http.Request) {
	providerID, query := r.PathValue("providerId"), r.URL.Query()
	var flow string
	if name := oidc.FlowCookieName(query.Get("state")); name != "" {
		flow = session.CookieValue(r, name)
	}
	out, err := h.svc.Callback(r.Context(), oidc.CallbackInput{
		ProviderID:    providerID,
		Query:         query,
		Binding:       session.CookieValue(r, session.CookieBinding),
		Flow:          flow,
		SessionCookie: session.CookieValue(r, session.CookieSession),
		ClientAddr:    h.o.ClientAddr(r),
		UserAgent:     r.UserAgent(),
		Source:        h.o.Source(r),
	})
	if err != nil {
		var f *oidc.LoginFailure
		if errors.As(err, &f) {
			clearFlow(w, providerID, query.Get("state"), flow)
			writeErrorPage(w, r, f, h.o.DefaultLocale)
			return
		}
		httpserver.Problem(w, r, err)
		return
	}
	clearFlow(w, providerID, query.Get("state"), flow)
	session.SetCookies(w, out.Session.Secret, out.Session.CSRF)
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, out.ReturnTo, http.StatusFound)
}

// clearFlow removes the flow cookie the callback was given. A callback refused
// before its flow was looked at (an unknown provider, the callback budget)
// keeps it, so the sign-in can still complete.
func clearFlow(w http.ResponseWriter, providerID, state, presented string) {
	if presented == "" {
		return
	}
	if c := oidc.ClearingFlowCookie(providerID, state); c != nil {
		http.SetCookie(w, c)
	}
}

// HandleLogout is POST /auth/logout (R-AUTH-013): with the session cookie and
// the CSRF checks of R-AUTH-012 it ends the session, clears both cookies and
// answers 200 with {"redirectTo": …}. It is idempotent: an ended or unknown
// session still answers 200 with /ui/logged-out. GET answers 405 through the
// router, so image tags and links cannot log anyone out.
func (h *Handler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	// The session's provider access is opened before the end deletes it; it is revoked only when the session did end.
	revoke := h.revokeAfterLogout(r)
	ended, err := h.sessions.Logout(r)
	if err != nil {
		httpserver.Problem(w, r, session.Problem(err))
		return
	}
	if ended.Ended {
		revoke()
	}
	session.ClearCookies(w)
	out := h.svc.Logout(r.Context(), oidc.LogoutInput{Session: ended, Source: h.o.Source(r)})
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]string{"redirectTo": out.RedirectTo})
}

// loginRequest is the body of POST /auth/local/login: the password and, with a security key declared, the assertion of one
// (R-AUTH-048).
type loginRequest struct {
	Username    string                     `json:"username"`
	Password    string                     `json:"password"`
	SecurityKey *oidc.SecurityKeyAssertion `json:"securityKey"`
}

// HandleLocalChallenge is POST /auth/local/challenge (R-AUTH-048): the challenge of a local sign-in with a security key. It passes
// the origin check, the flow-start limit and the usable-account check of the local login, writes no row, and answers 200 with
// {challenge, rpId, timeoutMs, keys} and the sealed challenge cookie; 409 security_key_not_declared while no key is declared.
func (h *Handler) HandleLocalChallenge(w http.ResponseWriter, r *http.Request) {
	if !session.SameOrigin(r, h.o.Origin(r)) {
		httpserver.Problem(w, r, errs.E(errs.Forbidden, errs.CodeCSRFFailed, "The local login must come from the Quader UI (Origin or Sec-Fetch-Site)."))
		return
	}
	if err := h.svc.AdmitLocalLogin(r.Context(), h.o.ClientAddr(r)); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out, err := h.svc.LocalChallenge()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	http.SetCookie(w, out.Cookie)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}

// HandleLocalLogin is POST /auth/local/login (R-AUTH-014, R-AUTH-048). It answers 204 with
// the session cookies, 401 invalid_credentials (whichever factor failed) or security_key_required, 403 local_login_disabled, 429
// for the lockout or the flow-start limit, and 503 while the replica holds a
// replaced password or the verification slots are taken. A presented challenge cookie is removed whatever the outcome: the
// browser runs a new challenge for the next attempt.
func (h *Handler) HandleLocalLogin(w http.ResponseWriter, r *http.Request) {
	if !session.SameOrigin(r, h.o.Origin(r)) {
		httpserver.Problem(w, r, errs.E(errs.Forbidden, errs.CodeCSRFFailed, "The local login must come from the Quader UI (Origin or Sec-Fetch-Site)."))
		return
	}
	challenge := session.CookieValue(r, oidc.ChallengeCookieName)
	if challenge != "" {
		http.SetCookie(w, oidc.ClearingChallengeCookie())
	}
	addr := h.o.ClientAddr(r)
	if err := h.svc.AdmitLocalLogin(r.Context(), addr); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	var req loginRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, maxLoginBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		httpserver.Problem(w, r, errs.E(errs.Invalid, errs.CodeInvalid, "The body must be {\"username\": …, \"password\": …, \"securityKey\": {…}}, securityKey only with a declared key."))
		return
	}
	created, err := h.svc.LocalLogin(r.Context(), oidc.LocalLoginInput{
		Username: req.Username, Password: req.Password, SecurityKey: req.SecurityKey, Challenge: challenge, Origin: h.o.Origin(r),
		SessionCookie: session.CookieValue(r, session.CookieSession),
		ClientAddr:    addr, UserAgent: r.UserAgent(), Source: h.o.Source(r),
	})
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	session.SetCookies(w, created.Secret, created.CSRF)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
