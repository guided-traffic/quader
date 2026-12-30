package ollama

import (
	"bytes"
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// tagReader is a repository of the class that holds the manifest doc of team/llama under the tag 3b, read by a caller who may read its
// artifacts or, refused, its metadata alone: a local one that was pushed the manifest and the blobs, a remote one whose upstream has them.
func tagReader(t *testing.T, class formats.Class, refused bool, doc []byte, blobs ...blob) *formattest.Host {
	t.Helper()
	const name = "team/llama"
	if class == formats.Local {
		o := hostOptions()
		o.RefuseArtifacts = refused
		h := formattest.NewHost(New(), o)
		fx := &fixture{t: t, h: h, twin: bind(h), up: h.Uploads().(*memSessions)}
		putBlobs(h, name, blobs...)
		fx.push(name, "3b", TypeModel, doc, http.StatusCreated)
		return h
	}
	up := &formattest.MemRemote{Docs: map[string][]byte{TagPath(name, "3b"): doc}, Artifacts: map[string][]byte{ManifestPath(name, digest(doc)): doc}}
	for _, b := range blobs {
		up.Artifacts[BlobPath(name, b.digest())] = b.data
	}
	h := formattest.NewHost(New(), formattest.HostOptions{Class: class, Remote: up, Data: newTwin(), Resolver: proceedResolver{}, RefuseArtifacts: refused})
	bind(h)
	h.PutItem(ManifestPath(name, digest(doc)), TypeModel, doc)
	return h
}

// TestR_OLL_003_AReaderOfMetadataReadsAManifestByItsTagAndPullsNothing: a caller refused the model's content gets the manifest of a tag by
// GET and HEAD from a local and a remote repository, which counts no download, and is refused the same manifest by its digest; a caller who
// may pull gets both, and a remote's GET of the tag is counted once (R-OLL-003, R-OLL-016, R-STOR-015). Kit, milliseconds; a model of a few
// bytes.
func TestR_OLL_003_AReaderOfMetadataReadsAManifestByItsTagAndPullsNothing(t *testing.T) {
	cfg, layers := model("3b")
	doc := manifestOf(cfg, layers)
	for _, class := range []formats.Class{formats.Local, formats.Remote} {
		for _, refused := range []bool{false, true} {
			h := tagReader(t, class, refused, doc, append(layers, cfg)...)
			get := func(method, path string) (int, []byte) {
				r, err := h.Serve(context.Background(), method, "v2/team/llama/"+path, nil, false)
				if err != nil {
					t.Fatal(err)
				}
				return r.Code, r.Body.Bytes()
			}
			for _, method := range []string{http.MethodHead, http.MethodGet} {
				if code, body := get(method, "manifests/3b"); code != http.StatusOK || method == http.MethodGet && !bytes.Equal(body, doc) {
					t.Errorf("%s, artifacts refused %v, %s of the tag: %d %s", class, refused, method, code, body)
				}
			}
			want, counted := http.StatusOK, 0
			if refused {
				want = http.StatusNotFound
			} else if class == formats.Remote {
				counted = 1
			}
			if got := h.RecordedDownloads(); len(got) != counted {
				t.Errorf("%s, artifacts refused %v: the tag's reads counted %v, want %d", class, refused, got, counted)
			}
			for _, path := range []string{"manifests/" + digest(doc), "blobs/" + cfg.digest()} {
				if code, _ := get(http.MethodGet, path); code != want {
					t.Errorf("%s, artifacts refused %v, %s: %d, want %d", class, refused, path, code, want)
				}
			}
		}
	}
}
