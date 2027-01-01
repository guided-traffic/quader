//go:build integration

package files

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/oci"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/qname"
)

// removalInTx removes the paths through the real item store (LockRemoval, the hook) in a transaction that waits for release before it
// commits. lockPkg also takes the package row first, as the sweep does for a name that has one.
func removalInTx(t *testing.T, f *ociFixture, name string, lockPkg bool, paths ...string) (locked, release chan struct{}, done chan error) {
	t.Helper()
	ctx := context.Background()
	repo, err := f.r.reader.ByName(ctx, qname.Repo{Project: "it", Key: "oci-local"})
	if err != nil {
		t.Fatal(err)
	}
	locked, release, done = make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- f.r.db.InTx(ctx, func(tx meta.Tx) error {
			if lockPkg {
				ptx, _ := postgres.Unwrap(tx)
				if _, err := ptx.Exec(ctx, `SELECT 1 FROM packages WHERE repo_id = $1 AND name = $2 FOR UPDATE`, repo.ID, name); err != nil {
					return err
				}
			}
			if err := f.r.items.RemoveIn(ctx, tx, items.RemoveSpec{Repo: items.RepoOf(repo), Paths: paths, Actor: audit.Actor{Kind: "system", Name: "removal"}}); err != nil {
				return err
			}
			close(locked)
			<-release
			return nil
		})
	}()
	return locked, release, done
}

func lockWait(t *testing.T, f *ociFixture) {
	t.Helper()
	waitFor(t, "a lock wait", 30*time.Second, func() bool {
		return f.count(`SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND datname = current_database()`) > 0
	})
	t.Logf("waiting: %s", f.e.text(`SELECT COALESCE(string_agg(left(regexp_replace(query, '\s+', ' ', 'g'), 90), ' | '), '') FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND datname = current_database()`))
}

// A removal that holds the rows of a layer before a real push of a manifest that names it, for a name without a package row (no package
// lock: the blob rows arbitrate, R-OCI-019): the push is refused and writes no rows.
func TestR_OCI_019_ARemovalThatWinsLeavesNoManifestOverAnUnlockedName(t *testing.T) {
	f := newOCIFixture(t)
	cfg, layer := f.blob("race", []byte("{}")), f.blob("race", []byte("layer"))
	if n := f.count(`SELECT count(*) FROM packages WHERE name = 'race'`); n != 0 {
		t.Fatalf("%d package rows before the push", n)
	}
	lp := oci.BlobPath("race", layer)
	locked, release, done := removalInTx(t, f, "race", false, lp)
	<-locked
	resCh := make(chan response, 1)
	go func() { resCh <- f.push("writer", "race", "1", ociManifest(cfg, layer), ociCT) }()
	lockWait(t, f)
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	res := <-resCh
	rows, refs := f.count(`SELECT count(*) FROM oci_manifests WHERE name = 'race'`), f.count(`SELECT count(*) FROM oci_references WHERE name = 'race'`)
	t.Logf("push %d %s; rows %d refs %d layer items %d", res.status, res.body, rows, refs, f.count(`SELECT count(*) FROM items WHERE path = $1`, lp))
	if res.status/100 == 2 || rows != 0 || refs != 0 {
		t.Fatal("DANGLING: a manifest naming a removed layer committed")
	}
}

// The same for a name that has a package row, which the removal locks first.
func TestR_OCI_019_ARemovalThatWinsLeavesNoManifestOverALockedName(t *testing.T) {
	f := newOCIFixture(t)
	cfg0, l0 := f.blob("race", []byte("{}")), f.blob("race", []byte("layer0"))
	wantOCI(t, f.push("writer", "race", "0", ociManifest(cfg0, l0), ociCT), 201, "")
	layer := f.blob("race", []byte("layer1"))
	lp := oci.BlobPath("race", layer)
	locked, release, done := removalInTx(t, f, "race", true, lp)
	<-locked
	resCh := make(chan response, 1)
	go func() { resCh <- f.push("writer", "race", "1", ociManifest(cfg0, layer), ociCT) }()
	lockWait(t, f)
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	res := <-resCh
	t.Logf("push %d %s", res.status, res.body)
	if res.status/100 == 2 {
		t.Fatal("DANGLING: a manifest naming a removed layer committed")
	}
}

