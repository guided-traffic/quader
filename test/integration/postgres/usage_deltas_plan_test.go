//go:build integration

package postgres

import (
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// The byte bound's read of a repository's unfolded usage deltas (R-REPO-052, Q-REPO-159): migration 00203 is an expand step of one
// CREATE INDEX CONCURRENTLY, and the plan of MirrorUsage reads the repository's rows through it, with the arguments the pass gives and
// as a generic plan of a prepared statement, instead of scanning every delta of the cluster. The statement is read from the query
// file, so the test follows it. 20,000 rows over 2,000 repositories, every fifth physical (repo_id NULL): enough for the planner to
// prefer the index, a few hundred kilobytes.
func TestR_REPO_052_TheByteBoundReadsTheRepositorysDeltasByIndex(t *testing.T) {
	st := getStack(t)
	ensureRuntimeRole(t, st)
	_, _, admin := migrated(t, st)
	ctx := context.Background()
	mustExec(t, admin, "SET search_path = quader, public")

	t.Run("R-HA-018 the index step is an expand step of one concurrent statement and the index exists", func(t *testing.T) {
		steps, err := postgres.EmbeddedSteps()
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, s := range steps {
			if s.Version != 203 {
				continue
			}
			found = true
			if s.Phase != "expand" || !s.NoTx || !strings.Contains(s.SQL, "CREATE INDEX CONCURRENTLY IF NOT EXISTS storage_usage_deltas_repo ") {
				t.Errorf("%s: phase %q, no-transaction %v", s.Name, s.Phase, s.NoTx)
			}
		}
		if !found {
			t.Error("step 203 is missing")
		}
		if !scalar[bool](t, admin, "SELECT to_regclass($1) IS NOT NULL", schemaName+".storage_usage_deltas_repo") {
			t.Error("the index storage_usage_deltas_repo is missing")
		}
	})

	mustExec(t, admin, `INSERT INTO storage_usage_deltas (repo_id, logical_bytes, files, physical_bytes, blobs)
		SELECT CASE WHEN g % 5 = 0 THEN NULL ELSE g % 2000 + 1 END,
		       CASE WHEN g % 5 = 0 THEN 0 ELSE 100 END, CASE WHEN g % 5 = 0 THEN 0 ELSE 1 END,
		       CASE WHEN g % 5 = 0 THEN 100 ELSE 0 END, CASE WHEN g % 5 = 0 THEN 1 ELSE 0 END
		  FROM generate_series(1, 20000) g`)
	mustExec(t, admin, "ANALYZE storage_usage_deltas")

	sql, order := statement(t, "mirror.sql", "MirrorUsage")
	if len(order) != 1 || order[0] != "repo_id" {
		t.Fatalf("MirrorUsage takes %v", order)
	}
	explain := func(t *testing.T, query string, args ...any) string {
		t.Helper()
		rows, err := admin.Query(ctx, "EXPLAIN (FORMAT TEXT) "+query, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var lines []string
		for rows.Next() {
			var l string
			if err := rows.Scan(&l); err != nil {
				t.Fatal(err)
			}
			lines = append(lines, l)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		out := strings.Join(lines, "\n")
		t.Logf("MirrorUsage:\n%s", out)
		return out
	}
	usesIndex := func(t *testing.T, p string) {
		t.Helper()
		if !strings.Contains(p, "storage_usage_deltas_repo") || strings.Contains(p, "Seq Scan on storage_usage_deltas") {
			t.Errorf("plan:\n%s", p)
		}
	}

	t.Run("R-REPO-052 the pass's read takes the repository's deltas through the index", func(t *testing.T) {
		usesIndex(t, explain(t, sql, int64(7)))
	})
	t.Run("R-REPO-052 the generic plan of the prepared statement takes the index as well", func(t *testing.T) {
		mustExec(t, admin, "SET plan_cache_mode = force_generic_plan")
		defer mustExec(t, admin, "RESET plan_cache_mode")
		mustExec(t, admin, "PREPARE mirror_usage(bigint) AS "+sql)
		defer mustExec(t, admin, "DEALLOCATE mirror_usage")
		usesIndex(t, explain(t, "EXECUTE mirror_usage(7)"))
	})
	t.Run("R-REPO-052 the read sums the repository's deltas and the folded counter", func(t *testing.T) {
		// Repository 7 has ten deltas of 100 bytes (g = 6, 2006, …, 18006) and no counter row.
		if got := scalar[int64](t, admin, sql, int64(7)); got != 1000 {
			t.Errorf("logical bytes %d, want 1000", got)
		}
	})
}
