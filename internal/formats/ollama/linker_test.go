package ollama

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// listed is a repository whose name m holds the list L of the models a and b under the tag 1 and the model a under the tag a, so that a is
// stored twice, as a manifest and as the list's child; all share the layer base.
type listed struct {
	*fixture
	list, a, b       []byte
	of               map[string][]string // the blobs of a and of b alone
	base             string
	tag1, tagA       string
	pathL, manA      string
	childA, childB   string
	everythingListed []string
}

const lname = "team/m"

func newListed(t *testing.T) *listed {
	t.Helper()
	fx := &listed{fixture: newFixture(t), of: map[string][]string{}}
	base := blob{"application/vnd.ollama.image.params", []byte(`{"stop":["x"]}`)}
	fx.base = BlobPath(lname, base.digest())
	one := func(seed string) []byte {
		cfg, layers := model(seed)
		putBlobs(fx.h, lname, cfg, layers[0], layers[1], base)
		fx.of[seed] = []string{BlobPath(lname, cfg.digest()), BlobPath(lname, layers[0].digest()), BlobPath(lname, layers[1].digest())}
		return manifestOf(cfg, append(layers, base))
	}
	fx.a, fx.b = one("a"), one("b")
	fx.list = listOf(fx.a, fx.b)
	putBlobs(fx.h, lname, blob{data: fx.a}, blob{data: fx.b})
	fx.push(lname, "1", TypeList, fx.list, http.StatusCreated)
	fx.push(lname, "a", TypeModel, fx.a, http.StatusCreated)
	fx.tag1, fx.tagA, fx.pathL, fx.manA = TagPath(lname, "1"), TagPath(lname, "a"), ManifestPath(lname, digest(fx.list)), ManifestPath(lname, digest(fx.a))
	fx.childA, fx.childB = BlobPath(lname, digest(fx.a)), BlobPath(lname, digest(fx.b))
	fx.everythingListed = paths([]string{fx.childA, fx.childB, fx.base}, fx.of["a"], fx.of["b"])
	return fx
}

func paths(of ...[]string) []string {
	out := slices.Concat(of...)
	slices.Sort(out)
	return out
}

// file is the item at the path as the journal names it.
func (fx *listed) file(path string) formats.NamedFile {
	sum := map[string]string{fx.tag1: digest(fx.list), fx.tagA: digest(fx.a)}[path]
	if sum == "" {
		sum = path[strings.LastIndexByte(path, '/')+1:]
	}
	return formats.NamedFile{Path: path, SHA256: strings.TrimPrefix(sum, "sha256:")}
}

// The journal names one file per push (Q-OLL-77): the tag of a push by tag, the manifest of a push by digest, never a blob, a list's
// child included, and never what a commit's lead names. A tag points at its manifest, whose bytes may lie at the path of a list's child
// alone. A list's files are its children and what they name; a child names its layers, the same bytes without a list name nothing. Unit,
// milliseconds, two models of a few bytes in memory.
func TestR_OLL_020_ATagNamesEveryFileOfItsModel(t *testing.T) {
	f, fx := New(), newListed(t)
	for _, c := range []struct {
		path string
		lead bool
		want bool
	}{{fx.tag1, true, true}, {fx.pathL, true, true}, {fx.pathL, false, false}, {fx.childA, true, false}, {TagsPath(lname), true, false}, {"team/m/other", true, false}} {
		if got := f.JournalsStored(c.path, c.lead); got != c.want {
			t.Errorf("JournalsStored(%s, lead %t) = %t", c.path, c.lead, got)
		}
	}
	if to, ok := f.PointsAt(fx.file(fx.tagA)); !ok || to != (formats.PointedFile{NamedFile: fx.file(fx.manA), Twin: fx.childA, MediaType: TypeModel}) {
		t.Errorf("a tag points at %+v, %t", to, ok)
	}
	if to, ok := f.PointsAt(fx.file(fx.manA)); ok {
		t.Errorf("a manifest points at %+v", to)
	}
	named := func(what, from string, want []string) {
		t.Helper()
		got, err := f.NamedBy(t.Context(), nil, fx.twin, fx.h.Ref(), []formats.NamedFile{fx.file(from)})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, x := range got {
			out = append(out, x.Path)
		}
		if slices.Sort(out); !slices.Equal(out, want) {
			t.Errorf("%s names\n%q\nwant\n%q", what, out, want)
		}
	}
	ofA := paths(fx.of["a"], []string{fx.base})
	named("a tag on a list", fx.tag1, paths(fx.everythingListed, []string{fx.pathL}))
	named("a tag on a model", fx.tagA, paths(ofA, []string{fx.manA}))
	named("a list's child", fx.childA, ofA)
	named("a layer", fx.base, nil)
	if err := fx.h.Remove(t.Context(), nil, "trash", fx.tag1); err != nil {
		t.Fatal(err)
	}
	named("a child whose list is in the trash can", fx.childB, nil)
	named("a list in the trash can", fx.pathL, fx.everythingListed)
}

