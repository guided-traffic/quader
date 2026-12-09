package cluster

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/config"
)

// stuckDB is a control pool whose every call waits for a connection that never frees up, as a saturated pool does under host
// load: it returns only when the context of the call ends, with that context's error. A set log records every call's context.
type stuckDB struct{ log *callLog }

func (s stuckDB) Exec(ctx context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	s.log.add(ctx)
	<-ctx.Done()
	return pgconn.CommandTag{}, ctx.Err()
}

func (s stuckDB) Query(ctx context.Context, _ string, _ ...any) (pgx.Rows, error) {
	s.log.add(ctx)
	<-ctx.Done()
	return nil, ctx.Err()
}

func (s stuckDB) QueryRow(ctx context.Context, _ string, _ ...any) pgx.Row {
	s.log.add(ctx)
	<-ctx.Done()
	return nil
}

// callLog is the contexts of the calls a stuckDB received; called is closed at the first.
type callLog struct {
	mu     sync.Mutex
	ctxs   []context.Context
	called chan struct{}
}

func newCallLog() *callLog { return &callLog{called: make(chan struct{})} }

func (l *callLog) add(ctx context.Context) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.ctxs) == 0 {
		close(l.called)
	}
	l.ctxs = append(l.ctxs, ctx)
}

func (l *callLog) contexts() []context.Context {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]context.Context(nil), l.ctxs...)
}

// okDB is a pool that deletes at once.
type okDB struct{}

func (okDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("DELETE 1"), nil
}

func (okDB) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }

func (okDB) QueryRow(context.Context, string, ...any) pgx.Row { return nil }

// stopAfter runs Stop in a close phase of the given length and returns what it returned.
func stopAfter(t *testing.T, r *Registry, phase time.Duration) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), phase)
	defer cancel()
	return stopIn(t, r, ctx)
}

// stopIn runs Stop in the close phase ctx. waitGuard is no bound of the case: whether Stop ends with the phase is what the
// calls it made show (TestR_HA_011_RegistryStopEndsWithTheClosePhase).
func stopIn(t *testing.T, r *Registry, ctx context.Context) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- r.Stop(ctx) }()
	select {
	case err := <-done:
		return err
	case <-time.After(waitGuard):
		t.Fatalf("Stop did not return within the guard of %s", waitGuard)
		return nil
	}
}

