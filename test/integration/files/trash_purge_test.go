//go:build integration

package files

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
)

// TestR_STOR_022_ADeletionThatCannotBePurgedStopsNoOther: the oldest deletion's purge is refused by its format; the collection run's purge
// removes the younger ones of both repositories, records why at the deletion and leaves it alone until its pause is over; the trash can
// shows it to an administrator only; the emptying of the trash can tries it at once and says that it is left; a purge that succeeds ends it.
func TestR_STOR_022_ADeletionThatCannotBePurgedStopsNoOther(t *testing.T) {
	hooks := &hookProbe{log: &orderLog{}}
	e := newEnv(t)
	e.breakGlass()
	r := e.newReplica("all", replicaOpts{hooks: hooks, worker: true})
	r.createRepository("first", nil)
	r.createRepository("second", nil)
	e.user("keeper")
	e.grant(r, "trash-keeper", []string{"first"}, authz.PatternLists{}, map[string][]string{"user:keeper": {"read", "deploy", "delete"}})
	drop := func(path string) {
		t.Helper()
		if res := r.put("admin", path, "x"); res.status != http.StatusCreated {
			t.Fatalf("%s: %d %s", path, res.status, res.body)
		}
		if res := r.do("admin", http.MethodDelete, path, nil); res.status != http.StatusNoContent {
			t.Fatalf("delete %s: %d %s", path, res.status, res.body)
		}
	}
	refuse := func(path string) {
		hooks.mu.Lock()
		defer hooks.mu.Unlock()
		hooks.failPurge = path
	}
	left := func() int64 { return e.number(`SELECT count(*) FROM trash_operations`) }
	pause := func() int64 {
		return e.number(`SELECT round(extract(epoch FROM purge_retry_at - purge_failed_at))::bigint FROM trash_operations WHERE path = 'a.txt'`)
	}
	purge := func(purged, failed int) {
		t.Helper()
		res, err := r.items.PurgeExpiredTrash(t.Context(), false)
		if err != nil || res.Purged != purged || res.Failed != failed || (res.Err() != nil) != (failed > 0) {
			t.Fatalf("the purge: %+v, %v; want %d purged and %d failed", res, err, purged, failed)
		}
	}
	for _, p := range []string{"/files/it/first/a.txt", "/files/it/first/b.txt", "/files/it/second/c.txt"} {
		drop(p)
	}
	e.exec(`UPDATE storage_settings SET trash_retention_days = 0 WHERE id = 1`)
	refuse("a.txt")

	purge(2, 1)
	if left() != 1 || pause() != 15*60 {
		t.Fatalf("%d deletions left, the next attempt after %d s; want the refused one after 15 minutes", left(), pause())
	}
	drop("/files/it/second/d.txt")
	purge(1, 0) // the pause: the refused one is not tried
	e.exec(`UPDATE trash_operations SET purge_retry_at = now()`)
	purge(0, 1)
	if pause() != 30*60 {
		t.Errorf("the pause after the second failure is %d s, want half an hour", pause())
	}

	type page struct {
		Items []struct {
			Path         string
			PurgeFailure *struct {
				Failures     int
				Code, Reason string
			}
		}
	}
	list := func(user, query string) page {
		t.Helper()
		var p page
		res := r.get(user, "/api/v1/trash-can/operations"+query)
		if res.status != http.StatusOK {
			t.Fatalf("%s %s: %d %s", user, query, res.status, res.body)
		}
		if err := json.Unmarshal(res.body, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	drop("/files/it/first/e.txt")
	if p := list("admin", ""); len(p.Items) != 2 {
		t.Errorf("the administrator sees %+v", p)
	}
	if p := list("admin", "?purgeFailed=true"); len(p.Items) != 1 || p.Items[0].Path != "a.txt" || p.Items[0].PurgeFailure == nil ||
		p.Items[0].PurgeFailure.Failures != 2 || p.Items[0].PurgeFailure.Code != "not_found" || p.Items[0].PurgeFailure.Reason != "The version does not exist." {
		t.Errorf("the failed deletions: %+v", p)
	}
	if p := list("keeper", ""); len(p.Items) != 2 || p.Items[0].PurgeFailure != nil || p.Items[1].PurgeFailure != nil {
		t.Errorf("a member reads why a purge failed: %+v", p)
	}

	if res := r.postJSON("admin", "/api/v1/trash-can/purge", nil); res.status != http.StatusAccepted {
		t.Fatalf("empty: %d %s", res.status, res.body)
	}
	waitFor(t, "the emptying of the trash can", 20*time.Second, func() bool {
		return e.number(`SELECT count(*) FROM job WHERE kind = 'trash-purge' AND state = 'succeeded'`) == 1
	})
	if res := e.text(`SELECT result::text FROM job WHERE kind = 'trash-purge'`); res != `{"failed": 1, "purged": 1}` || left() != 1 {
		t.Errorf("the job's result: %s, %d deletions left", res, left())
	}

	refuse("")
	e.exec(`UPDATE trash_operations SET purge_retry_at = now()`)
	purge(1, 0)
	if left() != 0 {
		t.Errorf("%d deletions left", left())
	}
}

// TestR_STOR_023_AFileThatCannotComeBackStaysAlone: the job trash-restore meets a file whose format fails with an error that is no refusal.
// The files beside it in its batch and after it come back with the first attempt; the job fails, tries the file again and ends once it can
// come back.
func TestR_STOR_023_AFileThatCannotComeBackStaysAlone(t *testing.T) {
	hooks := &hookProbe{log: &orderLog{}, failRestore: "tree/2.bin"}
	e := newEnv(t)
	e.breakGlass()
	r := e.newReplica("all", replicaOpts{hooks: hooks, worker: true, storage: func(c *config.Storage) { c.Delete.MaxSyncItems, c.Delete.BatchSize = 3, 2 }})
	r.createRepository("bin", nil)
	for _, p := range []string{"1", "2", "3", "4"} {
		if res := r.put("admin", "/files/it/bin/tree/"+p+".bin", "x"); res.status != http.StatusCreated {
			t.Fatalf("%s: %d %s", p, res.status, res.body)
		}
	}
	if res := r.do("admin", http.MethodDelete, "/files/it/bin/tree", nil); res.status/100 != 2 {
		t.Fatalf("%d %s", res.status, res.body)
	}
	live := func() int64 {
		return e.number(`SELECT count(*) FROM items WHERE path LIKE 'tree/%.bin' AND trashed_at IS NULL`)
	}
	waitFor(t, "the delete job", 20*time.Second, func() bool { return live() == 0 })
	id := e.text(`SELECT DISTINCT trash_operation::text FROM items WHERE path LIKE 'tree/%.bin'`)
	if res := r.postJSON("admin", "/api/v1/trash-can/restorations", map[string]any{"operationId": id}); res.status != http.StatusAccepted {
		t.Fatalf("restore: %d %s", res.status, res.body)
	}
	waitFor(t, "the first attempt", 20*time.Second, func() bool {
		return e.number(`SELECT count(*) FROM job WHERE kind = 'trash-restore' AND state = 'queued' AND error::text LIKE '%tree/2.bin%'`) == 1
	})
	if n := live(); n != 3 {
		t.Fatalf("%d files are back after the first attempt, want the three others", n)
	}
	hooks.mu.Lock()
	hooks.failRestore = ""
	hooks.mu.Unlock()
	waitFor(t, "the next attempt", 30*time.Second, func() bool {
		return live() == 4 && e.number(`SELECT count(*) FROM job WHERE kind = 'trash-restore' AND state = 'succeeded'`) == 1
	})
}
