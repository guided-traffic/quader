package session

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// End reasons of a session row (ui_session.end_reason).
const (
	EndLogout           = "logout"
	EndIdle             = "idle"
	EndAbsolute         = "absolute"
	EndEvicted          = "evicted"
	EndRevoked          = "revoked"
	EndPrincipalDisable = "principal_disabled"
	EndReauthRotated    = "reauth_rotated"
	EndPasswordChanged  = "password_changed"
)

// touchEvery is the touch interval of R-AUTH-010: a request 60 s or more after
// the newest last_seen_at the replica has read sends the conditional touch.
const touchEvery = 60 * time.Second

// Defaults of the identity keys this package reads (R-AUTH-023), used while the
// composition root passes none.
const (
	DefaultRevocationBound = 2 * time.Second
	DefaultCacheTTL        = 15 * time.Second
	defaultMaxEntries      = 100000
)

// Options configure a [Store].
type Options struct {
	// DB is the replica's PostgreSQL store; its request pool runs every statement.
	DB *postgres.DB
	// Changes records the end of a session in the area auth; nil records none (a
	// command that ends nothing). *cluster.Changes implements it.
	Changes Notifier
	// Fresh is the freshness gate of Q-AUTH-10; nil bypasses the cache on every
	// lookup, the safe reading of "no change log".
	Fresh Freshness
	// Caches holds the session cache; nil caches nothing.
	Caches *cache.Registry
	// Audit records auth.session.ended and auth.csrf_failed; nil discards.
	Audit audit.Recorder
	Log   *slog.Logger
	// Metrics registers the session families; AuthMetrics counts the cache
	// bypasses in the family the identity area owns (quader_auth_cache_bypassed_total).
	Metrics     prometheus.Registerer
	AuthMetrics *principal.Metrics

	Sessions   config.AuthSessions
	BreakGlass config.AuthBreakGlass
	// Providers are the IDs of auth.oidc.providers: a session of a login provider the replica does not list is refused
	// (R-AUTH-009); quader migrate ends it.
	Providers []string
	// RevocationBound is auth.revocation_bound and CacheTTL auth.tokens.cache_ttl
	// of the identity area; zero takes the defaults above.
	RevocationBound time.Duration
	CacheTTL        time.Duration
	// Origin returns the origin of the base URL that serves the request
	// (R-AUTH-012), without a trailing slash; an empty result refuses every
	// unsafe cookie-authenticated request.
	Origin func(*http.Request) string
	// MaxCacheEntries bounds the session cache.
	MaxCacheEntries int
	// Recent are the markers of sessions validated a short time ago, which a throttled address may still present (R-AUTH-038); nil
	// keeps none.
	Recent RecentSessions
	// Source fills the source of the events this store writes; nil records the
	// user agent only.
	Source SourceFunc
}

// Store is the UI session component of one replica (R-AUTH-010 to R-AUTH-013):
// it creates sessions, implements [Validator] and ends sessions. It keeps no
// session state that a later request depends on: the cache holds positive
// copies of rows invalidated through the area auth, and the newest
// last_seen_at per cached session only saves touch statements (R-AUTH-042).
type Store struct {
	o     Options
	log   *slog.Logger
	m     *metrics
	cache *cache.Cache[string, *entry]

	fmu     sync.Mutex
	flights map[string]*flight
	// fillHook, when set, replaces the read of a row by readRow (tests).
	fillHook func(ctx context.Context, key string) (*entry, error)

	cmu      sync.Mutex
	csrfLast map[string]time.Time // auth.csrf_failed de-duplication per session, per replica

	providers map[string]bool // Options.Providers
	keys      map[string]bool // the names of Options.BreakGlass.SecurityKeys (R-AUTH-048)
}

// unlisted reports whether the session came from a login provider this replica does not list (R-AUTH-009). Such a session is refused
// and not ended: during a rolling update that adds a provider, a replica of the older configuration must not end the sessions of
// the newer one; quader migrate ends the sessions of a removed provider.
func (s *Store) unlisted(e *entry) bool {
	return e.authMethod == MethodOIDC && !s.providers[e.providerID]
}