// R-HA-011: the deletion of the replica's own row is a close step, so it ends with the close phase and the process exits
// inside the pod's grace period. Behind a pool that cannot hand out a connection it used to wait its own five seconds, past
// the close deadline, and the phase was abandoned (F-94). Every call it makes ends by the phase's deadline: a wall-clock
// bound on Stop's return measured the load of the host.
func TestR_HA_011_RegistryStopEndsWithTheClosePhase(t *testing.T) {
	log := newCallLog()
	r, err := NewRegistry(RegistryOptions{DB: stuckDB{log}, Identity: ReplicaIdentity{UID: "uid", Name: "a", Role: "web"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	deadline, _ := ctx.Deadline()
	if err := stopIn(t, r, ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Stop = %v, want the deadline of the close phase", err)
	}
	calls := log.contexts()
	if len(calls) == 0 {
		t.Fatal("Stop made no call to delete the row")
	}
	for i, c := range calls {
		if d, ok := c.Deadline(); !ok || d.After(deadline) {
			t.Fatalf("call %d of Stop ends at %v (has a deadline: %v), after the close phase's %v", i+1, d, ok, deadline)
		}
	}
}

// R-HA-011, R-ARCH-024 step 6, R-OPS-003: the final deletion does not queue on the control connection, which the change-log
// poll and the readiness checks still use during the close phase; it runs on the idle request pool and ends without an error
// (Q-HA-202).
func TestR_HA_011_RegistryStopDoesNotWaitForTheControlConnection(t *testing.T) {
	r, err := NewRegistry(RegistryOptions{DB: stuckDB{}, ShutdownDB: okDB{}, Identity: ReplicaIdentity{UID: "uid", Name: "a", Role: "web"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := stopAfter(t, r, 200*time.Millisecond); err != nil {
		t.Fatalf("Stop = %v, want the row deleted on the request pool", err)
	}
}

// R-ARCH-024 step 1, R-OPS-003 (Q-HA-283): marking the row draining is the first thing a stopping replica does, and it runs on
// the request pool like the deletion. On the control connection it queued behind the poll and the readiness checks for the
// whole call timeout (10 s) when the database stalled, and that time came out of the budget of every later phase.
func TestR_ARCH_024_RegistryDrainDoesNotWaitForTheControlConnection(t *testing.T) {
	log := newCallLog()
	r, err := NewRegistry(RegistryOptions{DB: stuckDB{log}, ShutdownDB: okDB{}, Identity: ReplicaIdentity{UID: "uid", Name: "a", Role: "web"}})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { r.Drain(context.Background()); close(done) }()
	select {
	case <-done:
	case <-log.called:
		t.Fatal("Drain waits for the control connection")
	case <-time.After(waitGuard):
		t.Fatalf("Drain did not return within the guard of %s", waitGuard)
	}
}

// flakyDB fails the first `fail` statements as a server that ended its connections does (a switchover of the primary), then
// executes every statement; it records the statements it executed.
type flakyDB struct {
	mu    sync.Mutex
	fail  int
	tried int
	ran   []string
}

func (f *flakyDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tried++
	if f.fail > 0 {
		f.fail--
		return pgconn.CommandTag{}, &pgconn.PgError{Code: "57P01", Message: "terminating connection due to administrator command"}
	}
	f.ran = append(f.ran, sql)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (f *flakyDB) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (f *flakyDB) QueryRow(context.Context, string, ...any) pgx.Row        { return nil }

func (f *flakyDB) attempts() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tried
}

func (f *flakyDB) executed() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.ran...)
}

// waitGuard ends a case whose Stop or Drain never returns. It is no bound of the requirement: a slow runner only makes the
// case take longer.
const waitGuard = 30 * time.Second

func logTo(buf *syncBuf) *slog.Logger { return slog.New(slog.NewTextHandler(buf, nil)) }

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }

func (s *syncBuf) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// R-ARCH-024 step 1, R-OPS-003 (F-146, Q-HA-307): the mark draining is retried within the drain step. A switchover of the
// primary ends the replica's connections for some seconds, and one attempt that failed then was the only one.
func TestR_ARCH_024_RegistryDrainRetriesTheMarkWithinTheDrainStep(t *testing.T) {
	db := &flakyDB{fail: 2}
	var logs syncBuf
	r, err := NewRegistry(RegistryOptions{DB: stuckDB{}, ShutdownDB: db, Identity: ReplicaIdentity{UID: "uid", Name: "a", Role: "worker"}, Log: logTo(&logs)})
	if err != nil {
		t.Fatal(err)
	}
	// A step without an end, so that the host's load cannot end it before the third attempt.
	r.Drain(context.Background())
	if n := len(db.executed()); n != 1 {
		t.Fatalf("the mark draining reached the row %d times after two failed attempts, want once", n)
	}
	if !strings.Contains(logs.String(), "replica row: write failed; retrying") || !strings.Contains(logs.String(), "replica row marked draining") {
		t.Errorf("the log does not say that the mark waited for the database:\n%s", logs.String())
	}
}

// R-ARCH-024 step 1, R-HA-011 (Q-ARCH-460): the retries end with the drain step, whatever the database does.
func TestR_ARCH_024_RegistryDrainRetriesEndWithTheDrainStep(t *testing.T) {
	var logs syncBuf
	db := &flakyDB{fail: 1 << 30}
	r, err := NewRegistry(RegistryOptions{DB: stuckDB{}, ShutdownDB: db, Identity: ReplicaIdentity{UID: "uid", Name: "a", Role: "worker"}, Log: logTo(&logs)})
	if err != nil {
		t.Fatal(err)
	}
	// The step ends when the case ends it, after a retry: a loop that ignored the step would run on for good, which the guard
	// (no bound of the case) catches, and a loop that gave up early would return before the step ended.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { r.Drain(ctx); close(done) }()
	waitFor(t, "a retry of the mark", waitGuard, func() bool { return db.attempts() >= 2 })
	select {
	case <-done:
		t.Fatal("Drain gave up before the end of its step")
	default:
	}
	cancel()
	select {
	case <-done:
	case <-time.After(waitGuard):
		t.Fatalf("Drain did not return within the guard of %s after its step ended", waitGuard)
	}
	if !strings.Contains(logs.String(), "replica row not marked draining in the drain step") {
		t.Errorf("the failed mark is not logged:\n%s", logs.String())
	}
}

// R-HA-011, R-OPS-003 (Q-HA-307): the final deletion is retried within the close phase, so a switchover of a few seconds during
// the stop does not leave the row behind.
func TestR_HA_011_RegistryStopRetriesTheDeletion(t *testing.T) {
	db := &flakyDB{fail: 3}
	var logs syncBuf
	r, err := NewRegistry(RegistryOptions{DB: stuckDB{}, ShutdownDB: db, Identity: ReplicaIdentity{UID: "uid", Name: "a", Role: "worker"}, Log: logTo(&logs)})
	if err != nil {
		t.Fatal(err)
	}
	// A close phase without an end but Stop's own deletion window: three failures take 1.75 s of pauses.
	if err := stopIn(t, r, context.Background()); err != nil {
		t.Fatalf("Stop = %v, want the row deleted on a later attempt", err)
	}
	if ran := db.executed(); len(ran) != 1 || !strings.Contains(ran[0], "DELETE FROM replica") {
		t.Fatalf("statements that reached the database: %v, want the deletion once", ran)
	}
	if !strings.Contains(logs.String(), "replica row deleted") {
		t.Errorf("the log does not say that the deletion waited for the database:\n%s", logs.String())
	}
}

// R-OPS-003 (Q-OPS-210, Q-HA-307): a row that cannot be deleted is named in the log with what it will be listed as: signed off
// when the mark draining reached it, lost when the database answered neither.
func TestR_OPS_003_RegistryStopNamesWhatTheRowLeftBehindIsListedAs(t *testing.T) {
	for _, c := range []struct {
		name   string
		marked bool
		want   string
	}{
		{"marked", true, "it was marked draining and counts as signed off"},
		{"not marked", false, "replica row neither marked draining nor deleted"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var logs syncBuf
			r, err := NewRegistry(RegistryOptions{DB: stuckDB{}, ShutdownDB: stuckDB{}, Identity: ReplicaIdentity{UID: "uid", Name: "a", Role: "worker"}, Log: logTo(&logs)})
			if err != nil {
				t.Fatal(err)
			}
			r.marked = c.marked
			if err := stopAfter(t, r, 300*time.Millisecond); err == nil {
				t.Fatal("Stop reported a deletion that did not happen")
			}
			if !strings.Contains(logs.String(), c.want) {
				t.Errorf("log does not contain %q:\n%s", c.want, logs.String())
			}
		})
	}
}

// R-OPS-003 (Q-HA-309): a heartbeat that has not reached the row for longer than system.heartbeat_stale_after is logged once as
// what it means to the other replicas, and its return is logged.
func TestR_OPS_003_RegistryLogsAHeartbeatThatWentStale(t *testing.T) {
	var logs syncBuf
	r, err := NewRegistry(RegistryOptions{
		DB: stuckDB{}, Identity: ReplicaIdentity{UID: "uid", Name: "a", Role: "worker"},
		Config: config.System{HeartbeatInterval: time.Second, HeartbeatStaleAfter: 3 * time.Second}, Log: logTo(&logs),
	})
	if err != nil {
		t.Fatal(err)
	}
	r.lastWritten = time.Now().Add(-2 * time.Second)
	fail := errors.New("dial error")
	r.noteHeartbeat(fail)
	if strings.Contains(logs.String(), "level=ERROR") {
		t.Fatalf("a heartbeat failed 2 s after the last write is reported as stale:\n%s", logs.String())
	}
	r.lastWritten = time.Now().Add(-4 * time.Second)
	r.noteHeartbeat(fail)
	r.noteHeartbeat(fail)
	if n := strings.Count(logs.String(), "the other replicas list this replica as lost"); n != 1 {
		t.Fatalf("the stale heartbeat is logged %d times, want once:\n%s", n, logs.String())
	}
	r.noteHeartbeat(nil)
	if !strings.Contains(logs.String(), "replica heartbeat written again") {
		t.Errorf("the heartbeat's return is not logged:\n%s", logs.String())
	}
}
