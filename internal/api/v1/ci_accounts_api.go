package v1

import (
	"net/http"
	"slices"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/account"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
)

// The connected accounts at CI providers (identity-and-authentication.md R-AUTH-047) and the provider connections
// (ci-federation.md R-CI-037). The caller's own operations take a UI session only: the access is sealed with the session cookie, so a
// personal access token, a service-account token or a CI token gets 403 session_required before anything is read. An administrator
// reads and disconnects a user's accounts (identities:read, identities:write) and never sees or uses a token.

func (s *Server) accounts(w http.ResponseWriter, r *http.Request) (*account.Service, bool) {
	if s.o.Auth.Accounts == nil {
		httpserver.Problem(w, r, unavailable("The connected accounts"))
		return nil, false
	}
	return s.o.Auth.Accounts, true
}

// accountCaller is the UI session of the request with its cookie, or 403 session_required for any other credential.
func accountCaller(r *http.Request) (account.Caller, error) {
	p := httpcaller.PrincipalFrom(r.Context())
	cookie := session.CookieValue(r, session.CookieSession)
	if p.Credential.Method != httpcaller.MethodSession || p.Credential.SessionID == "" || !session.WellFormed(cookie) {
		return account.Caller{}, errs.E(errs.Forbidden, errs.CodeSessionRequired,
			"Connected accounts are managed in a signed-in browser session: their access is sealed with the session's cookie.")
	}
	return account.Caller{
		SessionID: p.Credential.SessionID, PrincipalID: p.ID, Cookie: cookie, BreakGlass: p.Kind == httpcaller.KindBreakGlass,
		Source: auditSource(r),
	}, nil
}

// ListOwnCiProviders implements GET /api/v1/users/me/ci-providers.
func (s *Server) ListOwnCiProviders(w http.ResponseWriter, r *http.Request) {
	svc, ok := s.accounts(w, r)
	if !ok {
		return
	}
	if _, err := userPrincipalName(r); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	offered, err := s.connectedAccountsOffered(r, svc)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	// The start's address is of the session that reads it; any other credential connects nothing and gets none.
	var cookie string
	if c, err := accountCaller(r); err == nil {
		cookie = c.Cookie
	}
	out := gen.CiProviderChoices{Offered: offered, Items: []gen.CiProviderChoice{}}
	for _, p := range svc.Providers() {
		c := gen.CiProviderChoice{
			Name: p.Name, Kind: gen.CiProviderKind(p.Kind), WebUrl: p.WebURL, Connect: gen.CiProviderChoiceConnect(account.HowToken),
			Revocable: p.Revocable, RevokePage: p.RevokePage,
		}
		if p.HasApp() {
			c.Connect = gen.CiProviderChoiceConnect(account.HowApp)
			c.StartUrl = optString(account.StartPath(p.Name, cookie))
		}
		out.Items = append(out.Items, c)
	}
	writeJSON(w, r, http.StatusOK, out)
}

// connectedAccountsOffered is the rule of R-UI-280: the section is shown to a user who can write CI mappings somewhere (ci:write, or
// Owner of a project) and providers are declared, or who has an account connected.
func (s *Server) connectedAccountsOffered(r *http.Request, svc *account.Service) (bool, error) {
	p := httpcaller.PrincipalFrom(r.Context())
	n, err := svc.Count(r.Context(), p.ID)
	if err != nil {
		return false, errs.Wrap(err, "api.ciAccounts")
	}
	if n > 0 {
		return true, nil
	}
	if len(svc.Providers()) == 0 || s.o.Authz.Engine == nil {
		return false, nil
	}
	me, err := s.o.Authz.Engine.Effective(r.Context(), caller(r))
	if err != nil {
		return false, err
	}
	if slices.Contains(me.Capabilities, authz.CIWrite) {
		return true, nil
	}
	return slices.ContainsFunc(me.Memberships, func(m authz.Membership) bool { return m.Role == authz.ProjectRoleOwner }), nil
}

func toConnectedAccount(a account.Account) gen.ConnectedAccount {
	out := gen.ConnectedAccount{
		Id: uuidOf(a.ID), Provider: a.Provider, ProviderAccountId: a.ProviderAccountID, Login: a.Login,
		How: gen.ConnectedAccountHow(a.How), ConnectedAt: utc(a.ConnectedAt), Sessions: a.Sessions, Revocable: a.Revocable,
		WebUrl: optString(a.WebURL), RevokePage: optString(a.RevokePage),
	}
	if a.Kind != "" {
		k := gen.ConnectedAccountKind(a.Kind)
		out.Kind = &k
	}
	if a.LastUsedAt != nil {
		t := utc(*a.LastUsedAt)
		out.LastUsedAt = &t
	}
	if a.ActiveUntil != nil {
		t := utc(*a.ActiveUntil)
		out.ActiveUntil = &t
	}
	return out
}

