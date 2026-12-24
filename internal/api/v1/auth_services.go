package v1

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/clilogin"
	"github.com/guided-traffic/quader/internal/auth/oidc"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/account"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/scim"
)

// AuthServices are what the identity and login operations need beyond the
// system operations (users, groups, service accounts, tokens, sessions, login
// options, the runtime authentication settings and the user preferences). The
// composition root fills it; a nil Manager disables the identity operations with
// 503 unavailable instead of a panic, a nil Sessions the session operations.
type AuthServices struct {
	// Manager is the write side of the principal table. An idempotent create
	// calls its ...Tx forms inside the transaction of the idempotency row
	// (R-API-014).
	Manager *principal.Manager
	// Tokens is the token service; an idempotent create or rotation calls its
	// ...Tx forms the same way.
	Tokens *token.Service
	// Settings is the runtime authentication settings store.
	Settings *token.SettingsStore
	// Sessions is the session store; nil on a replica without one.
	Sessions SessionService
	// Login renders the login options; nil on a replica without a login.
	Login LoginService
	// TokenRevocations is the limiter auth.token_revocations of the revocation by
	// value, per client address (R-AUTH-038): a budget of its own, so that a flood of
	// revocations from a shared address never blocks its sign-ins. Nil: no limit.
	TokenRevocations FlowLimiter
	// EndpointConfigured reports whether the configuration holds an endpoint of
	// that name. A token listing shows the bound names it does not hold under
	// unknownEndpoints (R-EP-011). Nil: every name counts as configured.
	EndpointConfigured func(name string) bool
	// PublicContent reports whether an anonymous visitor reads anything through the endpoint of the request (`publicContent`
	// of login-options, R-AUTH-009). Nil: false.
	PublicContent func(ctx context.Context) bool
	// Accounts is the connected accounts at CI providers (R-AUTH-047) and the provider connections (R-CI-037); nil answers their
	// operations with 503.
	Accounts *account.Service
	// CLILogin is the browser login of command-line tools (R-AUTH-034, R-AUTH-036): the device grant and the approval; nil answers
	// their operations with 503.
	CLILogin *clilogin.Service
	// TrustedProxies says that server.trusted_proxies names the edge; without it the settings status warns that npm's poll binding
	// compares the edge's addresses (R-AUTH-034).
	TrustedProxies bool
	// SCIM serves the SCIM routes (R-AUTH-039); nil answers them as switched off.
	SCIM *scim.Service
	// Config is the auth section: the session windows, the provider issuers for a
	// pending identity link, the break-glass username, the ceilings.
	Config config.Auth
}

// FlowLimiter counts a request of an address against a limiter of R-AUTH-038 and
// says whether it may go on, and if not for how long to wait (*kv.Limiter behind
// an adapter).
type FlowLimiter interface {
	Allow(ctx context.Context, bucket string) (ok bool, retryAfter time.Duration)
}

// SessionService is the part of the session store the API calls
// (*session.Store).
type SessionService interface {
	// Validate resolves the session cookie of the request; it is how an operation
	// learns the session's last interactive authentication (R-AUTH-011).
	Validate(ctx context.Context, cookie string) (session.Info, error)
	List(ctx context.Context, principalID string) ([]session.LiveSession, error)
	EndOne(ctx context.Context, principalID, sessionID, reason string, actor audit.Actor) (bool, error)
	EndExcept(ctx context.Context, principalID, keepID, reason string, actor audit.Actor) ([]string, error)
	EndPrincipalSessions(ctx context.Context, principalID string, actor audit.Actor) ([]string, error)
}

// LoginService renders the options of the sign-in screen (*oidc.Service).
type LoginService interface {
	LoginOptions(publicContent bool) oidc.LoginOptions
	// BreakGlassPassword says whether the replica can verify the break-glass
	// password; the settings status shows it (R-AUTH-040).
	BreakGlassPassword(ctx context.Context) (oidc.PasswordStatus, error)
	// BreakGlassRPID is the relying party ID of the local administrator's security keys, the host of server.base_url (R-AUTH-048).
	BreakGlassRPID() string
}

