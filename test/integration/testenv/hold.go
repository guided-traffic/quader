package testenv

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// HoldLocks runs the statement in a transaction on a connection of its own to the database and keeps the locks it takes, as another
// request's open change does, until the function it returns, or the cleanup when a failure leaves it open, rolls it back. The statement
// names its tables with their schema.
func HoldLocks(tb testing.TB, database, sql string, args ...any) (release func()) {
	tb.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, PgDSN(tb, database))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = conn.Close(context.Background()) })
	tx, err := conn.Begin(ctx)
	if err != nil {
		tb.Fatal(err)
	}
	release = sync.OnceFunc(func() {
		if err := tx.Rollback(context.Background()); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			tb.Errorf("releasing the held locks: %v", err)
		}
	})
	tb.Cleanup(release)
	if _, err := tx.Exec(ctx, sql, args...); err != nil {
		tb.Fatal(err)
	}
	return release
}

// HeldAt starts a request that writes and returns once its transaction waits to write the table, which this holds until release: whatever
// commits meanwhile commits beside the open write. release lets the write go on and returns its answer.
func (s *Stack) HeldAt(table string, write func() Answer) (release func() Answer) {
	s.tb.Helper()
	free := HoldLocks(s.tb, s.Database(), "LOCK TABLE quader."+table+" IN SHARE MODE")
	answer := make(chan Answer, 1)
	go func() { answer <- write() }()
	WaitFor(s.tb, "the write at "+table, 20*time.Second, func() bool {
		return len(answer) > 0 || s.Number(`SELECT count(*) FROM pg_locks WHERE NOT granted AND relation = $1::regclass`, "quader."+table) > 0
	})
	if len(answer) > 0 {
		a := <-answer
		s.tb.Fatalf("the write ended before it wrote %s: %d %s", table, a.Status, a.Body)
	}
	return func() Answer {
		free()
		return <-answer
	}
}
