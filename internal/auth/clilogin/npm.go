package clilogin

import (
	"context"
	"errors"
	"net/netip"
	"strings"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// NpmStart is the start of npm's web login (R-AUTH-034 step 1).
type NpmStart struct {
	// Repository is the repository the login started at, "<projectKey>/<repoKey>": the approval page names it, and the scope "only
	// this registry" reaches it.
	Repository string
	// UIBaseURL is the origin of the web interface for the request (httpserver.RequestInfo.UIBaseURL, endpoints.md Q-EP-111): the
	// two URLs of the answer are absolute https URLs on it, the approval page and the poll, whose /auth/ the same endpoint serves.
	UIBaseURL string
	Addr      netip.Addr
	UserAgent string
}

// NpmURLs is the answer of the start: the page the user opens and the address npm polls. DoneURL holds the poll secret, which
// exists nowhere else.
type NpmURLs struct {
	LoginURL, DoneURL string
}

// StartNpm creates the pending login of npm's web login. With auth.cli_login.npm_web_login off it answers 404, and npm falls back to
// its legacy login (R-AUTH-034 "Turning it off").
func (s *Service) StartNpm(ctx context.Context, in NpmStart) (NpmURLs, error) {
	if !s.o.Config.NpmWebLogin {
		return NpmURLs{}, errs.E(errs.NotFound, errs.CodeNotFound,
			"npm's web login is switched off on this installation (auth.cli_login.npm_web_login): log in with an access token as password.")
	}
	base, err := httpsBase(in.UIBaseURL)
	if err != nil {
		return NpmURLs{}, err
	}
	if err := s.admitStart(ctx, in.Addr); err != nil {
		return NpmURLs{}, err
	}
	pub, poll := randomSecret(16), randomSecret(32)
	if _, err := s.insert(ctx, row{
		publicID: pub, pollSecret: poll, kind: KindNpm, repository: in.Repository, addr: in.Addr, userAgent: in.UserAgent,
	}); err != nil {
		return NpmURLs{}, err
	}
	s.m.logins.WithLabelValues(KindNpm, "started").Inc()
	return NpmURLs{LoginURL: qname.Page(base, "cli-login/"+pub), DoneURL: base + "/auth/cli/" + poll}, nil
}

// httpsBase is the base URL without its trailing slash; npm requires both URLs of the start to be absolute https URLs, so another
// base URL cannot start a login.
func httpsBase(base string) (string, error) {
	base = strings.TrimSuffix(base, "/")
	if !strings.HasPrefix(base, "https://") {
		return "", errs.E(errs.Unavailable, errs.CodeUnavailable,
			"The command-line login needs an https base URL (server.base_url): the client opens and polls absolute https addresses.")
	}
	return base, nil
}

// The answers of npm's poll (R-AUTH-034 step 3).
const (
	PollPending = "pending"
	PollToken   = "token"
	PollDenied  = "denied"
	PollGone    = "gone"
)

// NpmPoll is the answer of one poll: State is one of the Poll constants, Token the new token's value with PollToken.
type NpmPoll struct {
	State string
	Token string
}

// PollNpm is one poll of npm's done URL (R-AUTH-034 step 3), from addr. It runs under the row's lock: a poll from outside the network
// that started the login is recorded and answered as gone whatever the row's state, and an approved login is consumed in the
// transaction that mints its token.
func (s *Service) PollNpm(ctx context.Context, pollSecret string, addr netip.Addr, src audit.Source) (NpmPoll, error) {
	if pollSecret == "" || len(pollSecret) > 64 {
		return NpmPoll{State: PollGone}, nil
	}
	var out NpmPoll
	refused := false
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out, refused = NpmPoll{}, false
		qs := principal.Queries(tx)
		rows, err := qs.CLILoginLockByPollSecret(ctx, hashOf(pollSecret))
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			out.State = PollGone
			return nil
		}
		r := rows[0]
		if !s.binding.Matches(parseAddr(r.RequestedAddr), addr) {
			refused = true
			out.State = PollGone
			return s.refuse(ctx, tx, qs, r, addr, src)
		}
		out.State = npmState(r)
		if out.State != PollToken {
			return nil
		}
		created, ok, err := s.mint(ctx, tx, mintSpec{
			id: r.ID, kind: KindNpm, decidedBy: r.DecidedBy, scope: scopeBytes(r.TokenScope), ttlSecs: r.TokenTtlSecs,
			selfRotatable: r.TokenSelfRotatable, source: src,
		})
		if err != nil {
			return err
		}
		if !ok {
			out.State = PollGone
			return nil
		}
		out.Token = created.Secret
		return nil
	})
	if err != nil {
		return NpmPoll{}, principal.DBErr("clilogin.poll", err)
	}
	if refused {
		s.m.pollRefused.Inc()
	}
	return out, nil
}