// A tag push that links to a stored manifest while a removal deletes the manifest: no tag is left over a manifest that is gone.
func TestR_OCI_018_ATagLinkRacingTheDeleteOfItsManifestLeavesNoDanglingTag(t *testing.T) {
	f := newOCIFixture(t)
	cfg, layer := f.blob("race2", []byte("{}")), f.blob("race2", []byte("layer2"))
	m := ociManifest(cfg, layer)
	d := shaOf(m)
	wantOCI(t, f.push("writer", "race2", d, m, ociCT), 201, "")
	mPath := oci.ManifestPath("race2", d)
	locked, release, done := removalInTx(t, f, "race2", true, mPath)
	<-locked
	resCh := make(chan response, 1)
	go func() { resCh <- f.push("writer", "race2", "1", m, ociCT) }()
	lockWait(t, f)
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	res := <-resCh
	tags := f.count(`SELECT count(*) FROM items WHERE path = $1`, oci.TagPath("race2", "1"))
	items := f.count(`SELECT count(*) FROM items WHERE path = $1`, mPath)
	rows := f.count(`SELECT count(*) FROM oci_manifests WHERE name = 'race2'`)
	t.Logf("tag push %d %s; tag items %d manifest items %d rows %d", res.status, res.body, tags, items, rows)
	if tags == 1 && (items == 0 || rows == 0) {
		t.Fatal("DANGLING tag")
	}
}

// TestR_STOR_022_APermanentRemovalTakesThePackageBeforeItsItems: the permanent removal of a file in the trash can waits for the package's
// row before it deletes an item, the order of a restore of the same file, so neither waits for a row the other holds (R-ARCH-019). Integration,
// under a second beside the fixture, one manifest of a few hundred bytes.
func TestR_STOR_022_APermanentRemovalTakesThePackageBeforeItsItems(t *testing.T) {
	f := newOCIFixture(t)
	ctx := t.Context()
	cfg, layer := f.blob("gone", []byte("{}")), f.blob("gone", []byte("layer"))
	wantOCI(t, f.push("writer", "gone", "1", ociManifest(cfg, layer), ociCT), 201, "")
	if res := f.r.do("admin", http.MethodDelete, "/files/it/oci-local/"+oci.TagPath("gone", "1"), nil); res.status != http.StatusNoContent {
		t.Fatalf("delete the tag: %d %s", res.status, res.body)
	}
	trashed := func() int64 {
		return f.count(`SELECT count(*) FROM items WHERE path LIKE 'gone/%' AND trashed_at IS NOT NULL`)
	}
	if trashed() == 0 {
		t.Fatal("the trash can holds no file of the image")
	}
	purged := make(chan error, 1)
	// What a restore does first: it holds the package's row, and the items come after it.
	if err := f.r.db.InTx(ctx, func(tx meta.Tx) error {
		ptx, _ := postgres.Unwrap(tx)
		if _, err := ptx.Exec(ctx, `SELECT 1 FROM packages WHERE name = 'gone' FOR UPDATE`); err != nil {
			return err
		}
		go func() { _, err := f.r.items.EmptyTrash(ctx); purged <- err }()
		lockWait(t, f)
		var free int64
		if err := ptx.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 FROM items WHERE path LIKE 'gone/%' AND trashed_at IS NOT NULL
			FOR UPDATE SKIP LOCKED) i`).Scan(&free); err != nil {
			return err
		}
		if n := trashed(); free != n {
			t.Errorf("%d of %d trashed items are free while the permanent removal waits for the package, want all", free, n)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := <-purged; err != nil {
		t.Fatal(err)
	}
	if n := trashed(); n != 0 {
		t.Errorf("%d trashed items are left after the permanent removal", n)
	}
}
