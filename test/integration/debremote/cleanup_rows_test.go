//go:build integration

package debremote

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/remotecache"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_STOR_045_AnIndexTakesItsRowsWithItsLastStoredCopy: the rows a Debian remote parsed from an index go with the last copy of the
// index the task remote-cache-cleanup removes, not before (storage.md R-STOR-045, Q-STOR-788). After an update the remote holds the
// index twice: the Packages.gz the client fetched, a metadata entry, and the by-hash file of the SHA-256 the parse read, an item. The
// cleanup that removes the entries alone leaves the rows; the one that removes the by-hash file too takes them, with their entries.
// The release's record stays, whose floor the anti-rollback rule needs. Integration, about 2 s, the stub's index of main/binary-amd64.
func TestR_STOR_045_AnIndexTakesItsRowsWithItsLastStoredCopy(t *testing.T) {
	e := newEnv(t)
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "debremote", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	c, err := remotecache.New(remotecache.Options{
		DB: db, Repos: e.r.App.Repositories(), Items: func() remotecache.Remover { return e.r.App.Items() },
		Documents: e.r.App.DocumentRows,
	})
	if err != nil {
		t.Fatal(err)
	}
	clean := func() remotecache.Result {
		t.Helper()
		res, err := c.Clean(context.Background(), remotecache.Checkpoint{}, func(remotecache.Checkpoint) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	e.fetchIndexes(rUnused)
	id := e.repoID(rUnused)
	indexRows := func() int64 {
		return e.st.Number(`SELECT count(*) FROM deb_remote_indexes WHERE repo_id = $1 AND path = $2`, id, packages)
	}
	eventually(t, 10*time.Second, "the rows of main/binary-amd64 and the by-hash file the parse read", func() bool {
		return indexRows() == 1 && e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path LIKE '%/by-hash/SHA256/%'`, id) == 1
	})

	// The documents go unused for three days; the by-hash file was fetched just now.
	e.st.Exec(`UPDATE remote_cache_entries SET last_used_at = now() - interval '72 hours' WHERE repo_id = $1 AND kind = 'metadata'`, id)
	if res := clean(); res.Entries == 0 || res.Removed != 0 {
		t.Fatalf("%+v: want the documents removed and no file", res)
	}
	if n := indexRows(); n != 1 {
		t.Fatalf("the rows of an index whose by-hash copy is stored: %d, want them kept", n)
	}

	// Then the by-hash file goes unused too: the last copy, and the rows with it.
	e.st.Exec(`UPDATE items SET created_at = now() - interval '72 hours' WHERE repo_id = $1`, id)
	e.st.Exec(`UPDATE item_download_stats s SET last_download_at = now() - interval '72 hours' FROM items i
		WHERE i.id = s.item_id AND i.repo_id = $1`, id)
	if res := clean(); res.Removed == 0 {
		t.Fatalf("%+v: want the by-hash file removed", res)
	}
	if n := indexRows(); n != 0 {
		t.Fatalf("the rows of an index without a stored copy: %d, want none", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM deb_remote_entries WHERE repo_id = $1 AND index_path = $2`, id, packages); n != 0 {
		t.Fatalf("the entries of the dropped index: %d, want none", n)
	}
	if n := e.rows("deb_remote_releases", rUnused); n == 0 {
		t.Fatal("the release's record went with its document")
	}
}
