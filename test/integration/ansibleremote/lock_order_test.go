//go:build integration

package ansibleremote

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/remotecache"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_ANS_018_R_STOR_045_ARemovalBesideTheCleanupWaitsForItAndLeavesNoRow: the removal of a remote's cached archives and the task
// remote-cache-cleanup, which takes the documents of the same collection and role, run at the same time and neither ends the other in a
// deadlock (Q-ANS-14850). Whichever comes first, the rows the two share are gone when both are: a removal that finds a document on its way
// out waits for it, one with the README's row in its hands already, and the cleanup passes over the documents a removal holds and takes
// them on its next run.
//
// Integration, in process against the stack; one collection archive and one role archive of a few hundred bytes each, in two repositories.
func TestR_ANS_018_R_STOR_045_ARemovalBesideTheCleanupWaitsForItAndLeavesNoRow(t *testing.T) {
	e := newEnv(t, options{})
	repos := []string{e.fresh(), e.fresh()}
	for _, repo := range repos {
		e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{remote,cache,unusedRetentionHours}', '24') WHERE key = $1`, repo)
	}
	r := e.jobsReplica()
	db, err := postgres.Open(t.Context(), e.st.DatabaseConfig(), "ansibleremote", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	c, err := remotecache.New(remotecache.Options{
		DB: db, Repos: r.App.Repositories(), Items: func() remotecache.Remover { return r.App.Items() }, Documents: r.App.DocumentRows,
	})
	if err != nil {
		t.Fatal(err)
	}
	clean := func() error {
		_, err := c.Clean(context.Background(), remotecache.Checkpoint{}, func(remotecache.Checkpoint) error { return nil })
		return err
	}
	const collection, role = "collections/acme/tools/acme-tools-1.0.0.tar.gz", "roles/16/2.0.0.tar.gz"
	remove := func(e *aenv, repo, path string) testenv.Answer {
		return e.st.Do(r, http.MethodDelete, "/files/"+project+"/"+repo+"/"+path, e.admin, nil)
	}
	// state is the rows of the flag, the facts, the README, the documentation and the announced digest, and the stored documents.
	state := func(e *aenv, id int64) string {
		return e.st.Text(`SELECT concat_ws(' ', (SELECT count(*) FROM ansible_collection_deprecations WHERE repo_id = $1),
			(SELECT count(*) FROM ansible_roles WHERE repo_id = $1), (SELECT count(*) FROM ansible_roles WHERE repo_id = $1 AND readme_state = 'available' AND readme_html <> ''),
			(SELECT count(*) FROM ansible_version_docs WHERE repo_id = $1), (SELECT count(*) FROM ansible_upstream_versions WHERE repo_id = $1),
			(SELECT count(*) > 0 FROM remote_cache_entries WHERE repo_id = $1 AND kind = 'metadata'))`, id)
	}
	// installed fetches a collection and a role through the repository and lets their documents go unused for three days.
	installed := func(t *testing.T, e *aenv, repo string) int64 {
		t.Helper()
		for _, p := range []string{"v3/collections/acme/tools/", "v3/collections/acme/tools/versions/1.0.0/", "v3/artifacts/collections/acme-tools-1.0.0.tar.gz"} {
			if a := e.get(r, repo, p); a.Status != http.StatusOK {
				t.Fatalf("%s: %d %.300s", p, a.Status, a.Body)
			}
		}
		e.installRole(r, repo)
		id := e.repoID(repo)
		eventually(t, 30*time.Second, "the jobs of the archives", func() bool {
			return state(e, id) == "0 1 1 1 1 t" &&
				e.st.Number(`SELECT count(*) FROM job WHERE kind = 'ansible-remote-describe' AND state IN ('queued', 'running')`) == 0
		})
		e.st.Exec(`INSERT INTO ansible_collection_deprecations (repo_id, name) VALUES ($1, 'acme.tools')`, id)
		e.st.Exec(`UPDATE remote_cache_entries SET last_used_at = now() - interval '72 hours' WHERE repo_id = $1`, id)
		return id
	}
	waiting := func(t *testing.T, e *aenv, what string, n int64, query string) {
		t.Helper()
		testenv.WaitFor(t, what, 15*time.Second, func() bool { return e.st.Number(query) >= n })
	}
	reruns := func() float64 {
		return max(0, testenv.MetricValue(r.Metrics(t), `quader_db_retries_total{kind="serialization"}`))
	}
	before := reruns()

	t.Run("the cleanup has the documents", func(t *testing.T) {
		e := e.at(t)
		id := installed(t, e, repos[0])
		// The role's content document went before, so the removal of its archive has changed the role's row when it comes to the lookup the
		// cleanup holds.
		e.st.Exec(`DELETE FROM remote_cache_entries WHERE repo_id = $1 AND path = 'roles/16/content.json'`, id)
		release := testenv.HoldLocks(t, e.st.Database(), "LOCK TABLE quader.ansible_collection_deprecations IN SHARE MODE")
		cleaned := make(chan error, 1)
		go func() { cleaned <- clean() }()
		waiting(t, e, "the cleanup before the rows of its documents", 1,
			`SELECT count(*) FROM pg_locks WHERE NOT granted AND relation = 'quader.ansible_collection_deprecations'::regclass`)
		removed := make(chan testenv.Answer, 2)
		for _, p := range []string{collection, role} {
			go func() { removed <- remove(e, repos[0], p) }()
		}
		waiting(t, e, "both removals behind the cleanup's documents", 2, `SELECT count(*) FROM pg_locks WHERE NOT granted AND locktype = 'transactionid'`)
		release()
		if err := <-cleaned; err != nil {
			t.Errorf("the cleanup: %v", err)
		}
		for range 2 {
			if a := <-removed; a.Status/100 != 2 {
				t.Errorf("a removal beside the cleanup: %d %.300s", a.Status, a.Body)
			}
		}
		if got := state(e, id); got != "0 0 0 0 0 f" {
			t.Errorf("after both: flag, facts, README, documentation, digest, documents = %s, want none", got)
		}
	})

	t.Run("the removal has the documents", func(t *testing.T) {
		e := e.at(t)
		id := installed(t, e, repos[1])
		release := e.st.HeldAt("audit_event", func() testenv.Answer { return remove(e, repos[1], collection) })
		if err := clean(); err != nil {
			t.Errorf("the cleanup beside the removal: %v", err)
		}
		// The role's documents are nobody's: the cleanup takes them, and its archive keeps the role's rows.
		if got := state(e, id); got != "1 1 1 1 1 t" {
			t.Errorf("beside the open removal: flag, facts, README, documentation, digest, documents = %s, want the collection's documents and every row", got)
		}
		if a := release(); a.Status/100 != 2 {
			t.Fatalf("the removal beside the cleanup: %d %.300s", a.Status, a.Body)
		}
		if a := remove(e, repos[1], role); a.Status/100 != 2 {
			t.Fatalf("the removal of the role's archive: %d %.300s", a.Status, a.Body)
		}
		if err := clean(); err != nil {
			t.Errorf("the next cleanup: %v", err)
		}
		if got := state(e, id); got != "0 0 0 0 0 f" {
			t.Errorf("after the next run: flag, facts, README, documentation, digest, documents = %s, want none", got)
		}
	})

	if n := reruns() - before; n != 0 {
		t.Errorf("%v transactions ran again, want none: no deadlock between the two", n)
	}
}
