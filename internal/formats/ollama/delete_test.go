package ollama

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// get answers GET of a path below v2/ with its status and its body.
func (fx *fixture) get(path string) (int, string) {
	fx.t.Helper()
	r, err := fx.h.Serve(context.Background(), http.MethodGet, "v2/"+path, nil, false)
	if err != nil {
		fx.t.Fatal(err)
	}
	return r.Code, r.Body.String()
}

// TestR_OLL_020_ARemovalJournalsEveryManifestWhoseRowGoes: removing a model's last tag journals ollama.manifest.deleted for the model with
// the number of items its cascade removed; removing a list's tag journals the list and the child only it named; a removal into the trash
// takes the model with its tag, drops no row and journals the model (storage.md Q-STOR-760), and its restore brings the model back
// and journals ollama.manifest.restored for it (R-STOR-023). Unit tier on the kit's memory
// host, blobs of a few bytes.
func TestR_OLL_020_ARemovalJournalsEveryManifestWhoseRowGoes(t *testing.T) {
	fx := newFixture(t)
	const name = "team/llama"
	if err := pushModel(name, "1b", "model")(fx.h); err != nil {
		t.Fatal(err)
	}
	cfg, layers := model("child")
	child := manifestOf(cfg, layers)
	putBlobs(fx.h, name, cfg, layers[0], layers[1], blob{data: child})
	fx.push(name, "latest", TypeList, listOf(child), http.StatusCreated)
	rq, err := fx.h.NewRequest(t.Context(), http.MethodGet, "v2/"+name+"/manifests/1b", nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := fx.h.Remove(t.Context(), rq, "trash", TagPath(name, "1b")); err != nil {
		t.Fatal(err)
	}
	if len(fx.twin.deleted) != 1 || fx.twin.deleted[0].Name != name {
		t.Fatalf("a removal into the trash journaled %+v, want the model", fx.twin.deleted)
	}
	fx.twin.deleted = nil
	cfgM, layersM := model("model")
	if code, _ := fx.get(name + "/manifests/" + digest(manifestOf(cfgM, layersM))); code != http.StatusNotFound {
		t.Fatalf("the trashed tag's model answers %d, want 404: it goes to the trash with its last tag", code)
	}
	if err := fx.h.Restore(t.Context(), nil, TagPath(name, "1b")); err != nil {
		t.Fatal(err)
	}
	// The restore journals the reversal, so a replay after a backup restore lifts the deletion's mark again (storage.md R-STOR-023).
	if r := fx.twin.restored; len(r) != 1 || r[0].Name != name || DigestText(r[0].Digest) != digest(manifestOf(cfgM, layersM)) {
		t.Fatalf("the restore journaled %+v, want the model", r)
	}

	if err := fx.h.Remove(t.Context(), rq, "delete", ManifestPath(name, digest(manifestOf(cfgM, layersM)))); err != nil {
		t.Fatal(err)
	}
	if len(fx.twin.deleted) != 1 {
		t.Fatalf("events %+v, want the model's", fx.twin.deleted)
	}
	got := fx.twin.deleted[0]
	if DigestText(got.Digest) != digest(manifestOf(cfgM, layersM)) || got.Name != name || got.Deleted != 4 {
		t.Errorf("event %+v, want the model with its restored tag, its config and two layers", got)
	}

	if err := fx.h.Remove(t.Context(), rq, "delete", TagPath(name, "latest")); err != nil {
		t.Fatal(err)
	}
	var journaled []string
	for _, d := range fx.twin.deleted[1:] {
		journaled = append(journaled, DigestText(d.Digest))
	}
	if want := sortedText(digest(listOf(child)), digest(child)); !slices.Equal(sortedText(journaled...), want) {
		t.Errorf("journaled %v, want the list and its child %v", journaled, want)
	}
}

// TestR_OLL_020_AWithheldModelIsServedNowhereAndNotPushedAgain: with a mark on a model, its tag and its manifest answer 404
// MANIFEST_UNKNOWN, a blob only it names 404 BLOB_UNKNOWN, a blob a kept model shares and the kept model's tag stay served, a push of the
// same manifest is 409 DENIED and the package view lists the kept tag alone. Unit tier on the kit's memory host, blobs of a few bytes.
func TestR_OLL_020_AWithheldModelIsServedNowhereAndNotPushedAgain(t *testing.T) {
	fx := newFixture(t)
	const name = "team/llama"
	cfg, layers := model("withheld")
	cfg2 := blob{cfg.mediaType, []byte(`{"kept":true}`)}
	putBlobs(fx.h, name, cfg, cfg2, layers[0], layers[1])
	withheld, kept := manifestOf(cfg, layers), manifestOf(cfg2, layers[:1])
	fx.push(name, "1b", TypeModel, withheld, http.StatusCreated)
	fx.push(name, "2b", TypeModel, kept, http.StatusCreated)
	if code, _ := fx.get(name + "/blobs/" + layers[1].digest()); code != http.StatusOK {
		t.Fatalf("the template before the mark: %d", code)
	}

	fx.twin.withhold(name, mustDigest(t, digest(withheld)))

	for _, c := range []struct {
		what, path string
		want       int
		code       string
	}{
		{"the withheld tag", name + "/manifests/1b", http.StatusNotFound, codeManifestUnknown},
		{"the withheld manifest by digest", name + "/manifests/" + digest(withheld), http.StatusNotFound, codeManifestUnknown},
		{"its config", name + "/blobs/" + cfg.digest(), http.StatusNotFound, codeBlobUnknown},
		{"its template, which only it names", name + "/blobs/" + layers[1].digest(), http.StatusNotFound, codeBlobUnknown},
		{"the layer the kept model shares", name + "/blobs/" + layers[0].digest(), http.StatusOK, ""},
		{"the kept tag", name + "/manifests/2b", http.StatusOK, ""},
	} {
		if code, body := fx.get(c.path); code != c.want || !strings.Contains(body, c.code) {
			t.Errorf("%s: %d %s, want %d %s", c.what, code, body, c.want, c.code)
		}
	}
	if body := fx.push(name, "1b", TypeModel, withheld, http.StatusConflict); !strings.Contains(body, codeDenied) || !strings.Contains(body, digest(withheld)) {
		t.Errorf("the push of the withheld manifest: %s", body)
	}
	if body := fx.push(name, "other", TypeList, listOf(withheld), http.StatusConflict); !strings.Contains(body, codeDenied) {
		t.Errorf("the push of a list that names the withheld model: %s", body)
	}
}

// TestR_OLL_020_APurgeLeavesAModelAPushStoredAgain: a model the trash took and a push stored again before the entry is purged keeps its
// row, its blobs and its tag through the purge of the trashed items, and the purge journals nothing of it (storage.md Q-STOR-744). Unit
// tier on the kit's memory host, blobs of a few bytes.
func TestR_OLL_020_APurgeLeavesAModelAPushStoredAgain(t *testing.T) {
	fx := newFixture(t)
	const name = "team/llama"
	push := pushModel(name, "1b", "model")
	if err := push(fx.h); err != nil {
		t.Fatal(err)
	}
	cfg, layers := model("model")
	d := digest(manifestOf(cfg, layers))
	if err := fx.h.Remove(t.Context(), nil, "trash", ManifestPath(name, d)); err != nil {
		t.Fatal(err)
	}
	if code, _ := fx.get(name + "/manifests/1b"); code != http.StatusNotFound {
		t.Fatalf("the trashed model's tag answers %d, want 404", code)
	}
	if err := push(fx.h); err != nil {
		t.Fatal(err)
	}
	fx.twin.deleted = nil // the trash journaled the model (storage.md Q-STOR-760)
	if err := fx.h.Purge(t.Context(), nil, ManifestPath(name, d), TagPath(name, "1b"), BlobPath(name, digest(cfg.data))); err != nil {
		t.Fatal(err)
	}
	if code, _ := fx.get(name + "/manifests/1b"); code != http.StatusOK {
		t.Errorf("the model pushed again answers %d after the purge, want 200", code)
	}
	if code, _ := fx.get(name + "/blobs/" + digest(layers[0].data)); code != http.StatusOK {
		t.Errorf("a layer of the model pushed again answers %d after the purge, want 200", code)
	}
	if len(fx.twin.deleted) != 0 {
		t.Errorf("the purge journaled %+v", fx.twin.deleted)
	}
}
