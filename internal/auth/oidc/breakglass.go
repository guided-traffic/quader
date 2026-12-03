package oidc

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// LockoutKey is the auth_lockout row of the break-glass account (R-AUTH-038).
const LockoutKey = "break-glass"

// Unlock clears a lockout of the break-glass account at once on every replica
// (R-AUTH-014, R-AUTH-015: every login attempt reads the row) and records
// auth.breakglass.unlocked with the outcome warning in the same transaction
// (Q-AUTH-37, Q-AUTH-423). It reports whether a lock was in force. `quader admin break-glass unlock` and
// `POST /api/v1/users/{breakGlassName}/unlock` both call it.
func Unlock(ctx context.Context, db meta.Runner, rec audit.Recorder, actor audit.Actor, src audit.Source) (bool, error) {
	var was bool
	err := db.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("the transaction does not come from the PostgreSQL store")
		}
		rows, err := q.New(ptx).Unlock(ctx, LockoutKey)
		if err != nil {
			return err
		}
		was = len(rows) == 1 && rows[0]
		details, _ := json.Marshal(map[string]any{"was_locked": was})
		return rec.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventAuthBreakGlassUnlocked, Actor: actor, Source: src, Outcome: audit.Warning, Details: details,
		})
	})
	return was, err
}

// slotWait is how long a local login waits for a verification slot before it
// answers 503 server_busy (R-AUTH-014).
const slotWait = time.Second

// BreakGlass is the one local account (R-AUTH-014) on a replica that serves the
// client listener. The password lives in a mounted file, never in PostgreSQL;
// the lockout and the newest password's generation live in rows that every
// attempt reads, so both are in force on every replica at once (R-AUTH-038,
// Q-AUTH-610).
type BreakGlass struct {
	s      *Service
	cfg    config.AuthBreakGlass
	log    *slog.Logger
	slots  chan struct{}
	userID string
	ledger passwordLedger

	mu    sync.RWMutex
	pw    *password // nil: no usable password, the local login answers 403
	gen   int64     // the generation of pw in the ledger (Q-AUTH-610)
	mtime time.Time
	size  int64
}

// newBreakGlass loads the password file, makes sure the break-glass user row
// exists, records the password in the ledger, and with the account disabled ends
// every break-glass session that is left (R-AUTH-014). A configured file that
// cannot be read, a plaintext shorter than 20 characters and a hash below the
// Argon2id floor stop the replica; an enabled account without a configured file
// refuses every local login (Q-AUTH-33). A replica that starts with a password no
// replica had recorded witnesses the rotation first: the record ends every
// break-glass session (Q-AUTH-610), also when every replica that held the old
// file is gone.
func newBreakGlass(ctx context.Context, s *Service) (*BreakGlass, error) {
	cfg := s.o.Auth.BreakGlass
	b := &BreakGlass{s: s, cfg: cfg, log: s.log.With("account", "break-glass"), slots: make(chan struct{}, max(cfg.MaxConcurrentVerifications, 1))}
	if !cfg.Enabled {
		if err := s.o.Sessions.EndBreakGlass(ctx, session.EndRevoked, audit.Actor{Kind: "system"}); err != nil {
			return nil, fmt.Errorf("ending the sessions of the disabled local administrator: %w", err)
		}
		return b, nil
	}
	var content []byte
	if cfg.PasswordFile == "" {
		b.log.Warn("auth.break_glass.enabled is true but auth.break_glass.password_file is empty: every local login is refused with 403 local_login_disabled")
	} else {
		if s.o.KeyRing == nil {
			return nil, errors.New("the local administrator needs the key ring: it seals the key of the password fingerprints (Q-AUTH-610)")
		}
		var err error
		if content, err = b.load(); err != nil {
			return nil, fmt.Errorf("auth.break_glass.password_file: %w", err)
		}
	}
	b.ledger = &pgLedger{db: s.o.DB, ring: s.o.KeyRing, sessions: s.o.Sessions}
	id, err := ensureUser(ctx, s.o.DB, cfg.Username)
	if err != nil {
		return nil, err
	}
	b.userID = id
	if content != nil {
		if err := b.recordLoaded(ctx, content); err != nil {
			return nil, fmt.Errorf("recording the local administrator's password: %w", err)
		}
	}
	return b, nil
}

