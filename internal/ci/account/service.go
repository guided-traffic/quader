// Package account holds the accounts users connect at CI providers so they can pick pipelines there (ci-federation.md R-CI-037,
// R-CI-038; identity-and-authentication.md R-AUTH-047). The account link persists and holds no secret; the provider's access token
// lives only for the session that obtained it, sealed with a key derived from that session's cookie and the key ring
// (secrets.SessionSealer, Q-AUTH-613). A refresh token is never kept, a pasted token never beyond the sign-in. The connections are
// declared in the values (ci.providers, Q-CI-80) and applied by quader migrate ([ApplyDeclared]).
package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/oidc"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/secrets"
)

// tokenColumn is the session-bound column of the access (R-AUTH-047): the walks over the key ring's values never see it.
var tokenColumn = secrets.RegisterSessionBound("user_ci_account_token", "session_id,account_id", "sealed")

// TokenColumn returns the handle of the sealed access column, for the key-ring status that names it.
func TokenColumn() secrets.Column { return tokenColumn }

// How an account was connected.
const (
	HowApp   = "app"
	HowToken = "token"
)

// Validator resolves a session cookie (*session.Store).
type Validator interface {
	Validate(ctx context.Context, cookie string) (session.Info, error)
}

// Options configure a [Service].
type Options struct {
	DB        *postgres.DB
	Ring      *secrets.KeyRing
	Providers []config.CIProvider
	// BaseURL is server.base_url: the callback URL registered at a provider is <base>/auth/connect/<name>/callback.
	BaseURL  string
	Sessions Validator
	// Client returns the HTTP client of a connection (its CA bundle and proxy, the outbound policy).
	Client func(config.CIProvider) (*http.Client, error)
	Audit  audit.Recorder
	Log    *slog.Logger
	// ReadSecret reads a client secret file; nil reads the file and trims its white space. It is read at each use, so a
	// rotated Secret needs no restart.
	ReadSecret func(path string) (string, error)
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// Service is the connected accounts of one replica. It holds no state a later request depends on: the flow lives in a sealed
// cookie, the access in a row sealed with the session cookie (R-AUTH-042).
type Service struct {
	o      Options
	byName map[string]config.CIProvider
	flows  *flowSealer
	access *secrets.SessionSealer
	log    *slog.Logger
}

// New builds the service.
func New(o Options) (*Service, error) {
	if o.DB == nil || o.Ring == nil || o.Sessions == nil || o.Client == nil {
		return nil, errors.New("account: the service needs the database, the key ring, the session store and the client factory")
	}
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	if o.ReadSecret == nil {
		o.ReadSecret = readSecretFile
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	log := o.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	flows, err := newFlowSealer(o.Ring)
	if err != nil {
		return nil, err
	}
	access, err := o.Ring.SessionSealer(AccessSealInfo)
	if err != nil {
		return nil, err
	}
	s := &Service{o: o, byName: map[string]config.CIProvider{}, flows: flows, access: access, log: log.With("component", "ci_account")}
	for _, p := range o.Providers {
		s.byName[p.Name] = p
	}
	return s, nil
}

func readSecretFile(path string) (string, error) {
	b, err := os.ReadFile(path) //nolint:gosec // operator-configured path of a mounted Secret
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

// Provider is a connection as the API shows it: never the client secret or its file.
type Provider struct {
	Name, Kind, WebURL, APIURL string
	// ClientID is the app's client ID, "" for a connection whose users paste a token.
	ClientID string
	// CallbackURL is what the administrator registers at the provider.
	CallbackURL string
	// Revocable: the provider has an API that ends an access token.
	Revocable bool
	// RevokePage is the provider's own page where a user ends the authorization.
	RevokePage       string
	CABundleRef      string
	UseOutboundProxy bool
}

// HasApp reports whether users connect through an app (otherwise they paste a token).
func (p Provider) HasApp() bool { return p.ClientID != "" }

func (s *Service) provider(p config.CIProvider) Provider {
	k := kindOf(p.Kind)
	return Provider{
		Name: p.Name, Kind: p.Kind, WebURL: p.EffectiveWebURL(), APIURL: p.EffectiveAPIURL(), ClientID: p.ClientID,
		CallbackURL: strings.TrimSuffix(s.o.BaseURL, "/") + CallbackPath(p.Name),
		Revocable:   k.revoke != nil && p.ClientID != "", RevokePage: k.page(p), CABundleRef: p.CABundleRef, UseOutboundProxy: p.UseOutboundProxy,
	}
}

// Providers lists the connections of the values, by name.
func (s *Service) Providers() []Provider {
	out := make([]Provider, 0, len(s.o.Providers))
	for _, p := range s.o.Providers {
		out = append(out, s.provider(p))
	}
	slices.SortFunc(out, func(a, b Provider) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// Account is a connected account as its user and an administrator see it: never a token.
type Account struct {
	ID, Provider, ProviderAccountID, Login, How string
	ConnectedAt                                 time.Time
	LastUsedAt                                  *time.Time
	// ActiveUntil is when the access of the session that asks ends; nil when that session holds none.
	ActiveUntil *time.Time
	// Sessions counts the sessions that hold access now.
	Sessions int64
	// Kind, WebURL, Revocable and RevokePage come from the connection; Kind is "" for a connection the replica does not list.
	Kind, WebURL, RevokePage string
	Revocable                bool
}

// List returns the accounts of a principal, with the access of sessionID ("" for an administrator's view).
func (s *Service) List(ctx context.Context, principalID, sessionID string) ([]Account, error) {
	var rows []q.CiAccountsOfPrincipalRow
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		rows, err = q.New(db).CiAccountsOfPrincipal(ctx, q.CiAccountsOfPrincipalParams{PrincipalID: principalID, SessionID: sessionID})
		return err
	})
	if err != nil {
		return nil, errs.Wrap(err, "ci_account.list")
	}
	out := make([]Account, 0, len(rows))
	for _, r := range rows {
		a := Account{
			ID: r.ID, Provider: r.Provider, ProviderAccountID: r.ProviderAccountID, Login: r.Login, How: r.How,
			ConnectedAt: r.ConnectedAt.Time, LastUsedAt: optTime(r.LastUsedAt.Valid, r.LastUsedAt.Time),
			ActiveUntil: optTime(r.ActiveUntil.Valid, r.ActiveUntil.Time), Sessions: r.Sessions,
		}
		if p, ok := s.byName[r.Provider]; ok {
			pv := s.provider(p)
			a.Kind, a.WebURL, a.Revocable, a.RevokePage = pv.Kind, pv.WebURL, pv.Revocable, pv.RevokePage
		}
		out = append(out, a)
	}
	return out, nil
}

// Count returns how many accounts a principal connected.
func (s *Service) Count(ctx context.Context, principalID string) (int64, error) {
	var n int64
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		n, err = q.New(db).CiAccountCountOfPrincipal(ctx, principalID)
		return err
	})
	return n, err
}

// Caller is the UI session of a request on a connected account: its ID and principal as the authentication stage resolved them,
// and the cookie's secret, which only the browser holds and which the seal needs.
type Caller struct {
	SessionID   string
	PrincipalID string
	Cookie      string
	BreakGlass  bool
	Source      audit.Source
}

// sessionRequired is the refusal of a request without a UI session.
func sessionRequired() error {
	return errs.E(errs.Forbidden, errs.CodeSessionRequired,
		"A connected account is used and connected only in a signed-in browser session: its access is sealed with the session's cookie.")
}

func (c Caller) check() error {
	if c.SessionID == "" || !session.WellFormed(c.Cookie) {
		return sessionRequired()
	}
	if c.BreakGlass {
		return errs.E(errs.Forbidden, errs.CodeForbidden, "The local administrator's emergency session connects no accounts (Q-AUTH-614).")
	}
	return nil
}

func (s *Service) known(name string) (config.CIProvider, error) {
	p, ok := s.byName[name]
	if !ok {
		return config.CIProvider{}, errs.E(errs.NotFound, errs.CodeNotFound, "No provider connection of that name is declared.")
	}
	return p, nil
}

// StartOutput is where the browser goes to authorize, and the flow cookie it carries back.
type StartOutput struct {
	AuthorizationURL string
	Flow             *http.Cookie
}

// Start begins a connect (GET /auth/connect/{provider}/start, whose key the handler has compared): the session of the cookie connects, at a connection with an app.
func (s *Service) Start(ctx context.Context, provider, cookie, returnTo string) (StartOutput, error) {
	p, err := s.known(provider)
	if err != nil {
		return StartOutput{}, err
	}
	if p.ClientID == "" {
		return StartOutput{}, errs.E(errs.Conflict, errs.CodeCIProviderTokenOnly, "The connection "+p.Name+" has no app registration: paste a token.")
	}
	info, err := s.o.Sessions.Validate(ctx, cookie)
	if err != nil {
		return StartOutput{}, sessionRequired()
	}
	if err := (Caller{SessionID: info.ID, PrincipalID: info.Principal.ID, Cookie: cookie, BreakGlass: info.AuthMethod == session.MethodBreakGlass}).check(); err != nil {
		return StartOutput{}, err
	}
	state := session.NewSecret()
	f := flowState{
		Provider: p.Name, SessionID: info.ID, Principal: info.Principal.ID, ReturnTo: oidc.SafeReturnTo(returnTo),
		Expires: s.o.Now().Add(FlowTTL),
	}
	query := url.Values{"client_id": {p.ClientID}, "state": {state}}
	k := kindOf(p.Kind)
	if k.pkce {
		f.Verifier = session.NewSecret()
		query.Set("code_challenge", challenge(f.Verifier))
		query.Set("code_challenge_method", "S256")
	}
	sealed, err := s.flows.seal(state, f)
	if err != nil {
		return StartOutput{}, errs.Wrap(err, "ci_account.start")
	}
	return StartOutput{AuthorizationURL: k.authorize(p, query, s.provider(p).CallbackURL), Flow: flowCookie(p.Name, state, sealed)}, nil
}

// Outcomes of a connect, as the callback's redirect names them in the query parameter connect.
const (
	OutcomeConnected = "connected"
	OutcomeDenied    = "denied"
	OutcomeExpired   = "expired"
	OutcomeFailed    = "failed"
)

// CallbackInput is what the callback hands over.
type CallbackInput struct {
	Provider string
	Query    url.Values
	// Flow is the flow cookie of the query's state; Cookie the session cookie.
	Flow, Cookie string
	Source       audit.Source
}

// Callback ends a connect (GET /auth/connect/{provider}/callback) and returns where the browser goes: the flow's return path with
// connect=<outcome> and the connection's name. A connect completes only in the session that started it.
func (s *Service) Callback(ctx context.Context, in CallbackInput) string {
	now := s.o.Now()
	f, err := s.flows.open(in.Query.Get("state"), in.Flow, now)
	if err != nil || f.Provider != in.Provider {
		return withOutcome("/ui/user-settings/connected-accounts", OutcomeExpired, in.Provider)
	}
	back := func(outcome string) string { return withOutcome(f.ReturnTo, outcome, f.Provider) }
	if in.Query.Get("error") != "" {
		return back(OutcomeDenied)
	}
	p, ok := s.byName[f.Provider]
	if !ok || p.ClientID == "" {
		return back(OutcomeFailed)
	}
	info, err := s.o.Sessions.Validate(ctx, in.Cookie)
	if err != nil || info.ID != f.SessionID || info.Principal.ID != f.Principal {
		return back(OutcomeExpired)
	}
	caller := Caller{SessionID: info.ID, PrincipalID: info.Principal.ID, Cookie: in.Cookie, BreakGlass: info.AuthMethod == session.MethodBreakGlass, Source: in.Source}
	if err := caller.check(); err != nil {
		return back(OutcomeFailed)
	}
	if err := s.connectWithCode(ctx, caller, p, in.Query.Get("code"), f.Verifier); err != nil {
		s.log.Warn("connecting an account failed", "provider", p.Name, "error", observability.Scrub(err.Error()))
		return back(OutcomeFailed)
	}
	return back(OutcomeConnected)
}

func withOutcome(returnTo, outcome, provider string) string {
	u, err := url.Parse(returnTo)
	if err != nil {
		u = &url.URL{Path: "/ui/user-settings/connected-accounts"}
	}
	v := u.Query()
	v.Set("connect", outcome)
	v.Set("provider", provider)
	u.RawQuery = v.Encode()
	return u.String()
}

func (s *Service) connectWithCode(ctx context.Context, c Caller, p config.CIProvider, code, verifier string) error {
	if code == "" {
		return errors.New("the callback carries no code")
	}
	secret, err := s.o.ReadSecret(p.ClientSecretFile)
	if err != nil {
		return fmt.Errorf("read the client secret file: %w", err)
	}
	client, err := s.o.Client(p)
	if err != nil {
		return err
	}
	k := kindOf(p.Kind)
	ans, err := k.exchange(ctx, client, p, secret, code, verifier, s.provider(p).CallbackURL)
	if err != nil {
		return err
	}
	id, err := k.user(ctx, client, p, ans.AccessToken)
	if err != nil {
		return err
	}
	_, err = s.store(ctx, c, p, id, HowApp, ans.AccessToken, expiry(s.o.Now(), ans.ExpiresIn))
	return err
}

// Paste connects an account with a token the user pasted (POST /api/v1/users/me/ci-accounts): one call to the provider's user
// endpoint checks it, and it is sealed like an app's access, for this sign-in only.
func (s *Service) Paste(ctx context.Context, c Caller, provider, token string) (Account, error) {
	if err := c.check(); err != nil {
		return Account{}, err
	}
	p, err := s.known(provider)
	if err != nil {
		return Account{}, err
	}
	if p.ClientID != "" {
		return Account{}, errs.E(errs.Conflict, errs.CodeCIProviderAppOnly, "The connection "+p.Name+" connects through its app.")
	}
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 4096 || strings.ContainsAny(token, " \t\r\n") {
		return Account{}, errs.E(errs.Unprocessable, errs.CodeCIProviderTokenRejected, "The token is empty, too long or holds white space.")
	}
	client, err := s.o.Client(p)
	if err != nil {
		return Account{}, errs.Wrap(err, "ci_account.client")
	}
	id, err := kindOf(p.Kind).user(ctx, client, p, token)
	if err != nil {
		var pe *ProviderError
		if errors.As(err, &pe) && (pe.Status == http.StatusUnauthorized || pe.Status == http.StatusForbidden) {
			return Account{}, errs.E(errs.Unprocessable, errs.CodeCIProviderTokenRejected, "The provider "+p.Name+" did not accept the token.")
		}
		return Account{}, errs.E(errs.UpstreamFailed, errs.CodeCIProviderUnavailable, observability.Scrub(err.Error()))
	}
	accountID, err := s.store(ctx, c, p, id, HowToken, token, s.o.Now().Add(24*time.Hour))
	if err != nil {
		return Account{}, err
	}
	list, err := s.List(ctx, c.PrincipalID, c.SessionID)
	if err != nil {
		return Account{}, err
	}
	for _, a := range list {
		if a.ID == accountID {
			return a, nil
		}
	}
	return Account{}, errs.E(errs.Internal, errs.CodeInternal, "The connected account was not found after it was stored.")
}

// store writes the account link and the session's sealed access in one transaction, with ci_account.connected.
func (s *Service) store(ctx context.Context, c Caller, p config.CIProvider, id identity, how, token string, expires time.Time) (string, error) {
	if id.ID == "" || id.ID == "0" {
		return "", errors.New("the provider named no account")
	}
	var accountID string
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		row, err := qs.CiAccountUpsert(ctx, q.CiAccountUpsertParams{
			ID: uuid.NewString(), PrincipalID: c.PrincipalID, Provider: p.Name, ProviderAccountID: truncate(id.ID, 128),
			Login: truncate(id.Login, 256), How: how,
		})
		if err != nil {
			return err
		}
		accountID = row.ID
		sealed, err := s.access.Seal(tokenColumn, secrets.Row(c.SessionID, accountID), c.Cookie, s.binding(c, p.Name, accountID), []byte(token))
		if err != nil {
			return err
		}
		if err := qs.CiAccountTokenPut(ctx, q.CiAccountTokenPutParams{
			SessionID: c.SessionID, AccountID: accountID, Sealed: sealed, TtlSeconds: max(time.Until(expires).Seconds(), 1),
		}); err != nil {
			return err
		}
		return s.o.Audit.RecordTx(ctx, tx, event(audit.EventCIAccountConnected, audit.Actor{Kind: "user", ID: c.PrincipalID}, c.Source, c.PrincipalID,
			map[string]any{"provider": p.Name, "accountId": accountID, "providerAccountId": id.ID, "login": id.Login, "how": how}))
	})
	return accountID, err
}

