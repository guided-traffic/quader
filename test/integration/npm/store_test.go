//go:build integration

package npm

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/audit"
	npmdata "github.com/guided-traffic/quader/internal/formatdata/npm"
	"github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The data port the composition root binds is the interface the format declares.
var _ npm.Store = (*npmdata.Store)(nil)

// TestR_ARCH_009_TheDataPortWritesTagsAndTombstones drives the writes that the work
// package of dist-tags and unpublish calls (R-NPM-016, R-NPM-017, R-NPM-008) against
// PostgreSQL: the tags map is stored as given, modified_at moves forward, a tombstone
// outlives the version row it came from and refuses its number.
func TestR_ARCH_009_TheDataPortWritesTagsAndTombstones(t *testing.T) {
	e := newEnv(t)
	a := e.replica("web-a")
	e.mustPublish(a, "npm-local", e.tokA, pkg{Name: "ported", Version: "1.0.0"})
	e.mustPublish(a, "npm-local", e.tokA, pkg{Name: "ported", Version: "1.1.0", Tag: "next"})

	db, err := postgres.Open(context.Background(), e.st.DatabaseConfig(), "store-test", "web", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	st, err := npmdata.New(npmdata.Options{DB: db, Recorder: audit.Nop{}})
	if err != nil {
		t.Fatal(err)
	}
	var pkgID, repoID, v110 int64
	e.st.Query(`SELECT p.id, p.repo_id, pv.id FROM packages p JOIN package_versions pv ON pv.package_id = p.id WHERE p.name = 'ported' AND pv.version = '1.1.0'`,
		func(r pgx.Rows) error { return r.Scan(&pkgID, &repoID, &v110) })
	_ = v110
	au := rows.Audit{RepoKey: "npm-local", Actor: rows.Actor{Kind: "user", ID: e.alice.ID, Name: "alice"}}
	modified := func() time.Time {
		var ts time.Time
		e.st.Query(`SELECT modified_at FROM npm_packages WHERE package_id = $1`, func(r pgx.Rows) error { return r.Scan(&ts) }, pkgID)
		return ts
	}
	before := modified()
	in := func(fn func(tx meta.Tx) error) {
		t.Helper()
		if err := db.InTx(context.Background(), fn); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("Tags reads what a publish stored", func(t *testing.T) {
		in(func(tx meta.Tx) error {
			tags, err := st.Tags(context.Background(), tx, pkgID)
			if err != nil || tags["latest"] != "1.0.0" || tags["next"] != "1.1.0" {
				t.Fatalf("%v %v", tags, err)
			}
			return nil
		})
	})
	t.Run("SetTag stores the map and moves modified_at forward", func(t *testing.T) {
		e := e.at(t)
		in(func(tx meta.Tx) error {
			return st.SetTag(context.Background(), tx, rows.SetTagInput{
				RepoID: repoID, PackageID: pkgID, Name: "ported", Tag: "stable", Version: "1.0.0",
				Tags: map[string]string{"latest": "1.0.0", "next": "1.1.0", "stable": "1.0.0"}, At: time.Now(), Audit: au,
			})
		})
		if tags := e.tags("npm-local", "ported"); tags["stable"] != "1.0.0" || len(tags) != 3 {
			t.Fatalf("tags %v", tags)
		}
		if !modified().After(before) {
			t.Fatal("modified_at did not move")
		}
		// an At in the past still moves it forward by a millisecond
		mid := modified()
		in(func(tx meta.Tx) error {
			return st.DeleteTag(context.Background(), tx, rows.DeleteTagInput{
				RepoID: repoID, PackageID: pkgID, Name: "ported", Tag: "stable", Previous: "1.0.0",
				Tags: map[string]string{"latest": "1.0.0", "next": "1.1.0"}, At: mid.Add(-time.Hour), Audit: au,
			})
		})
		if !modified().After(mid) {
			t.Fatal("modified_at went back")
		}
	})
	t.Run("Tombstone writes the row with the integrity of the version and refuses the number", func(t *testing.T) {
		e := e.at(t)
		want := e.st.Text(`SELECT nv.integrity FROM npm_versions nv WHERE nv.version_id = $1`, v110)
		in(func(tx meta.Tx) error {
			got, err := st.Tombstone(context.Background(), tx, rows.TombstoneInput{
				RepoID: repoID, PackageID: pkgID, VersionID: v110, Name: "ported", Version: "1.1.0", Source: "unpublish", By: e.alice.ID,
				Tags: map[string]string{"latest": "1.0.0"}, At: time.Now(), Audit: au,
			})
			if err != nil || got != want {
				t.Fatalf("integrity %q %v, want %q", got, err, want)
			}
			// a second tombstone of the same number keeps the first and returns the same integrity
			again, err := st.Tombstone(context.Background(), tx, rows.TombstoneInput{
				RepoID: repoID, PackageID: pkgID, VersionID: v110, Name: "ported", Version: "1.1.0", Source: "journal", By: e.alice.ID,
				Tags: map[string]string{"latest": "1.0.0"}, At: time.Now(), Audit: au,
			})
			if err != nil || again != want {
				t.Fatalf("again: %q %v", again, err)
			}
			return nil
		})
		if got := e.st.Text(`SELECT source FROM npm_tombstones WHERE name = 'ported' AND version = '1.1.0'`); got != "unpublish" {
			t.Fatalf("source %q", got)
		}
		facts, err := st.VersionFacts(context.Background(), repoID, "ported", "1.1.0")
		if err != nil || !facts.Tombstoned || !facts.Live {
			t.Fatalf("%+v %v", facts, err)
		}
		// the core writer removes the version row afterwards; the tombstone stays
		e.st.Exec(`DELETE FROM package_versions WHERE id = $1`, v110)
		facts, err = st.VersionFacts(context.Background(), repoID, "ported", "1.1.0")
		if err != nil || !facts.Tombstoned || facts.Live {
			t.Fatalf("after the removal: %+v %v", facts, err)
		}
		if ans := e.publish(a, "npm-local", e.tokA, pkg{Name: "ported", Version: "1.1.0", Tag: "next"}); ans.Status != 409 || code(t, ans) != "npm_version_unpublished" {
			t.Fatalf("%d %s", ans.Status, ans.Body)
		}
	})
	t.Run("VersionFacts of a version that never existed is the zero value", func(t *testing.T) {
		facts, err := st.VersionFacts(context.Background(), repoID, "ported", "9.9.9")
		if err != nil || facts.Live || facts.Tombstoned {
			t.Fatalf("%+v %v", facts, err)
		}
	})
}

// TestR_ARCH_015_AnotherReplicaReadsTheRevisionAndTheDocumentOfAPublishAtOnce: the reads a virtual repository's cached merge rests on,
// from a pool of their own that stands for another replica, opened before the publishes. Right after each publish's answer
// packages.rev_seq of the package is higher (Store.RevSeqs, which every hit of a cached merge compares, R-ARCH-015), npm's document
// lists the version, and the revision the document carries is the one RevSeqs reads, so a merge recorded with it is checked
// against the same number; a repository without the package reads 0. No cache and no message in between: what the virtual
// document of another replica shows at once is TestR_NPM_030_AVirtualDocumentAnotherReplicaHasCachedShowsAPublishAtOnce's, its
// 100 runs the nightly's. One replica, two publishes of a few hundred bytes.
func TestR_ARCH_015_AnotherReplicaReadsTheRevisionAndTheDocumentOfAPublishAtOnce(t *testing.T) {
	e := newEnv(t)
	a := e.replica("web-a")
	db, err := postgres.Open(context.Background(), e.st.DatabaseConfig(), "replica-b", "web", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	pkgs, err := packages.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := npmdata.New(npmdata.Options{DB: db, Recorder: audit.Nop{}})
	if err != nil {
		t.Fatal(err)
	}
	local := e.st.Number(`SELECT id FROM repositories WHERE key = 'npm-local'`)
	other := e.st.Number(`SELECT id FROM repositories WHERE key = 'npm-claims'`)
	read := func() (map[int64]int64, rows.LocalPackage, bool) {
		t.Helper()
		revs, err := pkgs.RevSeqs(context.Background(), []int64{local, other}, "fresh")
		if err != nil {
			t.Fatal(err)
		}
		doc, found, err := docs.LocalDocument(context.Background(), local, "fresh")
		if err != nil {
			t.Fatal(err)
		}
		return revs, doc, found
	}
	if revs, _, found := read(); revs[local] != 0 || revs[other] != 0 || found {
		t.Fatalf("before the first publish: revisions %v, document found %v", revs, found)
	}
	var prev int64
	for _, v := range []string{"1.0.0", "1.1.0"} {
		e.mustPublish(a, "npm-local", e.tokA, pkg{Name: "fresh", Version: v})
		revs, doc, found := read()
		if revs[local] <= prev {
			t.Fatalf("after the publish of %s the revision is %d, it was %d", v, revs[local], prev)
		}
		if revs[other] != 0 {
			t.Errorf("a repository without the package reads revision %d", revs[other])
		}
		if !found || doc.RevSeq != revs[local] {
			t.Fatalf("after the publish of %s the document (found %v) carries revision %d, RevSeqs reads %d", v, found, doc.RevSeq, revs[local])
		}
		if !slices.ContainsFunc(doc.Versions, func(lv rows.LocalVersion) bool { return lv.Version == v }) {
			t.Fatalf("the document of revision %d does not list %s", doc.RevSeq, v)
		}
		prev = revs[local]
	}
}
