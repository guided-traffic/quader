package testenv

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// RestorePoint copies the stack's database as it is now and returns the copy's name and the moment of the copy: the database a restore to
// this moment brings back, before `quader admin post-restore --restored-to` replays the journal into it (ha-and-helm.md R-HA-054). A
// process or a replica runs on the copy with QUADER_DATABASE_NAME. The copy needs the database without sessions, so every session of it
// is ended: the stack connects again, and a running replica's pool does so by itself. The copy goes with the test.
func (s *Stack) RestorePoint(tb testing.TB) (database string, at time.Time) {
	tb.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	maint, err := pgx.Connect(ctx, PgDSN(tb, "postgres"))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		_, _ = maint.Exec(context.Background(), "DROP DATABASE IF EXISTS "+database+" WITH (FORCE)")
		_ = maint.Close(context.Background())
	})
	database = s.name + "_t"

	s.adminMu.Lock()
	defer s.adminMu.Unlock()
	_ = s.admin.Close(ctx)
	if err := maint.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&at); err != nil {
		tb.Fatal(err)
	}
	for _, sql := range []string{
		"ALTER DATABASE " + s.name + " WITH ALLOW_CONNECTIONS false",
		"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '" + s.name + "'",
		"CREATE DATABASE " + database + " TEMPLATE " + s.name,
		"ALTER DATABASE " + s.name + " WITH ALLOW_CONNECTIONS true",
	} {
		if _, err := maint.Exec(ctx, sql); err != nil {
			tb.Fatalf("%s: %v", sql, err)
		}
	}
	conn, err := pgx.Connect(ctx, PgDSN(tb, s.name))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = conn.Close(context.Background()) })
	if _, err := conn.Exec(ctx, "SET search_path TO quader"); err != nil {
		tb.Fatal(err)
	}
	s.admin = conn
	return database, at.UTC()
}
