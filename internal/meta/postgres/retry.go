package postgres

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

// maxSerializationRetries is how often meta.InTx repeats a transaction that
// failed with SQLSTATE 40001 or 40P01, or with meta.ErrConcurrentChange
// (R-ARCH-019).
const maxSerializationRetries = 3

type retryKind uint8

const (
	retryNo retryKind = iota
	// retrySerialization is a serialization failure or a deadlock: the server
	// rolled the transaction back and the same work can run again at once.
	retrySerialization
	// retryFailover is an error that a failover or a restart of the server or
	// pooler produces: the connection is gone, refused or read-only. The work
	// can run again once a new connection finds the new primary.
	retryFailover
)

// classify says whether err is worth another attempt.
func classify(err error) retryKind {
	if err == nil {
		return retryNo
	}
	if errors.Is(err, meta.ErrConcurrentChange) {
		// A decision made without a lock found its ground changed at the commit (Q-ARCH-1118): the attempt is rolled back, and
		// the next one decides on what committed.
		return retrySerialization
	}
	var stalled *stalledError
	if errors.As(err, &stalled) {
		// A read whose statement passed the bound while the database answered no probe waited for a database that was not
		// there, typically in a transaction-mode pooler's queue during a switchover (Q-ARCH-1082): an outage, not a slow statement.
		return retryFailover
	}
	var unknown *outcomeUnknownError
	if errors.As(err, &unknown) || errors.Is(err, errStatementBound) {
		// A statement that passed the request's bound (Q-ARCH-650) is no outage: its connection is closed because the driver
		// cancelled it, and running it again would pass the bound again.
		return retryNo
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch {
		case pe.Code == "40001" || pe.Code == "40P01":
			return retrySerialization
		case pe.Code == "08P01":
			// protocol_violation. A refused startup parameter never passes by waiting. PgBouncer also answers a stopping
			// instance's clients with it ("server shutting down"), a client whose server it cannot reach ("pgbouncer cannot
			// connect to server") and a client while its server connections cannot be made ("server login has been failing,
			// cached error: connect failed (server_login_retry)"): those are a lost pooler instance, a failover behind it or
			// an outage, and they pass (R-HA-007, R-HA-058, Q-HA-266).
			if strings.Contains(pe.Message, "server shutting down") || strings.Contains(pe.Message, "pgbouncer cannot connect to server") || strings.Contains(pe.Message, "server login has been failing") {
				return retryFailover
			}
			// "invalid server parameter": the server PgBouncer linked the client to died while PgBouncer set the client's
			// parameters on it (a switchover ends the old primary's connections), before the client's statement was sent.
			// It comes at the first statement of a transaction, never at COMMIT, so the work runs again (Q-HA-306).
			if strings.Contains(pe.Message, "invalid server parameter") {
				return retryFailover
			}
			// "bouncer config error" at login: PgBouncer found no database to authenticate the client against, which a CloudNativePG
			// pooler answers while it reloads its configuration during a switchover. It comes before any statement, so the
			// connection is made again (Q-HA-564).
			var ce *pgconn.ConnectError
			if errors.As(err, &ce) && strings.Contains(pe.Message, "bouncer config error") {
				return retryFailover
			}
			return retryNo
		case pe.Code == "28P01":
			// invalid_password. At connect it is Quader's own credential, which no wait repairs. On a connection that is
			// already authenticated only a pooler sends it: its server login failed while the client waited for a server
			// (after a switchover the new primary holds a new verifier, R-HA-058), and the statement never ran (Q-HA-306).
			var ce *pgconn.ConnectError
			if errors.As(err, &ce) {
				return retryNo
			}
			return retryFailover
		case strings.HasPrefix(pe.Code, "08"), // connection exception
			pe.Code == "57P01", // admin_shutdown
			pe.Code == "57P02", // crash_shutdown
			pe.Code == "57P03", // cannot_connect_now (starting up, in recovery)
			pe.Code == "25006", // read_only_sql_transaction: a demoted primary
			pe.Code == "53300": // too_many_connections: transient during a failover
			return retryFailover
		}
		return retryNo
	}
	if isTLSVerification(err) {
		// A certificate the configured CA does not verify is a configuration
		// error, not an outage: it does not pass by waiting (CR2-6).
		return retryNo
	}
	if pgconn.SafeToRetry(err) {
		return retryFailover
	}
	var ce *pgconn.ConnectError
	if errors.As(err, &ce) {
		return retryFailover
	}
	var cc *connClosedError
	if errors.As(err, &cc) {
		return retryFailover
	}
	var own *functionError
	if errors.As(err, &own) {
		return retryNo
	}
	if looksLost(err) {
		return retryFailover
	}
	return retryNo
}

