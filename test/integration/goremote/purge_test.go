//go:build integration

package goremote

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/gostub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// purgeAndRefetch is the purge of a restore that left the remote caches out, over the remote that cached Hello's v1.0.0 (R-BAK-008,
// R-GO-010): the cached files, the stored documents and the rows of gomod_versions are gone, a second purge finds nothing, and the next
// request of the zip asks the upstream again, as on an empty remote. It runs in the installation of the remote's test, which has cached
// them.
func purgeAndRefetch(t *testing.T, e *tenv, repo string) {
	t.Helper()
	zip := gostub.Hello + "/@v/v1.0.0.zip"
	id := e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, repo)
	count := func(table string) int64 { return e.st.Number(`SELECT count(*) FROM `+table+` WHERE repo_id = $1`, id) }
	items := func() int64 {
		return e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NULL`, id, zip)
	}
	if count("remote_cache_entries") == 0 || count("gomod_versions") == 0 || items() != 1 {
		t.Fatalf("the cache before the purge: %d entries, %d version rows, %d items", count("remote_cache_entries"), count("gomod_versions"), items())
	}
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "go-purge", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	purge := func() {
		t.Helper()
		for _, p := range fixup.Purgers() {
			if p.Name == "go-remote" {
				if err := p.Purge(context.Background(), db, fixup.Env{ExcludeRemoteCaches: true, Items: e.r.App.Items()}); err != nil {
					t.Fatalf("purge: %v", err)
				}
				return
			}
		}
		t.Fatal("no purger go-remote")
	}
	purge()
	if n, m, k := count("remote_cache_entries"), count("gomod_versions"), items(); n != 0 || m != 0 || k != 0 {
		t.Errorf("left after the purge: %d cache entries, %d version rows, %d items", n, m, k)
	}
	purge() // repeatable

	e.stub.Reset()
	if a := e.get(repo, zip); a.Status != http.StatusOK {
		t.Fatalf("the zip after the purge: %d %.200s", a.Status, a.Body)
	}
	if n := e.requests(gostub.KindZip, "/"+zip); n != 1 {
		t.Errorf("after the purge the stub was asked for the zip %d times, want once", n)
	}
}
