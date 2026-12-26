//go:build integration

package files

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/api/v1/apitest"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
)

// TestR_STOR_023_RestoreAndPermanentRemoval runs the trash can's listing, restore and permanent removal over the management API against
// PostgreSQL and the object store, in process: a folder's deletion listed as one and restored whole with its folder, a restore into an
// occupied path skipped and then replaced with overwrite, a permanent removal, the job of a restore above storage.delete.max_sync_items,
// a hidden repository that answers as a missing one, a deployer of one folder that finds its entries there, and emptying the trash can.
// About 3 s; twelve files of at most five bytes.
func TestR_STOR_023_RestoreAndPermanentRemoval(t *testing.T) {
	e := newEnv(t)
	e.breakGlass()
	r := e.newReplica("a", replicaOpts{worker: true, validate: apitest.New(t, v1.EmbeddedYAML()), storage: func(c *config.Storage) { c.Delete.MaxSyncItems = 3 }})
	r.createRepository("bin", nil)
	r.createRepository("vault", nil) // granted to nobody
	e.user("keeper")
	e.user("viewer")
	e.user("packer")
	e.grant(r, "trash-keeper", []string{"bin"}, authz.PatternLists{}, map[string][]string{"user:keeper": {"read", "deploy", "delete", "overwrite"}})
	e.grant(r, "trash-viewer", []string{"bin"}, authz.PatternLists{}, map[string][]string{"user:viewer": {"read"}})
	e.grant(r, "trash-packer", []string{"vault"}, authz.PatternLists{Include: []string{"team/in/**"}}, map[string][]string{"user:packer": {"deploy"}})
	waitFor(t, "the policies", 10*time.Second, func() bool {
		return r.get("viewer", "/files/it/bin/").status == 200 && r.get("keeper", "/files/it/bin/").status == 200 &&
			r.get("packer", "/api/v1/trash-can/items?repository=it/vault").status == 200
	})
	for path, content := range map[string]string{"b/c.bin": "cee", "b/d.bin": "dee", "a.bin": "one"} {
		if res := r.put("keeper", "/files/it/bin/"+path, content); res.status != http.StatusCreated {
			t.Fatalf("upload %s: %d %s", path, res.status, res.body)
		}
	}
	list := func(user, path string) []any {
		t.Helper()
		res := r.get(user, path)
		if res.status != http.StatusOK {
			t.Fatalf("GET %s: %d %s", path, res.status, res.body)
		}
		got, _ := res.json(t)["items"].([]any)
		return got
	}
	restore := func(user string, body map[string]any) (int, map[string]any) {
		t.Helper()
		res := r.postJSON(user, "/api/v1/trash-can/restorations", body)
		if res.status >= 500 {
			t.Fatalf("restore: %d %s", res.status, res.body)
		}
		return res.status, res.json(t)
	}

	var op string
	t.Run("R-STOR-023 a folder's deletion is listed as one to whoever may deploy there, its files by its id", func(t *testing.T) {
		r := r.at(t)
		if res := r.do("keeper", http.MethodDelete, "/files/it/bin/b", nil); res.status != http.StatusNoContent {
			t.Fatalf("%d %s", res.status, res.body)
		}
		ops := list("keeper", "/api/v1/trash-can/operations?repository=it/bin")
		if len(ops) != 1 {
			t.Fatalf("operations %v, want the folder's deletion", ops)
		}
		o := ops[0].(map[string]any)
		if o["path"] != "b" || o["cause"] != "delete" || o["items"] != float64(2) || o["bytes"] != float64(6) || o["trashedBy"] != "user:keeper" {
			t.Errorf("operation %v", o)
		}
		op, _ = o["id"].(string)
		if got := list("viewer", "/api/v1/trash-can/operations"); len(got) != 0 {
			t.Errorf("a reader without deploy sees %v", got)
		}
		entries := list("keeper", "/api/v1/trash-can/items?operationId="+op)
		if len(entries) != 2 || entries[0].(map[string]any)["operationId"] != op {
			t.Errorf("entries %v", entries)
		}
		// The page of one deletion's files reads the deletion by its id (Q-UI-2091): the one, or nothing for whoever may not see it.
		if got := list("keeper", "/api/v1/trash-can/operations?repository=it/bin&operationId="+op); len(got) != 1 || got[0].(map[string]any)["id"] != op {
			t.Errorf("the deletion by its id: %v", got)
		}
		if got := list("keeper", "/api/v1/trash-can/operations?operationId=00000000-0000-0000-0000-000000000001"); len(got) != 0 {
			t.Errorf("another id: %v", got)
		}
		if got := list("viewer", "/api/v1/trash-can/operations?operationId="+op); len(got) != 0 {
			t.Errorf("a reader without deploy sees the deletion by its id: %v", got)
		}
	})

	t.Run("R-STOR-023 a restore needs deploy and delete, and brings the deletion back whole with its folder", func(t *testing.T) {
		r := r.at(t)
		e := e.at(t)
		if status, _ := restore("viewer", map[string]any{"operationId": op}); status != http.StatusForbidden {
			t.Errorf("a reader's restore answered %d", status)
		}
		status, out := restore("keeper", map[string]any{"operationId": op})
		if status != http.StatusOK || out["restored"] != float64(2) || out["skipped"] != float64(0) {
			t.Fatalf("restore: %d %v", status, out)
		}
		for path, want := range map[string]string{"b/c.bin": "cee", "b/d.bin": "dee"} {
			if got := r.get("keeper", "/files/it/bin/"+path); got.status != http.StatusOK || got.text() != want {
				t.Errorf("%s after the restore: %d %q", path, got.status, got.body)
			}
		}
		if n := e.number(`SELECT count(*) FROM trash_operations`); n != 0 {
			t.Errorf("%d operations left after the whole deletion came back", n)
		}
		if n := len(r.rec.ofType("artifact.restored")); n != 2 {
			t.Errorf("%d artifact.restored, want one per file", n)
		}
	})

	t.Run("R-STOR-023 a restore into an occupied path is skipped, and with overwrite replaces the occupant, which goes to the trash", func(t *testing.T) {
		r := r.at(t)
		e := e.at(t)
		if res := r.put("keeper", "/files/it/bin/a.bin", "two"); res.status/100 != 2 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		src := map[string]any{"repository": "it/bin", "path": "a.bin"}
		status, out := restore("keeper", map[string]any{"source": src})
		if status != http.StatusOK || out["restored"] != float64(0) || out["skipped"] != float64(1) || len(codes(out)) != 1 || codes(out)[0] != "exists" {
			t.Fatalf("without overwrite: %d %v", status, out)
		}
		if got := r.get("keeper", "/files/it/bin/a.bin"); got.text() != "two" {
			t.Errorf("the occupant reads %q", got.body)
		}
		status, out = restore("keeper", map[string]any{"source": src, "overwrite": true})
		if status != http.StatusOK || out["restored"] != float64(1) {
			t.Fatalf("with overwrite: %d %v", status, out)
		}
		if got := r.get("keeper", "/files/it/bin/a.bin"); got.text() != "one" {
			t.Errorf("the restored file reads %q", got.body)
		}
		if n := e.number(`SELECT count(*) FROM trash_operations WHERE path = 'a.bin' AND cause = 'overwrite' AND bytes = 3`); n != 1 {
			t.Errorf("%d overwrite operations holding the replaced occupant, want one", n)
		}
	})

	t.Run("R-STOR-023 a permanent removal needs delete or manage and removes the entries for good", func(t *testing.T) {
		r := r.at(t)
		e := e.at(t)
		q := "/api/v1/trash-can/items?repository=it/bin&path=" + url.QueryEscape("a.bin")
		if res := r.do("viewer", http.MethodDelete, q, nil); res.status != http.StatusForbidden {
			t.Errorf("a reader's removal answered %d %s", res.status, res.body)
		}
		if res := r.do("keeper", http.MethodDelete, q, nil); res.status != http.StatusNoContent {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if n := e.number(`SELECT count(*) FROM items WHERE trashed_at IS NOT NULL`) + e.number(`SELECT count(*) FROM trash_operations`); n != 0 {
			t.Errorf("%d entries and operations left", n)
		}
		if n := len(r.rec.ofType("artifact.purged")); n != 1 {
			t.Errorf("%d artifact.purged, want one", n)
		}
		if res := r.do("keeper", http.MethodDelete, q, nil); res.status != http.StatusNotFound {
			t.Errorf("a removal of nothing answered %d", res.status)
		}
	})

	t.Run("R-STOR-023 R-API-027 a restore above storage.delete.max_sync_items runs as the job trash-restore", func(t *testing.T) {
		r := r.at(t)
		e := e.at(t)
		for _, p := range []string{"job/1.bin", "job/2.bin", "job/3.bin", "job/4.bin"} {
			if res := r.put("keeper", "/files/it/bin/"+p, "x"); res.status != http.StatusCreated {
				t.Fatalf("%s: %d %s", p, res.status, res.body)
			}
		}
		if res := r.do("keeper", http.MethodDelete, "/files/it/bin/job", nil); res.status/100 != 2 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		waitFor(t, "the delete job", 20*time.Second, func() bool {
			return e.number(`SELECT count(*) FROM items WHERE trashed_at IS NOT NULL AND path LIKE 'job/%'`) == 4
		})
		id := e.text(`SELECT trash_operation::text FROM items WHERE path = 'job/4.bin' AND trashed_at IS NOT NULL`)
		status, out := restore("keeper", map[string]any{"operationId": id})
		job, _ := out["job"].(map[string]any)
		if status != http.StatusAccepted || job["kind"] != "trash-restore" {
			t.Fatalf("a large restore: %d %v", status, out)
		}
		waitFor(t, "the restore job", 20*time.Second, func() bool {
			return e.number(`SELECT count(*) FROM items WHERE trashed_at IS NULL AND path LIKE 'job/%.bin'`) == 4
		})
	})

	t.Run("R-STOR-023 R-AUTHZ-016 an entry of a repository the caller cannot see is an unknown one", func(t *testing.T) {
		r := r.at(t)
		e := e.at(t)
		for _, p := range []string{"bin/own.bin", "vault/secret.bin"} {
			if res := r.put("admin", "/files/it/"+p, "x"); res.status != http.StatusCreated {
				t.Fatalf("%s: %d %s", p, res.status, res.body)
			}
			if res := r.do("admin", http.MethodDelete, "/files/it/"+p, nil); res.status != http.StatusNoContent {
				t.Fatalf("%s: %d %s", p, res.status, res.body)
			}
		}
		own := e.number(`SELECT id FROM items WHERE path = 'own.bin' AND trashed_at IS NOT NULL`)
		secret := e.number(`SELECT id FROM items WHERE path = 'secret.bin' AND trashed_at IS NOT NULL`)
		op := e.text(`SELECT trash_operation::text FROM items WHERE path = 'secret.bin' AND trashed_at IS NOT NULL`)
		const restorations, entries, noOp = "/api/v1/trash-can/restorations", "/api/v1/trash-can/items", "00000000-0000-0000-0000-000000000001"
		place := func(repo, path string) map[string]any { return map[string]any{"repository": repo, "path": path} }
		same := func(what string, hidden, unknown response) {
			t.Helper()
			bare := func(res response) string { return requestID.ReplaceAllString(res.text(), "") }
			if hidden.status != http.StatusNotFound || unknown.status != http.StatusNotFound || bare(hidden) != bare(unknown) {
				t.Errorf("%s: %d %s for the hidden, %d %s for the unknown", what, hidden.status, hidden.body, unknown.status, unknown.body)
			}
		}
		same("a restore by id", r.postJSON("keeper", restorations, map[string]any{"ids": []int64{secret}}), r.postJSON("keeper", restorations, map[string]any{"ids": []int64{1 << 40}}))
		same("a restore of a deletion", r.postJSON("keeper", restorations, map[string]any{"operationId": op}), r.postJSON("keeper", restorations, map[string]any{"operationId": noOp}))
		same("a removal by id", r.do("keeper", http.MethodDelete, fmt.Sprintf("%s?ids=%d", entries, secret), nil), r.do("keeper", http.MethodDelete, fmt.Sprintf("%s?ids=%d", entries, int64(1)<<40), nil))
		same("a listing by name", r.get("keeper", entries+"?repository=it/vault"), r.get("keeper", entries+"?repository=it/nowhere"))
		same("a copy's target",
			r.postJSON("keeper", "/api/v1/content/copy", map[string]any{"source": place("it/bin", "b"), "target": place("it/vault", "b")}),
			r.postJSON("keeper", "/api/v1/content/copy", map[string]any{"source": place("it/bin", "b"), "target": place("it/nowhere", "b")}))

		// A reader sees the repository, so the refusal names it.
		if res := r.postJSON("viewer", restorations, map[string]any{"ids": []int64{own, secret}}); res.status != http.StatusForbidden ||
			!strings.Contains(res.text(), "it/bin") || strings.Contains(res.text(), "it/vault") {
			t.Errorf("a reader's restore: %d %s", res.status, res.body)
		}
		status, out := restore("keeper", map[string]any{"ids": []int64{own, secret}})
		if status != http.StatusOK || out["restored"] != float64(1) || out["skipped"] != float64(0) || len(codes(out)) != 0 {
			t.Errorf("an own and a hidden entry: %d %v", status, out)
		}
		if n := e.number(`SELECT count(*) FROM items WHERE path = 'secret.bin' AND trashed_at IS NOT NULL`); n != 1 {
			t.Errorf("%d hidden entries left in the trash can, want one", n)
		}
	})

	t.Run("R-STOR-023 a deployer of one folder finds its entries by the repository and a folder above", func(t *testing.T) {
		r := r.at(t)
		if res := r.put("admin", "/files/it/vault/team/in/own.bin", "x"); res.status != http.StatusCreated {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if res := r.do("admin", http.MethodDelete, "/files/it/vault/team", nil); res.status != http.StatusNoContent {
			t.Fatalf("%d %s", res.status, res.body)
		}
		for query, want := range map[string]int{"": 1, "?repository=it/vault": 1, "?repository=it/vault&path=team/in/own.bin": 1, "?repository=it/vault&path=team": 1, "?repository=it/vault&path=secret.bin": 0} {
			res := r.get("packer", "/api/v1/trash-can/items"+query)
			var got []any
			if res.status == http.StatusOK {
				got, _ = res.json(t)["items"].([]any)
			}
			if res.status != http.StatusOK || len(got) != want {
				t.Errorf("%q: %d with %d entries, want %d: %s", query, res.status, len(got), want, res.body)
			}
		}
		const restorations = "/api/v1/trash-can/restorations"
		at := func(path string) response {
			return r.postJSON("packer", restorations, map[string]any{"source": map[string]any{"repository": "it/vault", "path": path}})
		}
		hidden, none := at("secret.bin"), at("nothing.bin")
		if hidden.status != http.StatusNotFound || none.status != http.StatusNotFound || requestID.ReplaceAllString(hidden.text(), "") != requestID.ReplaceAllString(none.text(), "") {
			t.Errorf("a restore of an entry it does not see: %d %s, of a path that holds nothing: %d %s", hidden.status, hidden.body, none.status, none.body)
		}
	})

	t.Run("R-STOR-023 emptying the trash can is a system administrator's job", func(t *testing.T) {
		r := r.at(t)
		e := e.at(t)
		if res := r.do("keeper", http.MethodDelete, "/files/it/bin/job/1.bin", nil); res.status != http.StatusNoContent {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if res := r.postJSON("keeper", "/api/v1/trash-can/purge", nil); res.status != http.StatusForbidden {
			t.Errorf("a member's purge answered %d", res.status)
		}
		res := r.postJSON("admin", "/api/v1/trash-can/purge", nil)
		if job, _ := res.json(t)["job"].(map[string]any); res.status != http.StatusAccepted || job["kind"] != "trash-purge" {
			t.Fatalf("purge: %d %s", res.status, res.body)
		}
		waitFor(t, "the purge job", 20*time.Second, func() bool { return e.number(`SELECT count(*) FROM trash_operations`) == 0 })
		if n := e.number(`SELECT count(*) FROM items WHERE trashed_at IS NOT NULL`); n != 0 {
			t.Errorf("%d entries left", n)
		}
	})
}
