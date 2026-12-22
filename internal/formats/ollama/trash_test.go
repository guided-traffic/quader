package ollama

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// What the trash can holds of a name, beside what is live (Q-OLL-81): who keeps a manifest's rows, and who refuses the removal of a file two
// models share. Unit tier over the kit's host and the format's twin: no database, models of a few bytes.

func (fx *fixture) remove(reason string, paths ...string) error {
	fx.t.Helper()
	return fx.h.Remove(fx.t.Context(), nil, reason, paths...)
}

func (fx *fixture) must(err error) {
	fx.t.Helper()
	if err != nil {
		fx.t.Fatal(err)
	}
}

func (fx *fixture) live(p string) bool {
	fx.t.Helper()
	_, ok, err := fx.h.Items().Stat(fx.t.Context(), fx.h.Ref(), formats.Path{Path: p})
	fx.must(err)
	return ok
}

// TestR_OLL_005_APurgeLeavesTheRowsAnotherFileNeeds: a manifest's row goes with the last file that holds the manifest, as its own item or as a
// list's child, live or in the trash can. A purge that judged by the live files alone took the rows of a model deleted twice, and the
// restore of the second deletion brought back a model whose layers no manifest names.
func TestR_OLL_005_APurgeLeavesTheRowsAnotherFileNeeds(t *testing.T) {
	const name = "team/llama"
	cfg, layers := model("x")
	child := manifestOf(cfg, layers)
	list := listOf(child)
	for _, c := range []struct {
		what string
		// Each deletion is a tag; deleted are the pushes and deletions in order.
		history func(fx *fixture)
		// purged is the tag whose deletion is purged first, last the other one's.
		purged, last string
		// needs are the rows the other deletion's restore needs.
		needs []string
	}{
		{"the same model deleted twice", func(fx *fixture) {
			fx.must(pushModel(name, "1", "x")(fx.h))
			fx.must(fx.remove("trash", TagPath(name, "1")))
			fx.must(pushModel(name, "2", "x")(fx.h))
			fx.must(fx.remove("trash", TagPath(name, "2")))
		}, "1", "2", []string{digest(child)}},
		{"a model's own tag purged before the list that names it", func(fx *fixture) {
			fx.must(pushList(name, "1", "x")(fx.h))
			fx.push(name, "2", TypeModel, child, http.StatusCreated)
			fx.must(fx.remove("trash", TagPath(name, "2")))
			fx.must(fx.remove("trash", TagPath(name, "1")))
		}, "2", "1", []string{digest(list), digest(child)}},
		{"a list purged before the own tag of the model it names", func(fx *fixture) {
			fx.must(pushList(name, "1", "x")(fx.h))
			fx.push(name, "2", TypeModel, child, http.StatusCreated)
			fx.must(fx.remove("trash", TagPath(name, "2")))
			fx.must(fx.remove("trash", TagPath(name, "1")))
		}, "1", "2", []string{digest(child)}},
	} {
		t.Run(c.what, func(t *testing.T) {
			fx := newFixture(t)
			c.history(fx)
			fx.must(fx.h.Purge(t.Context(), nil, TagPath(name, c.purged)))
			if got := fx.twin.rowsOf(name); !slices.Equal(got, sortedText(c.needs...)) {
				t.Fatalf("rows %v after the first purge, want %v", got, c.needs)
			}
			fx.must(fx.h.Purge(t.Context(), nil, TagPath(name, c.last)))
			if got := fx.twin.rowsOf(name); len(got) != 0 {
				t.Errorf("rows %v after both purges", got)
			}
		})
	}
}

// TestR_OLL_005_ALayerATrashedModelNamesIsDeletedIntoTheTrashAlone: a layer two deleted models shared is live. Its deletion into the trash
// can, alone or with the name's whole folder, is refused by neither of them, and the restore of a model that names it asks for it first; a
// permanent removal is refused with the deletion's place, since no restore could bring the layer back. A live model refuses both.
func TestR_OLL_005_ALayerATrashedModelNamesIsDeletedIntoTheTrashAlone(t *testing.T) {
	const name = "team/llama"
	cfg, layers := model("x")
	shared := BlobPath(name, layers[0].digest())
	setup := func(t *testing.T) *fixture {
		fx := newFixture(t)
		other := blob{cfg.mediaType, []byte(`{"other":true}`)}
		fx.must(pushModel(name, "1", "x")(fx.h))
		putBlobs(fx.h, name, other)
		fx.push(name, "2", TypeModel, manifestOf(other, layers[:1]), http.StatusCreated)
		fx.must(fx.remove("trash", TagPath(name, "1")))
		return fx
	}
	refused := func(t *testing.T, err error, words string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), words) {
			t.Fatalf("got %v, want a refusal with %q", err, words)
		}
	}
	t.Run("alone", func(t *testing.T) {
		fx := setup(t)
		refused(t, fx.remove("trash", shared), "cannot be deleted")
		fx.must(fx.remove("trash", TagPath(name, "2")))
		if !fx.live(shared) {
			t.Fatal("the last deletion took the layer the first one's restore needs")
		}
		refused(t, fx.remove("delete", shared), "lies in the trash can")
		fx.must(fx.remove("trash", shared))
		refused(t, fx.h.Restore(t.Context(), nil, TagPath(name, "1")), "restore it from the trash can first")
		fx.must(fx.h.Restore(t.Context(), nil, shared))
		fx.must(fx.h.Restore(t.Context(), nil, TagPath(name, "1")))
	})
	t.Run("with the name's folder", func(t *testing.T) {
		fx := setup(t)
		var paths []string
		for p := range fx.h.LiveItems(name + "/") {
			paths = append(paths, p)
		}
		slices.Sort(paths)
		fx.must(fx.remove("trash", paths...))
		if live := fx.h.LiveItems(name + "/"); len(live) != 0 {
			t.Fatalf("still stored: %v", live)
		}
		// The later deletion holds the layer; its purge by hand is refused by nothing, though the first one still names it.
		fx.must(fx.h.Purge(t.Context(), nil, TagPath(name, "2")))
		refused(t, fx.h.Restore(t.Context(), nil, TagPath(name, "1")), "restore it from the trash can first")
	})
}

// TestR_OLL_005_APermanentRemovalLeavesWhatADeletionInTheTrashNeeds: with the trash can switched off a deletion is permanent. It leaves the rows
// of a model whose earlier deletion lies in the trash can, with the files they name, and it leaves the rows of a model of its own when the
// copy a list named goes.
func TestR_OLL_005_APermanentRemovalLeavesWhatADeletionInTheTrashNeeds(t *testing.T) {
	const name = "team/llama"
	cfg, layers := model("x")
	child := manifestOf(cfg, layers)
	t.Run("the model again", func(t *testing.T) {
		fx := newFixture(t)
		fx.must(pushModel(name, "1", "x")(fx.h))
		fx.must(fx.remove("trash", TagPath(name, "1")))
		fx.must(pushModel(name, "2", "x")(fx.h))
		putBlobs(fx.h, name, blob{data: child}) // a copy no list names changes nothing
		fx.must(fx.remove("delete", TagPath(name, "2")))
		if fx.live(ManifestPath(name, digest(child))) || !slices.Equal(fx.twin.rowsOf(name), []string{digest(child)}) {
			t.Errorf("rows %v, want the trashed model's, and its second manifest gone", fx.twin.rowsOf(name))
		}
		if !fx.live(BlobPath(name, layers[0].digest())) {
			t.Error("the removal took a layer the trashed model names")
		}
	})
	t.Run("the copy a list named", func(t *testing.T) {
		fx := newFixture(t)
		fx.must(pushModel(name, "1", "x")(fx.h))
		putBlobs(fx.h, name, blob{data: child})
		fx.must(fx.remove("trash", TagPath(name, "1")))
		fx.must(fx.remove("delete", BlobPath(name, digest(child))))
		if got := fx.twin.rowsOf(name); !slices.Equal(got, []string{digest(child)}) {
			t.Errorf("rows %v, want the trashed model's", got)
		}
		fx.must(fx.h.Restore(t.Context(), nil, TagPath(name, "1")))
	})
}

// TestR_OLL_005_APushWritesTheRowAStoredModelLost: a push of a model or a list whose manifest is stored without its row, or whose child's row
// is gone, writes the row, by the tag it has, by a new tag and by digest. The stored file is what the push sends, so the commit changes no
// item and runs no hook: without the row written beside it the push answered 201 and the sweep still saw files no manifest names.
func TestR_OLL_005_APushWritesTheRowAStoredModelLost(t *testing.T) {
	const name = "team/llama"
	cfg, layers := model("x")
	child := manifestOf(cfg, layers)
	list := listOf(child)
	for _, c := range []struct {
		what, mediaType string
		body            []byte
		push            func(h *formattest.Host) error
		lost            string
		rows            []string
	}{
		{"a model", TypeModel, child, pushModel(name, "1", "x"), digest(child), []string{digest(child)}},
		{"a list", TypeList, list, pushList(name, "1", "x"), digest(list), []string{digest(list), digest(child)}},
		{"a list's child", TypeList, list, pushList(name, "1", "x"), digest(child), []string{digest(list), digest(child)}},
	} {
		for _, ref := range []string{"1", "2", "digest"} {
			t.Run(c.what+" by "+ref, func(t *testing.T) {
				fx := newFixture(t)
				if ref == "digest" {
					ref = digest(c.body)
				}
				fx.must(c.push(fx.h))
				fx.must(fx.twin.RemoveManifest(t.Context(), nil, fx.h.Ref().ID, name, mustDigest(t, c.lost)))
				fx.push(name, ref, c.mediaType, c.body, http.StatusCreated)
				if got := fx.twin.rowsOf(name); !slices.Equal(got, sortedText(c.rows...)) {
					t.Fatalf("rows %v after the push, want %v", got, c.rows)
				}
				if refs, err := fx.twin.References(t.Context(), nil, fx.h.Ref().ID, name, mustDigest(t, digest(child))); err != nil || len(refs) != 3 {
					t.Errorf("the model's row names %d files (%v), want its configuration and two layers", len(refs), err)
				}
			})
		}
	}
}