// recordLoaded records the password the replica loaded at start in the ledger.
func (b *BreakGlass) recordLoaded(ctx context.Context, content []byte) error {
	rec, err := b.ledger.record(ctx, content)
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.gen = rec.generation
	b.mu.Unlock()
	b.warnReplaced(rec)
	return nil
}

// load reads the password file and replaces the verifier; it returns the
// content for the ledger.
func (b *BreakGlass) load() ([]byte, error) {
	fi, err := os.Stat(b.cfg.PasswordFile)
	if err != nil {
		return nil, err
	}
	content, err := os.ReadFile(b.cfg.PasswordFile)
	if err != nil {
		return nil, err
	}
	pw, err := parsePassword(content)
	if err != nil {
		return nil, err
	}
	if pw.hashed {
		b.log.Warn("the local administrator's password file holds a hash; its strength cannot be checked (R-AUTH-014)")
	}
	b.mu.Lock()
	b.pw, b.mtime, b.size = pw, fi.ModTime(), fi.Size()
	b.mu.Unlock()
	return content, nil
}

// warnReplaced logs that the replica mounts a password that was replaced: it
// refuses the local login until its file holds the newest password.
func (b *BreakGlass) warnReplaced(rec recorded) {
	if rec.generation != rec.newest {
		b.log.Warn("the local administrator's password file holds a password that was replaced; this replica refuses the local login until the file holds the newest one (Q-AUTH-610)",
			"generation", rec.generation, "newest", rec.newest)
	}
}

// usable reports whether the account can sign in on this replica.
func (b *BreakGlass) usable() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.cfg.Enabled && b.pw != nil
}

// PasswordStatus says whether the break-glass account can verify a password on
// this replica (R-AUTH-014, R-AUTH-040).
type PasswordStatus string

// The values of [PasswordStatus] and of status.breakGlass.passwordStatus.
const (
	// PasswordOK: the account is enabled and the replica holds a usable password.
	PasswordOK PasswordStatus = "ok"
	// PasswordNotConfigured: the account is enabled and auth.break_glass.password_file
	// is empty, so every local login is refused (Q-AUTH-33).
	PasswordNotConfigured PasswordStatus = "not_configured"
	// PasswordUnusable: the account is enabled and a file is configured, but the
	// replica holds no usable password, because a rotated file did not hold one.
	PasswordUnusable PasswordStatus = "unusable"
	// PasswordSuperseded: the replica holds a password that another one replaced
	// (Q-AUTH-610), so it refuses every local login until the rotated Secret
	// reaches it.
	PasswordSuperseded PasswordStatus = "superseded"
	// PasswordNotApplicable: the account is disabled.
	PasswordNotApplicable PasswordStatus = "not_applicable"
)

// BreakGlassPassword reports the state of the break-glass password on this
// replica, so the settings status can say why every local sign-in is refused.
// Whether the replica's password was replaced is read from the ledger, as the
// sign-in reads it (Q-AUTH-610).
func (s *Service) BreakGlassPassword(ctx context.Context) (PasswordStatus, error) {
	cfg := s.o.Auth.BreakGlass
	switch {
	case !cfg.Enabled:
		return PasswordNotApplicable, nil
	case cfg.PasswordFile == "":
		return PasswordNotConfigured, nil
	case s.bg == nil || !s.bg.usable():
		return PasswordUnusable, nil
	}
	return s.bg.superseded(ctx)
}

// superseded compares the replica's generation with the newest one any replica
// has recorded.
func (b *BreakGlass) superseded(ctx context.Context) (PasswordStatus, error) {
	newest, err := b.ledger.newest(ctx)
	if err != nil {
		return "", postgres.Unavailable(err)
	}
	b.mu.RLock()
	gen := b.gen
	b.mu.RUnlock()
	if gen != newest {
		return PasswordSuperseded, nil
	}
	return PasswordOK, nil
}