// keyUndeclared reports whether a local administrator session is one the declared security keys no longer admit (R-AUTH-048): opened
// with a key that is not declared, or with the password alone while any key is. Such a session is refused here and not ended: during a
// rolling update that declares a key, a replica of the older configuration must not end the sessions the newer one opened; a replica
// ends them at start ([Store.EndBreakGlassOfUndeclaredKeys]).
func (s *Store) keyUndeclared(e *entry) bool {
	if !e.breakGlass {
		return false
	}
	if e.breakGlassKey == "" {
		return len(s.keys) > 0
	}
	return !s.keys[e.breakGlassKey]
}

var _ Validator = (*Store)(nil)

// New builds the store and registers its cache.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errors.New("session: the store needs the database")
	}
	if o.RevocationBound <= 0 {
		o.RevocationBound = DefaultRevocationBound
	}
	if o.CacheTTL <= 0 {
		o.CacheTTL = DefaultCacheTTL
	}
	if o.MaxCacheEntries <= 0 {
		o.MaxCacheEntries = defaultMaxEntries
	}
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	log := o.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	m, err := newMetrics(o.Metrics)
	if err != nil {
		return nil, err
	}
	s := &Store{
		o: o, log: log.With("component", "session"), m: m, flights: map[string]*flight{}, csrfLast: map[string]time.Time{},
		providers: make(map[string]bool, len(o.Providers)), keys: make(map[string]bool, len(o.BreakGlass.SecurityKeys)),
	}
	for _, p := range o.Providers {
		s.providers[p] = true
	}
	for _, k := range o.BreakGlass.SecurityKeys {
		s.keys[k.Name] = true
	}
	if o.Caches != nil {
		s.cache = registerCache(o.Caches, o.CacheTTL, o.MaxCacheEntries)
	}
	return s, nil
}

// entry is a validated session row on this replica. Its deadlines are on the
// replica's monotonic clock, derived from the database's ages at the read, so
// every replica ends a session at the moment the row says (Q-AUTH-13).
type entry struct {
	entryRow

	mu       sync.Mutex
	lastSeen time.Time // the newest last_seen_at read for the session, a lower bound of the row's
}

// entryRow is what an entry keeps of its row and never changes: [entryFrom]
// fills it and [entry.copyForRequest] copies it whole (Q-AUTH-700).
type entryRow struct {
	id, principalID, principalName, principalStatus, principalKind string
	breakGlass                                                     bool
	authMethod, providerID, breakGlassKey                          string
	csrf                                                           []byte
	authenticatedAt                                                time.Time // as stored
	authLocal                                                      time.Time
	absDeadline                                                    time.Time
	idle                                                           time.Duration
}

func (e *entry) seen() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.lastSeen
}

// advance keeps the newer of the kept value and t: the kept value never exceeds
// the row's, so a replica never skips a touch the row needs (R-AUTH-010).
func (e *entry) advance(t time.Time) {
	e.mu.Lock()
	if t.After(e.lastSeen) {
		e.lastSeen = t
	}
	e.mu.Unlock()
}

// kindOf is the kind of a session's principal: the local administrator's or a user's (R-AUTHZ-010).
func kindOf(breakGlass bool) principal.Kind {
	if breakGlass {
		return principal.KindBreakGlass
	}
	return principal.KindUser
}

// actorOf names a session's principal as the actor of an event of its request.
func actorOf(p principal.Principal) audit.Actor {
	return audit.Actor{Kind: string(p.Kind), ID: p.ID, Name: p.Name, AuthMethod: "session"}
}

func (e *entry) info() Info {
	return Info{
		ID:         e.id,
		Principal:  principal.Principal{ID: e.principalID, Kind: kindOf(e.breakGlass), Name: e.principalName, Status: principal.Status(e.principalStatus)},
		AuthMethod: e.authMethod, ProviderID: e.providerID, BreakGlassKey: e.breakGlassKey, AuthenticatedAt: e.authenticatedAt,
		ExpiresAt: e.expiresAt(), csrf: e.csrf, authLocal: e.authLocal,
	}
}

// expiresAt is the earlier of the two deadlines of [entry.live]: the time the session ends without another request.
func (e *entry) expiresAt() time.Time {
	idle := e.seen().Add(e.idle)
	if e.absDeadline.Before(idle) {
		return e.absDeadline
	}
	return idle
}

