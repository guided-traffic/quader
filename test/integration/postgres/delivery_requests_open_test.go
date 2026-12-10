//go:build integration

package postgres

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
)

// TestR_CUR_019_TheOpenRequestsGaugeCountsTheOpenEntriesOfEachRepository: the Postgres side of the gauge
// quader_remote_delivery_requests_open (remote-curation.md R-CUR-019, Q-CUR-271), the queue store's OpenRequests
// (DeliveryRequestsOpenCounts): one row per repository with an open entry, holding the number of its open entries; an entry that was
// allowed, declined or withdrawn is not counted, and a repository with none open has no row. How the dispatch sets the gauge from these
// rows is the unit test TestR_CUR_019_TheOpenRequestsGaugeReadsTheOpenEntriesAtTheDispatch. Integration tier, milliseconds after the
// migration of the area's fresh database; data: six rows of three repositories.
func TestR_CUR_019_TheOpenRequestsGaugeCountsTheOpenEntriesOfEachRepository(t *testing.T) {
	st := getStack(t)
	cfg, _, admin := migrated(t, st)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "it-requests-open", meta.RoleWorker, quiet)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(db.Close)
	repo := func(key string) int64 {
		t.Helper()
		mustExec(t, admin, "INSERT INTO quader.repositories (key, format, class, project_id) VALUES ($1, 'npm', 'remote', (SELECT id FROM quader.project WHERE key = 'it'))", key)
		return scalar[int64](t, admin, "SELECT id FROM quader.repositories WHERE key = $1", key)
	}
	ask := func(repoID int64, name, state string) {
		t.Helper()
		mustExec(t, admin, "INSERT INTO quader.remote_delivery_requests (id, repo_id, name, state) VALUES (gen_random_uuid(), $1, $2, $3)", repoID, name, state)
	}
	two, one, none := repo("requests-two"), repo("requests-one"), repo("requests-none")
	ask(two, "left-pad", "open")
	ask(two, "lodash", "open")
	ask(two, "express", "allowed")
	ask(one, "react", "open")
	ask(one, "vue", "declined")
	ask(none, "jquery", "withdrawn")

	rows, err := queue.NewPGStore(db, nil).OpenRequests(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]int64{}
	for _, r := range rows {
		if r.State != "open" {
			t.Errorf("the row of repository %d is in the state %q, want open", r.RepoID, r.State)
		}
		got[r.RepoID] = r.N
	}
	if want := map[int64]int64{two: 2, one: 1}; !maps.Equal(got, want) {
		t.Fatalf("open entries by repository = %v, want %v (repository %d has only a withdrawn one)", got, want, none)
	}
}