// without is the port of a repository some of whose files a removal took already.
type without struct {
	*twin
	gone map[string]bool
}

func (w without) ExistingItems(ctx context.Context, tx formats.Tx, repoID int64, paths []string) (map[string]int64, error) {
	return w.twin.ExistingItems(ctx, tx, repoID, slices.DeleteFunc(slices.Clone(paths), func(p string) bool { return w.gone[p] }))
}

func (w without) TagsPointingAt(ctx context.Context, tx formats.Tx, repoID int64, name string, d [32]byte) ([]string, error) {
	tags, err := w.twin.TagsPointingAt(ctx, tx, repoID, name, d)
	return slices.DeleteFunc(tags, func(tag string) bool { return w.gone[TagPath(name, tag)] }), err
}

// What a backup's replay removes is refused by nothing and takes only what the restored database holds above it (Q-OLL-78): a blob the
// served manifests that name it, a manifest its tags, and the layers no served manifest names any more (b, whose list goes with a's layer, is
// served no more); never a list's children, which the journal names when the source removed them. A model that goes as a manifest and stays as a list's child keeps its layers. Unit,
// milliseconds, two models of a few bytes in memory.
func TestR_OLL_020_AReplayedRemovalTakesWhatNamesTheFileAndTheLayersItLeavesUnnamed(t *testing.T) {
	for name, c := range map[string]struct {
		remove func(fx *listed) []string
		want   func(fx *listed) []string
	}{
		"a list": {
			func(fx *listed) []string { return []string{fx.pathL} },
			func(fx *listed) []string { return []string{fx.tag1, fx.pathL} },
		},
		"a list with its children, one of them a tagged model": {
			func(fx *listed) []string { return []string{fx.tag1, fx.pathL, fx.childA, fx.childB} },
			func(fx *listed) []string { return paths([]string{fx.tag1, fx.pathL, fx.childA, fx.childB}, fx.of["b"]) },
		},
		"a tagged model a list names": {
			func(fx *listed) []string { return []string{fx.manA} },
			func(fx *listed) []string { return []string{fx.tagA, fx.manA} },
		},
		"a layer of a model that is stored twice": {
			func(fx *listed) []string { return fx.of["a"][:1] },
			func(fx *listed) []string {
				return paths([]string{fx.tag1, fx.pathL, fx.tagA, fx.manA, fx.childA, fx.base}, fx.of["a"])
			},
		},
		"a blob nothing names": {
			func(fx *listed) []string {
				putBlobs(fx.h, lname, blob{data: []byte("loose")})
				return []string{BlobPath(lname, digest([]byte("loose")))}
			},
			func(*listed) []string { return []string{BlobPath(lname, digest([]byte("loose")))} },
		},
	} {
		fx := newListed(t)
		remove := c.remove(fx)
		st := without{fx.twin, map[string]bool{}}
		live := fx.h.LiveItems("")
		var replay func(tx formats.Tx, w formats.PackageWriter, paths []string) error
		replay = func(tx formats.Tx, w formats.PackageWriter, paths []string) error {
			var items []formats.RemovedItem
			for _, p := range paths {
				if d, ok := live[p]; ok && !st.gone[p] {
					st.gone[p] = true
					items = append(items, formats.RemovedItem{Item: formats.ItemRef{Repo: fx.h.Ref(), Path: p}, SHA256: d[:]})
				}
			}
			if len(items) == 0 {
				return nil
			}
			return New().OnItemsRemoved(t.Context(), tx, formats.ItemsEvent{
				Repo: fx.h.Ref(), Items: items, Reason: "trash", Replay: true, Packages: w, Data: st,
				Cascade: func(_ context.Context, p ...string) error { return replay(tx, w, p) },
			})
		}
		if err := fx.h.Write(t.Context(), nil, func(tx formats.Tx, w formats.PackageWriter) error { return replay(tx, w, remove) }); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got, want := paths(slices.Collect(maps.Keys(st.gone))), paths(c.want(fx)); !slices.Equal(got, want) {
			t.Errorf("%s takes\n%q\nwant\n%q", name, got, want)
		}
	}
}

