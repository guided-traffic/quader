package postgres

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
)

// queueBackend is a database behind a transaction-mode pooler, as far as a read and its probe see it: it completes every startup and
// answers a simple query with one row holding the integer 1, after holding it for wait(sql). A held query is the pooler's queue while
// it has no server for its client: PgBouncer sends nothing until a server login succeeds, then runs the query. A cancel request ends
// its connection, as PgBouncer drops one for a client that waits. seen counts the queries whose text contains mark.
func queueBackend(t *testing.T, wait func(sql string) time.Duration, mark string) (port int, seen *atomic.Int32) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() { close(done); _ = ln.Close() })
	seen = new(atomic.Int32)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				be := pgproto3.NewBackend(c, c)
				for {
					m, err := be.ReceiveStartupMessage()
					if err != nil {
						return
					}
					switch m.(type) {
					case *pgproto3.SSLRequest:
						_, _ = c.Write([]byte{'N'})
						continue
					case *pgproto3.CancelRequest:
						return
					}
					break
				}
				be.Send(&pgproto3.AuthenticationOk{})
				be.Send(&pgproto3.ParameterStatus{Name: "standard_conforming_strings", Value: "on"})
				be.Send(&pgproto3.ParameterStatus{Name: "client_encoding", Value: "UTF8"})
				be.Send(&pgproto3.BackendKeyData{ProcessID: 1, SecretKey: []byte{0, 0, 0, 1}})
				be.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
				_ = be.Flush()
				for {
					m, err := be.Receive()
					if err != nil {
						return
					}
					switch m := m.(type) {
					case *pgproto3.Query:
						if strings.Contains(m.String, mark) {
							seen.Add(1)
						}
						select {
						case <-done:
							return
						case <-time.After(wait(m.String)):
						}
						be.Send(&pgproto3.RowDescription{Fields: []pgproto3.FieldDescription{{Name: []byte("n"), DataTypeOID: 23, DataTypeSize: 4, TypeModifier: -1}}})
						be.Send(&pgproto3.DataRow{Values: [][]byte{[]byte("1")}})
						be.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
						be.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
						if be.Flush() != nil {
							return
						}
					case *pgproto3.Terminate:
						return
					}
				}
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, seen
}