// errGone marks a row that does not authenticate: absent, ended, or of a
// principal that is not an active user. The cache never stores it.
var errGone = errors.New("session: not live")

// errNoRow is the errGone of a cookie that names no row at all.
var errNoRow = fmt.Errorf("%w: no such session", errGone)

// A break-glass session opened with a password that is not the newest one any
// replica has recorded does not authenticate either (Q-AUTH-610): the record of
// the newer password ended it, and a row that escaped that end is refused here.
// Neither does a session whose method is not its principal's (Q-AUTH-697): one a
// login provider opened never reads as the local administrator.
func entryFrom(r q.SessionBySecretRow, at time.Time) (*entry, error) {
	if r.Ended || r.PrincipalStatus != string(principal.StatusActive) || r.PrincipalKind != string(principal.KindUser) || !r.PasswordCurrent {
		return nil, errGone
	}
	if r.IsBreakGlass != (r.AuthMethod == MethodBreakGlass) {
		return nil, errGone
	}
	return &entry{
		entryRow: entryRow{
			id: r.ID, principalID: r.PrincipalID, principalName: r.PrincipalName, principalStatus: r.PrincipalStatus,
			principalKind: r.PrincipalKind, breakGlass: r.IsBreakGlass, authMethod: r.AuthMethod, providerID: r.ProviderID,
			breakGlassKey: r.BreakGlassKey, csrf: r.CsrfSha256, authenticatedAt: r.AuthenticatedAt.Time,
			authLocal:   at.Add(-seconds(r.AuthenticatedAgoS)),
			absDeadline: at.Add(seconds(r.AbsoluteLeftS)),
			idle:        seconds(r.IdleS),
		},
		lastSeen: at.Add(-seconds(r.SeenAgoS)),
	}, nil
}

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// Validate is [Store.Check] for a person's request that the throttle does not hold: the login flows, which have limits of their own.
func (s *Store) Validate(ctx context.Context, cookie string) (Info, error) {
	return s.Check(ctx, cookie, Request{})
}

// Check resolves a session cookie (R-AUTH-010, R-AUTH-023). It returns
// ErrInvalid for every cookie that does not name a live session of an active
// user, ErrThrottled for a cookie a throttled address may not ask about, and a
// 503 error when PostgreSQL does not answer, never a stale acceptance.
//
// A person's request moves the idle deadline and ends a session whose deadline
// has passed. A background request changes nothing: no touch, no end, neither of
// this session nor of the local administrator's while the account is off; it
// reports such a session as ErrInvalid and leaves the row to the next request
// that may write (Q-API-184, Q-AUTH-20121).
func (s *Store) Check(ctx context.Context, cookie string, req Request) (Info, error) {
	if !WellFormed(cookie) {
		return Info{}, ErrInvalid
	}
	key := string(Hash(cookie))
	e, err := s.resolve(ctx, key, req)
	if errors.Is(err, errGone) {
		return Info{}, ErrInvalid
	}
	if err != nil {
		return Info{}, err
	}
	if e.breakGlass && !s.o.BreakGlass.Enabled {
		// R-AUTH-014: a replica that runs with the account disabled ends every
		// break-glass session presented to it, whichever replica opened it.
		if !req.Background {
			if err := s.EndBreakGlass(ctx, EndRevoked, audit.Actor{Kind: "system"}); err != nil {
				s.log.Warn("ending the sessions of a disabled local administrator failed", "error", err)
			}
		}
		return Info{}, ErrInvalid
	}
	if s.unlisted(e) || s.keyUndeclared(e) {
		return Info{}, ErrInvalid
	}
	if !req.Background {
		s.touch(ctx, e)
	}
	return e.info(), nil
}

// resolve finds the entry of a cookie and applies both deadlines.
func (s *Store) resolve(ctx context.Context, key string, req Request) (*entry, error) {
	e, err := s.admitted(ctx, key, req)
	if err != nil {
		return nil, err
	}
	if !req.Background {
		return s.checkDeadlines(ctx, key, e)
	}
	if e.live(time.Now()) {
		return e, nil
	}
	// The replica's view says the session ended; only the row can say it did not.
	if e, err = s.readRow(ctx, key); err != nil {
		return nil, err
	}
	if !e.live(time.Now()) {
		return nil, errGone
	}
	return e, nil
}