// DisplayName is the product's name for its own system account, the local administrator (R-AUTH-014): stored as its display name
// and written again at every start. A screen shows its own translation for the account of origin system.
const DisplayName = "Local administrator"

// UserID is the principal ID of the break-glass user, "" while disabled.
func (b *BreakGlass) UserID() string { return b.userID }

// ensureUser creates the break-glass user row, a user with origin system and
// is_break_glass, or renames it to the configured username and writes the
// product's display name again. Concurrent replicas serialize on the unique
// indexes (R-AUTH-014).
func ensureUser(ctx context.Context, db *postgres.DB, name string) (string, error) {
	var id string
	err := db.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("break-glass: the transaction does not come from the PostgreSQL store")
		}
		qs := q.New(ptx)
		rows, err := qs.BreakGlassUser(ctx)
		if err != nil {
			return err
		}
		if len(rows) == 1 {
			id = rows[0].ID
			n, err := qs.RenameBreakGlassUser(ctx, q.RenameBreakGlassUserParams{ID: id, Name: name})
			if err != nil {
				return fmt.Errorf("renaming the local administrator to %q (is the name taken by another user?): %w", name, err)
			}
			_ = n
			return qs.SetBreakGlassDisplayName(ctx, q.SetBreakGlassDisplayNameParams{PrincipalID: id, DisplayName: DisplayName})
		}
		created, err := qs.InsertBreakGlassPrincipal(ctx, q.InsertBreakGlassPrincipalParams{ID: session.NewID(), Name: name})
		if err != nil {
			return err
		}
		if len(created) == 0 {
			// The name is taken: by a break-glass row a concurrent replica just
			// committed, or by an ordinary user.
			if rows, err = qs.BreakGlassUser(ctx); err != nil {
				return err
			}
			if len(rows) == 1 {
				id = rows[0].ID
				return nil
			}
			return fmt.Errorf("auth.break_glass.username %q is the name of an existing user; choose another", name)
		}
		id = created[0]
		return qs.InsertBreakGlassUser(ctx, q.InsertBreakGlassUserParams{PrincipalID: id, DisplayName: DisplayName})
	})
	return id, err
}

// watch looks at the password file every check_interval and handles a rotation
// (R-AUTH-014). Each iteration has its own deadline and holds no connection
// between iterations (R-AUTH-042).
func (b *BreakGlass) watch(ctx context.Context) {
	if !b.cfg.Enabled || b.cfg.PasswordFile == "" {
		return
	}
	t := time.NewTicker(b.cfg.CheckInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			ictx, cancel := context.WithTimeout(ctx, 30*time.Second)
			if err := b.CheckRotation(ictx); err != nil {
				b.log.Warn("the check of the local administrator's password file failed; retrying at the next interval", "error", err)
			}
			cancel()
		}
	}
}

// CheckRotation handles a changed password file (Q-AUTH-14, Q-AUTH-610). When
// the content changed, it records the new password in the ledger. A password no
// replica had recorded is the newest from then on: the transaction that records
// it ends every break-glass session with reason password_changed and records the
// ends in the area auth. A password another replica recorded first ends nothing
// again. Only after that commit does this replica switch to the new file, so the
// end always precedes the new password.
func (b *BreakGlass) CheckRotation(ctx context.Context) error {
	fi, err := os.Stat(b.cfg.PasswordFile)
	if err != nil {
		return err
	}
	b.mu.RLock()
	same := fi.ModTime().Equal(b.mtime) && fi.Size() == b.size
	cur := b.pw
	b.mu.RUnlock()
	if same {
		return nil
	}
	content, err := os.ReadFile(b.cfg.PasswordFile)
	if err != nil {
		return err
	}
	next, perr := parsePassword(content)
	if perr == nil && cur != nil && next.fingerprint == cur.fingerprint {
		b.mu.Lock()
		b.mtime, b.size = fi.ModTime(), fi.Size()
		b.mu.Unlock()
		return nil
	}
	if perr != nil {
		// A rotated file that does not hold a usable password refuses every login
		// until it is fixed; the old password never comes back.
		if err := b.ledger.unusable(ctx); err != nil {
			return err
		}
		b.mu.Lock()
		b.mtime, b.size, b.pw, b.gen = fi.ModTime(), fi.Size(), nil, 0
		b.mu.Unlock()
		b.log.Error("the local administrator's rotated password file is not usable; local login is refused", "error", perr)
		return nil
	}
	rec, err := b.ledger.record(ctx, content)
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.mtime, b.size, b.pw, b.gen = fi.ModTime(), fi.Size(), next, rec.generation
	b.mu.Unlock()
	b.log.Info("the local administrator's password was rotated")
	b.warnReplaced(rec)
	return nil
}

