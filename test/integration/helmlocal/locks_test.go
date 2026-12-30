//go:build integration

package helmlocal

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_HELM_012_AnActOfSeveralChartsTakesTheirPackageRowsFirst: a copy, a restore and a permanent removal from the trash can of the two
// charts a and b hold the package rows of both before the first of them, in the repository whose index they change; an upload of another
// version of b that arrives meanwhile is stored after them, and no transaction runs twice. A copy leaves no package row of a name whose
// version is refused, and keeps the one whose version it stored. What the unit tier cannot show: the locks and the rows themselves. No
// pause decides: a second connection holds the item row of b, and every wait is read from the database. Charts of a few hundred bytes;
// under a second a case past the stack.
func TestR_HELM_012_AnActOfSeveralChartsTakesTheirPackageRowsFirst(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "helmlocks"})
	ops := st.User("ops")
	st.Bind("admin", ops)
	keys := []string{"copy-from", "copy-to", "restore", "purge", "refused-from", "refused-to"}
	for _, k := range keys {
		st.Repository(k, "local", "helm", "")
	}
	st.Policy("ops", []string{"read", "deploy", "delete"}, keys, ops)
	e := &env{t: t, st: st, tokAdmin: st.Token(ops, scope.Scope{Inherit: true, Admin: true})}
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})

	copyCharts := func(e *env, source, target string) testenv.Answer {
		return e.st.Do(e.r, http.MethodPost, "/api/v1/content/copy", e.tokAdmin, map[string]any{
			"source": map[string]string{"repository": project + "/" + source, "path": "charts"},
			"target": map[string]string{"repository": project + "/" + target, "path": "charts"},
		})
	}
	remove := func(e *env, key string) testenv.Answer {
		return e.st.Do(e.r, http.MethodDelete, "/files/"+project+"/"+key+"/charts", e.tokAdmin, nil)
	}
	for _, c := range []struct {
		name, held, changed string
		trashed             bool
		act                 func(e *env) testenv.Answer
		status              int
	}{
		{name: "R_STOR_019 a copy", held: "copy-from", changed: "copy-to", status: http.StatusOK, act: func(e *env) testenv.Answer {
			return copyCharts(e, "copy-from", "copy-to")
		}},
		{name: "R_STOR_023 a restore", held: "restore", changed: "restore", trashed: true, status: http.StatusOK, act: func(e *env) testenv.Answer {
			return e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.tokAdmin, map[string]any{"operationId": e.operation("restore")})
		}},
		{name: "R_STOR_023 a permanent removal from the trash can", held: "purge", changed: "purge", trashed: true, status: http.StatusNoContent, act: func(e *env) testenv.Answer {
			return e.st.Do(e.r, http.MethodDelete, "/api/v1/trash-can/items?operationId="+e.operation("purge"), e.tokAdmin, nil)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := e.at(t)
			for _, n := range []string{"a", "b"} {
				e.upload(c.held, n, "1.0.0")
			}
			if c.trashed {
				if a := remove(e, c.held); a.Status != http.StatusNoContent {
					t.Fatalf("the removal before: %d %s", a.Status, a.Body)
				}
			}
			if c.changed != c.held || c.trashed {
				e.upload(c.changed, "b", "0.9.0") // so that the folders of b stand, which an upload would wait at otherwise
			}
			before := e.reruns()
			ctx := t.Context()
			conn, err := pgx.Connect(ctx, testenv.PgDSN(t, e.st.Database()))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = conn.Close(context.Background()) })
			other, err := conn.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			tag, err := other.Exec(ctx, `SELECT 1 FROM quader.items i JOIN quader.repositories r ON r.id = i.repo_id
				WHERE r.key = $1 AND i.path = 'charts/b/b-1.0.0.tgz' FOR UPDATE OF i`, c.held)
			if err != nil || tag.RowsAffected() != 1 {
				t.Fatalf("hold the item: %v, %d rows", err, tag.RowsAffected())
			}
			acted, stored := make(chan testenv.Answer, 1), make(chan testenv.Answer, 1)
			go func() { acted <- c.act(e) }()
			act := e.waiter("the act at the item", conn.PgConn().PID())
			if free := e.free(c.changed); len(free) != 0 {
				t.Errorf("while the act waits, the package rows of %v are free, want none", free)
			}
			go func() {
				stored <- e.send(http.MethodPost, "/api/helm/"+project+"/"+c.changed+"/api/charts", e.tokAdmin, "application/gzip", chart(t, "b", "2.0.0", "x"), false)
			}()
			e.waiter("the upload at the act", act)
			if err := other.Rollback(ctx); err != nil {
				t.Fatal(err)
			}
			if a := <-acted; a.Status != c.status {
				t.Errorf("the act: %d %s", a.Status, a.Body)
			}
			if a := <-stored; a.Status != http.StatusCreated {
				t.Errorf("the upload: %d %s", a.Status, a.Body)
			}
			if n := e.reruns() - before; n != 0 {
				t.Errorf("%v transactions ran again, want none", n)
			}
		})
	}

	// The target holds the chart B, so it refuses b, whose name differs by case only (R-HELM-003), and takes a.
	t.Run("R_STOR_019 a refused version leaves no package", func(t *testing.T) {
		e := e.at(t)
		e.upload("refused-from", "a", "1.0.0")
		e.upload("refused-from", "b", "1.0.0")
		e.upload("refused-to", "B", "1.0.0")
		a := copyCharts(e, "refused-from", "refused-to")
		if a.Status != http.StatusOK {
			t.Fatalf("the copy: %d %s", a.Status, a.Body)
		}
		if got := e.st.Text(`SELECT coalesce(string_agg(p.name, ' ' ORDER BY p.name COLLATE "C"), '') FROM packages p JOIN repositories r ON r.id = p.repo_id
			WHERE r.key = 'refused-to'`); got != "B a" {
			t.Errorf("the target's packages after the copy: %q, want B and a; the copy answered %s", got, a.Body)
		}
	})
}

