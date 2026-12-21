//go:build integration

package cranremote

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/cranstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// purgeAndRefetch is the purge of a restore that left the remote caches out, over a remote that cached a file and its index (R-BAK-008,
// formats/cran.md R-CRAN-015): the cached file, its row and the stored documents are gone, a second purge finds nothing, and the next
// request of the file asks the upstream again, as on an empty remote.
func purgeAndRefetch(t *testing.T, e *tenv, repo, root, p string) {
	t.Helper()
	id := e.repoID(repo)
	count := func(table string) int64 { return e.st.Number(`SELECT count(*) FROM `+table+` WHERE repo_id = $1`, id) }
	if count("remote_cache_entries") == 0 || count("cran_files") == 0 || e.stored(repo, p) != 1 {
		t.Fatalf("the cache before the purge: %d entries, %d rows, %d items", count("remote_cache_entries"), count("cran_files"),
			e.stored(repo, p))
	}
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "cran-purge", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	purge := func() {
		t.Helper()
		for _, pg := range fixup.Purgers() {
			if pg.Name == "cran-remote" {
				if err := pg.Purge(context.Background(), db, fixup.Env{ExcludeRemoteCaches: true, Items: e.r.App.Items()}); err != nil {
					t.Fatalf("purge: %v", err)
				}
				return
			}
		}
		t.Fatal("no purger cran-remote")
	}
	purge()
	if n, m, k := count("remote_cache_entries"), count("cran_files"), e.stored(repo, p); n != 0 || m != 0 || k != 0 {
		t.Errorf("left after the purge: %d cache entries, %d rows, %d items", n, m, k)
	}
	purge() // repeatable

	e.stub.Reset()
	if a := e.get(repo, p); a.Status != http.StatusOK {
		t.Fatalf("the file after the purge: %d %s", a.Status, snippet(a.Body))
	}
	if n := e.requests(cranstub.KindFile, "/"+root+"/"+p); n != 1 {
		t.Errorf("after the purge the stub was asked for the file %d times, want once", n)
	}
}