// admit refuses the local login of a replica whose password is not the newest
// one any replica has recorded (Q-AUTH-610): its file is older than a rotation
// that another replica, or one that has gone since, has seen. It answers 503
// break_glass_rotating until the kubelet delivers the new file and the next
// check notices it.
func (b *BreakGlass) admit(gen, newest int64) error {
	if gen == newest {
		return nil
	}
	return b.replaced()
}

// replaced is the refusal of [BreakGlass.admit]; Retry-After is check_interval.
func (b *BreakGlass) replaced() error {
	return errs.E(errs.Unavailable, errs.CodeBreakGlassRotating, "The local administrator's password was rotated and this server does not hold the new one yet; retry later.",
		errs.WithRetryAfter(b.cfg.CheckInterval))
}

// LocalLoginInput is one sign-in attempt of the break-glass account, already parsed
// by the edge (POST /auth/local/login).
type LocalLoginInput struct {
	Username, Password string
	// SessionCookie is the session cookie the request presented; a session it
	// names is replaced.
	SessionCookie string
	ClientAddr    string
	UserAgent     string
	// Source is the audit source of the request.
	Source audit.Source
}

// AdmitLocalLogin is what a request of POST /auth/local/login passes before its
// body is read (R-AUTH-014): the flow-start limit of the client address
// (R-AUTH-038) and the account being usable. 429 rate_limited and 403
// local_login_disabled are its refusals.
func (s *Service) AdmitLocalLogin(ctx context.Context, clientAddr string) error {
	if err := s.allow(ctx, clientAddr); err != nil {
		return err
	}
	if s.bg == nil || !s.bg.usable() {
		return errs.E(errs.Forbidden, errs.CodeLocalLoginDisabled, "The local login is disabled.")
	}
	return nil
}

// LocalLogin verifies the attempt and creates the session (R-AUTH-014). The
// errors are 401 invalid_credentials, 403 local_login_disabled, 429 for the
// lockout, and 503 while the replica holds a replaced password or the
// verification slots are taken; the caller has passed [Service.AdmitLocalLogin].
func (s *Service) LocalLogin(ctx context.Context, in LocalLoginInput) (session.Created, error) {
	if s.bg == nil {
		return session.Created{}, errs.E(errs.Forbidden, errs.CodeLocalLoginDisabled, "The local login is disabled.")
	}
	return s.bg.login(ctx, in)
}

