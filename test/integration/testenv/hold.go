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
