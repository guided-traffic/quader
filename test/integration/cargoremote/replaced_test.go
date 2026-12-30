//go:build integration

package cargoremote

import (
	"bytes"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// liveRemote is a remote whose index files are stale at once, so that each request reads its upstream's again.
const liveRemote = "cargo-live"

// alwaysStale gives a remote's documents no freshness period.
func alwaysStale(remote map[string]any) { remote["cache"].(map[string]any)["metadataTtlSeconds"] = 0 }

// replacedCases fills a .crate of a crate the remote holds nothing of while the crate's index file is stored again with the version
// yanked, at two points of the fill's transaction: before its hook compares the file's digest, so that the fill is committed again
// with the new line, and after it, where the index file's fill waits and marks the version. A lock on a table the transaction writes next
// holds it at the point. The version is yanked at the end of both, and the blob of the fill that ran twice outlives a collection pass.
func replacedCases(t *testing.T, e *tenv) {
	for _, c := range []struct{ name, crate, table string }{
		{"R-CARGO-015 an index file replaced before the fill compares it", "replaced-before", "quader.items"},
		{"R-CARGO-015 an index file replaced after the fill compared it", "replaced-after", "quader.cargo_versions"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := e.at(t)
			v := version(c.crate, "1.0.0")
			e.stub.SetCrate("crates", c.crate, v)
			release := testenv.HoldLocks(t, e.st.Database(), "LOCK TABLE "+c.table+" IN SHARE MODE")
			crate := e.later(names.CratePath(c.crate, "1.0.0"))
			testenv.WaitFor(t, "the fill's transaction at "+c.table, 20*time.Second, func() bool {
				return e.st.Number(`SELECT count(*) FROM pg_locks WHERE NOT granted AND locktype = 'relation' AND relation = $1::text::regclass`, c.table) > 0
			})
			v.Yanked = true
			e.stub.SetCrate("crates", c.crate, v)
			index := e.later(names.IndexPath(c.crate))
			testenv.WaitFor(t, "the index file's fill, or its wait for the .crate's", 20*time.Second, func() bool {
				return len(index) > 0 ||
					e.st.Number(`SELECT count(*) FROM pg_locks WHERE NOT granted AND locktype IN ('transactionid', 'tuple')`) > 0
			})
			release()
			if a := <-crate; a.Status != http.StatusOK || !bytes.Equal(a.Body, v.Body) {
				t.Fatalf("the .crate: %d %.300s", a.Status, a.Body)
			}
			if got := lines(t, <-index); !got["1.0.0"] {
				t.Fatalf("the index file lists %v, want 1.0.0 yanked", got)
			}
			if n := e.st.Number(`SELECT count(*) FROM cargo_versions WHERE repo_id = $1 AND name = $2 AND yanked`, e.repoID(liveRemote), c.crate); n != 1 {
				t.Errorf("%d yanked rows of %s, want the one the stored index file names", n, c.crate)
			}
			e.collect()
			if n := e.st.Number(`SELECT count(*) FROM items i JOIN blobs b ON b.sha256 = i.blob_sha256 WHERE i.repo_id = $1 AND i.path = $2
			                       AND i.trashed_at IS NULL AND b.state = 'live'`, e.repoID(liveRemote), names.CratePath(c.crate, "1.0.0")); n != 1 {
				t.Errorf("%d items with a live blob after a collection pass, want the .crate's", n)
			}
			if a := e.get(liveRemote, names.CratePath(c.crate, "1.0.0")); a.Status != http.StatusOK || !bytes.Equal(a.Body, v.Body) {
				t.Errorf("the .crate after a collection pass: %d %.300s", a.Status, a.Body)
			}
		})
	}
}

// later is get of a path of liveRemote whose answer the channel receives.
func (e *tenv) later(p string) <-chan testenv.Answer {
	out := make(chan testenv.Answer, 1)
	go func() {
		defer close(out)
		out <- e.get(liveRemote, p)
	}()
	return out
}

// collect runs one full collection pass with no grace period over every blob of the installation.
func (e *tenv) collect() {
	e.t.Helper()
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		e.t.Fatal(err)
	}
	db, err := postgres.Open(e.t.Context(), loaded.Config.Database, "cargo-collect", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	cfg := loaded.Config.Storage
	cfg.GC.GracePeriod, cfg.GC.DeleteSettle = 0, 50*time.Millisecond // no commit runs beside it
	res, err := blob.NewCollector(cfg, e.r.App.Blobs().Connections(), db, blob.WithCollectorLogger(testenv.Quiet())).
		Run(e.t.Context(), blob.RunOptions{Mode: blob.GCFull})
	if err != nil || res.Paused || res.Errors != 0 {
		e.t.Fatalf("the collection pass: %+v, %v", res, err)
	}
}