// binding is what a sealed access is bound to besides its row: the session, the principal, the connection and the account.
func (s *Service) binding(c Caller, provider, accountID string) []string {
	return []string{c.SessionID, c.PrincipalID, provider, accountID}
}

// Access is an opened access of one session to one account: what a call to the provider needs (R-CI-038). Its token is a
// [observability.Secret], so it renders as the redaction mark wherever it is logged by mistake.
type Access struct {
	AccountID string
	Provider  config.CIProvider
	Token     observability.Secret
	Client    *http.Client
}

// Authorization is the Authorization header of a call with the access.
func (a Access) Authorization() string { return kindOf(a.Provider.Kind).header(a.Token.Reveal()) }

// Open opens the access of the caller's session to one of its accounts. A request without the cookie is session_required; another
// session, another principal, a wrong cookie and an expired access are [ErrNoAccess]: nothing is opened.
func (s *Service) Open(ctx context.Context, c Caller, accountID string) (Access, error) {
	if err := c.check(); err != nil {
		return Access{}, err
	}
	var rows []q.CiAccountTokenGetRow
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		rows, err = q.New(db).CiAccountTokenGet(ctx, q.CiAccountTokenGetParams{SessionID: c.SessionID, AccountID: accountID})
		return err
	})
	if err != nil {
		return Access{}, errs.Wrap(err, "ci_account.open")
	}
	if len(rows) == 0 {
		return Access{}, ErrNoAccess
	}
	p, ok := s.byName[rows[0].Provider]
	if !ok {
		return Access{}, ErrNoAccess
	}
	plain, err := s.access.Open(tokenColumn, secrets.Row(c.SessionID, accountID), c.Cookie, s.binding(c, p.Name, accountID), rows[0].Sealed)
	if err != nil {
		return Access{}, ErrNoAccess
	}
	client, err := s.o.Client(p)
	if err != nil {
		return Access{}, errs.Wrap(err, "ci_account.client")
	}
	return Access{AccountID: accountID, Provider: p, Token: observability.Secret(plain), Client: client}, nil
}

// ErrNoAccess: the session holds no access to the account it can open; the user connects again (the picker's bounce, R-CI-038).
var ErrNoAccess = errors.New("account: this session holds no access to the account")

// Used records a call made with an access: ci_account.used and the account's last use (R-AUTH-047).
func (s *Service) Used(ctx context.Context, c Caller, a Access, call, object string, count int) {
	if err := s.o.DB.Read(ctx, func(db q.DBTX) error { return q.New(db).CiAccountUsed(ctx, a.AccountID) }); err != nil {
		s.log.Warn("recording the use of a connected account failed", "error", err)
	}
	s.o.Audit.Record(ctx, event(audit.EventCIAccountUsed, audit.Actor{Kind: "user", ID: c.PrincipalID}, c.Source, c.PrincipalID,
		map[string]any{"provider": a.Provider.Name, "accountId": a.AccountID, "call": call, "object": object, "count": count}))
}

// DisconnectInput names an account to disconnect. Session is the user's own session, nil for an administrator: only the user's
// session can open its access to revoke it at the provider.
type DisconnectInput struct {
	PrincipalID, AccountID string
	By                     string // "user" or "admin"
	Actor                  audit.Actor
	Source                 audit.Source
	Session                *Caller
}

// Disconnect forgets an account: its link and its access in every session go in one transaction with ci_account.disconnected.
// When the user's own session holds an access the provider can revoke, it is revoked at the provider after the commit; a failure
// there is an event, not an error. It reports whether the account existed.
func (s *Service) Disconnect(ctx context.Context, in DisconnectInput) (bool, error) {
	var pending []revocation
	if in.Session != nil {
		if a, err := s.Open(ctx, *in.Session, in.AccountID); err == nil {
			pending = append(pending, revocation{access: a})
		}
	}
	found := false
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err := qs.CiAccountDelete(ctx, q.CiAccountDeleteParams{ID: in.AccountID, PrincipalID: in.PrincipalID})
		if err != nil || len(rows) == 0 {
			return err
		}
		found = true
		return s.o.Audit.RecordTx(ctx, tx, event(audit.EventCIAccountDisconnected, in.Actor, in.Source, in.PrincipalID,
			map[string]any{"provider": rows[0].Provider, "accountId": in.AccountID, "login": rows[0].Login, "how": rows[0].How, "by": in.By}))
	})
	if err != nil {
		return false, errs.Wrap(err, "ci_account.disconnect")
	}
	if found {
		s.revokeAll(ctx, in.PrincipalID, in.Actor, in.Source, "disconnect", pending)
	}
	return found, nil
}

