package ollama

import (
	"bytes"
	"crypto/sha256"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

// closureOf asks the closure of name:tag copied as toName:toTag in the repository repo of the fixture's host.
func (fx *fixture) closureOf(repo formats.RepoRef, name, tag, toName, toTag string) ([]formats.ClosureItem, error) {
	return New().VersionClosure(fx.t.Context(), fx.h, repo, formats.CopyVersion{Package: name, Version: tag, TargetPackage: toName, TargetVersion: toTag})
}

// refusals are the codes of the closure's refused items by source path.
func refusals(items []formats.ClosureItem) map[string]string {
	out := map[string]string{}
	for _, it := range items {
		if e, ok := errs.As(it.Refusal); ok {
			out[it.Source] = e.Code
		}
	}
	return out
}

// TestR_STOR_119_TheClosureOfAnOllamaTag: a list's tag copied under another name and tag takes the tag, the list, its child stored as a
// blob and the child's config and layers, each at the same place under the target name (Q-OLL-61); the target's name and tag are
// folded, and one outside the grammar is refused with invalid_name or invalid_version. A remote's tag whose layers its cache does not hold is refused item by item with ollama_not_cached (Q-OLL-62);
// a list of more than 4096 manifests is refused whole. Unit tier on the kit's memory host, blobs of a few bytes.
func TestR_STOR_119_TheClosureOfAnOllamaTag(t *testing.T) {
	fx := newFixture(t)
	const name = "team/llama"
	if err := pushList(name, "latest", "child")(fx.h); err != nil {
		t.Fatal(err)
	}
	cfg, layers := model("child")
	child := manifestOf(cfg, layers)
	list := listOf(child)
	local := fx.h.Ref()

	got, err := fx.closureOf(local, name, "latest", "Team/Copy", "V1")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		TagPath(name, "latest"):            TagPath("team/copy", "v1"),
		ManifestPath(name, digest(list)):   ManifestPath("team/copy", digest(list)),
		BlobPath(name, digest(child)):      BlobPath("team/copy", digest(child)),
		BlobPath(name, cfg.digest()):       BlobPath("team/copy", cfg.digest()),
		BlobPath(name, layers[0].digest()): BlobPath("team/copy", layers[0].digest()),
		BlobPath(name, layers[1].digest()): BlobPath("team/copy", layers[1].digest()),
	}
	if len(got) != len(want) {
		t.Fatalf("the closure has %d items, want %d: %+v", len(got), len(want), got)
	}
	for _, it := range got {
		if want[it.Source] != it.Target || it.Refusal != nil {
			t.Errorf("%s lands at %s (%v), want %s", it.Source, it.Target, it.Refusal, want[it.Source])
		}
	}
	for _, c := range []struct{ to, tag, code string }{{"team", "v1", errs.CodeInvalidName}, {"team/copy", "-v1", errs.CodeInvalidVersion}} {
		if _, err := fx.closureOf(local, name, "latest", c.to, c.tag); !hasCode(err, c.code) {
			t.Errorf("the target %s:%s: %v, want %s", c.to, c.tag, err, c.code)
		}
	}

	// A remote's tag: its document and its model's manifest item and row, without the layers no client pulled.
	const cached = "team/cached"
	rcfg, rlayers := model("remote")
	doc := manifestOf(rcfg, rlayers)
	fx.h.PutItem(ManifestPath(cached, digest(doc)), TypeModel, doc)
	fx.h.PutItem(BlobPath(cached, rcfg.digest()), blobContentType, rcfg.data)
	if err := fx.twin.PutManifest(t.Context(), nil, manifestInput(local.ID, cached, mustParse(t, doc, TypeModel))); err != nil {
		t.Fatal(err)
	}
	fx.twin.listTag(-1, cached, "7b", doc)
	remote := local
	remote.Class = formats.Remote
	got, err = fx.closureOf(remote, cached, "7b", cached, "7b")
	if err != nil {
		t.Fatal(err)
	}
	r := refusals(got)
	if len(r) != 2 || r[BlobPath(cached, rlayers[0].digest())] != errs.CodeOllamaNotCached || r[BlobPath(cached, rlayers[1].digest())] != errs.CodeOllamaNotCached {
		t.Errorf("a remote's tag without its layers: the refusals %v", r)
	}
	if !slices.ContainsFunc(got, func(it formats.ClosureItem) bool {
		return it.Source == ManifestPath(cached, digest(doc)) && it.Target == TagPath(cached, "7b") && it.Refusal == nil
	}) {
		t.Errorf("a remote's tag is not linked to the manifest item its document names: %+v", got)
	}

	// A list of 4096 children and itself.
	const wide = "team/wide"
	var big rows.ManifestInput
	big.RepoID, big.Name, big.MediaType = local.ID, wide, TypeList
	big.Digest = sha256.Sum256([]byte("wide"))
	for i := range maxClosureManifests {
		c := sha256.Sum256([]byte{byte(i), byte(i >> 8)})
		big.References = append(big.References, rows.Reference{Target: c, Kind: rows.KindChild})
		if err := fx.twin.PutManifest(t.Context(), nil, rows.ManifestInput{Manifest: rows.Manifest{RepoID: local.ID, Name: wide, Digest: c, MediaType: TypeModel}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := fx.twin.PutManifest(t.Context(), nil, big); err != nil {
		t.Fatal(err)
	}
	fx.h.PutItem(TagPath(wide, "latest"), TypeList, []byte("wide"))
	if _, err := fx.closureOf(local, wide, "latest", wide, "latest"); !hasCode(err, errs.CodeCopyNotSupported) {
		t.Errorf("a list of 4097 manifests: %v, want copy_not_supported", err)
	}
}

// TestR_OLL_009_ACopyCountsWhatAListsModelsName: a list a remote cached was held against no bound of a push, so the copy of its tag counts
// the configs and layers its models name, a file two of them share for each: at the bound it is taken whole, past it it is refused as the
// push of such a list is, and a local source alike. Unit, microseconds; two models that share three files, with a lowered bound.
func TestR_OLL_009_ACopyCountsWhatAListsModelsName(t *testing.T) {
	const name = "team/shared"
	fx := newFixture(t)
	remote := fx.h.Ref()
	remote.Class = formats.Remote
	cfg, layers := model("shared")
	first := manifestOf(cfg, layers)
	second := bytes.Replace(first, []byte("{"), []byte(`{"n":1,`), 1)
	list := listOf(first, second)
	for body, mediaType := range map[string]string{string(first): TypeModel, string(second): TypeModel, string(list): TypeList} {
		if err := fx.twin.PutManifest(t.Context(), nil, manifestInput(remote.ID, name, mustParse(t, []byte(body), mediaType))); err != nil {
			t.Fatal(err)
		}
	}
	fx.twin.listTag(-1, name, "latest", list)
	fx.h.PutItem(TagPath(name, "local"), TypeList, list)
	defer func(b listBounds) { pushBounds = b }(pushBounds)
	for repo, tag := range map[*formats.RepoRef]string{&remote: "latest", new(fx.h.Ref()): "local"} {
		pushBounds.blobs = 6
		if items, err := fx.closureOf(*repo, name, tag, name, "copy"); err != nil || len(items) != 1+3+3 {
			t.Errorf("%s at the bound: %d items, %v; want the tag, three manifests and three files", tag, len(items), err)
		}
		pushBounds.blobs = 5
		items, err := fx.closureOf(*repo, name, tag, name, "copy")
		if err != nil || len(items) != 1 || items[0].Source != TagPath(name, tag) {
			t.Fatalf("%s past the bound: %+v, %v, want the tag alone", tag, items, err)
		}
		e, ok := errs.As(items[0].Refusal)
		if !ok || e.Code != errs.CodeOllamaManifestInvalid || e.Detail != "The models of the list name more than 5 configs and layers together." {
			t.Errorf("%s past the bound: %v, want the refusal of a push", tag, items[0].Refusal)
		}
		if b, _ := errs.BoundOf(items[0].Refusal); b != (errs.Bound{Key: errs.BoundModelLayers, Limit: 5, Value: 6}) {
			t.Errorf("%s past the bound carries %+v", tag, b)
		}
	}
}

// TestR_STOR_119_ATagACopyMovedBelongsToItsVersion: a copy onto a tag the target holds leaves the tag's item with the tag's version, so a
// later deletion of the tag takes the version with it. Unit, milliseconds; two models of a few bytes on the kit's memory host.
func TestR_STOR_119_ATagACopyMovedBelongsToItsVersion(t *testing.T) {
	const name = "team/llama"
	fx := newFixture(t)
	var moved []byte
	for tag, seed := range map[string]string{"stable": "one", "2b": "two"} {
		cfg, layers := model(seed)
		putBlobs(fx.h, name, append(layers, cfg)...)
		m := manifestOf(cfg, layers)
		fx.push(name, tag, TypeModel, m, http.StatusCreated)
		if tag == "2b" {
			moved = m
		}
	}
	sum := sha256.Sum256(moved)
	tag := fx.h.ReplaceByCopy(TagPath(name, "stable"), TypeModel, moved)
	ev := formats.CopyEvent{
		Source: fx.h.Ref(), Target: fx.h.Ref(), Package: name, Version: "2b", TargetPackage: name, TargetVersion: "stable", Data: fx.twin,
		Items: []formats.CopiedItem{{Target: tag, SHA256: sum[:], Size: int64(len(moved))}},
	}
	rq, err := fx.h.NewRequest(t.Context(), http.MethodPut, "v2/"+name+"/manifests/stable", nil)
	fx.must(err)
	fx.must(fx.h.WriteCopy(t.Context(), rq, func(tx formats.Tx, w formats.PackageWriter) error {
		ev.Packages = w
		return New().OnItemsCopied(t.Context(), tx, ev)
	}))
	fx.must(fx.remove("delete", tag.Path))
	var versions []string
	for _, v := range fx.h.StoredVersions() {
		versions = append(versions, v.Version)
	}
	if want := []string{"2b"}; !slices.Equal(versions, want) {
		t.Errorf("the versions after the deletion of the tag %v, want %v", versions, want)
	}
}

func mustParse(t *testing.T, body []byte, mediaType string) *Manifest {
	t.Helper()
	m, err := Parse(body, mediaType)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func hasCode(err error, code string) bool {
	e, ok := errs.As(err)
	return ok && e.Code == code
}