// admitted looks a cookie up under the failed-credential throttle of its address (R-AUTH-038, Q-AUTH-20122), as the token service
// does a token: an entry of the replica's cache costs nothing and passes; a throttled address may look up only a session with a
// marker; a cookie that names no row at all counts as a rejected credential. A cookie whose session ended does not count: a browser
// keeps presenting it until the person signs in again, and nobody else can name such a row.
func (s *Store) admitted(ctx context.Context, key string, req Request) (*entry, error) {
	if s.cacheUsable() {
		if e, ok := s.cache.Get(key); ok {
			return e, nil
		}
	}
	if req.Throttle != nil && req.Throttle.Exceeded(ctx) {
		if s.o.Recent == nil || !s.o.Recent.Seen(ctx, []byte(key)) {
			return nil, ErrThrottled
		}
		s.o.AuthMetrics.ThrottleExempt("marker")
	}
	look := s.lookup
	if req.Background {
		look = s.peekLookup
	}
	e, err := look(ctx, key)
	if errors.Is(err, errNoRow) && req.Throttle != nil {
		req.Throttle.Count(ctx)
	}
	if err != nil {
		return nil, err
	}
	s.mark(ctx, key)
	return e, nil
}

// mark lets the session's next lookup pass a throttled address; without Valkey there is no marker.
func (s *Store) mark(ctx context.Context, key string) {
	if s.o.Recent == nil {
		return
	}
	if err := s.o.Recent.Mark(ctx, []byte(key)); err != nil {
		s.log.Debug("session marker not written", "error", err)
	}
}

// cacheUsable reports whether the replica's cache may answer (Q-AUTH-10).
func (s *Store) cacheUsable() bool {
	return s.cache != nil && s.o.Fresh != nil && s.o.Fresh.FreshWithin(s.o.RevocationBound)
}

// peekLookup is [Store.lookup] for a background request, which must leave no
// trace: a session the cache does not hold is read from PostgreSQL (sharing the
// query of concurrent requests) and not kept. An entry cached by such a read
// would hold its row for the whole SafetyTTL although no person's request
// validated the session since, and a change of the row that sends no message (the
// time of the last authentication) would reach this replica late.
func (s *Store) peekLookup(ctx context.Context, key string) (*entry, error) {
	if s.cacheUsable() {
		return s.shared(ctx, key)
	}
	return s.lookup(ctx, key)
}

// lookup answers from the cache while the change log is fresh (Q-AUTH-10) and
// from PostgreSQL otherwise, sharing one query per credential.
func (s *Store) lookup(ctx context.Context, key string) (*entry, error) {
	if s.cacheUsable() {
		return s.cache.Load(ctx, key, func(ctx context.Context) (*entry, error) { return s.fill(ctx, key) })
	}
	if s.cache != nil {
		s.o.AuthMetrics.Bypassed("changes_stale")
	}
	return s.shared(ctx, key)
}

// live reports whether both deadlines of the entry still hold at now: the
// absolute one, and the idle one counted from the newest last_seen_at read. It is
// the one rule of a person's and of a background request.
func (e *entry) live(now time.Time) bool {
	return now.Before(e.absDeadline) && now.Before(e.seen().Add(e.idle))
}

// readRow reads the row of a session from PostgreSQL, not from the cache. A test
// replaces it with fillHook.
func (s *Store) readRow(ctx context.Context, key string) (*entry, error) {
	if s.fillHook != nil {
		return s.fillHook(ctx, key)
	}
	return s.fill(ctx, key)
}

// fill reads the row. A row that does not authenticate is errGone, so the
// cache keeps positive results only.
func (s *Store) fill(ctx context.Context, key string) (*entry, error) {
	var rows []q.SessionBySecretRow
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		rows, err = q.New(db).SessionBySecret(ctx, []byte(key))
		return err
	})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errNoRow
	}
	return entryFrom(rows[0], time.Now())
}

// flight is one lookup that concurrent requests for the same credential share
// while the gate bypasses the cache (R-AUTH-023).
type flight struct {
	started time.Time
	done    chan struct{}
	e       *entry
	err     error
}

