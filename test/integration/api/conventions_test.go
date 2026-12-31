//go:build integration

package api

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/api/v1/apitest"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// countedStatements counts the statements that return no rows.
type countedStatements struct {
	q.DBTX
	n int
}

func (c *countedStatements) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	c.n++
	return c.DBTX.Exec(ctx, sql, args...)
}

func newWidgetTable(e *env) { e.exec(widgetSchema) }

// TestConventionsOnTheTestResource runs the contract tests of E1.6 — cursor
// pagination, ETag with If-Match, merge patch and idempotency keys — on the
// widget resource, with every request answered by another of three replicas.
// Pointing the suite at the repository resource is a matter of filling
// apitest.Resource.
func TestConventionsOnTheTestResource(t *testing.T) {
	e := newEnv(t, true)
	newWidgetTable(e)
	nodes := []*node{e.newNode("web-1", nodeOpts{widgets: true}), e.newNode("web-2", nodeOpts{widgets: true}), e.newNode("web-3", nodeOpts{widgets: true})}
	c := e.cluster(nodes...)
	c.token = e.alice.token
	apitest.RunContract(t, apitest.Resource{
		Name: "widgets", Collection: "http://cluster/test/widgets", Do: c.do,
		Create: func(n int) map[string]any {
			return map[string]any{"name": "w-" + randHex(4) + "-" + itoa(n), "color": "red", "labels": map[string]string{"team": "a"}}
		},
		Key:   func(m map[string]any) string { return m["name"].(string) },
		Patch: map[string]any{"color": "blue"}, PatchMember: "color", PatchValue: "blue",
		ClearMember: "color", ClearedValue: nil,
		ImmutableMember: "name", ImmutableValue: "other-name",
		OtherQuery: "sort=-name", Put: true,
	})
}

// errRollback ends a transaction a test held open without a commit.
var errRollback = errors.New("rolled back by the test")

