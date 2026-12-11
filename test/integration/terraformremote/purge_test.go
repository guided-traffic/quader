//go:build integration

package terraformremote

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// Integration, area terraformremote: one zip of a few hundred bytes, fetched twice around the purge.
func TestR_BAK_008_TheTerraformPurgerEmptiesARemoteCacheAndForgetsItsVersions(t *testing.T) {
	e := newEnv(t)
	r := e.start()
	repo := e.fresh()
	id := e.repoID(repo)
	if a := e.get(r, repo, e.zipPath(newer, linux)); a.Status != http.StatusOK {
		t.Fatalf("the zip: %d %s", a.Status, a.Body)
	}
	count := func(table string) int64 { return e.st.Number(`SELECT count(*) FROM `+table+` WHERE repo_id = $1`, id) }
	if count("tf_versions") != 1 || count("tf_files") != 1 || count("remote_cache_entries") == 0 {
		t.Fatalf("the cache before the purge: %d versions, %d files, %d entries", count("tf_versions"), count("tf_files"), count("remote_cache_entries"))
	}

	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "terraform-purge", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	purge := func() {
		t.Helper()
		for _, p := range fixup.Purgers() {
			if p.Name == "terraform-remote" {
				if err := p.Purge(context.Background(), db, fixup.Env{ExcludeRemoteCaches: true, Items: r.App.Items()}); err != nil {
					t.Fatalf("purge: %v", err)
				}
				return
			}
		}
		t.Fatal("no purger terraform-remote")
	}
	purge()
	for _, table := range []string{"tf_versions", "tf_files", "remote_cache_entries"} {
		if n := count(table); n != 0 {
			t.Errorf("%d rows of %s left", n, table)
		}
	}
	if items, _ := e.stored(repo); items != 0 {
		t.Errorf("%d zips left", items)
	}
	purge() // repeatable

	// The first request afterwards verifies and fetches as on an empty remote.
	before := e.zips()
	if a := e.get(r, repo, e.zipPath(newer, linux)); a.Status != http.StatusOK || sum(a.Body) != e.zipSum(newer, linux) {
		t.Fatalf("the zip after the purge: %d", a.Status)
	}
	if n := e.zips(); n != before+1 {
		t.Errorf("%d fetches of the zip after the purge, want 1", n-before)
	}
	if count("tf_versions") != 1 || count("tf_files") != 1 {
		t.Errorf("after the refill: %d versions, %d files, want 1 and 1", count("tf_versions"), count("tf_files"))
	}
}
