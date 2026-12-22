package oci

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// The trash and the purge of a removal over the kit's host and the format's twin (storage.md Q-STOR-744, R-OCI-007): the trash takes
// what a delete takes and keeps the rows, a restore brings the image back whole, and a purge never takes the rows of a manifest a push
// stored again. No database; manifests of a few hundred bytes.

func (fx *fixture) live(path string) bool {
	fx.t.Helper()
	_, ok, err := fx.h.Items().Stat(context.Background(), fx.h.Ref(), formats.Path{Path: path})
	if err != nil {
		fx.t.Fatal(err)
	}
	return ok
}

func (fx *fixture) hasRow(name, digest string) bool {
	fx.twin.mu.Lock()
	defer fx.twin.mu.Unlock()
	_, ok := fx.twin.manifests[mkey{fx.h.Ref().ID, name, hexOf(digest)}]
	return ok
}

// TestR_OCI_007_TheTrashOfATaggedIndexTakesItsTagAndChildAndKeepsTheRows: the trash of an index's manifest takes its tag and the child
// only the index lists, as a delete does, leaves every row, and the restore of the index brings the tag, the index and the child back.
func TestR_OCI_007_TheTrashOfATaggedIndexTakesItsTagAndChildAndKeepsTheRows(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{})
	_, child := fx.image("app", "child", "layer")
	idx := indexOf(child + " linux/amd64")
	fx.wantStatus(fx.put("app/manifests/1", idx, ctIndex), http.StatusCreated, "")
	ctx := context.Background()
	if err := fx.h.Remove(ctx, nil, "delete", TagPath("app", "child")); err != nil {
		t.Fatal(err)
	}
	if err := fx.h.Remove(ctx, nil, "trash", ManifestPath("app", sha(idx))); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{TagPath("app", "1"), ManifestPath("app", sha(idx)), ManifestPath("app", child)} {
		if fx.live(p) {
			t.Errorf("%s is live after the trash", p)
		}
	}
	if !fx.hasRow("app", sha(idx)) || !fx.hasRow("app", child) {
		t.Error("the trash took a manifest's row")
	}
	if err := fx.h.Restore(ctx, nil, ManifestPath("app", sha(idx))); err != nil {
		t.Fatal(err)
	}
	fx.wantStatus(fx.get("app/manifests/1"), http.StatusOK, "")
	fx.wantStatus(fx.get("app/manifests/"+child), http.StatusOK, "")
}

// TestR_OCI_007_APurgeLeavesAManifestAPushStoredAgain: a manifest taken by the trash and pushed again before its entry is purged keeps
// its row and its items through the purge of the trashed ones.
func TestR_OCI_007_APurgeLeavesAManifestAPushStoredAgain(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{})
	m, d := fx.image("app", "1", "layer")
	ctx := context.Background()
	if err := fx.h.Remove(ctx, nil, "trash", ManifestPath("app", d)); err != nil {
		t.Fatal(err)
	}
	if fx.live(TagPath("app", "1")) {
		t.Fatal("the trash of the manifest left its tag")
	}
	fx.wantStatus(fx.put("app/manifests/1", m, ctImage), http.StatusCreated, "")
	if err := fx.h.Purge(ctx, nil, ManifestPath("app", d)); err != nil {
		t.Fatal(err)
	}
	if !fx.hasRow("app", d) {
		t.Error("the purge took the row of the manifest pushed again")
	}
	fx.wantStatus(fx.get("app/manifests/1"), http.StatusOK, "")
}

// TestR_OCI_007_AManifestKeepsItsRowWhileAnotherDeletionHoldsIt: an image deleted twice lies in the trash can twice under one path. The
// purge of the first deletion, and a permanent removal while a deletion lies there, leave the manifest's row and what it names to the
// other one: without them its restore brought back an image whose layers no manifest names, and the sweep took them (R-OCI-019). The last
// purge takes the row.
func TestR_OCI_007_AManifestKeepsItsRowWhileAnotherDeletionHoldsIt(t *testing.T) {
	ctx := context.Background()
	for _, second := range []string{"trash", "delete"} {
		t.Run("then "+second, func(t *testing.T) {
			fx := newFixture(t, formattest.HostOptions{})
			m, d := fx.image("app", "1", "layer")
			if err := fx.h.Remove(ctx, nil, "trash", ManifestPath("app", d)); err != nil {
				t.Fatal(err)
			}
			fx.wantStatus(fx.put("app/manifests/2", m, ctImage), http.StatusCreated, "")
			if err := fx.h.Remove(ctx, nil, second, ManifestPath("app", d)); err != nil {
				t.Fatal(err)
			}
			last := TagPath("app", "1")
			if second == "trash" {
				if err := fx.h.Purge(ctx, nil, TagPath("app", "1")); err != nil {
					t.Fatal(err)
				}
				last = TagPath("app", "2")
			}
			if !fx.hasRow("app", d) {
				t.Fatal("the row the other deletion's restore needs is gone")
			}
			if err := fx.h.Purge(ctx, nil, last); err != nil {
				t.Fatal(err)
			}
			if fx.hasRow("app", d) {
				t.Error("the last purge left the row")
			}
		})
	}
}
