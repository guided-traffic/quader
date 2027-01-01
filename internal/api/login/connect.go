package login

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/ci/account"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/panics"
)

// The browser routes of a connect (identity-and-authentication.md R-AUTH-047): a signed-in user's browser goes to the provider and
// comes back with the code, as a sign-in does. Both answer with a redirect: to the provider, or back into the UI with
// connect=<outcome>, never with a problem document a browser would show as text.
const (
	RouteConnectStart    = "GET /auth/connect/{provider}/start"
	RouteConnectCallback = "GET /auth/connect/{provider}/callback"
)

// connectedAccountsPage is where a connect that cannot start returns.
const connectedAccountsPage = "/ui/user-settings/connected-accounts"

// revocationBudget bounds the revocations at the providers after a logout; they run after the answer.
const revocationBudget = 15 * time.Second

// HandleConnectStart is GET /auth/connect/{provider}/start?key=…&return_to=/ui/…: it redirects to the provider's authorization with the
// flow cookie. Only a request of Quader's own origin starts a connect (session.SameOrigin, Q-AUTH-702), at the address an answer of its
// session gave out (account.StartPath, Q-AUTH-58710): a link in a mail or in a text, another site's page and a client that sends neither
// Origin nor Sec-Fetch-Site return to the UI with connect=failed.
func (h *Handler) HandleConnectStart(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	w.Header().Set("Cache-Control", "no-store")
	if h.o.Accounts == nil {
		http.Redirect(w, r, outcome(connectedAccountsPage, account.OutcomeFailed, provider), http.StatusFound)
		return
	}
	query, cookie := r.URL.Query(), session.CookieValue(r, session.CookieSession)
	if !session.SameOrigin(r, h.o.Origin(r)) || !account.StartKeyFits(provider, cookie, query.Get(account.StartKeyParam)) {
		http.Redirect(w, r, outcome(connectedAccountsPage, account.OutcomeFailed, provider), http.StatusFound)
		return
	}
	out, err := h.o.Accounts.Start(r.Context(), provider, cookie, query.Get("return_to"))
	if err != nil {
		result := account.OutcomeFailed
		if e, ok := errs.As(err); ok && e.Code == errs.CodeSessionRequired {
			result = account.OutcomeExpired
		}
		http.Redirect(w, r, outcome(connectedAccountsPage, result, provider), http.StatusFound)
		return
	}
	http.SetCookie(w, out.Flow)
	http.Redirect(w, r, out.AuthorizationURL, http.StatusFound)
}

// HandleConnectCallback is GET /auth/connect/{provider}/callback: it ends the connect, removes the flow cookie and returns to the
// UI with the outcome.
func (h *Handler) HandleConnectCallback(w http.ResponseWriter, r *http.Request) {
	provider, query := r.PathValue("provider"), r.URL.Query()
	w.Header().Set("Cache-Control", "no-store")
	if h.o.Accounts == nil {
		http.Redirect(w, r, outcome(connectedAccountsPage, account.OutcomeFailed, provider), http.StatusFound)
		return
	}
	var flow string
	if name := account.FlowCookieName(query.Get("state")); name != "" {
		flow = session.CookieValue(r, name)
	}
	to := h.o.Accounts.Callback(r.Context(), account.CallbackInput{
		Provider: provider, Query: query, Flow: flow, Cookie: session.CookieValue(r, session.CookieSession), Source: h.o.Source(r),
	})
	if c := account.ClearingFlowCookie(provider, query.Get("state")); c != nil && flow != "" {
		http.SetCookie(w, c)
	}
	http.Redirect(w, r, to, http.StatusFound)
}

func outcome(path, result, provider string) string {
	return path + "?" + url.Values{"connect": {result}, "provider": {provider}}.Encode()
}

// revokeAfterLogout opens the session's provider access before the logout ends it and revokes it at the providers afterwards, on
// its own goroutine, so a slow or failing provider never delays or fails the logout (R-AUTH-047).
func (h *Handler) revokeAfterLogout(r *http.Request) func() {
	if h.o.Accounts == nil {
		return func() {}
	}
	revoke := h.o.Accounts.PrepareLogout(r.Context(), session.CookieValue(r, session.CookieSession))
	if revoke == nil {
		return func() {}
	}
	ctx := context.WithoutCancel(r.Context())
	return func() {
		panics.Go(h.o.Log, "the revocation of connected accounts after a logout", func() {
			rctx, cancel := context.WithTimeout(ctx, revocationBudget)
			defer cancel()
			revoke(rctx)
		}, nil)
	}
}
