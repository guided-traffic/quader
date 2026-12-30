package oci

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// tagReader is a repository of the class that holds the manifest doc of the image app under the tag 1, read by a caller who may read its
// artifacts or, refused, its metadata alone: a local one that was pushed the manifest and the blobs, a remote one whose upstream has them.
func tagReader(t *testing.T, class formats.Class, refused bool, doc []byte, blobs ...[]byte) *fixture {
	t.Helper()
	o := formattest.HostOptions{RefuseArtifacts: refused}
	if class == formats.Local {
		fx := newFixture(t, o)
		for _, b := range blobs {
			fx.blob("app", b)
		}
		fx.wantStatus(fx.put("app/manifests/1", doc, ctImage), http.StatusCreated, "")
		return fx
	}
	up := &formattest.MemRemote{Docs: map[string][]byte{TagPath("app", "1"): doc}, Artifacts: map[string][]byte{ManifestPath("app", sha(doc)): doc}}
	for _, b := range blobs {
		up.Artifacts[BlobPath("app", sha(b))] = b
	}
	tw := newTwin()
	o.Class, o.Remote, o.Data, o.Resolver = class, up, tw, proceedResolver{}
	h := formattest.NewHost(New(), o)
	tw.host = h
	h.PutItem(ManifestPath("app", sha(doc)), ctImage, doc)
	return &fixture{t: t, f: New(), h: h, twin: tw}
}

// TestR_OCI_009_AReaderOfMetadataReadsAManifestByItsTagAndPullsNothing: a caller refused the image's content gets the manifest of a tag by
// GET and HEAD from a local and a remote repository, which counts no download, and is refused the same manifest by its digest; a caller who
// may pull gets both, and a remote's GET of the tag is counted once (R-OCI-009, Q-OCI-222, R-STOR-015). Kit, milliseconds; an image of a
// few bytes.
func TestR_OCI_009_AReaderOfMetadataReadsAManifestByItsTagAndPullsNothing(t *testing.T) {
	cfg, layer := []byte(`{"os":"linux"}`), []byte("layer")
	doc := imageManifestBytes(sha(cfg), sha(layer))
	for _, class := range []formats.Class{formats.Local, formats.Remote} {
		for _, refused := range []bool{false, true} {
			fx := tagReader(t, class, refused, doc, cfg, layer)
			for _, method := range []string{http.MethodHead, http.MethodGet} {
				r := fx.request(method, "app/manifests/1", nil, "")
				if r.Code != http.StatusOK || r.Header().Get("Docker-Content-Digest") != sha(doc) || method == http.MethodGet && !bytes.Equal(r.Body.Bytes(), doc) {
					t.Errorf("%s, artifacts refused %v, %s of the tag: %d %s", class, refused, method, r.Code, r.Body)
				}
			}
			want, counted := http.StatusOK, 0
			if refused {
				want = http.StatusNotFound
			} else if class == formats.Remote {
				counted = 1
			}
			if got := fx.h.RecordedDownloads(); len(got) != counted {
				t.Errorf("%s, artifacts refused %v: the tag's reads counted %v, want %d", class, refused, got, counted)
			}
			for _, path := range []string{"app/manifests/" + sha(doc), "app/blobs/" + sha(cfg)} {
				if r := fx.get(path); r.Code != want {
					t.Errorf("%s, artifacts refused %v, %s: %d, want %d", class, refused, path, r.Code, want)
				}
			}
		}
	}
}
