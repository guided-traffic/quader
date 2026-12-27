package session

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
)

// Auth methods of a session row (ui_session.auth_method).
const (
	MethodOIDC       = "oidc"
	MethodBreakGlass = "break_glass"
)

// Info is what a valid session yields. It holds no secret: the CSRF hash it
// carries for [Validator.CheckCSRF] is unexported and is a SHA-256, not the token.
type Info struct {
	ID string
	// Principal is the signed-in principal, checked active by the validator. A
	// break-glass session has Kind principal.KindBreakGlass (R-AUTHZ-010).
	Principal principal.Principal
	// AuthMethod is MethodOIDC or MethodBreakGlass; ProviderID names the provider
	// of an OIDC session.
	AuthMethod string
	ProviderID string
	// BreakGlassKey is the name of the declared security key a local administrator session was opened with (R-AUTH-048); "" for
	// one opened with the password alone and for every other session.
	BreakGlassKey string
	// AuthenticatedAt is the last interactive authentication (R-AUTH-011), as the
	// row stores it.
	AuthenticatedAt time.Time
	// ExpiresAt is when the session ends unless another request comes: the earlier of its absolute deadline and its idle deadline
	// (R-AUTH-011), as this replica knows them after the request's touch. The idle deadline is counted from the replica's kept
	// last_seen_at, a lower bound of the row's, so the value is never later than the row's end (R-UI-002's warning, Q-AUTH-686).
	ExpiresAt time.Time

	csrf []byte
	// authLocal is AuthenticatedAt on this replica's monotonic clock, derived
	// from the database's age of the value, so the recent-authentication check
	// compares no two clocks.
	authLocal time.Time
}

// AuthenticatedWithin reports whether the last interactive authentication is at
// most d ago (R-AUTH-011 recent authentication).
func (i Info) AuthenticatedWithin(d time.Duration) bool {
	if i.authLocal.IsZero() {
		return false
	}
	return time.Since(i.authLocal) <= d
}

// ErrInvalid covers an unknown, expired, ended or evicted session and a
// disabled principal. The stage answers 401 and the cookie is not retried
// against a lower-ranked source (R-AUTH-001).
var ErrInvalid = errors.New("session: invalid")

// ErrPrincipalNotActive is returned by Create when the principal was disabled
// before the session could be written (R-AUTH-016): no session is created.
var ErrPrincipalNotActive = errors.New("session: the principal is not active")

// ErrPasswordReplaced is returned by Create when a break-glass session would carry
// a password that is no longer the newest one any replica has recorded
// (Q-AUTH-610): no session is created.
var ErrPasswordReplaced = errors.New("session: the local administrator's password was replaced")

// ErrOtherMethod is returned by Create when the session's method is not the
// principal's (R-AUTH-014, Q-AUTH-697): the local administrator signs in with its
// own method only, and nobody else with that one. No session is created.
var ErrOtherMethod = errors.New("session: the principal does not sign in with this method")

// ErrCSRF is returned when the CSRF rules of R-AUTH-012 refuse a request.
var ErrCSRF = errors.New("session: csrf check failed")

// ErrThrottled is returned when the client address is throttled and the cookie is neither in the replica's cache nor marked as
// validated a short time ago (R-AUTH-038). The cookie was not looked up. The stage answers 429.
var ErrThrottled = errors.New("session: client address throttled")

// Throttle is the failed-credential throttle of R-AUTH-038 for one request's client address (auth.NewAddressThrottle).
type Throttle interface {
	// Exceeded reports whether the address is in throttled mode.
	Exceeded(ctx context.Context) bool
	// Count records one rejected credential from the address.
	Count(ctx context.Context)
}

// RecentSessions are the markers that let a throttled address present a session validated a short time ago (kv.TokenSeen, which the
// tokens share). A marker never authenticates anyone.
type RecentSessions interface {
	// Mark records a session validated from PostgreSQL.
	Mark(ctx context.Context, secretSHA256 []byte) error
	// Seen reports whether a marker exists; any failure is false.
	Seen(ctx context.Context, secretSHA256 []byte) bool
}

// Request is what a validation needs to know of the request that presents the cookie.
type Request struct {
	// Background marks a request no person made: the UI's own refreshes (R-AUTH-010) and the choice of a page's language and theme.
	// It resolves the session and changes nothing.
	Background bool
	// Throttle is the throttle of the client address; nil for none.
	Throttle Throttle
}

// Validator resolves the session cookie of a request.
type Validator interface {
	// Check resolves the cookie value (cache auth_sessions, then ui_session).
	Check(ctx context.Context, cookie string, req Request) (Info, error)
	// CheckCSRF applies R-AUTH-012 to a request that carries the session: the
	// rules depend on method and path family, so the validator sees the request.
	CheckCSRF(r *http.Request, s Info) error
}
