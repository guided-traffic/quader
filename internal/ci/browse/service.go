package browse

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/ci/account"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
)

// Accounts is what the picker needs of the connected accounts (*account.Service): the caller's access to one account, the
// record of its use, the caller's accounts and the connections.
type Accounts interface {
	Open(ctx context.Context, c account.Caller, accountID string) (account.Access, error)
	Used(ctx context.Context, c account.Caller, a account.Access, call, object string, count int)
	List(ctx context.Context, principalID, sessionID string) ([]account.Account, error)
	Providers() []account.Provider
}

// Service browses with the caller's connected accounts (R-CI-038). It holds no state: each request opens the session's sealed
// access, calls the provider once and records ci_account.used.
type Service struct {
	accounts Accounts
	now      func() time.Time
}

// NewService builds the picker's service over the connected accounts.
func NewService(a Accounts) *Service { return &Service{accounts: a, now: time.Now} }

// Tenants lists one page of the account's tenants.
func (s *Service) Tenants(ctx context.Context, c account.Caller, accountID string, q Query) (Page[Tenant], error) {
	return run(ctx, s, c, accountID, "tenants", q.Only, func(l Lister, call Call) (Page[Tenant], error) { return l.Tenants(ctx, call, q) })
}

// Repositories lists one page of a tenant's repositories; tenant is a Tenant.Key.
func (s *Service) Repositories(ctx context.Context, c account.Caller, accountID, tenant string, q Query) (Page[Repository], error) {
	return run(ctx, s, c, accountID, "repositories", tenant, func(l Lister, call Call) (Page[Repository], error) {
		return l.Repositories(ctx, call, tenant, q)
	})
}

// Branches lists one page of a repository's branches; repository is a Repository.Key.
func (s *Service) Branches(ctx context.Context, c account.Caller, accountID, repository string, q Query) (Page[Branch], error) {
	return run(ctx, s, c, accountID, "branches", repository, func(l Lister, call Call) (Page[Branch], error) {
		return l.Branches(ctx, call, repository, q)
	})
}

// Environments lists one page of a repository's environments; repository is a Repository.Key.
func (s *Service) Environments(ctx context.Context, c account.Caller, accountID, repository string, q Query) (Page[Environment], error) {
	return run(ctx, s, c, accountID, "environments", repository, func(l Lister, call Call) (Page[Environment], error) {
		return l.Environments(ctx, call, repository, q)
	})
}

func run[T any](ctx context.Context, s *Service, c account.Caller, accountID, list, object string, f func(Lister, Call) (Page[T], error)) (Page[T], error) {
	a, err := s.accounts.Open(ctx, c, accountID)
	if errors.Is(err, account.ErrNoAccess) {
		return Page[T]{}, s.connectRequired(ctx, c, accountID, "This sign-in holds no access to the account: connect it.")
	}
	if err != nil {
		return Page[T]{}, err
	}
	l, ok := For(a.Provider.Kind)
	if !ok {
		return Page[T]{}, errs.E(errs.Unprocessable, errs.CodePickNotSupported, "The connection "+a.Provider.Name+" has no picker.")
	}
	page, err := f(l, Call{Client: a.Client, API: a.Provider.EffectiveAPIURL(), Authorization: a.Authorization()})
	if err != nil {
		return Page[T]{}, s.problem(ctx, c, a, err)
	}
	s.accounts.Used(ctx, c, a, list, object, len(page.Items))
	return page, nil
}

// connectRequired is 409 connect_required with the connection's name and, for an app, the start of a connect; an account that is
// not the caller's is 404.
func (s *Service) connectRequired(ctx context.Context, c account.Caller, accountID, detail string) error {
	list, err := s.accounts.List(ctx, c.PrincipalID, c.SessionID)
	if err != nil {
		return err
	}
	for _, a := range list {
		if a.ID != accountID {
			continue
		}
		opts := []errs.Option{errs.WithExtension("provider", a.Provider), errs.WithExtension("connect", account.HowToken)}
		for _, p := range s.accounts.Providers() {
			if p.Name == a.Provider && p.HasApp() {
				opts = []errs.Option{
					errs.WithExtension("provider", a.Provider), errs.WithExtension("connect", account.HowApp),
					errs.WithExtension("startUrl", account.StartPath(p.Name, c.Cookie)),
				}
			}
		}
		return errs.E(errs.Conflict, errs.CodeConnectRequired, detail, opts...)
	}
	return errs.E(errs.NotFound, errs.CodeNotFound, "The connected account does not exist.")
}

// problem says a provider's refusal in full (R-UI-281): an access the provider no longer takes leads to connecting again,
// GitHub's single sign-on names the organization's authorization, a rate limit its time.
func (s *Service) problem(ctx context.Context, c account.Caller, a account.Access, err error) error {
	var bad BadQuery
	if errors.As(err, &bad) {
		switch bad.Param {
		case ParamCursor:
			return errs.E(errs.Invalid, errs.CodeInvalidCursor, "The cursor is not one this list issued.")
		case ParamSearch:
			return errs.E(errs.Invalid, errs.CodeValidation, "The search text has at most "+strconv.Itoa(MaxSearch)+" characters on one line.",
				errs.WithFields(errs.AtMost(ParamSearch, MaxSearch, errs.UnitCharacters)))
		}
		return errs.E(errs.Invalid, errs.CodeValidation, "The parameter "+strconv.Quote(bad.Param)+" is not a key this list takes.",
			errs.WithFields(errs.InvalidValue(bad.Param, errs.ReasonUnknown, "is not a key a page of this list handed out")))
	}
	var e *Error
	if !errors.As(err, &e) {
		return err
	}
	name := a.Provider.Name
	switch e.Failure {
	case Expired:
		return s.connectRequired(ctx, c, a.AccountID, "The provider "+name+" no longer accepts this sign-in's access (401): connect the account again.")
	case SSORequired:
		opts := []errs.Option{}
		if e.SSOURL != "" {
			opts = append(opts, errs.WithExtension("authorizeUrl", e.SSOURL))
		}
		return errs.E(errs.Forbidden, errs.CodeCIProviderSSORequired,
			"GitHub asks for single sign-on before it shows "+e.Call+": authorize the app for the organization at GitHub, then search again.", opts...)
	case RateLimited:
		opts := []errs.Option{}
		detail := "The provider " + name + " limits the requests of this account (" + statusText(e.Status) + "). Try again later."
		if !e.RetryAt.IsZero() {
			wait := max(e.RetryAt.Sub(s.now()), time.Second)
			opts = append(opts, errs.WithRetryAfter(wait), errs.WithExtension("retryAt", e.RetryAt.UTC().Format(time.RFC3339)))
			detail = "The provider " + name + " limits the requests of this account (" + statusText(e.Status) + ") until " +
				e.RetryAt.UTC().Format("15:04:05 UTC") + "."
		}
		return errs.E(errs.RateLimited, errs.CodeCIProviderRateLimited, detail, opts...)
	case NotFound:
		return errs.E(errs.NotFound, errs.CodeNotFound, "The provider "+name+" answered "+e.Call+" with 404: it does not exist, or the account cannot see it.")
	}
	return errs.E(errs.UpstreamFailed, errs.CodeCIProviderUnavailable, "The provider "+name+": "+observability.Scrub(e.Error())+".")
}

func statusText(status int) string {
	if status == 0 {
		return "no answer"
	}
	return "HTTP " + strconv.Itoa(status)
}
