//go:build integration

package pypiremote

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/pypistub"
)

// purgeAndRefetch is the purge of a restore that left the remote caches out, over a remote that cached the file at path of the
// project (R-BAK-008, R-PYPI-013): the cached files, the stored pages, the URL map's rows and the file rows are gone, a second purge finds
// nothing, and the first request afterwards asks the page and the file again, as on an empty remote. It runs in the installation of
// TestR_PYPI_013_ARemoteServesAnUpstreamIndex, which has cached them; a second installation would cost seven seconds.
func purgeAndRefetch(t *testing.T, e *tenv, repo, projectName, file string) {
	t.Helper()
	path := "packages/" + projectName + "/" + file
	id := e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, repo)
	count := func(table string) int64 { return e.st.Number(`SELECT count(*) FROM `+table+` WHERE repo_id = $1`, id) }
	if count("remote_cache_entries") == 0 || count("pypi_files") == 0 || e.items(repo, path) != 1 {
		t.Fatalf("the cache before the purge: %d entries, %d file rows, %d items", count("remote_cache_entries"), count("pypi_files"), e.items(repo, path))
	}
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "pypi-purge", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	purge := func() {
		t.Helper()
		for _, p := range fixup.Purgers() {
			if p.Name == "pypi-remote" {
				if err := p.Purge(context.Background(), db, fixup.Env{ExcludeRemoteCaches: true, Items: e.r.App.Items()}); err != nil {
					t.Fatalf("purge: %v", err)
				}
				return
			}
		}
		t.Fatal("no purger pypi-remote")
	}
	purge()
	if n, m, k := count("remote_cache_entries"), count("pypi_files"), e.items(repo, path); n != 0 || m != 0 || k != 0 {
		t.Errorf("left after the purge: %d cache entries, %d file rows, %d items", n, m, k)
	}
	purge() // repeatable

	e.stub.Reset()
	if a := e.get(repo, path); a.Status != http.StatusOK {
		t.Fatalf("the file after the purge: %d %.200s", a.Status, a.Body)
	}
	if p, n := e.requests(pypistub.KindPage, "/simple/"+projectName+"/"), e.requests(pypistub.KindFile, "/"+file); p != 1 || n != 1 {
		t.Errorf("after the purge the stub was asked for the page %d and the file %d times, want once each", p, n)
	}
}
