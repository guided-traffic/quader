//go:build integration

package ansibleremote

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestR_BAK_008_TheAnsiblePurgerEmptiesARemoteCacheAndForgetsItsRecordedDigests(t *testing.T) {
	e := newEnv(t, options{})
	const returned = "galaxy-returned" // a repository of the built-in project, which alone holds retired ones
	e.st.Exec(`WITH r AS (
	             INSERT INTO repositories (key, class, format, config, project_id)
	             SELECT $1, class, format, config, (SELECT id FROM project WHERE key = 'upstream') FROM repositories WHERE key = $2 RETURNING id)
	           INSERT INTO upstream_repository (repository_id, kind) SELECT id, 'preset' FROM r`, returned, rDocsOff)
	r := e.start(1)[0]
	repo := e.fresh()
	id := e.repoID(repo)
	const file = "v3/artifacts/collections/acme-base-1.0.0.tar.gz"
	if a := e.get(r, repo, file); a.Status != http.StatusOK {
		t.Fatalf("archive: %d %s", a.Status, a.Body)
	}
	count := func(table string) int64 {
		return e.st.Number(`SELECT count(*) FROM `+table+` WHERE repo_id = $1`, id)
	}
	if count("ansible_upstream_versions") != 1 || count("remote_cache_entries") == 0 || count("items") == 0 {
		t.Fatalf("the cache is empty before the purge: %d digests, %d entries, %d items", count("ansible_upstream_versions"), count("remote_cache_entries"), count("items"))
	}

	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "ansible-purge", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	purge := func() {
		t.Helper()
		for _, p := range fixup.Purgers() {
			if p.Name == "ansible-remote" {
				if err := p.Purge(context.Background(), db, fixup.Env{ExcludeRemoteCaches: true, Items: r.App.Items()}); err != nil {
					t.Fatalf("purge: %v", err)
				}
				return
			}
		}
		t.Fatal("no purger ansible-remote")
	}
	purge()
	if n := count("ansible_upstream_versions"); n != 0 {
		t.Errorf("%d recorded digests left", n)
	}
	if n := count("remote_cache_entries"); n != 0 {
		t.Errorf("%d cache entries left", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND kind = 'file'`, id); n != 0 {
		t.Errorf("%d cached items left", n)
	}
	purge() // repeatable

	// The first request afterwards fetches the document and the archive as on an empty remote and records the digest again.
	before := e.requests("/api/v3/collections/acme/base/versions/1.0.0/")
	want, _ := e.digest("acme.base", "1.0.0")
	if a := e.get(r, repo, file); a.Status != http.StatusOK || sum(a.Body) != want {
		t.Fatalf("archive after the purge: %d", a.Status)
	}
	if got := e.requests("/api/v3/collections/acme/base/versions/1.0.0/"); got != before+1 {
		t.Errorf("%d requests for the version document, want %d", got, before+1)
	}
	if n := count("ansible_upstream_versions"); n != 1 {
		t.Errorf("%d recorded digests after the refill, want 1", n)
	}

	t.Run("R-REPO-067 what the purge of a retired repository removed before it was declared again is fetched again", func(t *testing.T) {
		e := e.at(t)
		const archive = "/api/v3/plugin/ansible/content/published/collections/artifacts/acme-base-1.0.0.tar.gz"
		id := e.st.Number(`SELECT id FROM repositories WHERE key = $1`, returned)
		stored := func(table string) int64 {
			return e.st.Number(`SELECT count(*) FROM `+table+` WHERE repo_id = $1`, id)
		}
		fetch := func() {
			t.Helper()
			if a := e.st.Do(r, http.MethodGet, "/api/ansible/upstream/"+returned+"/"+file, e.admin, nil); a.Status != http.StatusOK || sum(a.Body) != want {
				t.Fatalf("archive: %d %s", a.Status, a.Body)
			}
		}
		fetch()
		svc, err := repository.NewService(repository.Options{Runner: db, Notifier: unheard{}, DeleteBatch: 1})
		if err != nil {
			t.Fatal(err)
		}
		e.st.Exec(`UPDATE upstream_repository SET retired_at = now() WHERE repository_id = $1`, id)
		args := fmt.Appendf(nil, `{"repoId":%d,"key":"upstream/%s"}`, id, returned)
		if err := svc.RunUpstreamPurgeJob(t.Context(), args, afterBatch(func() {
			if stored("items") == 0 {
				e.st.Exec(`UPDATE upstream_repository SET retired_at = NULL WHERE repository_id = $1`, id)
			}
		})); err != nil {
			t.Fatal(err)
		}
		if items, digests, entries := stored("items"), stored("ansible_upstream_versions"), stored("remote_cache_entries"); items != 0 || digests != 1 || entries == 0 {
			t.Fatalf("%d items, %d recorded digests and %d cache entries stayed, want none, 1 and the documents'", items, digests, entries)
		}
		asked := e.requests(archive)
		fetch() // from the upstream
		fetch() // from the cache
		if got := e.requests(archive) - asked; got != 1 {
			t.Errorf("%d requests for the archive, want 1", got)
		}
	})
}

// afterBatch is the run of a purge that calls next after each batch.
type afterBatch func()

func (f afterBatch) SaveProgress(context.Context, int64, int64, jobs.Unit) error {
	f()
	return nil
}

// unheard is the change log of a purge, which notes nothing.
type unheard struct{}

func (unheard) Notify(meta.Tx, string, int, any) error { return nil }
