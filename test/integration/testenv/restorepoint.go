package testenv

import (
	"context"
	"os/exec"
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

// HoldBuilds holds the index builds of a repository back until release: a running job that no worker has takes their key, and jobs of one
// key never run together. A change made meanwhile is what a restore point finds pending.
func (s *Stack) HoldBuilds(repo string) (release func()) {
	s.tb.Helper()
	id := s.Text(`INSERT INTO job (id, kind, queue, state, dedup_key, dedup_mode, locked_by, locked_until)
		SELECT gen_random_uuid(), format || '-index', 'index', 'running', 'index:' || id, 'coalesce', gen_random_uuid(), now() + interval '1 hour'
		  FROM repositories WHERE key = $1 RETURNING id::text`, repo)
	return func() {
		s.tb.Helper()
		s.Exec(`DELETE FROM job WHERE id = $1::uuid`, id)
	}
}

// PostRestore runs `quader admin post-restore` of the binary of this tree on a restore point's database, as an operator does after a
// platform's point-in-time restore: the replay of the shipped journal and the fix-ups (backup-and-restore.md R-BAK-022). It waits first
// until the source shipped its journal, and returns what the command printed.
func (s *Stack) PostRestore(tb testing.TB, database string, at time.Time) string {
	tb.Helper()
	WaitFor(tb, "the journal's shipping", 30*time.Second, func() bool { return s.Number(`SELECT count(*) FROM revocation_outbox`) == 0 })
	cmd := exec.CommandContext(tb.Context(), QuaderBinary(tb), "admin", "post-restore", "--restored-to", at.Format(time.RFC3339)) //nolint:gosec // G204: the binary of this tree
	cmd.Env = ChildEnv(append(s.Environ(), "QUADER_DATABASE_NAME="+database, "QUADER_POD_NAME=post-restore")...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		tb.Fatalf("quader admin post-restore: %v\n%s", err, out)
	}
	return string(out)
}
