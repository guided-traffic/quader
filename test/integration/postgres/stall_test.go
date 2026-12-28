//go:build integration

package postgres

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// stallProxy stands between a replica and the stack's PostgreSQL and stands for a database that does not answer: while it is
// stalled it accepts connections and reads what the client sends, and forwards nothing in either direction and dials nothing,
// until it resumes. A server that is starved, frozen or failing over looks the same from the client. The stack's own PostgreSQL
// stays untouched, so the other tests of the stack are not affected.
type stallProxy struct {
	t        *testing.T
	ln       net.Listener
	upstream string

	mu      sync.Mutex
	gate    chan struct{} // closed while the proxy forwards; open while it is stalled
	newGate chan struct{} // closed while the proxy connects new connections; open while it holds them (holdNew)
	onHeld  func()        // called for each chunk that arrives while the proxy is stalled; nil calls nothing (stallAndTell)
}

func newStallProxy(t *testing.T, upstream string) *stallProxy {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &stallProxy{t: t, ln: ln, upstream: upstream, gate: make(chan struct{}), newGate: make(chan struct{})}
	close(p.gate)
	close(p.newGate)
	t.Cleanup(func() { p.resume(); p.releaseNew(); _ = ln.Close() })
	go p.accept()
	return p
}

func (p *stallProxy) port() int { return p.ln.Addr().(*net.TCPAddr).Port }

func (p *stallProxy) open() chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.gate
}

func (p *stallProxy) stall() {
	p.mu.Lock()
	defer p.mu.Unlock()
	select {
	case <-p.gate:
		p.gate = make(chan struct{})
	default:
	}
}

// stallAndTell is stall, and calls held when a chunk arrives that the proxy holds: what the client sent now waits for its answer.
func (p *stallProxy) stallAndTell(held func()) {
	p.stall()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onHeld = held
}

// arrived tells of a chunk that is held.
func (p *stallProxy) arrived() {
	p.mu.Lock()
	defer p.mu.Unlock()
	select {
	case <-p.gate:
	default:
		if p.onHeld != nil {
			p.onHeld()
		}
	}
}

func (p *stallProxy) resume() {
	p.mu.Lock()
	defer p.mu.Unlock()
	select {
	case <-p.gate:
	default:
		close(p.gate)
	}
}

// holdNew stands for a database that serves its connections and is slow to take a new one, as a starved server is: the connections
// that exist go on, a new one is accepted and gets no answer, a cancel request's among them, until releaseNew.
func (p *stallProxy) holdNew() {
	p.mu.Lock()
	defer p.mu.Unlock()
	select {
	case <-p.newGate:
		p.newGate = make(chan struct{})
	default:
	}
}

func (p *stallProxy) releaseNew() {
	p.mu.Lock()
	defer p.mu.Unlock()
	select {
	case <-p.newGate:
	default:
		close(p.newGate)
	}
}

func (p *stallProxy) accept() {
	for {
		c, err := p.ln.Accept()
		if err != nil {
			return
		}
		go p.serve(c)
	}
}

func (p *stallProxy) serve(c net.Conn) {
	defer c.Close()
	<-p.open()
	p.mu.Lock()
	held := p.newGate
	p.mu.Unlock()
	<-held
	up, err := net.Dial("tcp", p.upstream)
	if err != nil {
		return
	}
	defer up.Close()
	done := make(chan struct{}, 2)
	go func() { p.pump(up, c); done <- struct{}{} }()
	go func() { p.pump(c, up); done <- struct{}{} }()
	<-done
}

// pump copies from src to dst and holds every chunk it read while the proxy is stalled.
func (p *stallProxy) pump(dst, src net.Conn) {
	buf := make([]byte, 32<<10)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			p.arrived()
			<-p.open()
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				if cw, ok := dst.(*net.TCPConn); ok {
					_ = cw.CloseWrite()
				}
			}
			return
		}
	}
}