func (e *env) upload(key, name, version string) {
	e.t.Helper()
	wantSaved(e.t, e.send(http.MethodPost, "/api/helm/"+project+"/"+key+"/api/charts", e.tokAdmin, "application/gzip", chart(e.t, name, version, "x"), false))
}

func (e *env) operation(key string) string {
	return e.st.Text(`SELECT t.id::text FROM trash_operations t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1`, key)
}

// waiter waits for the one backend that waits for pid and returns it.
func (e *env) waiter(what string, pid uint32) uint32 {
	e.t.Helper()
	var got int64
	testenv.WaitFor(e.t, what, 20*time.Second, func() bool {
		got = e.st.Number(`SELECT coalesce(min(pid), 0) FROM pg_stat_activity WHERE datname = current_database() AND $1::int = ANY(pg_blocking_pids(pid))`, int64(pid))
		return got != 0
	})
	return uint32(got) //nolint:gosec // a process id
}

// free are the charts of the repository whose stored package row no transaction holds.
func (e *env) free(key string) []string {
	e.t.Helper()
	conn, err := pgx.Connect(e.t.Context(), testenv.PgDSN(e.t, e.st.Database()))
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	id := e.st.Number(`SELECT id FROM repositories WHERE key = $1`, key)
	rows, err := conn.Query(e.t.Context(), `SELECT name FROM quader.packages WHERE repo_id = $1 ORDER BY name FOR NO KEY UPDATE SKIP LOCKED`, id)
	if err != nil {
		e.t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		e.t.Fatal(err)
	}
	return slices.Compact(names)
}

// reruns is how many transactions of the replica the database ended and the replica ran again.
func (e *env) reruns() float64 {
	e.t.Helper()
	return max(testenv.MetricValue(e.r.Metrics(e.t), `quader_db_retries_total{kind="serialization"}`), 0)
}
