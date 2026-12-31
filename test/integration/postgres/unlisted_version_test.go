//go:build integration

package postgres

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages"
)

// TestR_REPO_079_AVersionStoredAfterItsListingCarriesTheMark: a version the stored document leaves out is marked whether its file was
// stored before the document or after it, by a fill that read the document (NewVersion.Unlisted), and a version stored anew by one that did
// not loses the mark. Two versions of one gem; one cloned database, about 0.1 s.
func TestR_REPO_079_AVersionStoredAfterItsListingCarriesTheMark(t *testing.T) {
	cfg, _, admin := migrated(t, getStack(t))
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "it-unlisted", meta.RoleWeb, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	ctx := ctxT(t, 20*time.Second)
	mustExec(t, admin, "SET search_path = quader, public")
	mustExec(t, admin, "INSERT INTO project (id, key, display_name) VALUES (gen_random_uuid(), 'it', 'it') ON CONFLICT (key) DO NOTHING")
	var repo int64
	if err := admin.QueryRow(ctx, `INSERT INTO repositories (key, format, class, project_id)
		SELECT 'gems', 'rubygems', 'remote', id FROM project WHERE key = 'it' RETURNING id`).Scan(&repo); err != nil {
		t.Fatal(err)
	}
	in := func(fn func(meta.Tx) error) {
		t.Helper()
		if err := db.InTx(ctx, fn); err != nil {
			t.Fatal(err)
		}
	}
	// The commit of a file's fill, with what the format read in the stored document.
	store := func(v string, unlisted bool) {
		in(func(tx meta.Tx) error {
			w, err := packages.NewWriter(tx, "")
			if err != nil {
				return err
			}
			ref, _, err := w.EnsureLocked(ctx, repo, "rack", "rack")
			if err != nil {
				return err
			}
			_, err = w.InsertVersion(ctx, ref, packages.NewVersion{Version: v, SortKey: []byte(v), Unlisted: unlisted})
			return err
		})
	}
	store("3.0.8", false)
	in(func(tx meta.Tx) error { // the fill of the gem's info file, which lists neither
		_, _, err := packages.RecordUpstreamListing(ctx, tx, repo, packages.UpstreamListing{
			Packages: []packages.UpstreamPackage{{Name: "rack", Versions: []string{"3.1.0"}}},
		})
		return err
	})
	store("3.0.9", true)
	marks := func(v string) (n int) {
		t.Helper()
		if err := admin.QueryRow(ctx, "SELECT count(*) FROM version_upstream_gone WHERE version = $1", v).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, v := range []string{"3.0.8", "3.0.9"} {
		if n := marks(v); n != 1 {
			t.Errorf("%s carries %d marks, want 1", v, n)
		}
	}
	mustExec(t, admin, "DELETE FROM package_versions WHERE version = '3.0.9'")
	store("3.0.9", false)
	if n := marks("3.0.9"); n != 0 {
		t.Errorf("3.0.9 stored anew by a fill that read no document carries %d marks, want none", n)
	}
}