// shared joins a running query for key that started less than the revocation
// bound ago, or starts one. The query then started after every change older
// than the bound, so sharing keeps the bound; its result is never cached.
func (s *Store) shared(ctx context.Context, key string) (*entry, error) {
	return s.sharedFill(ctx, key, s.readRow)
}

// flightFillTimeout bounds the query of a shared lookup. It runs without the
// cancellation of the request that started it, because the requests that joined
// it must not fail with that request's cancellation; every request waits for it
// under its own context.
const flightFillTimeout = 10 * time.Second

func (s *Store) sharedFill(ctx context.Context, key string, fill func(context.Context, string) (*entry, error)) (*entry, error) {
	s.fmu.Lock()
	f, ok := s.flights[key]
	if !ok || time.Since(f.started) >= s.o.RevocationBound {
		f = &flight{started: time.Now(), done: make(chan struct{})}
		s.flights[key] = f
		// The query runs on its own, with its own bound: the request that started it
		// waits for it like the ones that join it, and stops waiting when its own
		// context ends, without taking the others' answer with it.
		// A panic in the query would otherwise end the process, since no net/http
		// goroutine recovers it here, and leave every waiter without an answer
		// (R-ARCH-028).
		panics.Go(s.log, "a shared session lookup", func() {
			fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), flightFillTimeout)
			defer cancel()
			f.e, f.err = fill(fctx, key)
		}, func(err error) {
			if err != nil {
				f.e, f.err = nil, errs.E(errs.Internal, errs.CodeInternal, "The session cannot be checked right now.")
			}
			// Leave the map before the answer is out: a request that comes after the
			// answer starts its own query instead of joining one that has ended.
			s.fmu.Lock()
			if s.flights[key] == f {
				delete(s.flights, key)
			}
			s.fmu.Unlock()
			close(f.done)
		})
	}
	s.fmu.Unlock()
	select {
	case <-f.done:
		if f.err != nil {
			return nil, f.err
		}
		return f.e.copyForRequest(), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// copyForRequest gives each request of a shared flight its own kept value.
func (e *entry) copyForRequest() *entry {
	return &entry{entryRow: e.entryRow, lastSeen: e.seen()}
}

// checkDeadlines applies both deadlines (R-AUTH-010, R-AUTH-011). A deadline
// that has passed on this replica's view is decided from the row: only when the
// row's deadline has passed too does the session end; otherwise the fresher row
// replaces the entry.
func (s *Store) checkDeadlines(ctx context.Context, key string, e *entry) (*entry, error) {
	now := time.Now()
	if e.live(now) {
		return e, nil
	}
	if s.cache != nil {
		s.cache.Invalidate(key)
	}
	fresh, err := s.readRow(ctx, key)
	if err != nil {
		return nil, err
	}
	now = time.Now()
	switch {
	case !now.Before(fresh.absDeadline):
		s.endIf(ctx, fresh.id, true)
		return nil, errGone
	case !now.Before(fresh.seen().Add(fresh.idle)):
		if s.endIf(ctx, fresh.id, false) {
			return nil, errGone
		}
		// Another replica touched the row between the read and the end.
		return s.fill(ctx, key)
	}
	return fresh, nil
}

// endIf ends the session for its absolute or idle deadline with the conditional
// statement of R-AUTH-010 and reports whether the row ended now. Neither end is
// audited (R-AUTH-041), and neither needs a change message: every replica
// decides both deadlines from the row.
func (s *Store) endIf(ctx context.Context, id string, absolute bool) bool {
	var ended []string
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		if absolute {
			ended, err = q.New(db).EndSessionIfAbsolute(ctx, id)
		} else {
			ended, err = q.New(db).EndSessionIfIdle(ctx, id)
		}
		return err
	})
	if err != nil {
		s.log.Warn("ending an expired session failed; the next request decides again", "session", id, "error", err)
		return absolute // an absolute deadline holds whatever the write did
	}
	return len(ended) > 0 || absolute
}

