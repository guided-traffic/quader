//go:build integration

package ociremote

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// After a restore from a backup that left the remote caches out, the OCI purger empties a remote's cache: its items through the
// storage delete path, whose hook drops the manifest rows and their references, and its cache entries; the next pull fetches as on an
// empty remote (R-BAK-008).
func TestR_BAK_008_TheOCIPurgerEmptiesARemoteCache(t *testing.T) {
	e := newEnv(t, options{})
	r := e.start(1)[0]
	e.pull(r, rAnon, "library/alpine", "3")
	refs := func() int64 {
		return e.st.Number(`SELECT count(*) FROM oci_references o JOIN repositories r ON r.id = o.repo_id WHERE r.key = $1`, rAnon)
	}
	if e.itemCount(rAnon, "") == 0 || e.manifestRows(rAnon, "library/alpine") == 0 || e.cacheEntries(rAnon, "") == 0 {
		t.Fatalf("the cache is empty before the purge: %d items, %d manifest rows, %d entries",
			e.itemCount(rAnon, ""), e.manifestRows(rAnon, "library/alpine"), e.cacheEntries(rAnon, ""))
	}

	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "oci-purge", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	purge := func() {
		t.Helper()
		for _, p := range fixup.Purgers() {
			if p.Name == "oci" {
				if err := p.Purge(context.Background(), db, fixup.Env{ExcludeRemoteCaches: true, Items: r.App.Items()}); err != nil {
					t.Fatalf("purge: %v", err)
				}
				return
			}
		}
		t.Fatal("no purger oci")
	}
	purge()
	if n := e.itemCount(rAnon, ""); n != 0 {
		t.Errorf("%d cached items left", n)
	}
	if n := e.manifestRows(rAnon, "library/alpine"); n != 0 {
		t.Errorf("%d manifest rows left", n)
	}
	if n := refs(); n != 0 {
		t.Errorf("%d references left", n)
	}
	if n := e.cacheEntries(rAnon, ""); n != 0 {
		t.Errorf("%d cache entries left", n)
	}
	purge() // repeatable

	before := e.stub.Counts().ManifestGets("library/alpine", "3")
	e.pull(r, rAnon, "library/alpine", "3")
	if got := e.stub.Counts().ManifestGets("library/alpine", "3") - before; got != 1 {
		t.Errorf("the pull after the purge sent %d requests for the tag, want 1", got)
	}
}