// identityReady answers 503 and reports false when the replica has no identity
// services (a worker, or the HTTP shell of a test).
func (s *Server) identityReady(w http.ResponseWriter, r *http.Request) bool {
	if s.o.Auth.Manager == nil || s.o.Auth.Tokens == nil || s.idem == nil {
		httpserver.Problem(w, r, unavailable("The identity API"))
		return false
	}
	return true
}

// caller is who acts and from where, for the audit events of a domain call. Its
// RoleHolders asks the decision point for roles:write only when the domain finds
// that the principal it changes holds a system role (R-AUTHZ-011, Q-AUTHZ-69), and NewLogins only when the change gives a user who
// already signs in another login (Q-AUTHZ-550),
// so a refusal is decided, and audited, only where it applies; a token's scope
// is its ceiling as for any other permission. A CI token never changes such a principal, whatever it holds (authorization.md
// Q-AUTHZ-446): a provisioning pipeline that could add a member to a group bound to admin would make anyone an administrator.
func (s *Server) caller(r *http.Request) principal.Caller {
	p := httpcaller.PrincipalFrom(r.Context())
	return principal.Caller{
		Actor:  edge.ActorFrom(p),
		Source: auditSource(r),
		RoleHolders: func(ctx context.Context) error {
			if p.Kind == httpcaller.KindCI {
				return errs.E(errs.Forbidden, errs.CodeCITokenRestricted, "A CI token cannot change a principal a system role is bound to.")
			}
			if s.o.Access == nil {
				return errs.E(errs.Forbidden, errs.CodeForbidden, "The permission roles:write is required.")
			}
			return s.o.Access.Require(ctx, string(authz.RolesWrite))
		},
		// No case for a CI token: updateUser, the one operation that asks, admits none (Q-AUTHZ-448).
		NewLogins: func(ctx context.Context) error {
			err := errs.E(errs.Forbidden, errs.CodeForbidden, "The account already signs in: another login for it needs the permission roles:write.")
			if s.o.Access == nil {
				return err
			}
			refused := s.o.Access.Require(ctx, string(authz.RolesWrite))
			if e, ok := errs.As(refused); ok && e.Code == errs.CodeForbidden {
				return err
			}
			return refused
		},
	}
}

// failIdentity answers a domain error: the refusals of the principal package that
// are not problems yet become the problems of R-AUTH-016, everything else goes
// through httpserver.Problem as it is.
func failIdentity(w http.ResponseWriter, r *http.Request, err error) {
	httpserver.Problem(w, r, identityErr(err))
}

func identityErr(err error) error {
	switch {
	case errors.Is(err, principal.ErrBreakGlass):
		return errs.E(errs.Conflict, errs.CodeBreakGlassImmutable, "The local administrator cannot be changed here, holds no login identity and joins no group; it is set in the configuration.")
	case errors.Is(err, principal.ErrAdminBinding):
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The administrator role binding is not available on this replica.")
	}
	return err
}

// afterName is the name the keyset query continues after, from a cursor of one
// sort-key value.
func afterName(lq ListQuery) (string, error) {
	switch len(lq.After) {
	case 0:
		return "", nil
	case 1:
		return lq.After[0], nil
	}
	return "", invalidCursor()
}

// oneOf refuses a filter value outside the allowed set.
func oneOf(name, value string, allowed ...string) error {
	if value == "" {
		return nil
	}
	for _, a := range allowed {
		if value == a {
			return nil
		}
	}
	return refusedParam(errs.NotOneOf(name, allowed...))
}

// boolText answers 400 for a filter value that is neither true nor false.
func boolText(name, value string) error {
	if value == "" || value == "true" || value == "false" {
		return nil
	}
	return unreadParam(name, errs.ReasonType, "must be true or false")
}

func refTo[T any](v T) *T { return &v }

// optString is nil for the empty string, so "no value" is the JSON null.
func optString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func optTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	u := t.UTC()
	return &u
}

func utc(t time.Time) time.Time { return t.UTC() }

func uuidOf(id string) openapi_types.UUID { return parseUUID(id) }

// location is the absolute URL of a path on the public base URL.
func location(r *http.Request, path string) string {
	return strings.TrimSuffix(httpserver.InfoFrom(r.Context()).BaseURL, "/") + path
}

// deref returns the slice a pointer holds, nil for a nil pointer.
func deref[T any](p *[]T) []T {
	if p == nil {
		return nil
	}
	return *p
}
