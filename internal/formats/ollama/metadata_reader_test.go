package ollama

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// tagReader is a repository of the class that holds the manifest doc of team/llama under the tag 3b, read by a caller who may read its
// artifacts or, refused, its metadata alone: a local one that was pushed the manifest and the blobs, a remote one whose upstream has them, or
// a virtual one with that remote as its member.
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
	o := formattest.HostOptions{Class: class, Remote: up, Data: newTwin(), Resolver: proceedResolver{}, RefuseArtifacts: refused}
	member := repository.Repository{ID: "2", Name: qname.Repo{Project: "team", Key: "hub"}, Class: repository.Remote, Format: string(ID), Lifecycle: "active"}
	if class == formats.Virtual {
		o.Resolver = remoteMemberResolver{member: formats.RepoRef{ID: 2, Name: member.Name, Class: formats.Remote, Format: ID}}
	}
	h := formattest.NewHost(New(), o)
	bind(h)
	if class == formats.Virtual {
		*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{member}, nil, 60)
	}
	h.PutItem(ManifestPath(name, digest(doc)), TypeModel, doc)
	return h
}

// TestR_OLL_003_AReaderOfMetadataReadsAManifestByItsTagAndPullsNothing: a caller refused the model's content gets the manifest of a tag by
// GET and HEAD from a local, a remote and a virtual repository, which counts no download, and is refused the same manifest by its digest; a caller who
// may pull gets both, and the GET of a remote's tag is counted once (R-OLL-003, R-OLL-016, R-STOR-015). Kit, milliseconds; a model of a few
// bytes.
func TestR_OLL_003_AReaderOfMetadataReadsAManifestByItsTagAndPullsNothing(t *testing.T) {
	cfg, layers := model("3b")
	doc := manifestOf(cfg, layers)
	for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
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
			} else if class != formats.Local {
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

// TestR_OLL_003_AManifestThatEmbedsABlobIsReadByWhoMayReadTheBlob: the GET of a tag whose manifest carries the bytes of its config or of a
// layer answers a caller who reads metadata alone as the GET of that blob does, from a local, a remote and a virtual repository; its HEAD, a manifest
// that carries the empty object alone, and every read of a caller who may pull are served (R-OLL-003, Q-OCI-47190). Kit, milliseconds; a
// model of a few bytes.
func TestR_OLL_003_AManifestThatEmbedsABlobIsReadByWhoMayReadTheBlob(t *testing.T) {
	cfg, layers := model("3b")
	embedding := func(b blob, key string, data []byte) []byte {
		d := fmt.Sprintf(`"digest":%q`, b.digest())
		return []byte(strings.Replace(string(manifestOf(cfg, layers)), d, d+fmt.Sprintf(`,%q:%q`, key, base64.StdEncoding.EncodeToString(data)), 1))
	}
	for _, c := range []struct {
		name string
		doc  []byte
		blob *blob
	}{
		{"the config", embedding(cfg, "data", cfg.data), &cfg},
		{"a layer under another spelling", embedding(layers[1], "Data", layers[1].data), &layers[1]},
		{"the empty object", embedding(cfg, "data", []byte("{}")), nil},
	} {
		for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
			for _, refused := range []bool{false, true} {
				h := tagReader(t, class, refused, c.doc, append(layers, cfg)...)
				get := func(method, path string) (int, []byte) {
					r, err := h.Serve(context.Background(), method, "v2/team/llama/"+path, nil, false)
					if err != nil {
						t.Fatal(err)
					}
					return r.Code, r.Body.Bytes()
				}
				if code, _ := get(http.MethodHead, "manifests/3b"); code != http.StatusOK {
					t.Errorf("%s, %s, artifacts refused %v, HEAD: %d", c.name, class, refused, code)
				}
				code, body := get(http.MethodGet, "manifests/3b")
				if !refused || c.blob == nil {
					if code != http.StatusOK || !bytes.Equal(body, c.doc) {
						t.Errorf("%s, %s, artifacts refused %v: %d %s", c.name, class, refused, code, body)
					}
					continue
				}
				if want, _ := get(http.MethodGet, "blobs/"+c.blob.digest()); code != want || want == http.StatusOK || bytes.Contains(body, []byte(c.blob.digest())) {
					t.Errorf("%s, %s, artifacts refused: %d %s, and its blob %d", c.name, class, code, body, want)
				}
			}
		}
	}
}
