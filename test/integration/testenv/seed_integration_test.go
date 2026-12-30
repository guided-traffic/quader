//go:build integration

package testenv

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// mintBesideTheCleanup mints a service account's token while a replica's token-cleanup runs: the task deletes a technical token without a secret
// (R-AUTH-045), so the harness writes both in one transaction, as the product does. A lock on the secrets' table holds the mint at its
// second row until the cleanup's statements have run.
func mintBesideTheCleanup(t *testing.T, s *Stack) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, PgDSN(t, s.Database()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `LOCK TABLE quader.api_token IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}

	sa := s.ServiceAccount("bot")
	cleaned := make(chan error, 1)
	go func() {
		cleaned <- func() error {
			for waits := false; !waits; {
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE relation = 'quader.api_token'::regclass AND NOT granted)`).Scan(&waits); err != nil {
					return err
				}
			}
			ids, err := q.New(tx).IdentityLockEndedTechnicalTokens(ctx, 1000)
			if err != nil {
				return err
			}
			if _, err := q.New(tx).IdentityDeleteEndedTechnicalTokens(ctx, ids); err != nil {
				return err
			}
			return tx.Commit(ctx)
		}()
	}()
	raw := s.Token(sa, scope.Default())
	if err := <-cleaned; err != nil {
		t.Fatal(err)
	}
	h := token.Hash(raw)
	if n := s.Number(`SELECT count(*) FROM api_token WHERE secret_sha256 = $1 AND technical_token_id IS NOT NULL`, h[:]); n != 1 {
		t.Fatalf("%d rows of the minted token, want 1", n)
	}
}