func writeAccounts(w http.ResponseWriter, r *http.Request, list []account.Account) {
	out := gen.ConnectedAccountList{Items: make([]gen.ConnectedAccount, 0, len(list))}
	for _, a := range list {
		out.Items = append(out.Items, toConnectedAccount(a))
	}
	writeJSON(w, r, http.StatusOK, out)
}

// ListOwnCiAccounts implements GET /api/v1/users/me/ci-accounts.
func (s *Server) ListOwnCiAccounts(w http.ResponseWriter, r *http.Request) {
	svc, ok := s.accounts(w, r)
	if !ok {
		return
	}
	c, err := accountCaller(r)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	list, err := svc.List(r.Context(), c.PrincipalID, c.SessionID)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeAccounts(w, r, list)
}

// ConnectOwnCiAccount implements POST /api/v1/users/me/ci-accounts (a pasted token).
func (s *Server) ConnectOwnCiAccount(w http.ResponseWriter, r *http.Request) {
	svc, ok := s.accounts(w, r)
	if !ok {
		return
	}
	c, err := accountCaller(r)
	var body gen.ConnectedAccountPaste
	if err == nil {
		err = DecodeJSON(w, r, &body, s.bodyLimit())
	}
	var a account.Account
	if err == nil {
		token := ""
		if body.Token != nil {
			token = *body.Token
		}
		a, err = svc.Paste(r.Context(), c, body.Provider, token)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusCreated, toConnectedAccount(a))
}

// DisconnectOwnCiAccount implements DELETE /api/v1/users/me/ci-accounts/{id}.
func (s *Server) DisconnectOwnCiAccount(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	svc, ok := s.accounts(w, r)
	if !ok {
		return
	}
	c, err := accountCaller(r)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	found, err := svc.Disconnect(r.Context(), account.DisconnectInput{
		PrincipalID: c.PrincipalID, AccountID: id.String(), By: "user", Actor: s.caller(r).Actor, Source: c.Source, Session: &c,
	})
	s.answerDisconnect(w, r, found, err)
}

func (s *Server) answerDisconnect(w http.ResponseWriter, r *http.Request, found bool, err error) {
	switch {
	case err != nil:
		httpserver.Problem(w, r, err)
	case !found:
		httpserver.Problem(w, r, errs.E(errs.NotFound, errs.CodeNotFound, "The connected account does not exist."))
	default:
		noContent(w)
	}
}

// ListUserCiAccounts implements GET /api/v1/users/{username}/ci-accounts.
func (s *Server) ListUserCiAccounts(w http.ResponseWriter, r *http.Request, username string) {
	svc, ok := s.accounts(w, r)
	if !ok || !s.identityReady(w, r) {
		return
	}
	u, err := s.o.Auth.Manager.GetUser(r.Context(), username)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	list, err := svc.List(r.Context(), u.ID, "")
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeAccounts(w, r, list)
}

// DisconnectUserCiAccount implements DELETE /api/v1/users/{username}/ci-accounts/{id}.
func (s *Server) DisconnectUserCiAccount(w http.ResponseWriter, r *http.Request, username string, id openapi_types.UUID) {
	svc, ok := s.accounts(w, r)
	if !ok || !s.identityReady(w, r) {
		return
	}
	u, err := s.o.Auth.Manager.GetUser(r.Context(), username)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	found, err := svc.Disconnect(r.Context(), account.DisconnectInput{
		PrincipalID: u.ID, AccountID: id.String(), By: "admin", Actor: s.caller(r).Actor, Source: auditSource(r),
	})
	s.answerDisconnect(w, r, found, err)
}

// ListCiProviders implements GET /api/v1/ci/providers.
func (s *Server) ListCiProviders(w http.ResponseWriter, r *http.Request) {
	svc, ok := s.accounts(w, r)
	if !ok {
		return
	}
	counts, err := svc.AccountsPerProvider(r.Context())
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := gen.CiProviderList{Items: []gen.CiProvider{}}
	for _, p := range svc.Providers() {
		c := gen.CiProvider{
			Name: p.Name, Kind: gen.CiProviderKind(p.Kind), WebUrl: p.WebURL, ApiUrl: p.APIURL, ClientId: optString(p.ClientID),
			Connect: gen.CiProviderConnect(account.HowToken), CallbackUrl: p.CallbackURL, Revocable: p.Revocable,
			CaBundleRef: optString(p.CABundleRef), UseOutboundProxy: p.UseOutboundProxy, Accounts: counts[p.Name],
			Source: gen.CiProviderSource("configuration"),
		}
		if p.HasApp() {
			c.Connect = gen.CiProviderConnect(account.HowApp)
		}
		out.Items = append(out.Items, c)
	}
	writeJSON(w, r, http.StatusOK, out)
}