// TestIdempotentCreate checks the cross-replica and concurrency rules of
// R-API-014 and R-API-051 on the widget resource.
func TestIdempotentCreate(t *testing.T) {
	e := newEnv(t, true)
	newWidgetTable(e)
	// The operations of web-2 wait 100 ms for a lock, not 5 s; the claim of a key waits its own second there as everywhere.
	nodes := []*node{e.newNode("web-1", nodeOpts{widgets: true}), e.newNode("web-2", nodeOpts{widgets: true, lockTimeout: 100 * time.Millisecond}), e.newNode("web-3", nodeOpts{widgets: true})}
	caller := e.alice.header()

	t.Run("R-API-051 a key replayed through another replica returns the stored outcome", func(t *testing.T) {
		e := e.at(t)
		first := send(t, e.cluster(nodes[0]), "POST", "/test/widgets", map[string]any{"name": "replay-a"}, append(caller, "Idempotency-Key", "k-replay")...)
		second := send(t, e.cluster(nodes[1]), "POST", "/test/widgets", map[string]any{"name": "replay-a"}, append(caller, "Idempotency-Key", "k-replay")...)
		if first.Status != 201 || second.Status != 201 || second.Header.Get("Idempotency-Replayed") != "true" ||
			string(first.Body) != string(second.Body) || first.Header.Get("X-Quader-Replica") == second.Header.Get("X-Quader-Replica") {
			t.Fatalf("%d/%d replayed=%q replicas %q/%q\n%s\n%s", first.Status, second.Status, second.Header.Get("Idempotency-Replayed"),
				first.Header.Get("X-Quader-Replica"), second.Header.Get("X-Quader-Replica"), first.Body, second.Body)
		}
		if n := e.scalar("SELECT count(*) FROM quader.widgets WHERE name = 'replay-a'"); n != 1 {
			t.Fatalf("%d widgets, want 1", n)
		}
	})

	t.Run("R-API-014 the scope is the principal and the key", func(t *testing.T) {
		other := e.bob.header()
		a := send(t, e.cluster(nodes[0]), "POST", "/test/widgets", map[string]any{"name": "scope-a"}, append(caller, "Idempotency-Key", "k-scope")...)
		b := send(t, e.cluster(nodes[1]), "POST", "/test/widgets", map[string]any{"name": "scope-b"}, append(other, "Idempotency-Key", "k-scope")...)
		if a.Status != 201 || b.Status != 201 || b.Header.Get("Idempotency-Replayed") != "" {
			t.Fatalf("%d %d replayed=%q", a.Status, b.Status, b.Header.Get("Idempotency-Replayed"))
		}
	})

	t.Run("R-API-014 a stored 4xx outcome is replayed, a different method or route or body is 422", func(t *testing.T) {
		e := e.at(t)
		h := append(append([]string{}, caller...), "Idempotency-Key", "k-409")
		send(t, e.cluster(nodes[0]), "POST", "/test/widgets", map[string]any{"name": "exists"}, caller...)
		first := send(t, e.cluster(nodes[0]), "POST", "/test/widgets", map[string]any{"name": "exists"}, h...)
		send(t, e.cluster(nodes[0]), "DELETE", "/test/widgets/exists", nil, caller...)
		again := send(t, e.cluster(nodes[2]), "POST", "/test/widgets", map[string]any{"name": "exists"}, h...)
		if first.Status != 409 || again.Status != 409 || again.Header.Get("Idempotency-Replayed") != "true" || again.Code(t) != "already_exists" {
			t.Fatalf("%d %d replayed=%q\n%s", first.Status, again.Status, again.Header.Get("Idempotency-Replayed"), again.Body)
		}
		if n := e.scalar("SELECT count(*) FROM quader.widgets WHERE name = 'exists'"); n != 0 {
			t.Fatal("the replay of a refusal created the widget")
		}
		if reused := send(t, e.cluster(nodes[1]), "POST", "/test/widgets", map[string]any{"name": "different"}, h...); reused.Status != 422 || reused.Code(t) != "idempotency_key_reused" {
			t.Fatalf("%d %s", reused.Status, reused.Body)
		}
	})

	t.Run("R-API-014 a failed first request leaves nothing behind: the retry runs again", func(t *testing.T) {
		e := e.at(t)
		h := append(append([]string{}, caller...), "Idempotency-Key", "k-rollback")
		nodes[0].widgets.failNext = true
		if a := send(t, e.cluster(nodes[0]), "POST", "/test/widgets", map[string]any{"name": "rolled-back"}, h...); a.Status != 500 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		if n := e.scalar("SELECT count(*) FROM quader.widgets WHERE name = 'rolled-back'"); n != 0 {
			t.Fatal("a failed create left the widget")
		}
		if n := e.scalar("SELECT count(*) FROM quader.api_idempotency_keys WHERE idem_key = 'k-rollback'"); n != 0 {
			t.Fatal("a 5xx stored its outcome")
		}
		if b := send(t, e.cluster(nodes[1]), "POST", "/test/widgets", map[string]any{"name": "rolled-back"}, h...); b.Status != 201 || b.Header.Get("Idempotency-Replayed") != "" {
			t.Fatalf("%d %s", b.Status, b.Body)
		}
	})

	t.Run("R-API-014 an answer that holds a token it does not declare is rolled back and never stored", func(t *testing.T) {
		e := e.at(t)
		raw, err := token.Generate(token.TypePAT)
		if err != nil {
			t.Fatal(err)
		}
		h := append(append([]string{}, caller...), "Idempotency-Key", "k-token")
		body := map[string]any{"name": "leaks-a-token", "labels": map[string]string{"note": raw}}
		if a := send(t, e.cluster(nodes[0]), "POST", "/test/widgets", body, h...); a.Status != 500 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		if n := e.scalar("SELECT count(*) FROM quader.widgets WHERE name = 'leaks-a-token'"); n != 0 {
			t.Fatal("the operation was not rolled back")
		}
		if n := e.scalar("SELECT count(*) FROM quader.api_idempotency_keys WHERE idem_key = 'k-token'"); n != 0 {
			t.Fatal("the answer with the token was stored")
		}
	})

	t.Run("R-API-014 concurrent duplicates answer 409 idempotency_in_progress within 1.5 s, and no connection waits on a lock longer", func(t *testing.T) {
		e := e.at(t)
		nodes[0].widgets.hold, nodes[0].widgets.entered = make(chan struct{}), make(chan struct{}, 1)
		h := append(append([]string{}, caller...), "Idempotency-Key", "k-hold")
		body := map[string]any{"name": "hold-1"}
		firstDone := make(chan answer, 1)
		go func() { firstDone <- send(t, e.cluster(nodes[0]), "POST", "/test/widgets", body, h...) }()
		select {
		case <-nodes[0].widgets.entered:
		case <-time.After(10 * time.Second):
			t.Fatal("the first request did not start")
		}

		const duplicates = 50
		var wg sync.WaitGroup
		type result struct {
			a answer
			d time.Duration
		}
		results := make([]result, duplicates)
		cl := e.cluster(nodes...)
		for i := range duplicates {
			wg.Add(1)
			go func() {
				defer wg.Done()
				start := time.Now()
				a := send(t, &webCluster{nodes: []*node{cl.nodes[i%3]}}, "POST", "/test/widgets", body, h...)
				results[i] = result{a, time.Since(start)}
			}()
		}
		// Sample the lock waits while the duplicates wait.
		var longest int64
		sampled := make(chan struct{})
		go func() {
			defer close(sampled)
			for end := time.Now().Add(1800 * time.Millisecond); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
				n, _ := e.stack.TryNumber(`SELECT coalesce(max(extract(epoch FROM now() - state_change) * 1000), 0)::bigint
					FROM pg_stat_activity WHERE datname = $1 AND wait_event_type = 'Lock' AND state = 'active'`, e.stack.Database())
				longest = max(longest, n)
			}
		}()
		wg.Wait()
		<-sampled
		for i, r := range results {
			if r.a.Status != 409 || r.a.Code(t) != "idempotency_in_progress" || r.a.Header.Get("Retry-After") != "1" {
				t.Fatalf("duplicate %d: %d %s retry-after %q", i, r.a.Status, r.a.Body, r.a.Header.Get("Retry-After"))
			}
			// The 1.5 s of R-API-014 is enforced with QUADER_PERF_GATE=1 (the nightly performance run; Q-ARCH-220): on the
			// CPU-limited runners 50 duplicates on three in-process replicas took up to 1.59 s. Per change the bound is
			// 2.5 s, which still fails a duplicate that waits for the first request, held here until the end of the test.
			if bound := 2500 * time.Millisecond; r.d > bound || (testenv.PerfGate() && r.d > 1500*time.Millisecond) {
				t.Errorf("duplicate %d took %s, want at most 1.5 s (2.5 s without QUADER_PERF_GATE=1)", i, r.d)
			}
		}
		if longest > 1500 {
			t.Errorf("a connection waited on a lock for %d ms", longest)
		}
		close(nodes[0].widgets.hold)
		first := <-firstDone
		if first.Status != 201 {
			t.Fatalf("the first request: %d %s", first.Status, first.Body)
		}
		if retry := send(t, e.cluster(nodes[2]), "POST", "/test/widgets", body, h...); retry.Status != 201 || retry.Header.Get("Idempotency-Replayed") != "true" || string(retry.Body) != string(first.Body) {
			t.Fatalf("retry after the commit: %d replayed=%q", retry.Status, retry.Header.Get("Idempotency-Replayed"))
		}
		if n := e.scalar("SELECT count(*) FROM quader.widgets WHERE name = 'hold-1'"); n != 1 {
			t.Fatalf("%d widgets, want 1", n)
		}
	})

	t.Run("R-API-014 a lock wait that runs out inside the operation answers as without a key and is not stored", func(t *testing.T) {
		e := e.at(t)
		// An uncommitted widget of the same name: the operation's INSERT waits for it until its lock_timeout.
		held, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
		go func() {
			done <- nodes[0].widgets.db.InPgxTx(context.Background(), func(tx pgx.Tx) error {
				if _, err := tx.Exec(context.Background(), "INSERT INTO widgets (id, name) VALUES (gen_random_uuid(), 'lock-wait')"); err != nil {
					return err
				}
				close(held)
				<-release
				return errRollback
			})
		}()
		select {
		case <-held:
		case err := <-done:
			t.Fatalf("the open insert: %v", err)
		}
		letGo := sync.OnceValue(func() error { close(release); return <-done })
		t.Cleanup(func() { _ = letGo() })

		h := append(append([]string{}, caller...), "Idempotency-Key", "k-lock-wait")
		body := map[string]any{"name": "lock-wait"}
		plain := send(t, e.cluster(nodes[1]), "POST", "/test/widgets", body, caller...)
		keyed := send(t, e.cluster(nodes[1]), "POST", "/test/widgets", body, h...)
		if plain.Status != 503 || plain.Code(t) != "database_timeout" || keyed.Status != plain.Status || keyed.Code(t) != plain.Code(t) ||
			keyed.Header.Get("Retry-After") != plain.Header.Get("Retry-After") {
			t.Fatalf("without a key %d %s\nwith a key %d %s\nwant 503 database_timeout twice", plain.Status, plain.Body, keyed.Status, keyed.Body)
		}
		if n := e.scalar("SELECT count(*) FROM quader.api_idempotency_keys WHERE idem_key = 'k-lock-wait'"); n != 0 {
			t.Fatal("the lock wait that ran out stored its outcome")
		}
		if err := letGo(); !errors.Is(err, errRollback) {
			t.Fatalf("the open insert: %v", err)
		}
		retry := send(t, e.cluster(nodes[1]), "POST", "/test/widgets", body, h...)
		again := send(t, e.cluster(nodes[2]), "POST", "/test/widgets", body, h...)
		if retry.Status != 201 || retry.Header.Get("Idempotency-Replayed") != "" || again.Status != 201 || again.Header.Get("Idempotency-Replayed") != "true" {
			t.Fatalf("the retry: %d %s\nits replay: %d replayed=%q", retry.Status, retry.Body, again.Status, again.Header.Get("Idempotency-Replayed"))
		}
	})

	t.Run("R-API-014 a concurrent duplicate of a refused request does not run the operation again", func(t *testing.T) {
		send(t, e.cluster(nodes[0]), "POST", "/test/widgets", map[string]any{"name": "hold-taken"}, caller...)
		nodes[0].widgets.hold, nodes[0].widgets.entered = make(chan struct{}), make(chan struct{}, 1)
		before := nodes[0].widgets.runs.Load() + nodes[1].widgets.runs.Load()
		h := append(append([]string{}, caller...), "Idempotency-Key", "k-refused-dup")
		body := map[string]any{"name": "hold-taken"}
		firstDone := make(chan answer, 1)
		go func() { firstDone <- send(t, e.cluster(nodes[0]), "POST", "/test/widgets", body, h...) }()
		select {
		case <-nodes[0].widgets.entered:
		case <-time.After(10 * time.Second):
			t.Fatal("the first request did not start")
		}
		second := make(chan answer, 1)
		go func() { second <- send(t, e.cluster(nodes[1]), "POST", "/test/widgets", body, h...) }()
		time.Sleep(300 * time.Millisecond) // the duplicate waits on the claimed row
		close(nodes[0].widgets.hold)
		first := <-firstDone
		dup := <-second
		if first.Status != 409 || first.Code(t) != "already_exists" {
			t.Fatalf("the first request: %d %s", first.Status, first.Body)
		}
		// The duplicate either timed out on the lock (409 in progress) or found the
		// stored refusal; it never ran the operation.
		if dup.Status != 409 || (dup.Code(t) != "already_exists" && dup.Code(t) != "idempotency_in_progress") {
			t.Fatalf("the duplicate: %d %s", dup.Status, dup.Body)
		}
		if ran := nodes[0].widgets.runs.Load() + nodes[1].widgets.runs.Load() - before; ran != 1 {
			t.Fatalf("the operation ran %d times, want 1", ran)
		}
		if again := send(t, e.cluster(nodes[2]), "POST", "/test/widgets", body, h...); again.Status != 409 || again.Header.Get("Idempotency-Replayed") != "true" {
			t.Fatalf("the replay: %d replayed=%q", again.Status, again.Header.Get("Idempotency-Replayed"))
		}
	})

	t.Run("R-API-014 the cleanup task deletes expired keys and waits for none a request holds", func(t *testing.T) {
		e := e.at(t)
		expired := func(keys ...string) {
			e.exec(`INSERT INTO quader.api_idempotency_keys (principal_id, idem_key, method, route, request_sha256, response_status, expires_at)
			        SELECT $1::uuid, k, 'POST', 'x', decode(repeat('00', 32), 'hex'), 201, now() - interval '1 hour' FROM unnest($2::text[]) k`, uuidV4(), keys)
		}
		left := func() int64 {
			return e.scalar("SELECT count(*) FROM quader.api_idempotency_keys WHERE idem_key LIKE 'old-%'")
		}
		db := e.openDB("cleanup")
		expired("old-a", "old-b", "old-c")
		counted := &countedStatements{DBTX: db.Main()}
		if n, err := v1.CleanupIdempotencyKeys(context.Background(), counted, 1); err != nil || n != 3 || counted.n != 4 || left() != 0 {
			t.Fatalf("a cleanup in steps of one row: %d rows in %d steps, %d left, %v; want 3 rows, and a fourth step that finds none", n, counted.n, left(), err)
		}

		expired("old-held", "old-1", "old-2")
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		tx, err := db.Main().Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "SELECT 1 FROM quader.api_idempotency_keys WHERE idem_key = 'old-held' FOR UPDATE"); err != nil {
			t.Fatal(err)
		}
		e.newNode("worker-1", nodeOpts{role: "worker"})
		a := send(t, e.cluster(nodes[0]), "POST", "/api/v1/system/tasks/idempotency-cleanup/run", nil, e.admin.header()...)
		// The real scheduler of the worker may have queued the task's first run
		// already; the trigger then names that run (409, R-OPS-020), which deletes the
		// keys all the same.
		queued := a.Status == 409 && a.JSON(t)["job"].(map[string]any)["kind"] == "idempotency-cleanup"
		if a.Status != 202 && !queued {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		waitFor(t, "the cleanup beside the held key", 20*time.Second, func() bool { return left() == 1 })
	})
}