// looksLost reports an error with the shape of a lost connection: an unexpected end, a refused, reset or closed connection, any other
// error of the network. The shape does not say whose connection it was.
func looksLost(err error) bool {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, net.ErrClosed) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne)
}

// judge says what the error err of a function that ran on a connection means: whether the connection is lost, and the error the retry
// sees. closed is what the driver says of the connection when the function has returned: it closes the connection on every error of its
// network. An error that only looks like a lost connection is therefore the function's own while the connection stands (Q-ARCH-150030).
func judge(err error, closed bool) (lost bool, _ error) {
	if err == nil {
		return closed, nil
	}
	kind := classify(err)
	if closed {
		if kind == retryNo {
			err = &connClosedError{err: err}
		}
		return true, err
	}
	if own := (&functionError{err: err}); kind == retryFailover && classify(own) == retryNo {
		return false, own
	}
	return kind == retryFailover, err
}

// IsFailoverError reports whether err is what a failover or a restart of the server or pooler produces (a connection that is gone,
// refused or read-only, SQLSTATE 57P01, 57P02, 57P03, 25006, 53300, class 08): the statement can run again once a new connection finds the
// new primary. A statement whose outcome is unknown (a lost COMMIT) is not one.
func IsFailoverError(err error) bool { return classify(err) == retryFailover }

// isTLSVerification reports a failed verification of the server's certificate or
// of the chain it presented: unknown authority, wrong host name, expired, not
// yet valid. pgconn wraps it in a ConnectError, which classify would take for an
// outage.
func isTLSVerification(err error) bool {
	var (
		cv *tls.CertificateVerificationError
		ua x509.UnknownAuthorityError
		hn x509.HostnameError
		ci x509.CertificateInvalidError
	)
	return errors.As(err, &cv) || errors.As(err, &ua) || errors.As(err, &hn) || errors.As(err, &ci)
}

// connClosedError marks an error after which the connection was found closed:
// the statement died with its connection, so the whole transaction is lost and
// can run again.
type connClosedError struct{ err error }

func (e *connClosedError) Error() string { return e.err.Error() }
func (e *connClosedError) Unwrap() error { return e.err }

// functionError marks an error that a function produced itself while its connection stood: a stored document that does not unpack, a request
// to another service that failed. It is no lost connection, whatever it looks like (Q-ARCH-150030).
type functionError struct{ err error }

func (e *functionError) Error() string { return e.err.Error() }
func (e *functionError) Unwrap() error { return e.err }

// outcomeUnknownError is a COMMIT that lost its connection: the server may or
// may not have committed. It is never retried, because the work may not be
// idempotent; the caller sees the database as unavailable.
type outcomeUnknownError struct{ err error }

func (e *outcomeUnknownError) Error() string {
	return "transaction outcome unknown, the connection ended during COMMIT: " + e.err.Error()
}
func (e *outcomeUnknownError) Unwrap() error { return e.err }

// Is makes the error match [ErrOutcomeUnknown].
func (e *outcomeUnknownError) Is(target error) bool { return target == ErrOutcomeUnknown }

// ErrOutcomeUnknown matches the error of a transaction whose COMMIT got no answer: it may be stored or not. What the caller wrote
// tells which, read in a transaction of its own.
var ErrOutcomeUnknown = errors.New("the outcome of the commit is unknown")

// retrier repeats an operation per R-ARCH-019 and R-HA-015.
type retrier struct {
	cfg   config.DatabaseRetry
	sleep func(ctx context.Context, d time.Duration) error
	now   func() time.Time
	// metrics counts the repeats and the unknown commits; nil records nothing.
	metrics *Metrics
}