type revocation struct{ access Access }

// PrepareLogout opens every access of the session of cookie before the logout ends it (the session's end deletes the rows), and
// returns what revokes them at their providers afterwards; nil when there is nothing to revoke. A failure to open is no access.
func (s *Service) PrepareLogout(ctx context.Context, cookie string) func(context.Context) {
	info, err := s.o.Sessions.Validate(ctx, cookie)
	if err != nil {
		return nil
	}
	var rows []q.CiAccountTokensOfSessionRow
	if err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		rows, err = q.New(db).CiAccountTokensOfSession(ctx, info.ID)
		return err
	}); err != nil || len(rows) == 0 {
		return nil
	}
	c := Caller{SessionID: info.ID, PrincipalID: info.Principal.ID, Cookie: cookie}
	var pending []revocation
	for _, r := range rows {
		if a, err := s.Open(ctx, c, r.AccountID); err == nil {
			pending = append(pending, revocation{access: a})
		}
	}
	if len(pending) == 0 {
		return nil
	}
	actor := audit.Actor{Kind: "user", ID: info.Principal.ID}
	return func(ctx context.Context) {
		s.revokeAll(ctx, info.Principal.ID, actor, audit.Source{}, "logout", pending)
	}
}

// revokeAll ends each access at its provider where the provider has an API and records the outcome; it never fails its caller.
func (s *Service) revokeAll(ctx context.Context, principalID string, actor audit.Actor, src audit.Source, trigger string, pending []revocation) {
	for _, r := range pending {
		a := r.access
		k := kindOf(a.Provider.Kind)
		details := map[string]any{"provider": a.Provider.Name, "accountId": a.AccountID, "trigger": trigger}
		outcome := audit.Success
		switch {
		case k.revoke == nil || a.Provider.ClientID == "":
			details["outcome"] = "unsupported"
		default:
			secret, err := s.o.ReadSecret(a.Provider.ClientSecretFile)
			if err == nil {
				err = k.revoke(ctx, a.Client, a.Provider, secret, a.Token.Reveal())
			}
			details["outcome"] = "revoked"
			if err != nil {
				details["outcome"], outcome = "failed", audit.Failure
				var pe *ProviderError
				if errors.As(err, &pe) && pe.Status != 0 {
					details["status"] = pe.Status
				}
				s.log.Warn("revoking a connected account's access at the provider failed", "provider", a.Provider.Name, "error", observability.Scrub(err.Error()))
			}
		}
		ev := event(audit.EventCIAccountProviderRevocation, actor, src, principalID, details)
		ev.Outcome = outcome
		s.o.Audit.Record(ctx, ev)
	}
}

func event(typ string, actor audit.Actor, src audit.Source, principalID string, details map[string]any) audit.Event {
	return audit.Event{
		Type: typ, Actor: actor, Outcome: audit.Success, Source: src, Subject: audit.Subject{Kind: "user", ID: principalID},
		Details: mustJSON(details),
	}
}

// AccountsPerProvider counts the connected accounts of each connection.
func (s *Service) AccountsPerProvider(ctx context.Context) (map[string]int64, error) {
	var rows []q.CiAccountsPerProviderRow
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		rows, err = q.New(db).CiAccountsPerProvider(ctx)
		return err
	})
	if err != nil {
		return nil, errs.Wrap(err, "ci_account.count")
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.Provider] = r.Accounts
	}
	return out, nil
}