// npmState maps the locked row to the answer, before the binding is passed.
func npmState(r q.CLILoginLockByPollSecretRow) string {
	switch {
	case r.Expired, r.Status == StatusConsumed:
		return PollGone
	case r.Status == StatusPending:
		return PollPending
	case r.Status == StatusDenied:
		return PollDenied
	}
	return PollToken
}

// refuse records a poll from outside the network that started the login (R-AUTH-034 address binding): the count, the address and
// the time on the row, and cli_login.poll_refused when the address differs from the previous refused one, so concurrent refusals on
// several replicas write one event per new address.
func (s *Service) refuse(ctx context.Context, tx meta.Tx, qs *q.Queries, r q.CLILoginLockByPollSecretRow, addr netip.Addr, src audit.Source) error {
	at := ""
	if addr.IsValid() {
		at = addr.Unmap().String()
	}
	if err := qs.CLILoginRefusePoll(ctx, q.CLILoginRefusePollParams{ID: r.ID, Addr: at}); err != nil {
		return err
	}
	if at == r.LastRefusedAddr {
		return nil
	}
	d := map[string]any{"refusedAddress": at, "requestedAddress": r.RequestedAddr}
	if r.RepositoryKey != "" {
		d["registry"] = r.RepositoryKey
	}
	return s.o.Audit.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventCLILoginPollRefused, Outcome: audit.Warning, Reason: "address_binding", Actor: audit.Actor{Kind: "anonymous"},
		Source: src, Subject: audit.Subject{Kind: "cli_login", ID: r.ID}, Details: mustJSON(d),
	})
}

// Legacy is npm's legacy login (R-AUTH-035): the password must be a valid personal or service-account token, which comes back as the
// token the client stores, so the legacy login never creates a credential. A password that is no such token answers 401 and counts
// against the failed-credential throttle of the address, as a credential of the authentication stage does (R-AUTH-038).
func (s *Service) Legacy(ctx context.Context, password string, addr netip.Addr, src audit.Source) (string, error) {
	if !s.o.Clients.NpmLegacyLogin {
		return "", errs.E(errs.Unauthenticated, errs.CodeInvalidCredentials,
			"npm's legacy login is switched off on this installation (auth.clients.npm_legacy_login): configure the token in .npmrc.")
	}
	req := token.Request{Source: src}
	if s.o.Throttle != nil {
		req.Throttle = s.o.Throttle(addr)
	}
	info, err := s.o.Tokens.Check(ctx, password, req)
	var throttled *token.ThrottledError
	switch {
	case errors.As(err, &throttled):
		return "", errs.E(errs.RateLimited, errs.CodeRateLimited, "Too many refused credentials from this address; retry later.",
			errs.WithRetryAfter(throttled.RetryAfter))
	case err != nil && isUnavailable(err):
		return "", err
	case err != nil, info.Type != token.TypePAT && info.Type != token.TypeSAT:
		return "", errs.E(errs.Unauthenticated, errs.CodeInvalidCredentials, "use an access token as password")
	}
	return password, nil
}

// isUnavailable reports whether the validation failed because PostgreSQL did not answer, which is no answer about the password.
func isUnavailable(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Kind == errs.Unavailable
}

// Logout is npm logout (R-AUTH-035): when the token in the path is the token that authenticates the request and
// auth.clients.npm_logout_revokes is on, it is revoked with the reason npm-logout. Whatever happens, the caller answers 200: npm
// keeps its credential on any error, and the answer says nothing about another token. The error is for the log only.
func (s *Service) Logout(ctx context.Context, presentedTokenID string, owner principal.Caller, pathToken string) error {
	if !s.o.Clients.NpmLogoutRevokes || presentedTokenID == "" || pathToken == "" {
		return nil
	}
	if !s.presents(ctx, pathToken, presentedTokenID, owner) {
		return nil
	}
	_, err := s.o.Tokens.Revoke(ctx, owner, presentedTokenID, "npm-logout")
	return err
}

// presents reports whether the token in the path is the token of the presented credential: a value that is no valid token, or
// another one, is not, and its refusal is no error of the logout.
func (s *Service) presents(ctx context.Context, pathToken, presentedTokenID string, owner principal.Caller) bool {
	info, err := s.o.Tokens.Check(ctx, pathToken, token.Request{Source: owner.Source})
	return err == nil && info.ID == presentedTokenID
}
