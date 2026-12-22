//go:build integration

package files

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_STOR_022_ADeletionGoesToTheTrash: a person's delete and overwrite in a local repository keep the rows as trashed entries of
// one trash operation each, out of every read, with the hooks told the reason "trash"; the storage settings carry the trash can's
// member under If-Match (Q-STOR-749); switched off, a delete removes for good; the collection run's purge removes what the retention
// no longer keeps, an operation as one, and its cascade never a live file (Q-STOR-760).
func TestR_STOR_022_ADeletionGoesToTheTrash(t *testing.T) {
	hooks := &hookProbe{log: &orderLog{}}
	e := newEnv(t)
	e.breakGlass()
	// The settings' row names who changed it (updated_by references principal): the stage's administrator gets a row.
	e.exec("INSERT INTO principal (id, kind, name) VALUES ($1::uuid, 'user', 'admin')", e.people["admin"].ID)
	web := e.newReplica("web", replicaOpts{hooks: hooks})
	web.createRepository("bin", nil)
	for _, p := range []string{"docs/a.txt", "tree/x.txt", "tree/y.txt", "tree/z/w.txt"} {
		if res := web.put("admin", "/files/it/bin/"+p, "v1 "+p); res.status != http.StatusCreated {
			t.Fatalf("%s: %d %s", p, res.status, res.body)
		}
	}
	trashed := func(path string) int64 {
		return e.number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id
			WHERE r.key = 'bin' AND i.path = $1 AND i.trashed_at IS NOT NULL AND i.trash_operation IS NOT NULL`, path)
	}

	t.Run("R-STOR-022 a delete through /files/ trashes the file in one operation, and no read finds it", func(t *testing.T) {
		web := web.at(t)
		e := e.at(t)
		hooks.mu.Lock()
		hooks.removed = nil
		hooks.mu.Unlock()
		if res := web.do("admin", http.MethodDelete, "/files/it/bin/docs/a.txt", nil); res.status != http.StatusNoContent {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if trashed("docs/a.txt") != 1 {
			t.Fatal("the file is not in the trash")
		}
		if n := e.number(`SELECT count(*) FROM trash_operations WHERE path = 'docs/a.txt' AND cause = 'delete' AND items = 1 AND bytes = 13`); n != 1 {
			t.Errorf("%d operations of the delete, want one of one file and 13 bytes", n)
		}
		if res := web.get("admin", "/files/it/bin/docs/a.txt"); res.status != http.StatusNotFound {
			t.Errorf("a read of the trashed file answered %d", res.status)
		}
		if res := web.get("admin", "/files/it/bin/docs/"); strings.Contains(res.text(), "a.txt") {
			t.Errorf("the listing shows the trashed file: %d %s", res.status, res.body)
		}
		hooks.mu.Lock()
		ev := hooks.removed
		hooks.mu.Unlock()
		if len(ev) != 1 || ev[0].Reason != items.ReasonTrash || ev[0].Operation == "" {
			t.Errorf("hook events = %+v, want one with the reason trash and the operation", ev)
		}
		del := web.rec.ofType("artifact.deleted")
		if len(del) == 0 || !strings.Contains(string(del[len(del)-1].Details), `"trashed":true`) {
			t.Errorf("artifact.deleted = %+v, want trashed", del)
		}
		// A new file at the trashed path is a live file of its own beside the entry.
		if res := web.put("admin", "/files/it/bin/docs/a.txt", "again"); res.status != http.StatusCreated {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if res := web.get("admin", "/files/it/bin/docs/a.txt"); res.status != http.StatusOK || res.text() != "again" {
			t.Errorf("the new file reads %d %q", res.status, res.body)
		}
	})

	t.Run("R-STOR-022 a folder's delete trashes its files in one operation and removes the folders", func(t *testing.T) {
		web := web.at(t)
		e := e.at(t)
		if res := web.do("admin", http.MethodDelete, "/files/it/bin/tree", nil); res.status != http.StatusNoContent {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if n := e.number(`SELECT items FROM trash_operations WHERE path = 'tree'`); n != 3 {
			t.Errorf("the folder's operation holds %d files, want 3", n)
		}
		if n := e.number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'bin' AND i.path LIKE 'tree%' AND i.kind = 'folder'`); n != 0 {
			t.Errorf("%d folders left", n)
		}
	})

	t.Run("R-STOR-022 an overwrite keeps the replaced content as a trashed entry of its own", func(t *testing.T) {
		web := web.at(t)
		e := e.at(t)
		if res := web.put("admin", "/files/it/bin/docs/a.txt", "third"); res.status/100 != 2 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if n := e.number(`SELECT count(*) FROM trash_operations WHERE path = 'docs/a.txt' AND cause = 'overwrite' AND items = 1 AND bytes = 5`); n != 1 {
			t.Errorf("%d operations of the overwrite, want one of the 5 bytes replaced", n)
		}
		if res := web.get("admin", "/files/it/bin/docs/a.txt"); res.text() != "third" {
			t.Errorf("the live file reads %q", res.body)
		}
	})

	var etag string
	t.Run("R-STOR-022 the storage settings carry the trash can under If-Match (R-API-012)", func(t *testing.T) {
		web := web.at(t)
		e := e.at(t)
		res := web.get("admin", "/api/v1/settings/storage")
		if res.status != http.StatusOK || res.hdr("ETag") == "" {
			t.Fatalf("%d %s", res.status, res.body)
		}
		etag = res.hdr("ETag")
		var doc map[string]any
		if err := json.Unmarshal(res.body, &doc); err != nil {
			t.Fatal(err)
		}
		trash, _ := doc["trash"].(map[string]any)
		if trash["enabled"] != true || trash["retentionDays"] != float64(14) {
			t.Errorf("trash = %v, want on for 14 days", doc["trash"])
		}
		body := func(enabled bool, days int) *bytes.Reader {
			b, _ := json.Marshal(map[string]any{
				"capacity": map[string]any{"warnPercent": 80, "limitPercent": 95},
				"trash":    map[string]any{"enabled": enabled, "retentionDays": days},
			})
			return bytes.NewReader(b)
		}
		ct := []string{"Content-Type", "application/json"}
		problemOf(t, web.do("admin", http.MethodPut, "/api/v1/settings/storage", body(false, 0), ct...), http.StatusPreconditionRequired, "precondition_required")
		stale := web.do("admin", http.MethodPut, "/api/v1/settings/storage", body(false, 0), append(ct, "If-Match", `"99"`)...)
		if p := problemOf(t, stale, http.StatusPreconditionFailed, "precondition_failed"); p["currentEtag"] != etag {
			t.Errorf("currentEtag = %v, want %s", p["currentEtag"], etag)
		}
		problemOf(t, web.do("admin", http.MethodPut, "/api/v1/settings/storage", body(true, 366), append(ct, "If-Match", etag)...), http.StatusUnprocessableEntity, "validation_failed")
		ok := web.do("admin", http.MethodPut, "/api/v1/settings/storage", body(false, 0), append(ct, "If-Match", etag)...)
		if ok.status != http.StatusOK || ok.hdr("ETag") == etag {
			t.Fatalf("%d %s, ETag %s", ok.status, ok.body, ok.hdr("ETag"))
		}
		if len(web.rec.ofType("storage.trash.changed")) != 1 {
			t.Error("storage.trash.changed was not recorded")
		}
		// A signed-in caller without settings:read reads what its delete dialog says (Q-API-539).
		e.user("plain")
		if res := web.get("plain", "/api/v1/trash-can/settings"); res.status != http.StatusOK || strings.TrimSpace(res.text()) != `{"enabled":false,"retentionDays":0}` {
			t.Errorf("the trash settings for a plain user: %d %s", res.status, res.body)
		}
	})

	t.Run("R-STOR-022 with the trash can off a delete removes for good", func(t *testing.T) {
		web := web.at(t)
		e := e.at(t)
		if res := web.do("admin", http.MethodDelete, "/files/it/bin/docs/a.txt", nil); res.status != http.StatusNoContent {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if n := e.number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'bin' AND i.path = 'docs/a.txt' AND i.trashed_at IS NULL`); n != 0 {
			t.Errorf("%d live files left", n)
		}
		if trashed("docs/a.txt") != 2 {
			t.Error("the delete touched the entries of the trash")
		}
	})

	t.Run("R-STOR-022 a purge's cascade purges what its operation holds and never the live file at the path", func(t *testing.T) {
		web := web.at(t)
		e := e.at(t)
		if res := web.put("admin", "/files/it/bin/tree/x.txt", "v2 tree/x.txt"); res.status != http.StatusCreated {
			t.Fatalf("%d %s", res.status, res.body)
		}
		op := e.text(`SELECT i.trash_operation::text FROM items i JOIN repositories r ON r.id = i.repo_id
			WHERE r.key = 'bin' AND i.path = 'tree/x.txt' AND i.trashed_at IS NOT NULL`)
		repo := items.RepoRef{
			ID: e.number(`SELECT id FROM repositories WHERE key = 'bin'`), Name: qname.Repo{Project: "it", Key: "bin"},
			Class: "local", Format: e.text(`SELECT format::text FROM repositories WHERE key = 'bin'`),
		}
		err := web.db.InTx(t.Context(), func(tx meta.Tx) error {
			return web.items.RemoveIn(t.Context(), tx, items.RemoveSpec{
				Repo: repo, Paths: []string{"tree/x.txt", "docs"}, Reason: items.ReasonPurge, Operation: op,
				Actor: audit.Actor{Kind: "system", Name: "removal"},
			})
		})
		if err != nil {
			t.Fatal(err)
		}
		if trashed("tree/x.txt") != 0 || trashed("docs/a.txt") != 2 {
			t.Errorf("the cascade purged %d of tree/x.txt and left %d of docs/a.txt, want the operation's one and none of another's",
				1-trashed("tree/x.txt"), trashed("docs/a.txt"))
		}
		if n := e.number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id
			WHERE r.key = 'bin' AND i.path = 'tree/x.txt' AND i.trashed_at IS NULL`); n != 1 {
			t.Errorf("%d live tree/x.txt, want the upload's", n)
		}
	})

	t.Run("R-STOR-022 the purge removes what the retention no longer keeps, and their blobs go to the collection", func(t *testing.T) {
		e := e.at(t)
		res, err := web.items.PurgeExpiredTrash(t.Context(), true)
		if err != nil || res.Purged != 4 {
			t.Fatalf("dry run: %+v, %v; want the four entries", res, err)
		}
		if res, err = web.items.PurgeExpiredTrash(t.Context(), false); err != nil || res.Purged != 4 || res.Failed != 0 {
			t.Fatalf("purge: %+v, %v", res, err)
		}
		if n := e.number(`SELECT count(*) FROM items WHERE trashed_at IS NOT NULL`) + e.number(`SELECT count(*) FROM trash_operations`); n != 0 {
			t.Errorf("%d entries and operations left", n)
		}
		if n := e.number(`SELECT count(*) FROM blob_gc_queue`); n == 0 {
			t.Error("no blob was queued for the collection")
		}
	})
}