// stalledConfig is a migrated database reached through a stall proxy, with a connect timeout of 1 s: the bound of every connection
// setup, the cancel request of a discarded connection among them (Q-ARCH-498).
func stalledConfig(t *testing.T) (config.Database, *stallProxy) {
	t.Helper()
	st := getStack(t)
	cfg, _, _ := migrated(t, st)
	p := newStallProxy(t, net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)))
	cfg.Port = p.port()
	cfg.ConnectTimeout = time.Second
	return cfg, p
}

// R-ARCH-019, R-HA-011, Q-ARCH-498: a statement on the control connection that its context cuts while the database does not
// answer gives the control pool's one place back within the connect timeout, not after the driver's cleanup of up to 15 s that
// waits for the same database; once the database answers, the control connection serves again within the connect timeout.
func TestR_ARCH_019_ACutControlStatementGivesThePlaceBackWhileTheDatabaseDoesNotAnswer(t *testing.T) {
	cfg, p := stalledConfig(t)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "pod-stall-place", meta.RoleWeb, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := db.Ready(ctxT(t, 10*time.Second)); err != nil {
		t.Fatalf("the control connection before the stall: %v", err)
	}
	p.stall()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	_, err = db.ControlPool().Exec(ctx, "SELECT 1")
	cancel()
	if err == nil {
		t.Fatal("a statement answered while the database was stalled")
	}
	cut := time.Now()
	for db.Stats().Control.Acquired != 0 {
		if time.Since(cut) > cfg.ConnectTimeout {
			t.Fatalf("the cut connection still held the control pool's place %s after the cut (connect timeout %s): %+v",
				time.Since(cut).Round(time.Millisecond), cfg.ConnectTimeout, db.Stats().Control)
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Logf("the place was free %s after the cut, with the database still stalled", time.Since(cut).Round(time.Millisecond))
	p.resume()
	back := time.Now()
	var last error
	for {
		actx, acancel := context.WithTimeout(context.Background(), cfg.ConnectTimeout)
		last = db.Ready(actx)
		acancel()
		if last == nil {
			break
		}
		if time.Since(back) > 2*cfg.ConnectTimeout {
			t.Fatalf("the control connection did not serve again within %s of the database answering: %v", 2*cfg.ConnectTimeout, last)
		}
	}
	t.Logf("the control connection served again %s after the database answered", time.Since(back).Round(time.Millisecond))
}

// R-ARCH-024 step 6, R-HA-011, Q-ARCH-499: a stop while the database does not answer, with no connection checked out by anyone,
// ends within its budget and without an error: what is left is the driver's cleanup of a connection already closed and the opening
// of a new one, which the exit of the process ends.
func TestR_ARCH_024_AStopWhileTheDatabaseDoesNotAnswerEndsWithinItsBudget(t *testing.T) {
	cfg, p := stalledConfig(t)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "pod-stall-stop", meta.RoleWeb, quiet)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Ready(ctxT(t, 10*time.Second)); err != nil {
		t.Fatalf("the control connection before the stall: %v", err)
	}
	p.stall()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	_, err = db.ControlPool().Exec(ctx, "SELECT 1")
	cancel()
	if err == nil {
		t.Fatal("a statement answered while the database was stalled")
	}
	// The budget of the close phase: twice the connect timeout, far below the 15 s the driver's cleanup may take.
	budget := 2 * cfg.ConnectTimeout
	cctx, ccancel := context.WithTimeout(context.Background(), budget)
	defer ccancel()
	start := time.Now()
	err = db.CloseContext(cctx)
	took := time.Since(start)
	if err != nil {
		t.Fatalf("the stop ended with %v after %s", err, took.Round(time.Millisecond))
	}
	if took >= budget {
		t.Fatalf("the stop took %s, its whole budget", took.Round(time.Millisecond))
	}
	t.Logf("the stop ended after %s with the database still stalled (budget %s)", took.Round(time.Millisecond), budget)
}

// Q-ARCH-498: a discarded connection's statement is still ended on the server. The cancel request goes out on a connection of its
// own, outside the pool, bounded by the connect timeout; the server's backend of the cut statement is gone within that bound and
// does not run the statement to its end.
func TestR_ARCH_019_TheStatementOfADiscardedConnectionEndsOnTheServer(t *testing.T) {
	cfg, _ := stalledConfig(t)
	admin := getStackAdmin(t, getStack(t), cfg)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "pod-stall-cancel", meta.RoleWeb, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	var pid int32
	if err := db.ControlPool().QueryRow(ctxT(t, 10*time.Second), "SELECT pg_backend_pid()").Scan(&pid); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	_, err = db.ControlPool().Exec(ctx, "SELECT pg_sleep(60)")
	cancel()
	if err == nil {
		t.Fatal("the sleep was not cut")
	}
	cut := time.Now()
	for scalar[int64](t, admin, "SELECT count(*) FROM pg_stat_activity WHERE pid = $1", pid) != 0 {
		if time.Since(cut) > cfg.ConnectTimeout {
			t.Fatalf("the backend %d of the cut statement still ran %s after the cut", pid, time.Since(cut).Round(time.Millisecond))
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Logf("the backend of the cut statement was gone %s after the cut", time.Since(cut).Round(time.Millisecond))
}

// R-ARCH-024 step 6, Q-HA-582: a transaction whose statement its context cuts lets its rows go once the server has read the close of
// its socket, not after the driver's cancel request, whose connect a starved database answers late. The proxy holds every new
// connection, the cancel request's among them; the row the cut transaction updated is free as soon as its statement has ended on the
// server (0.5 s), and the stop's flush of a replica that a released job's transaction held this way no longer waits for it.
func TestR_ARCH_024_ACutTransactionLetsItsRowsGoWithoutItsCancelRequest(t *testing.T) {
	cfg, p := stalledConfig(t)
	admin := getStackAdmin(t, getStack(t), cfg)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "pod-stall-rows", meta.RoleWeb, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	key := scalar[string](t, admin, "SELECT min(key) FROM "+cfg.Schema+".system_state")
	p.holdNew()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	err = db.InTx(ctx, func(tx meta.Tx) error {
		ptx, _ := postgres.Unwrap(tx)
		if _, err := ptx.Exec(ctx, "UPDATE system_state SET updated_at = now() WHERE key = $1", key); err != nil {
			return err
		}
		_, err := ptx.Exec(ctx, "SELECT pg_sleep(0.5)")
		return err
	})
	if err == nil {
		t.Fatal("the sleep was not cut")
	}
	returned := time.Now()
	if _, err := admin.Exec(ctxT(t, 10*time.Second), "SET lock_timeout = '5s'"); err != nil {
		t.Fatal(err)
	}
	ltx, err := admin.Begin(ctxT(t, 10*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ltx.Rollback(context.Background()) }()
	if _, err := ltx.Exec(ctxT(t, 10*time.Second), "SELECT 1 FROM "+cfg.Schema+".system_state WHERE key = $1 FOR UPDATE", key); err != nil {
		t.Fatalf("the row of the cut transaction was still held %s after InTx returned: %v", time.Since(returned).Round(time.Millisecond), err)
	}
	if took := time.Since(returned); took > 2*time.Second {
		t.Fatalf("the row of the cut transaction was free only %s after InTx returned", took.Round(time.Millisecond))
	}
	t.Logf("the row was free %s after InTx returned, with every new connection held", time.Since(returned).Round(time.Millisecond))
}

var itStallLease = cluster.RegisterLease("it_stall_lease", 79)

// R-HA-006, Q-HA-582: a lease whose connection the holder gives up on is free for another replica once the server has read the close of
// the connection's socket, not after the driver's cancel request, whose connect a starved database answers late. The proxy holds every
// new connection, the cancel request's among them; the holder's statement is cut at 100 ms and ends on the server at 300 ms, and
// another session takes the lease's advisory lock within 0.75 s of the cut.
func TestR_HA_006_ALeaseWhoseConnectionIsGivenUpOnIsFreeWithoutItsCancelRequest(t *testing.T) {
	cfg, p := stalledConfig(t)
	admin := getStackAdmin(t, getStack(t), cfg)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "pod-stall-lease", meta.RoleWorker, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	leases, err := cluster.NewLeases(cluster.LeaseOptions{
		Pool: db.LeasePool(), Config: config.Cluster{LeaseRetryInterval: time.Hour}, CheckInterval: time.Hour,
		WatchdogTimeout: 30 * time.Second, Log: quiet,
	})
	if err != nil {
		t.Fatal(err)
	}
	cut := make(chan time.Time, 1)
	leases.Hold(itStallLease, func(ctx context.Context, h *cluster.Held) {
		p.holdNew()
		sctx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		_, err := h.DB().Exec(sctx, "SELECT pg_sleep(0.3)")
		cancel()
		if err == nil {
			t.Error("the holder's statement was not cut")
		}
		cut <- time.Now()
		<-ctx.Done()
	})
	if err := leases.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = leases.Stop(ctxT(t, 20*time.Second)) })
	var at time.Time
	select {
	case at = <-cut:
	case <-time.After(10 * time.Second):
		t.Fatal("the lease was not acquired")
	}
	for !scalar[bool](t, admin, "SELECT pg_try_advisory_lock($1::int, $2::int)", cluster.LockLease, itStallLease.Number()) {
		if took := time.Since(at); took > 750*time.Millisecond {
			t.Fatalf("the lease was still held %s after its holder's connection was given up on", took.Round(time.Millisecond))
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Logf("another session took the lease %s after its holder's connection was given up on, with every new connection held",
		time.Since(at).Round(time.Millisecond))
	_ = scalar[bool](t, admin, "SELECT pg_advisory_unlock($1::int, $2::int)", cluster.LockLease, itStallLease.Number())
}

// R-BAK-013: what the restore runs on its one session, a statement in a transaction and the COPY of the load, ends when the stall
// watchdog cancels its context while the database answers nothing and the network acknowledges every byte, which no TCP keepalive
// notices; the session then closes without waiting for the database either, so the pod ends.
func TestR_BAK_013_ACancelledRestoreEndsWhileTheDatabaseDoesNotAnswer(t *testing.T) {
	cfg, p := stalledConfig(t)
	stalled := errors.New("no progress")
	for name, run := range map[string]func(context.Context, *postgres.RestoreSession, func()) error{
		"a statement of a transaction": func(ctx context.Context, s *postgres.RestoreSession, held func()) error {
			return s.InTx(ctx, func(tx meta.Tx) error {
				p.stallAndTell(held)
				ptx, _ := postgres.Unwrap(tx)
				_, err := ptx.Exec(ctx, "SELECT 1")
				return err
			})
		},
		"the COPY of a table": func(ctx context.Context, s *postgres.RestoreSession, held func()) error {
			conn, ok := s.DBTX().(*pgx.Conn)
			if !ok {
				return fmt.Errorf("the session is a %T", s.DBTX())
			}
			if _, err := conn.Exec(ctx, "CREATE TEMP TABLE stalled (line text)"); err != nil {
				return err
			}
			p.stallAndTell(held)
			_, err := conn.PgConn().CopyFrom(ctx, strings.NewReader("one\n"), "COPY stalled FROM STDIN")
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			p.resume()
			s, err := postgres.OpenRestoreSession(ctxT(t, 30*time.Second), cfg, opts(nil))
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancelCause(ctxT(t, 30*time.Second))
			defer cancel(nil)
			ended, held := make(chan error, 1), make(chan struct{})
			var once sync.Once
			go func() {
				err := run(ctx, s, func() { once.Do(func() { close(held) }) })
				s.Close(context.WithoutCancel(ctx))
				ended <- err
			}()
			select {
			case <-held: // the work was sent and waits for its answer
			case err := <-ended:
				t.Fatalf("the work ended before the database fell silent: %v", err)
			}
			cancel(stalled)
			cut := time.Now()
			select {
			case err := <-ended:
				if err == nil || !errors.Is(context.Cause(ctx), stalled) {
					t.Fatalf("err %v, cause %v: the work must end by the watchdog's cancel", err, context.Cause(ctx))
				}
			case <-time.After(20 * time.Second):
				t.Fatal("the work or the close of its session still waited for the database 20 s after the cancel")
			}
			t.Logf("ended %s after the cancel", time.Since(cut).Round(time.Millisecond))
		})
	}
}
