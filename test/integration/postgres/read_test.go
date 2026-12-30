//go:build integration

package postgres

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

func TestRead(t *testing.T) {
	st := getStack(t)
	cfg, _, admin := migrated(t, st)
	// The reads run under the product's default retry.max_elapsed of 30 s: the tests that do not stand for the bound need it to outlast a
	// new connection's dial on a loaded host, which took longer than the harness's 3 s at a load of 100 (Q-ARCH-702). The test of the
	// bound has a handle of its own with 3 s.
	bounded := cfg
	bounded.Retry.MaxElapsed = 3 * time.Second
	cfg.Retry.MaxElapsed = 30 * time.Second
	db := open(t, cfg, "it-read", meta.RoleWeb)
	ctx := ctxT(t, 5*time.Minute)

	t.Run("R-ARCH-019 Read repeats a read that a failover ended (SQLSTATE 57P01) on a new connection", func(t *testing.T) {
		attempts := 0
		err := db.Read(ctx, func(c q.DBTX) error {
			attempts++
			if attempts < 3 {
				_, err := c.Exec(ctx, `DO $$ BEGIN RAISE EXCEPTION 'terminating connection due to administrator command' USING ERRCODE = '57P01'; END $$`)
				return err
			}
			var one int
			return c.QueryRow(ctx, "SELECT 1").Scan(&one)
		})
		if err != nil || attempts != 3 {
			t.Fatalf("attempts = %d, err = %v", attempts, err)
		}
	})

	t.Run("R-CUR-034 a failure of the database that is no failover error is returned at once as Quader's own, its cause kept", func(t *testing.T) {
		attempts := 0
		err := db.Read(ctx, func(c q.DBTX) error {
			attempts++
			var n int
			return c.QueryRow(ctx, "SELECT 1/0").Scan(&n)
		})
		if e, ok := errs.As(err); attempts != 1 || !ok || e.Kind != errs.Internal || !postgres.IsState(err, "22012") {
			t.Fatalf("attempts = %d, err = %v, want internal with the division by zero as its cause", attempts, err)
		}
		err = db.InPgxTx(ctx, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "SELECT 1/0")
			return err
		})
		if e, ok := errs.As(err); !ok || e.Kind != errs.Internal || !postgres.IsState(err, "22012") {
			t.Fatalf("a transaction: %v, want internal with the division by zero as its cause", err)
		}
		// What is no failure of the database stays: a row that is not there and the function's own error.
		own := errors.New("own")
		if err := db.Read(ctx, func(q.DBTX) error { return own }); err != own { //nolint:errorlint // the same error, not one that wraps it
			t.Errorf("the function's own error came back as %v", err)
		}
		var n int
		if err := db.Read(ctx, func(c q.DBTX) error { return c.QueryRow(ctx, "SELECT 1 WHERE false").Scan(&n) }); err != pgx.ErrNoRows { //nolint:errorlint // as above
			t.Errorf("no row came back as %v", err)
		}
	})

	t.Run("R-ARCH-019 R-ARCH-023 a read that keeps failing ends as database_unavailable within retry.max_elapsed", func(t *testing.T) {
		short := open(t, bounded, "it-read-bound", meta.RoleWeb)
		start := time.Now()
		err := short.Read(ctx, func(c q.DBTX) error {
			_, err := c.Exec(ctx, `DO $$ BEGIN RAISE EXCEPTION 'down' USING ERRCODE = '57P01'; END $$`)
			return err
		})
		took := time.Since(start)
		var e *errs.Error
		if !errors.As(err, &e) || e.Kind != errs.Unavailable || e.Code != errs.CodeDatabaseUnavailable {
			t.Fatalf("err = %v, want database_unavailable", err)
		}
		if took > bounded.Retry.MaxElapsed+time.Second {
			t.Fatalf("took %s, the bound is %s", took, bounded.Retry.MaxElapsed)
		}
	})

	t.Run("R-ARCH-019 reads that run while every backend is terminated all succeed", func(t *testing.T) {
		// The backends are terminated after every killEvery-th read that succeeded, while the next one runs or waits for a connection, not
		// on a clock: a kill every 120 ms terminated every attempt of a read that took longer than that, which a host at a load of 40 to 60
		// made of a third of the reads, and those failed at retry.max_elapsed (Q-ARCH-702). Each read meets at most one round of kills,
		// whatever the host's speed, and 150 reads meet 37.
		const killEvery = 4
		stop := make(chan struct{})
		kill := make(chan struct{}, 1)
		var wg sync.WaitGroup
		var kills atomic.Int64
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				case <-kill:
				}
				var n int
				if err := admin.QueryRow(context.Background(),
					`SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity
					  WHERE datname = current_database() AND application_name LIKE 'quader:it-read:%' AND pid <> pg_backend_pid()`).Scan(&n); err == nil {
					kills.Add(int64(n))
				}
			}
		}()
		var failures []error
		var attempts atomic.Int64
		rctx := ctxT(t, 2*time.Minute) // a guard: the reads end on their own
		for i := 0; i < 150; i++ {
			err := db.Read(rctx, func(c q.DBTX) error {
				attempts.Add(1)
				var n int
				if err := c.QueryRow(ctx, "SELECT 1").Scan(&n); err != nil {
					return err
				}
				return c.QueryRow(ctx, "SELECT pg_sleep(0.005)::text IS NOT NULL, 1").Scan(new(bool), &n)
			})
			if err != nil {
				failures = append(failures, err)
			} else if (i+1)%killEvery == 0 {
				kill <- struct{}{}
			}
		}
		close(stop)
		wg.Wait()
		t.Logf("150 reads, %d attempts, %d terminated backends", attempts.Load(), kills.Load())
		if kills.Load() == 0 {
			t.Fatal("no backend was terminated: the test measured nothing")
		}
		if attempts.Load() <= 150 {
			t.Fatalf("%d attempts for 150 reads: no read was ever repeated, the test measured nothing", attempts.Load())
		}
		if len(failures) != 0 {
			t.Fatalf("%d of 150 reads failed after %d terminated backends, first: %v", len(failures), kills.Load(), failures[0])
		}
	})

	t.Run("R-ARCH-019 the system facts reads go through Read", func(t *testing.T) {
		killAll := func() {
			_, _ = admin.Exec(context.Background(), `SELECT pg_terminate_backend(pid) FROM pg_stat_activity
				WHERE datname = current_database() AND application_name LIKE 'quader:it-read:%' AND pid <> pg_backend_pid()`)
		}
		sctx := ctxT(t, 20*time.Second)
		killAll()
		f, err := db.SystemFacts(sctx)
		if err != nil || f.InstallationID == "" {
			t.Fatalf("SystemFacts after a terminated backend: %+v, %v", f, err)
		}
		killAll()
		if _, err := db.ServerVersion(sctx); err != nil {
			t.Fatalf("ServerVersion after a terminated backend: %v", err)
		}
	})
}
