//go:build integration

package genericremote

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

// Integration, area genericremote: a file of 64 bytes and a name that moves, fetched around the purge.
func TestR_BAK_008_TheGenericPurgerEmptiesARemoteCacheAndForgetsItsNames(t *testing.T) {
	e := newEnv(t)
	e.repo("gr", nil, nil)
	e.start()
	body := bytesOf("purged ", 64)
	e.stub.set(filesHost, "/releases/latest/x", answer{status: http.StatusFound, location: e.stub.url(filesHost, "/releases/v1/x")})
	e.stub.file("v1/x", "application/octet-stream", body)
	served(t, "the name before the purge", e.get("gr", "latest/x"), body)
	id := e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = 'gr'`, project)
	count := func(table string) int64 { return e.st.Number(`SELECT count(*) FROM `+table+` WHERE repo_id = $1`, id) }
	if count("remote_cache_entries") == 0 || e.stored("gr", "v1/x") != 1 {
		t.Fatalf("the cache before the purge: %d entries, %d files", count("remote_cache_entries"), e.stored("gr", "v1/x"))
	}

	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "generic-purge", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	purge := func() {
		t.Helper()
		for _, p := range fixup.Purgers() {
			if p.Name == "generic-remote" {
				if err := p.Purge(context.Background(), db, fixup.Env{ExcludeRemoteCaches: true, Items: e.r.App.Items()}); err != nil {
					t.Fatalf("purge: %v", err)
				}
				return
			}
		}
		t.Fatal("no purger generic-remote")
	}
	purge()
	if n := count("remote_cache_entries"); n != 0 {
		t.Errorf("%d cache entries left", n)
	}
	if n := e.stored("gr", "v1/x"); n != 0 {
		t.Errorf("%d files left", n)
	}
	purge() // repeatable

	// The first request afterwards asks the upstream as on an empty remote: the name's GET, the question of the name and the target's GET,
	// as before the purge.
	first := e.stub.counts.Snapshot().Total()
	e.stub.counts.Reset()
	served(t, "the name after the purge", e.get("gr", "latest/x"), body)
	if n := e.stub.counts.Snapshot().Total(); n != first {
		t.Errorf("%d upstream requests after the purge, want %d as on an empty remote", n, first)
	}
}
