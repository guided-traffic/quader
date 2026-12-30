package oci

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// tagReader is a repository of the class that holds the manifest doc of the image app under the tag 1, read by a caller who may read its
// artifacts or, refused, its metadata alone: a local one that was pushed the manifest and the blobs, a remote one whose upstream has them, or
// a virtual one with that remote as its member.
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
	member := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "hub"}, Class: repository.Remote, Format: string(ID), Lifecycle: "active"}
	if class == formats.Virtual {
		o.Resolver = remoteMemberResolver{member: formats.RepoRef{ID: 2, Name: member.Name, Class: formats.Remote, Format: ID}}
	}
	h := formattest.NewHost(New(), o)
	tw.host = h
	if class == formats.Virtual {
		*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{member}, nil, 60)
	}
	h.PutItem(ManifestPath("app", sha(doc)), ctImage, doc)
	return &fixture{t: t, f: New(), h: h, twin: tw}
}

// TestR_OCI_009_AReaderOfMetadataReadsAManifestByItsTagAndPullsNothing: a caller refused the image's content gets the manifest of a tag by
// GET and HEAD from a local, a remote and a virtual repository, which counts no download, and is refused the same manifest by its digest; a caller who
// may pull gets both, and the GET of a remote's tag is counted once (R-OCI-009, Q-OCI-222, R-STOR-015). Kit, milliseconds; an image of a
// few bytes.
func TestR_OCI_009_AReaderOfMetadataReadsAManifestByItsTagAndPullsNothing(t *testing.T) {
	cfg, layer := []byte(`{"os":"linux"}`), []byte("layer")
	doc := imageManifestBytes(sha(cfg), sha(layer))
	for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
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
			} else if class != formats.Local {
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

// embedding is doc with the content of the descriptor of b's digest beside the digest, as the image specification's data member.
func embedding(doc, b []byte) []byte {
	d := fmt.Sprintf(`"digest":%q`, sha(b))
	return []byte(strings.Replace(string(doc), d, d+fmt.Sprintf(`,"data":%q`, base64.StdEncoding.EncodeToString(b)), 1))
}

// TestR_OCI_009_AManifestThatEmbedsABlobIsReadByWhoMayReadTheBlob: the GET of a tag whose manifest embeds a config or a layer answers a
// caller who reads metadata alone as the GET of that blob does, from a local, a remote and a virtual repository; its HEAD, a manifest that embeds the
// empty object alone, and every read of a caller who may pull are served (R-OCI-009, Q-OCI-47190). Kit, milliseconds; an image of a few
// bytes.
func TestR_OCI_009_AManifestThatEmbedsABlobIsReadByWhoMayReadTheBlob(t *testing.T) {
	cfg, layer, empty := []byte(`{"os":"linux"}`), []byte("layer"), []byte("{}")
	sizes.Store(sha(cfg), len(cfg))
	sizes.Store(sha(layer), len(layer))
	sizes.Store(sha(empty), len(empty))
	image := imageManifestBytes(sha(cfg), sha(layer))
	for _, c := range []struct {
		name string
		doc  []byte
		blob []byte
	}{
		{"the config", embedding(image, cfg), cfg},
		{"a layer", embedding(image, layer), layer},
		{"the empty object", embedding(imageManifestBytes(sha(empty), sha(layer)), empty), nil},
	} {
		for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
			for _, refused := range []bool{false, true} {
				fx := tagReader(t, class, refused, c.doc, cfg, layer, empty)
				if r := fx.request(http.MethodHead, "app/manifests/1", nil, ""); r.Code != http.StatusOK {
					t.Errorf("%s, %s, artifacts refused %v, HEAD: %d", c.name, class, refused, r.Code)
				}
				r := fx.get("app/manifests/1")
				if !refused || c.blob == nil {
					if r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), c.doc) {
						t.Errorf("%s, %s, artifacts refused %v: %d %s", c.name, class, refused, r.Code, r.Body)
					}
					continue
				}
				if want := fx.get("app/blobs/" + sha(c.blob)); r.Code != want.Code || want.Code == http.StatusOK || bytes.Contains(r.Body.Bytes(), []byte(`"data"`)) {
					t.Errorf("%s, %s, artifacts refused: %d %s, and its blob %d", c.name, class, r.Code, r.Body, want.Code)
				}
			}
		}
	}
}

// TestR_OCI_024_AReferrerIsListedWithoutItsContent: a descriptor of an upstream's referrers answer that carries its manifest's content is
// listed with everything else it says and without that content, which the client fetches by its digest (R-OCI-024, Q-OCI-47190). Kit,
// milliseconds; one descriptor.
func TestR_OCI_024_AReferrerIsListedWithoutItsContent(t *testing.T) {
	up := &formattest.MemRemote{Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
		return &formats.QueryResult{Body: fmt.Appendf(nil, `{"schemaVersion":2,"manifests":[{"mediaType":%q,"digest":%q,"size":2,"data":"e30=","Data":"e30=","annotations":{"a":"b"}}]}`,
			ctImage, sha([]byte("{}")))}, nil
	}}
	tw := newTwin()
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Remote: up, Data: tw, Resolver: proceedResolver{}})
	tw.host = h
	r := (&fixture{t: t, f: New(), h: h, twin: tw}).get("app/referrers/" + sha([]byte("subject")))
	var got struct{ Manifests []map[string]any }
	if err := json.Unmarshal(r.Body.Bytes(), &got); err != nil || r.Code != http.StatusOK || len(got.Manifests) != 1 {
		t.Fatalf("%d %s (%v)", r.Code, r.Body, err)
	}
	if d := got.Manifests[0]; len(d) != 4 || d["digest"] != sha([]byte("{}")) || d["annotations"] == nil {
		t.Errorf("the descriptor %v, want its media type, digest, size and annotations", d)
	}
}
