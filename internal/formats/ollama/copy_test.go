package ollama

import (
	"crypto/sha256"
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
// folded, and one outside the grammar is refused with invalid_name or invalid_version. A withheld child is refused with
// ollama_manifest_unknown; a remote's tag whose layers its cache does not hold is refused item by item with ollama_not_cached (Q-OLL-62);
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

	fx.twin.withhold(name, sha256.Sum256(child))
	got, err = fx.closureOf(local, name, "latest", name, "latest")
	if err != nil {
		t.Fatal(err)
	}
	if r := refusals(got); len(r) != 1 || r[BlobPath(name, digest(child))] != errs.CodeOllamaManifestUnknown {
		t.Errorf("a withheld child: the refusals %v", r)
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