func newRetrier(cfg config.DatabaseRetry) retrier {
	return retrier{cfg: cfg, sleep: sleepCtx, now: time.Now}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// jitter spreads d by ±20 % so replicas that failed together do not retry together.
func jitter(d time.Duration) time.Duration {
	return time.Duration(float64(d) * (0.8 + 0.4*rand.Float64())) //nolint:gosec // not security relevant
}

// do runs op until it succeeds, fails with an error that is not retryable, or
// the bounds are used up: three repeats for serialization failures, and
// retry.max_elapsed (cut short by the context deadline) for failover errors.
// The error of an exhausted failover retry is the database being unavailable,
// that of exhausted serialization retries the answer of contended.
func (r retrier) do(ctx context.Context, op func() error) error {
	return r.doCtx(ctx, func(context.Context) error { return op() })
}

// retryDeadlineKey carries the end of retry.max_elapsed to the attempt, so that the wait for a pooled connection (and
// with it the dial of a new one) ends with the budget instead of with the request's deadline.
type retryDeadlineKey struct{}

// acquire takes a connection from the pool. The wait ends at the deadline that doCtx put into ctx, if any: a request
// that arrives while no connection can be made (every one is dialling a database that does not answer, the pool is
// full of them) fails with the database being unavailable within retry.max_elapsed, not at the client's timeout. The error of a
// wait that the budget ended names the pool's state; it is the cause in the log and in no answer.
func acquire(ctx context.Context, pool *pgxpool.Pool) (*pgxpool.Conn, error) {
	by, ok := ctx.Value(retryDeadlineKey{}).(time.Time)
	if !ok {
		return pool.Acquire(ctx)
	}
	wctx, cancel := context.WithDeadline(ctx, by)
	defer cancel()
	conn, err := pool.Acquire(wctx)
	if err != nil && wctx.Err() != nil && ctx.Err() == nil {
		return nil, fmt.Errorf("%w: %s", err, poolState(pool))
	}
	return conn, err
}

// doCtx is do for an operation that takes the context of the attempt.
func (r retrier) doCtx(ctx context.Context, op func(context.Context) error) error {
	start := r.now()
	actx := context.WithValue(ctx, retryDeadlineKey{}, start.Add(r.cfg.MaxElapsed))
	backoff := r.cfg.InitialBackoff
	serial := 0
	for {
		err := op(actx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return err
		}
		switch classify(err) {
		case retrySerialization:
			serial++
			if serial > maxSerializationRetries {
				r.metrics.exhausted()
				return contended(err)
			}
			r.metrics.retried(err)
			if r.sleep(ctx, jitter(time.Duration(serial)*10*time.Millisecond)) != nil {
				return err
			}
			// The database answered: retry.max_elapsed bounds an outage, so it counts again from here (Q-HA-507). Otherwise an
			// attempt that waited out a deadlock or a lock longer than the budget would find its connection's deadline passed and
			// answer 503 database_unavailable from a database that works.
			start = r.now()
			actx = context.WithValue(ctx, retryDeadlineKey{}, start.Add(r.cfg.MaxElapsed))
			backoff = r.cfg.InitialBackoff
		case retryFailover:
			wait := jitter(backoff)
			if r.now().Sub(start)+wait > r.cfg.MaxElapsed {
				return Unavailable(err)
			}
			r.metrics.retried(err)
			if r.sleep(ctx, wait) != nil {
				return Unavailable(err)
			}
			backoff = min(backoff*2, r.cfg.MaxBackoff)
		default:
			var unknown *outcomeUnknownError
			if errors.As(err, &unknown) {
				r.metrics.unknownCommit()
				return Unavailable(err)
			}
			return err
		}
	}
}

// contended is the answer of a write that lost every repeat to other changes: 503 with Retry-After, because the same request can
// succeed a moment later and this change was not stored (Q-ARCH-140440). A refusal that says more keeps its own sentence; an internal
// error is what a caller made of an error it did not know. The cause stays in the chain for classify and IsState.
func contended(err error) error {
	if e, ok := errs.As(err); ok && e.Kind != errs.Internal {
		return err
	}
	return errs.E(errs.Unavailable, errs.CodeUnavailable,
		"Other changes of the same data were being stored at the same time. This change was not stored; send the request again.",
		errs.WithRetryAfter(time.Second), errs.WithCause(err))
}

// Unavailable wraps a database failure as the 503 of R-ARCH-023.
func Unavailable(err error) error {
	var e *errs.Error
	if errors.As(err, &e) {
		return err
	}
	if IsStatementTimeout(err) {
		return errs.E(errs.Unavailable, errs.CodeDatabaseTimeout, "the database did not answer in time", errs.WithCause(err))
	}
	return errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "the database is not available", errs.WithCause(err))
}

// IsUnavailable reports whether err is a connectivity failure that survived
// the retries, a statement that the server cancelled for its timeout, or a
// write that lost every repeat to other changes.
func IsUnavailable(err error) bool {
	return errs.KindOf(err) == errs.Unavailable || classify(err) == retryFailover || IsStatementTimeout(err)
}

// IsLockTimeout reports a statement cancelled by lock_timeout (55P03), also
// when the error travels as the cause of an *errs.Error. It does not say which
// statement of a transaction waited: a caller that needs to know asks where the
// statement is, as the claim of an Idempotency-Key does (R-API-014).
func IsLockTimeout(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "55P03"
}

// IsStatementTimeout reports a statement cancelled by statement_timeout or lock_timeout.
func IsStatementTimeout(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && (pe.Code == "57014" || pe.Code == "55P03")
}