// A replayed tag gets its version again and publishes nothing (Q-OLL-77), and the manifest of a model the repository holds as a list's
// child is stored for it (Q-ARCH-1539). A tag on a manifest that is not stored, and a model the name does not record, are refused. Unit,
// milliseconds, two models of a few bytes in memory.
func TestR_OLL_020_AReplayedTagGetsItsVersionAndPublishesNothing(t *testing.T) {
	fx := newListed(t)
	published := len(fx.twin.published)
	replay := func(path string, body []byte) error {
		item := fx.h.PutItem(path, TypeModel, body)
		d := mustDigest(t, digest(body))
		return fx.h.Write(t.Context(), nil, func(tx formats.Tx, w formats.PackageWriter) error {
			return New().OnCommit(t.Context(), tx, formats.CommitEvent{
				Origin: formats.OriginUpload, Repo: fx.h.Ref(), Item: item, Path: formats.Path{Path: path}, Digests: formats.Digests{SHA256: d[:]},
				Replay: true, Packages: w, Data: fx.twin,
			})
		})
	}
	if err := replay(TagPath(lname, "b"), fx.b); err == nil {
		t.Error("a tag on a manifest that is not stored was linked")
	}
	if err := replay(ManifestPath(lname, digest(fx.b)), fx.b); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second replay finds the version
		if err := replay(TagPath(lname, "b"), fx.b); err != nil {
			t.Fatal(err)
		}
	}
	vs, _, _ := fx.h.Packages().Versions(t.Context(), fx.h.Ref(), lname)
	if len(vs) != 3 || len(fx.twin.published) != published {
		t.Errorf("versions %+v, %d published, want the tags 1, a and b and nothing published", vs, len(fx.twin.published)-published)
	}
	cfg, layers := model("unknown")
	if err := replay(ManifestPath(lname, digest(manifestOf(cfg, layers))), manifestOf(cfg, layers)); err == nil {
		t.Error("a model the name does not record was stored")
	}
}

// A restore from the trash can that would serve a model without a layer is refused with the missing file, and brings the model back once
// the layer is there (Q-OLL-79). Unit, milliseconds, a model of a few bytes in memory.
func TestR_OLL_020_ARestoredModelNeedsEveryFileItNames(t *testing.T) {
	fx := newFixture(t)
	const name = "team/llama"
	if err := pushModel(name, "1", "x")(fx.h); err != nil {
		t.Fatal(err)
	}
	_, layers := model("x")
	if err := fx.h.Remove(t.Context(), nil, "trash", TagPath(name, "1")); err != nil {
		t.Fatal(err)
	}
	lone := BlobPath(name, layers[0].digest())
	file := func(p string) formats.RemovedItem {
		cfg, _ := model("x")
		d := mustDigest(t, digest(manifestOf(cfg, layers)))
		return formats.RemovedItem{Item: formats.ItemRef{Repo: fx.h.Ref(), Path: p}, SHA256: d[:]}
	}
	restored := func() error {
		return fx.h.Write(t.Context(), nil, func(tx formats.Tx, w formats.PackageWriter) error {
			return New().OnItemsRestored(t.Context(), tx, formats.ItemsEvent{
				Repo: fx.h.Ref(), Items: []formats.RemovedItem{file(TagPath(name, "1"))}, Reason: "restore", Packages: w, Data: fx.twin,
			})
		})
	}
	cfg, _ := model("x")
	putBlobs(fx.h, name, cfg, layers[1])
	fx.h.PutItem(ManifestPath(name, digest(manifestOf(cfg, layers))), TypeModel, manifestOf(cfg, layers))
	if err := restored(); !hasCode(err, errs.CodeOllamaManifestBlobUnknown) || !strings.Contains(err.Error(), lone) {
		t.Fatalf("a restore without a layer: %v", err)
	}
	putBlobs(fx.h, name, layers[0])
	if err := restored(); err != nil {
		t.Fatal(err)
	}
}