// login runs one attempt: the lockout row first (every attempt reads it), then
// one Argon2id verification, which runs for unknown usernames too, so the
// answer time does not reveal the account name.
func (b *BreakGlass) login(ctx context.Context, in LocalLoginInput) (session.Created, error) {
	newest, err := b.checkLockout(ctx)
	if err != nil {
		return session.Created{}, err
	}
	b.mu.RLock()
	pw, gen := b.pw, b.gen
	b.mu.RUnlock()
	if pw == nil {
		return session.Created{}, errs.E(errs.Forbidden, errs.CodeLocalLoginDisabled, "The local login is disabled.")
	}
	if err := b.admit(gen, newest); err != nil {
		return session.Created{}, err
	}
	// The attempt is counted before it is verified, so attempts in parallel (on
	// this replica or on others) cannot all be verified before the failure that
	// locks the account has committed (R-AUTH-038).
	if err := b.reserveAttempt(ctx); err != nil {
		return session.Created{}, err
	}
	ok, err := b.verify(ctx, pw, in)
	if err != nil {
		b.releaseAttempt(ctx)
		return session.Created{}, err
	}
	if !ok {
		if err := b.recordFailure(ctx, in.Source); err != nil {
			return session.Created{}, err
		}
		matched := subtle.ConstantTimeCompare([]byte(in.Username), []byte(b.cfg.Username)) == 1
		b.audit(ctx, in.Source, audit.Failure, "invalid_credentials", "", matched)
		b.s.m.Attempt("breakglass", "failure", "invalid_credentials")
		return session.Created{}, errs.E(errs.Unauthenticated, errs.CodeInvalidCredentials, "The username or the password is wrong.")
	}
	// A failure that locked the account while this password was verified wins: the
	// right guess does not log in through a lock that has been committed.
	if _, err := b.checkLockout(ctx); err != nil {
		return session.Created{}, err
	}
	if err := b.s.o.DB.Read(ctx, func(db q.DBTX) error { return q.New(db).ResetLockoutFailures(ctx, LockoutKey) }); err != nil {
		return session.Created{}, postgres.Unavailable(err)
	}
	// The session carries the generation of the password it was opened with; the
	// store refuses it under the principal's row lock when another password was
	// recorded meanwhile (Q-AUTH-610).
	created, err := b.s.o.Sessions.Create(ctx, session.NewSession{
		PrincipalID: b.userID, BreakGlass: true, BreakGlassGeneration: gen, ClientAddr: in.ClientAddr, UserAgent: in.UserAgent,
		ReplaceCookie: in.SessionCookie,
	})
	if errors.Is(err, session.ErrPrincipalNotActive) {
		return session.Created{}, errs.E(errs.Forbidden, errs.CodeLocalLoginDisabled, "The local login is disabled.")
	}
	if errors.Is(err, session.ErrPasswordReplaced) {
		return session.Created{}, b.replaced()
	}
	if err != nil {
		return session.Created{}, postgres.Unavailable(err)
	}
	b.audit(ctx, in.Source, audit.Warning, "", created.ID, true)
	b.s.m.Attempt("breakglass", "success", "")
	details, _ := json.Marshal(map[string]string{"method": "breakglass", "session_id": created.ID})
	b.s.o.Audit.Record(ctx, audit.Event{
		Type: audit.EventAuthLoginSucceeded, Actor: audit.Actor{Kind: "break_glass", ID: b.userID, Name: b.cfg.Username},
		Outcome: audit.Success, Source: in.Source, Details: details,
	})
	return created, nil
}

// checkLockout reads the auth_lockout row: a lock answers 429 even for the
// right password (R-AUTH-038). It returns the generation of the newest password
// any replica has recorded (Q-AUTH-610). No replica caches either.
func (b *BreakGlass) checkLockout(ctx context.Context) (int64, error) {
	var rows []q.GetLockoutRow
	err := b.s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		rows, err = q.New(db).GetLockout(ctx, LockoutKey)
		return err
	})
	if err != nil {
		return 0, postgres.Unavailable(err)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	if l := rows[0].LockedForS; l > 0 {
		b.s.m.RateLimited("break_glass_lockout")
		return 0, errs.E(errs.RateLimited, errs.CodeBreakGlassLocked, "The local administrator is locked after too many failed logins.",
			errs.WithRetryAfter(seconds(l)))
	}
	return rows[0].NewestGeneration, nil
}

// verify runs the Argon2id verification in one of the replica's slots. An
// attempt that gets no slot within 1 s answers 503 server_busy (R-AUTH-014):
// each verification holds at least 64 MiB.
func (b *BreakGlass) verify(ctx context.Context, pw *password, in LocalLoginInput) (bool, error) {
	t := time.NewTimer(slotWait)
	defer t.Stop()
	select {
	case b.slots <- struct{}{}:
	case <-t.C:
		b.s.m.RateLimited("break_glass_verifications")
		return false, errs.E(errs.Unavailable, errs.CodeServerBusy, "Too many local logins are being verified; retry.", errs.WithRetryAfter(time.Second))
	case <-ctx.Done():
		return false, ctx.Err()
	}
	defer func() { <-b.slots }()
	passOK := pw.matches(in.Password)
	nameOK := subtle.ConstantTimeCompare([]byte(in.Username), []byte(b.cfg.Username)) == 1
	return passOK && nameOK, nil
}