// touch sends the conditional touch when the request arrives touchEvery or more
// after the newest last_seen_at the replica has read. A failed write is counted
// and never fails the request; the kept value stays, so the next request tries
// again (R-AUTH-010).
func (s *Store) touch(ctx context.Context, e *entry) {
	if time.Since(e.seen()) < touchEvery {
		return
	}
	var ages []float64
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		ages, err = q.New(db).TouchSession(ctx, e.id)
		return err
	})
	if err != nil {
		s.m.touchFailures.Inc()
		s.log.Debug("session touch failed", "session", e.id, "error", err)
		return
	}
	if len(ages) > 0 {
		e.advance(time.Now().Add(-seconds(ages[0])))
	}
}

// NewSession describes a session to create.
type NewSession struct {
	PrincipalID string
	// BreakGlass selects the auth method break_glass and the shorter timeouts of
	// auth.break_glass (R-AUTH-014).
	BreakGlass bool
	// BreakGlassGeneration is the generation of the password a break-glass session
	// is opened with (Q-AUTH-610); Create refuses it unless it is the newest.
	BreakGlassGeneration int64
	// BreakGlassKey is the name of the declared security key a break-glass session is opened with (R-AUTH-048); "" for one opened
	// with the password alone.
	BreakGlassKey string
	ProviderID    string
	// IDPSID is the sid claim; IDToken the raw ID token kept for id_token_hint
	// (R-AUTH-013). Neither is ever returned by an API.
	IDPSID  string
	IDToken string
	// ClientAddr and UserAgent are shown in the session list.
	ClientAddr string
	UserAgent  string
	// ReplaceCookie is the session cookie presented with the sign-in; that
	// session ends (fixation, R-AUTH-010).
	ReplaceCookie string
	// ReplaceID is the session a re-authentication replaces (R-AUTH-011); it ends
	// with reason reauth_rotated if it belongs to the same principal.
	ReplaceID string
}

// Created is a new session: the two cookie values, given to the browser once.
type Created struct {
	ID     string
	Secret string
	CSRF   string
	// Evicted are the sessions the limit ended (R-AUTH-010).
	Evicted []string
}

// Create creates a session in one transaction that first locks the principal's
// row, so concurrent logins of one user on different replicas cannot exceed
// max_per_user (R-AUTH-010). The ended predecessors are recorded in the area
// auth in the same transaction.
func (s *Store) Create(ctx context.Context, n NewSession) (Created, error) {
	c := Created{ID: NewID(), Secret: NewSecret(), CSRF: NewSecret()}
	idle, absolute := s.o.Sessions.IdleTimeout, s.o.Sessions.AbsoluteTimeout
	method := MethodOIDC
	if n.BreakGlass {
		idle, absolute, method = s.o.BreakGlass.IdleTimeout, s.o.BreakGlass.AbsoluteTimeout, MethodBreakGlass
	}
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		c.Evicted = nil
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		locked, err := qs.LockPrincipal(ctx, n.PrincipalID)
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return fmt.Errorf("session: principal %s does not exist", n.PrincipalID)
		}
		// Checked under the lock: a disable that ran meanwhile has ended the
		// sessions it saw, and one written now would be valid again on the
		// re-enable (R-AUTH-016).
		if locked[0].Status != "active" {
			return ErrPrincipalNotActive
		}
		if locked[0].IsBreakGlass != n.BreakGlass {
			return ErrOtherMethod
		}
		// A record of a newer break-glass password takes the same lock: checked
		// under it, the session either exists before that record ends it or is
		// never written (Q-AUTH-610).
		if n.BreakGlass {
			newest, err := qs.NewestBreakGlassGeneration(ctx)
			if err != nil {
				return err
			}
			if newest != n.BreakGlassGeneration {
				return ErrPasswordReplaced
			}
		}
		var ended []endedSession
		// The session a re-authentication replaces is usually the presented
		// cookie's: it ends first, with its own reason, so the cookie's end below
		// finds nothing live.
		if n.ReplaceID != "" {
			rows, err := s.endOwnSession(ctx, qs, n.ReplaceID, n.PrincipalID, c.ID)
			if err != nil {
				return err
			}
			ended = append(ended, rows...)
		}
		if WellFormed(n.ReplaceCookie) {
			// A sign-in of the same principal in the same browser continues the session it replaces; the session of another
			// principal, one planted in the browser, is withdrawn (Q-AUTHZ-262).
			rows, err := qs.EndSessionBySecret(ctx, q.EndSessionBySecretParams{
				SecretSha256: Hash(n.ReplaceCookie), Reason: EndRevoked, SuccessorID: c.ID, PrincipalID: n.PrincipalID,
			})
			if err != nil {
				return err
			}
			for _, r := range rows {
				ended = append(ended, endedSession{r.ID, r.SecretSha256Hex})
			}
		}
		evicted, err := s.evict(ctx, tx, qs, n.PrincipalID)
		if err != nil {
			return err
		}
		ended = append(ended, evicted...)
		for _, e := range evicted {
			c.Evicted = append(c.Evicted, e.id)
		}
		if err := qs.InsertSession(ctx, q.InsertSessionParams{
			ID: c.ID, SecretSha256: Hash(c.Secret), CsrfSha256: Hash(c.CSRF), PrincipalID: n.PrincipalID,
			AuthMethod: method, ProviderID: n.ProviderID, IdpSid: n.IDPSID, IDToken: n.IDToken,
			IdleS: idle.Seconds(), AbsoluteS: absolute.Seconds(), CreatedAddr: n.ClientAddr, UserAgent: storedtext.Cut(n.UserAgent, 512),
			BreakGlassGeneration: breakGlassGeneration(n), BreakGlassKey: breakGlassKey(n),
		}); err != nil {
			return err
		}
		return notifyEnded(s.o.Changes, tx, ended)
	})
	if err != nil {
		return Created{}, err
	}
	// The first request of the new session passes a throttled address: whoever shares it with an attacker can sign in and go on.
	s.mark(ctx, string(Hash(c.Secret)))
	return c, nil
}

// endOwnSession ends the session a re-authentication replaces, only if it is a
// live session of the same principal, and names its successor: a withdrawal of the
// successor reaches a delete job the replaced session queued (Q-AUTHZ-262).
func (s *Store) endOwnSession(ctx context.Context, qs *q.Queries, id, principalID, successor string) ([]endedSession, error) {
	own, err := qs.LiveSessionsOfPrincipal(ctx, principalID)
	if err != nil {
		return nil, err
	}
	for _, o := range own {
		if o == id {
			rows, err := qs.EndSessionReplaced(ctx, q.EndSessionReplacedParams{ID: id, PrincipalID: principalID, SuccessorID: successor})
			if err != nil {
				return nil, err
			}
			var out []endedSession
			for _, r := range rows {
				out = append(out, endedSession{r.ID, r.SecretSha256Hex})
			}
			return out, nil
		}
	}
	return nil, nil
}

// evict ends the oldest live sessions so that one more fits under
// max_per_user, and records auth.session.ended with reason evicted.
func (s *Store) evict(ctx context.Context, tx meta.Tx, qs *q.Queries, principalID string) ([]endedSession, error) {
	live, err := qs.LiveSessionsOfPrincipal(ctx, principalID)
	if err != nil {
		return nil, err
	}
	over := len(live) - s.o.Sessions.MaxPerUser + 1
	if over <= 0 {
		return nil, nil
	}
	rows, err := qs.EndSessionsByID(ctx, q.EndSessionsByIDParams{Ids: live[:over], Reason: EndEvicted, Withdrawn: false})
	if err != nil {
		return nil, err
	}
	var out []endedSession
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, endedSession{r.ID, r.SecretSha256Hex})
		ids = append(ids, r.ID)
	}
	if len(ids) > 0 {
		if err := s.o.Audit.RecordTx(ctx, tx, endedEvent(audit.Actor{Kind: "system"}, EndEvicted, principalID, ids, nil)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// breakGlassGeneration is the generation a session row stores: 0 (NULL) for an
// OIDC session.
func breakGlassGeneration(n NewSession) int64 {
	if !n.BreakGlass {
		return 0
	}
	return n.BreakGlassGeneration
}

// breakGlassKey is the security key a session row stores: "" (NULL) for an OIDC session and for one opened with the password alone.
func breakGlassKey(n NewSession) string {
	if !n.BreakGlass {
		return ""
	}
	return n.BreakGlassKey
}

// queries returns the sqlc queries on the transaction behind tx.
func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errors.New("session: the transaction does not come from the PostgreSQL store")
	}
	return q.New(ptx), nil
}
