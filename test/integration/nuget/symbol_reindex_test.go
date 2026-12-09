//go:build integration

package nuget

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	nugetdata "github.com/guided-traffic/quader/internal/formatdata/nuget"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_NUGET_025_AReindexAndTheTaskDescribeBringSymbolPackagesToTheirIndexing (Q-NUGET-181): the symbol package of nuget-local
// ended with index_error, the one of nuget-hard was stored an hour ago without a job (as one whose job ended after its attempts). The
// lag gauge counts the waiting one and not the failed one; the task describe's entry queues the job of the waiting one once, at its priority, and never
// the failed one; the reindex of nuget-local answers 202 with its job and 409 reindex_running while it waits, and on a worker clears
// index_error and queues the indexing again, so the key is served and nothing waits any more. One stack, the 8 KB package of the
// parser's test data.
func TestR_NUGET_025_AReindexAndTheTaskDescribeBringSymbolPackagesToTheirIndexing(t *testing.T) {
	e := newWriteEnv(t)
	a := e.replica("web-a")
	nup, sym := symbolTestdata(t, "Acme.Symbols.1.0.0.nupkg"), symbolTestdata(t, "Acme.Symbols.1.0.0.snupkg")
	for _, repo := range []string{"nuget-local", "nuget-hard"} {
		e.mustPush(a, repo, e.tokDev, nup)
		if ans := e.pushSymbols(a, repo, e.tokDev, sym); ans.Status != 201 {
			t.Fatalf("%s: %d %s", repo, ans.Status, ans.Body)
		}
	}
	const ofRepo = `(SELECT sp.version_id FROM nuget_symbol_package sp JOIN package_versions pv ON pv.id = sp.version_id
		JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id WHERE r.key = $1)`
	e.st.Exec(`DELETE FROM job WHERE kind = 'nuget-symbol-index'`)
	e.st.Exec(`UPDATE nuget_symbol_package SET indexed_at = now() - interval '1 day', index_error = 'unparseable',
		pending_since = now() - interval '2 days' WHERE version_id IN `+ofRepo, "nuget-local")
	e.st.Exec(`UPDATE nuget_symbol_package SET pending_since = now() - interval '1 hour' WHERE version_id IN `+ofRepo, "nuget-hard")

	db, err := postgres.Open(context.Background(), e.st.DatabaseConfig(), "nuget-symbol-reindex", "web", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	reg := jobs.NewRegistry()
	nugetdata.RegisterIndexJob(reg, nil)
	reg.Freeze()
	st, err := nugetdata.New(nugetdata.Options{DB: db, Recorder: audit.Nop{}, Jobs: jobs.NewQueue(jobs.QueueOptions{Registry: reg})})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	lags := func() map[string]float64 {
		t.Helper()
		rows, err := st.SymbolIndexLags(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]float64{}
		for _, r := range rows {
			out[r.Repo.String()] = r.Seconds
		}
		return out
	}
	// The failed package does not count; the waiting one counts from pending_since.
	if l := lags(); len(l) != 2 || l["it/nuget-local"] != 0 || l["it/nuget-hard"] < 3600 || l["it/nuget-hard"] > 3700 {
		t.Errorf("lag before = %v, want nuget-local 0 and nuget-hard about 3600", l)
	}

	port := nugetdata.SymbolIndexPort{S: st}
	if left, err := port.HasUndescribed(ctx); err != nil || !left {
		t.Fatalf("a package that waits without a job: left %v, %v", left, err)
	}
	if next, queued, done, err := port.QueueUndescribed(ctx, 0, 100, 200); err != nil || queued != 1 || !done || next == 0 {
		t.Fatalf("queue: next %d, queued %d, done %v, %v", next, queued, done, err)
	}
	if got := e.st.Text(`SELECT j.priority::text || '|' || ((j.args->>'version_id')::bigint IN `+ofRepo+`)::text
		FROM job j WHERE j.kind = 'nuget-symbol-index'`, "nuget-hard"); got != "200|true" {
		t.Errorf("the queued job = %q, want nuget-hard's package at priority 200", got)
	}
	if _, queued, _, err := port.QueueUndescribed(ctx, 0, 100, 200); err != nil || queued != 0 {
		t.Errorf("a second pass queued %d (%v)", queued, err)
	}
	if left, err := port.HasUndescribed(ctx); err != nil || left {
		t.Errorf("after the queueing: left %v, %v", left, err)
	}

	reindex := func() testenv.Answer {
		return e.st.Do(a, "POST", "/api/v1/projects/it/repositories/nuget-local/reindex", e.tokAdmin, nil)
	}
	ans := reindex()
	var ref struct {
		Job struct{ ID, Kind string } `json:"job"`
	}
	if ans.Status != 202 || json.Unmarshal(ans.Body, &ref) != nil || ref.Job.Kind != "nuget-reindex" {
		t.Fatalf("reindex: %d %s", ans.Status, ans.Body)
	}
	var problem struct {
		Code string              `json:"code"`
		Job  struct{ ID string } `json:"job"`
	}
	if again := reindex(); again.Status != 409 || json.Unmarshal(again.Body, &problem) != nil || problem.Code != "reindex_running" || problem.Job.ID != ref.Job.ID {
		t.Errorf("a second reindex while the first waits: %d %s", again.Status, again.Body)
	}

	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-a", Role: "worker"})
	testenv.WaitFor(t, "the reindex and both indexings", 60*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'nuget-reindex' AND state = 'succeeded'`) == 1 &&
			e.st.Number(`SELECT count(*) FROM job WHERE kind = 'nuget-symbol-index' AND state = 'succeeded' AND result->>'state' = 'indexed_now'`) == 2
	})
	if got := e.st.Text(`SELECT (result->>'cleared') || '|' || (result->>'queued') FROM job WHERE kind = 'nuget-reindex'`); got != "1|1" {
		t.Errorf("the reindex recorded %s", got)
	}
	if got := e.st.Number(`SELECT count(*) FROM nuget_symbol_package WHERE indexed_at IS NOT NULL AND index_error IS NULL`); got != 2 {
		t.Errorf("%d symbol packages indexed without an error, want 2", got)
	}
	if l := lags(); l["it/nuget-local"] != 0 || l["it/nuget-hard"] != 0 {
		t.Errorf("lag after = %v, want 0 for both", l)
	}
	if got := e.st.Do(a, "GET", "/api/nuget/it/nuget-local/v3/symbols/"+symKey, e.tokReader, nil); got.Status != 200 {
		t.Errorf("the key after the reindex: %d %s", got.Status, got.Body)
	}
}