// reserveAttempt counts one attempt in one statement on any replica. Only as many
// attempts as the lockout threshold are admitted to the verification between
// two resets: the next one answers 429 although the lock is not yet written,
// because the attempts in flight decide whether it is (R-AUTH-038).
func (b *BreakGlass) reserveAttempt(ctx context.Context) error {
	l := b.cfg.Lockout
	var rows []q.ReserveLockoutAttemptRow
	err := b.s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("break-glass: the transaction does not come from the PostgreSQL store")
		}
		var err error
		rows, err = q.New(ptx).ReserveLockoutAttempt(ctx, q.ReserveLockoutAttemptParams{AccountKey: LockoutKey, WindowS: l.Window.Seconds()})
		return err
	})
	if err != nil {
		return postgres.Unavailable(err)
	}
	if len(rows) == 1 && (rows[0].Locked || int(rows[0].Failures) > l.Threshold) {
		b.s.m.RateLimited("break_glass_lockout")
		return errs.E(errs.RateLimited, errs.CodeBreakGlassLocked, "The local administrator is locked after too many failed logins.",
			errs.WithRetryAfter(time.Second))
	}
	return nil
}

// releaseAttempt takes back an attempt that was never verified. It runs on a
// context of its own: the request may be the reason the verification did not run.
func (b *BreakGlass) releaseAttempt(ctx context.Context) {
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = b.s.o.DB.Read(rctx, func(db q.DBTX) error { return q.New(db).ReleaseLockoutAttempt(rctx, LockoutKey) })
}

// recordFailure locks the account when the failed attempt brought the count to the
// threshold and, when it does, writes auth.breakglass.locked in the same
// transaction (R-AUTH-038). The count itself was taken by reserveAttempt.
func (b *BreakGlass) recordFailure(ctx context.Context, src audit.Source) error {
	l := b.cfg.Lockout
	err := b.s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("break-glass: the transaction does not come from the PostgreSQL store")
		}
		rows, err := q.New(ptx).LockOnLockoutFailure(ctx, q.LockOnLockoutFailureParams{
			AccountKey: LockoutKey, Threshold: int32(l.Threshold), DurationS: l.Duration.Seconds(), //nolint:gosec // validated range
		})
		if err != nil || len(rows) == 0 {
			return err
		}
		details, _ := json.Marshal(map[string]any{"failures": rows[0].Failures, "locked_until": rows[0].LockedUntil.Time.UTC().Format(time.RFC3339)})
		return b.s.o.Audit.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventAuthBreakGlassLocked, Actor: audit.Actor{Kind: "anonymous"}, Outcome: audit.Warning,
			Source: src, Subject: audit.Subject{Kind: "user", ID: b.userID, Name: b.cfg.Username}, Details: details,
		})
	})
	if err != nil {
		return postgres.Unavailable(err)
	}
	return nil
}

// audit writes auth.breakglass.login for every attempt (R-AUTH-014): with the
// outcome warning for a sign-in, which an administrator should look at, and
// failure for a refused one; never success (Q-AUTH-423). It records whether the
// presented username was the account's, never the presented value: a password
// typed into the username field would otherwise land in the audit trail. The
// password never is recorded.
func (b *BreakGlass) audit(ctx context.Context, src audit.Source, outcome audit.Outcome, reason, sessionID string, usernameMatched bool) {
	d := map[string]any{"usernameMatched": usernameMatched}
	if sessionID != "" {
		d["session_id"] = sessionID
	}
	details, _ := json.Marshal(d)
	actor := audit.Actor{Kind: "anonymous"}
	if outcome != audit.Failure {
		actor = audit.Actor{Kind: "break_glass", ID: b.userID, Name: b.cfg.Username}
	}
	b.s.o.Audit.Record(ctx, audit.Event{
		Type: audit.EventAuthBreakGlassLogin, Actor: actor, Outcome: outcome, Reason: reason, Source: src,
		Subject: audit.Subject{Kind: "user", ID: b.userID, Name: b.cfg.Username}, Details: details,
	})
}

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }
