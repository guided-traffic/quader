package ollama

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

// push sends a manifest and fails the test on any answer but want.
func (fx *fixture) push(name, ref, mediaType string, body []byte, want int) string {
	fx.t.Helper()
	r, err := pushManifest(fx.h, name, ref, mediaType, body)
	if err != nil {
		fx.t.Fatal(err)
	}
	if r.Code != want {
		fx.t.Fatalf("PUT %s/manifests/%s: %d %s, want %d", name, ref, r.Code, r.Body, want)
	}
	return r.Body.String()
}

// TestR_OLL_009_AModelWhoseLayerIsMissingIsRefused: every config and layer must be stored under the name; the answer names the first one
// missing and stores nothing.
func TestR_OLL_009_AModelWhoseLayerIsMissingIsRefused(t *testing.T) {
	fx := newFixture(t)
	cfg, layers := model("m")
	putBlobs(fx.h, "team/llama", cfg, layers[1])
	body := fx.push("team/llama", "1b", TypeModel, manifestOf(cfg, layers), http.StatusBadRequest)
	if !strings.Contains(body, codeManifestBlobUnknown) || !strings.Contains(body, layers[0].digest()) {
		t.Fatalf("refusal %s", body)
	}
	if got := fx.h.LiveItems("team/llama/_tags/"); len(got) != 0 {
		t.Fatalf("a tag was stored: %v", got)
	}
}

// TestR_OLL_009_AListNeedsEachChildAndItsLayers: a list whose child is not stored, or whose child names a layer the name does not hold,
// is refused naming the child; a list of two stored children is stored with a child reference each and each child's row with its own
// blobs (Q-OLL-8). A child is no version: the list's tag is.
func TestR_OLL_009_AListNeedsEachChildAndItsLayers(t *testing.T) {
	fx := newFixture(t)
	const name = "team/llama"
	cfgA, layersA := model("a")
	cfgB, layersB := model("b")
	a, b := manifestOf(cfgA, layersA), manifestOf(cfgB, layersB)
	putBlobs(fx.h, name, cfgA, layersA[0], layersA[1], blob{data: a})
	body := fx.push(name, "latest", TypeList, listOf(a, b), http.StatusBadRequest)
	if !strings.Contains(body, codeManifestBlobUnknown) || !strings.Contains(body, digest(b)) {
		t.Fatalf("a missing child: %s", body)
	}
	putBlobs(fx.h, name, blob{data: b}, cfgB, layersB[1])
	body = fx.push(name, "latest", TypeList, listOf(a, b), http.StatusBadRequest)
	if !strings.Contains(body, codeManifestBlobUnknown) || !strings.Contains(body, layersB[0].digest()) {
		t.Fatalf("a child's missing layer: %s", body)
	}
	putBlobs(fx.h, name, layersB[0])
	fx.push(name, "latest", TypeList, listOf(a, b), http.StatusCreated)
	list := digest(listOf(a, b))
	if got, want := fx.twin.rowsOf(name), sortedText(list, digest(a), digest(b)); !slices.Equal(got, want) {
		t.Fatalf("rows %v, want the list's and both children's %v", got, want)
	}
	refs, _ := fx.twin.References(t.Context(), nil, 0, name, mustDigest(t, list))
	if len(refs) != 2 || refs[0].Kind != rows.KindChild || refs[0].Runner != "llamarunner" || refs[1].Format != "gguf" {
		t.Fatalf("the list's references %+v", refs)
	}
	childRefs, _ := fx.twin.References(t.Context(), nil, 0, name, mustDigest(t, digest(b)))
	if len(childRefs) != 3 || childRefs[0].Kind != rows.KindBlob {
		t.Fatalf("the child's references %+v", childRefs)
	}
	vs, _, _ := fx.h.Packages().Versions(t.Context(), fx.h.Ref(), name)
	if len(vs) != 1 || vs[0].Version != "latest" {
		t.Fatalf("versions %+v, want the list's tag alone", vs)
	}
}

// TestR_OLL_009_APushedTagRecordsItsPublishAndAMovedTagNeedsOverwrite: a new tag records package.published once with the claim of the
// first version; pushing it again with other content moves it, which asks overwrite and publishes nothing.
func TestR_OLL_009_APushedTagRecordsItsPublishAndAMovedTagNeedsOverwrite(t *testing.T) {
	fx := newFixture(t)
	if err := pushModel("team/llama", "1b", "one")(fx.h); err != nil {
		t.Fatal(err)
	}
	if err := pushModel("team/llama", "1b", "two")(fx.h); err != nil {
		t.Fatal(err)
	}
	if len(fx.twin.published) != 1 || fx.twin.published[0].Version != "1b" || fx.twin.published[0].Name != "team/llama" {
		t.Fatalf("published %+v", fx.twin.published)
	}
	overwrite := false
	for _, a := range fx.h.Authorizations() {
		if strings.HasSuffix(a.Target.Path, "/_tags/1b") && slices.Contains(a.Target.Actions, "overwrite") {
			overwrite = true
		}
	}
	if !overwrite {
		t.Fatal("the moved tag asked no overwrite")
	}
}

// TestR_OLL_005_RemovingTheLastTagRemovesTheModelAndKeepsASharedBlob: a push writes the manifest's row and one reference per blob; the
// removal of its last tag removes the manifest, its row and the blobs no other manifest of the name names, and keeps the one another
// model shares.
func TestR_OLL_005_RemovingTheLastTagRemovesTheModelAndKeepsASharedBlob(t *testing.T) {
	fx := newFixture(t)
	const name = "team/llama"
	cfg, layers := model("x")
	shared := layers[0]
	cfg2 := blob{cfg.mediaType, []byte(`{"other":true}`)}
	putBlobs(fx.h, name, cfg, cfg2, layers[0], layers[1])
	first, second := manifestOf(cfg, layers), manifestOf(cfg2, []blob{shared})
	fx.push(name, "1b", TypeModel, first, http.StatusCreated)
	fx.push(name, "2b", TypeModel, second, http.StatusCreated)
	refs, _ := fx.twin.References(t.Context(), nil, 0, name, mustDigest(t, digest(first)))
	if len(refs) != 3 {
		t.Fatalf("references %+v, want the config and two layers", refs)
	}
	rq, err := fx.h.NewRequest(t.Context(), http.MethodGet, "v2/team/llama/manifests/1b", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := fx.h.Remove(t.Context(), rq, "delete", TagPath(name, "1b")); err != nil {
		t.Fatal(err)
	}
	live := fx.h.LiveItems(name + "/")
	for _, gone := range []string{ManifestPath(name, digest(first)), BlobPath(name, cfg.digest()), BlobPath(name, layers[1].digest())} {
		if _, ok := live[gone]; ok {
			t.Errorf("%s is still stored", gone)
		}
	}
	for _, kept := range []string{BlobPath(name, shared.digest()), BlobPath(name, cfg2.digest()), TagPath(name, "2b")} {
		if _, ok := live[kept]; !ok {
			t.Errorf("%s was removed", kept)
		}
	}
	if got := fx.twin.rowsOf(name); !slices.Equal(got, []string{digest(second)}) {
		t.Errorf("rows %v, want the second model's alone", got)
	}
	// A blob a kept manifest names cannot be removed on its own.
	if err := fx.h.Remove(t.Context(), rq, "delete", BlobPath(name, shared.digest())); err == nil || !strings.Contains(err.Error(), "cannot be deleted") {
		t.Fatalf("removing a referenced blob: %v", err)
	}
}

// TestR_OLL_005_RemovingAListTakesItsChildrenAndTheirBlobs: the removal of a list's last tag removes the list, each child no other
// manifest names, the child's row and the blobs only the child named (Q-OLL-8).
func TestR_OLL_005_RemovingAListTakesItsChildrenAndTheirBlobs(t *testing.T) {
	fx := newFixture(t)
	const name = "team/llama"
	cfg, layers := model("child")
	child := manifestOf(cfg, layers)
	putBlobs(fx.h, name, cfg, layers[0], layers[1], blob{data: child})
	fx.push(name, "latest", TypeList, listOf(child), http.StatusCreated)
	rq, err := fx.h.NewRequest(t.Context(), http.MethodGet, "v2/team/llama/manifests/latest", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := fx.h.Remove(t.Context(), rq, "delete", TagPath(name, "latest")); err != nil {
		t.Fatal(err)
	}
	if live := fx.h.LiveItems(name + "/"); len(live) != 0 {
		t.Errorf("still stored: %v", live)
	}
	if got := fx.twin.rowsOf(name); len(got) != 0 {
		t.Errorf("rows %v", got)
	}
}

// TestR_OLL_005_RemovingANameTakesAListWithItsChildren: the delete of a name's folder holds the list, the children stored as its blobs and
// their layers at once, and takes them all, also when it reaches the hook in events of a part of the files each. A child that a tag of its
// own keeps refuses the removal of its layer. Unit, milliseconds, two models of a few bytes in memory.
func TestR_OLL_005_RemovingANameTakesAListWithItsChildren(t *testing.T) {
	const name = "team/llama"
	setup := func(t *testing.T) (*fixture, []string, blob) {
		fx := newFixture(t)
		if err := pushList(name, "latest", "x")(fx.h); err != nil {
			t.Fatal(err)
		}
		var paths []string
		for p := range fx.h.LiveItems(name + "/") {
			paths = append(paths, p)
		}
		slices.Sort(paths)
		_, layers := model("x")
		return fx, paths, layers[0]
	}
	t.Run("at once", func(t *testing.T) {
		fx, paths, _ := setup(t)
		if err := fx.h.Remove(t.Context(), nil, "delete", paths...); err != nil {
			t.Fatal(err)
		}
		if live := fx.h.LiveItems(name + "/"); len(live) != 0 {
			t.Errorf("still stored: %v", live)
		}
		if got := fx.twin.rowsOf(name); len(got) != 0 {
			t.Errorf("rows %v", got)
		}
	})
	t.Run("in parts", func(t *testing.T) {
		fx, paths, layer := setup(t)
		var taken []string
		err := fx.h.Write(t.Context(), nil, func(tx formats.Tx, w formats.PackageWriter) error {
			return New().OnItemsRemoved(t.Context(), tx, formats.ItemsEvent{
				Repo: fx.h.Ref(), Items: []formats.RemovedItem{{Item: formats.ItemRef{Repo: fx.h.Ref(), Path: BlobPath(name, layer.digest())}}}, Reason: "delete",
				Packages: w, Data: fx.twin, Cascade: func(_ context.Context, p ...string) error { taken = append(taken, p...); return nil },
				InScope: func(_ context.Context, p string) (bool, error) { return slices.Contains(paths, p), nil },
			})
		})
		if cfg, layers := model("x"); err != nil || !slices.Equal(taken, []string{BlobPath(name, digest(manifestOf(cfg, layers)))}) {
			t.Errorf("the part with the layer takes %v (%v), want the child that names it", taken, err)
		}
	})
	t.Run("a tagged child stays", func(t *testing.T) {
		fx, paths, _ := setup(t)
		if err := pushModel(name, "1b", "x")(fx.h); err != nil {
			t.Fatal(err)
		}
		if err := fx.h.Remove(t.Context(), nil, "delete", paths...); err == nil || !strings.Contains(err.Error(), "cannot be deleted") {
			t.Fatalf("the removal of the layers of a tagged model: %v", err)
		}
	})
}

func mustDigest(t *testing.T, s string) [32]byte {
	t.Helper()
	d, ok := ParseDigest(s)
	if !ok {
		t.Fatalf("%q is no digest", s)
	}
	return d
}

func sortedText(ds ...string) []string {
	out := slices.Clone(ds)
	slices.Sort(out)
	return out
}
