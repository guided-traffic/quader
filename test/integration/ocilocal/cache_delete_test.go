//go:build integration

package ocilocal

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/remotecache"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_045_TheCacheOfADisabledRemoteIsDeletedOnRequest: DELETE …/cache refuses a local repository and a remote that serves, and
// for a disabled remote answers 202 with the job remote-cache-delete to a holder of delete (manage alone is refused), records repository.cache_deleted with what the cache held, and
// refuses a second request while the job waits. The job, run in process as the cleanup's test runs its task, removes every cached file
// through the item store with the person as actor, whatever its last use, and leaves the file an examination row names; it removes
// nothing of a remote that serves again. Bytes of data, one replica, about a second.
func TestR_REPO_045_TheCacheOfADisabledRemoteIsDeletedOnRequest(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	put := func(body string) string {
		p := blobPath("library/app", body)
		e.put(repoCache, p, body, "application/octet-stream")
		return p
	}
	fresh, old := put("fetched an hour ago"), put("fetched long ago")
	examined := put("fetched for examination")
	e.st.Exec(`INSERT INTO remote_examinations (repo_id, name, version, files) VALUES ($1, 'library/app', '1.0', $2)`, e.repoID(repoCache), []string{examined})
	path := "/api/v1/projects/" + project + "/repositories/" + repoCache + "/cache"
	problem := func(a testenv.Answer, status int, code string) {
		t.Helper()
		if a.Status != status || a.JSON(t)["code"] != code {
			t.Fatalf("%d %s, want %d %s", a.Status, a.Body, status, code)
		}
	}

	a := e.st.Do(e.r, http.MethodDelete, "/api/v1/projects/"+project+"/repositories/"+repoLocal+"/cache", e.tokAdmin, nil)
	problem(a, http.StatusUnprocessableEntity, "not_applicable")
	a = e.st.Do(e.r, http.MethodDelete, path, e.tokAdmin, nil)
	problem(a, http.StatusConflict, "repository_enabled")

	doc := "/api/v1/projects/" + project + "/repositories/" + repoCache
	got := e.st.Do(e.r, http.MethodGet, doc, e.tokAdmin, nil)
	if p := e.st.Do(e.r, http.MethodPatch, doc, e.tokAdmin, []byte(`{"disabled":true}`), "If-Match", got.Header.Get("ETag"),
		"Content-Type", "application/merge-patch+json"); p.Status != http.StatusOK {
		t.Fatalf("disable: %d %s", p.Status, p.Body)
	}
	// The permission is delete, which evicts a remote's cached content (R-AUTHZ-006): manage without it is refused, delete alone queues.
	problem(e.st.Do(e.r, http.MethodDelete, path, e.tokManage, nil), http.StatusForbidden, "forbidden")
	a = e.st.Do(e.r, http.MethodDelete, path, e.tokEvict, nil)
	if a.Status != http.StatusAccepted {
		t.Fatalf("DELETE of a disabled remote's cache by a holder of delete: %d %s, want the job", a.Status, a.Body)
	}
	job, _ := a.JSON(t)["job"].(map[string]any)
	if job["kind"] != remotecache.DeleteKind {
		t.Fatalf("job %v, want the kind %s", job, remotecache.DeleteKind)
	}
	again := e.st.Do(e.r, http.MethodDelete, path, e.tokAdmin, nil)
	problem(again, http.StatusConflict, "cache_delete_running")
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'repository.cache_deleted' AND details->>'files' = '3'`); n != 1 {
		t.Errorf("%d events repository.cache_deleted with the 3 files the cache held, want 1", n)
	}

	d, err := remotecache.NewDeleter(remotecache.DeleterOptions{
		DB: e.db, Repos: e.r.App.Repositories(), Items: func() remotecache.Remover { return e.r.App.Items() }, Batch: 1,
	})
	must(t, err)
	args := remotecache.DeleteArgs{RepoID: e.repoID(repoCache), Key: project + "/" + repoCache, Actor: audit.Actor{Kind: "user", Name: "ops"}}
	saves := 0
	res, err := d.Delete(ctx, args, "", func(int, string) error { saves++; return nil })
	must(t, err)
	if res.Removed != 2 || res.Paused || saves != 2 {
		t.Fatalf("%+v after %d checkpoints: want both cached files removed, one batch each", res, saves)
	}
	for p, want := range map[string]int64{fresh: 0, old: 0, examined: 1} {
		if n := e.itemCount(repoCache, p); n != want {
			t.Errorf("%s: %d items, want %d", p, n, want)
		}
	}
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'artifact.deleted' AND actor_name = 'ops' AND repository = $1`,
		project+"/"+repoCache); n != 2 {
		t.Errorf("%d removals by the person who asked, want 2", n)
	}

	t.Run("a remote that serves again loses nothing", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec(`UPDATE repositories SET config = config - 'disabled' WHERE id = $1`, e.repoID(repoCache))
		kept := put("fetched after the switch-on")
		res, err := d.Delete(ctx, args, "", func(int, string) error { return nil })
		must(t, err)
		if res.Removed != 0 || e.itemCount(repoCache, kept) != 1 {
			t.Fatalf("%+v: the job removed a file of a remote that serves", res)
		}
	})
}