// queueDB is a DB whose main pool reaches the backend on port, with the retry budget of the failure table cut to budget.
func queueDB(t *testing.T, port int, budget time.Duration) *DB {
	t.Helper()
	dir := t.TempDir()
	c := testConfig()
	c.Host, c.Port, c.SSLMode, c.ConnectTimeout, c.TargetSessionAttrs = "127.0.0.1", port, "disable", 2*time.Second, "any"
	c.UsernameFile = filepath.Join(dir, "user")
	tlstest.WriteFile(t, c.UsernameFile, []byte("quader\n"))
	pc, err := newPoolConfig(c, poolSpec{
		kind: connKind{class: classMain}, ep: mainEndpoint(c), instance: "u", maxConns: 4,
		lifetime: time.Hour, idleTime: time.Hour, healthEach: time.Hour,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	pc.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	pool, err := pgxpool.NewWithConfig(context.Background(), pc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	c.Retry.InitialBackoff, c.Retry.MaxElapsed = 50*time.Millisecond, budget
	return &DB{main: pool, retry: newRetrier(c.Retry)}
}

func readOne(db *DB, ctx context.Context, sql string) error {
	return db.Read(ctx, func(d q.DBTX) error {
		var n int
		return d.QueryRow(ctx, sql).Scan(&n)
	})
}

// TestR_ARCH_023_AReadWhoseClientLeftKeepsTheCancellation: a read that waits for the database when its request's context is cancelled ends
// with an error whose cause is the cancelled context, so that its line in the log is no error (errs.FailureLevel). Unit tier, about 0.01 s,
// a backend in the process.
func TestR_ARCH_023_AReadWhoseClientLeftKeepsTheCancellation(t *testing.T) {
	const sql = "SELECT 1 /* left */"
	port, seen := queueBackend(t, func(s string) time.Duration {
		if s == sql {
			return time.Minute
		}
		return 0
	}, sql)
	db := queueDB(t, port, time.Second)
	ctx, leave := context.WithCancel(context.Background())
	defer leave()
	go func() {
		for seen.Load() == 0 {
			time.Sleep(time.Millisecond)
		}
		leave()
	}()
	if err := readOne(db, ctx, sql); !errors.Is(err, context.Canceled) {
		t.Fatalf("the read of a request whose client left: %v, want the cancelled context as its cause", err)
	}
}

func TestReadPastTheBoundWithoutADatabase(t *testing.T) {
	const bound = 200 * time.Millisecond

	t.Run("R-HA-007 R-HA-058 R-ARCH-019 a read held in a pooler's queue past the bound during a switchover is run again and answers when the database is back", func(t *testing.T) {
		// The pooler has no server for 600 ms (three bounds): every query that arrives meanwhile, the probe's among them, waits
		// until then, as PgBouncer's queue does while its server logins fail (nightly 47479778912, 8 s behind the poolers).
		back := time.Now().Add(3 * bound)
		port, seen := queueBackend(t, func(string) time.Duration { return time.Until(back) }, "SELECT n")
		db := queueDB(t, port, 5*time.Second)
		ctx := meta.WithStatementTimeout(context.Background(), bound)
		start := time.Now()
		if err := readOne(db, ctx, "SELECT n FROM one"); err != nil {
			t.Fatalf("the read failed after %s with %v; the switchover row of the failure table promises a stall within retry.max_elapsed", time.Since(start).Round(time.Millisecond), err)
		}
		// Against back itself, not a duration from start: what the set-up above took is part of the wait until back.
		if early := time.Until(back); early > 50*time.Millisecond {
			t.Errorf("the read answered %s before the database was back: it was not held", early)
		}
		if n := seen.Load(); n < 2 {
			t.Errorf("the read's statement arrived %d times, want at least 2: the first attempt passed the bound and was run again", n)
		}
	})

	t.Run("R-ARCH-019 a statement past the bound on a database that answers ends with 503 database_timeout and is not run again", func(t *testing.T) {
		port, seen := queueBackend(t, func(sql string) time.Duration {
			if strings.Contains(sql, "pg_sleep") {
				return time.Hour
			}
			return 0
		}, "pg_sleep")
		db := queueDB(t, port, 5*time.Second)
		ctx := meta.WithStatementTimeout(context.Background(), bound)
		start := time.Now()
		err := readOne(db, ctx, "SELECT pg_sleep(3600)::int")
		e, ok := errs.As(err)
		if !ok || e.Code != errs.CodeDatabaseTimeout {
			t.Fatalf("err = %v, want 503 %s", err, errs.CodeDatabaseTimeout)
		}
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("the read took %s: a slow statement on a database that answers ends at the bound and its probe", took)
		}
		if n := seen.Load(); n != 1 {
			t.Errorf("the slow statement arrived %d times, want 1", n)
		}
	})
}

// R-BAK-013: a restore opens its session within the budget of database.retry against a server that completes the login and then
// answers nothing: the guard's statements run before the restore's stall watchdog and have the connect timeout as their bound.
func TestR_BAK_013_TheRestoresSessionOpensOrFailsWithinItsBudget(t *testing.T) {
	port, _ := queueBackend(t, func(string) time.Duration { return 0 }, "never") // it does not answer the extended protocol
	c := testConfig()
	c.Host, c.Port, c.SSLMode, c.ConnectTimeout, c.TargetSessionAttrs = "127.0.0.1", port, "disable", 50*time.Millisecond, "any"
	c.UsernameFile = filepath.Join(t.TempDir(), "user")
	tlstest.WriteFile(t, c.UsernameFile, []byte("quader\n"))
	c.Retry.InitialBackoff, c.Retry.MaxElapsed = 10*time.Millisecond, 200*time.Millisecond
	ended := make(chan error, 1)
	go func() {
		s, err := OpenRestoreSession(context.Background(), c, MigrateOptions{Instance: "u"})
		if err == nil {
			s.Close(context.Background())
		}
		ended <- err
	}()
	select {
	case err := <-ended:
		if !IsUnavailable(err) {
			t.Fatalf("err = %v, want the database being unavailable", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the session still waited for the silent server after 20 s")
	}
}
