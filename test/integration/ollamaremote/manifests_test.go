//go:build integration

package ollamaremote

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/ollamastub"
)

// digestOf is the digest of the bytes of an answer.
func digestOf(b []byte) string {
	s := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(s[:])
}

// period is the metadata period of the remote whose tag moves; long enough for the read before the move to be served from the store.
const period = 2 * time.Second

// TestR_OLL_012_ManifestsAndListsByTag: a manifest the upstream labels application/json (the Hugging Face view) is stored with the type
// its document names and served with it, from the store too; a list is served as the upstream sent it, its child is served as a blob
// and recorded as the list's child; and a tag the upstream moves is served as stored within the metadata period and moved after it.
func TestR_OLL_012_ManifestsAndListsByTag(t *testing.T) {
	e := newEnv(t)
	e.remote("hub", e.hub(), nil)
	e.remote("reg", e.registry(), nil)
	e.remote("refusing", e.registry(), nil)
	e.remote("moving", e.registry(), map[string]any{"cache": map[string]any{"metadataTtlSeconds": int(period / time.Second)}})

	t.Run("R-OLL-012 a manifest labelled application/json is stored and served with the type its document names", func(t *testing.T) {
		e := e.at(t)
		want := e.manifest(ollamastub.HubModel, ollamastub.HubDefaultQuant)
		name := strings.ToLower(ollamastub.HubModel)
		for i := range 2 {
			a := e.get("hub", manifestPath(name, strings.ToLower(ollamastub.HubDefaultQuant)))
			if a.Status != http.StatusOK || !bytes.Equal(a.Body, want.Body) || a.Header.Get("Content-Type") != want.MediaType {
				t.Fatalf("read %d: %d %q %s", i+1, a.Status, a.Header.Get("Content-Type"), a.Body)
			}
		}
		got := e.st.Text(`SELECT media_type FROM ollama_manifests WHERE repo_id = $1`, e.repoID(t, project, "hub"))
		if got != want.MediaType {
			t.Fatalf("stored as %q, want %q", got, want.MediaType)
		}
	})

	t.Run("R-OLL-012 a list's child is served as a blob and recorded", func(t *testing.T) {
		e := e.at(t)
		list := e.manifest(ollamastub.ModelList, "latest")
		a := e.get("reg", manifestPath(ollamastub.ModelList, "latest"))
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, list.Body) || a.Header.Get("Content-Type") != ollamastub.MediaList {
			t.Fatalf("list: %d %q %s", a.Status, a.Header.Get("Content-Type"), a.Body)
		}
		if len(list.Children) == 0 {
			t.Fatal("the stub's list has no child")
		}
		child := list.Children[0]
		b := e.get("reg", blobPath(ollamastub.ModelList, child.Digest))
		if b.Status != http.StatusOK || digestOf(b.Body) != child.Digest {
			t.Fatalf("child: %d %s", b.Status, b.Body)
		}
		n := e.st.Number(`SELECT count(*) FROM ollama_references WHERE repo_id = $1 AND kind = 'child' AND encode(target, 'hex') = $2`,
			e.repoID(t, project, "reg"), strings.TrimPrefix(child.Digest, "sha256:"))
		if n != 1 {
			t.Fatalf("the child is recorded %d times", n)
		}
	})

	t.Run("R-OLL-016 a held list tells its formats and the size of both", func(t *testing.T) {
		e := e.at(t)
		list := e.manifest(ollamastub.ModelList, "latest")
		child := func(i int) (blobs int64) {
			var m struct {
				Config ollamastub.Descriptor
				Layers []ollamastub.Descriptor
			}
			if err := json.Unmarshal(e.blob(list.Children[i].Digest), &m); err != nil {
				t.Fatal(err)
			}
			blobs = m.Config.Size
			for _, l := range m.Layers {
				blobs += l.Size
			}
			return blobs
		}
		gguf, mlx := child(0), child(1)
		// Subtests run beside this one, so only what the remote holds already is counted: the tag's list and its first child.
		asked := func() int {
			c := e.stub.Counts()
			return c.Requests("GET", "/v2/"+manifestPath(ollamastub.ModelList, "latest")) + c.Requests("GET", "/v2/"+blobPath(ollamastub.ModelList, list.Children[0].Digest))
		}
		before := asked()
		if before != 2 {
			t.Fatalf("the list and its first child were read %d times before, want once each", before)
		}
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/reg/upstream/package?name="+url.QueryEscape(ollamastub.ModelList), e.admin, nil)
		var p struct {
			Versions []struct {
				Version string
				Size    int64
				Builds  []struct {
					Format string
					Size   int64
				}
			}
		}
		if err := json.Unmarshal(a.Body, &p); a.Status != http.StatusOK || err != nil || len(p.Versions) != 1 {
			t.Fatalf("the lookup: %d %v %s", a.Status, err, a.Body)
		}
		// The first child is recorded, so its size costs no request; the second, which no client pulled yet, is read as Ollama reads it.
		v := p.Versions[0]
		if v.Size != gguf+mlx || len(v.Builds) != 2 || v.Builds[0].Format != "gguf" || v.Builds[0].Size != gguf || v.Builds[1].Format != "mlx" || v.Builds[1].Size != mlx {
			t.Fatalf("%+v, want gguf %d and mlx %d", v, gguf, mlx)
		}
		if n := asked() - before; n != 0 {
			t.Errorf("the lookup asked %d times for what the remote holds", n)
		}
	})

	t.Run("R-REPO-040 a manifest Quader refuses is answered from memory at the second request", func(t *testing.T) {
		e := e.at(t)
		e.stub.SetMode(ollamastub.Mode{Mislabel: []string{ollamastub.ModelSmol}})
		t.Cleanup(func() { e.stub.SetMode(ollamastub.Mode{}) })
		p := manifestPath(ollamastub.ModelSmol, ollamastub.TagSmol)
		before := e.stub.Counts()
		for i := range 2 {
			if a := e.get("refusing", p); a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "was served as") {
				t.Fatalf("read %d: %d %s, want the 502 of a manifest that is not what it was served as", i+1, a.Status, a.Body)
			}
		}
		if n := e.stub.Counts().Requests("GET", "/v2/"+p) - before.Requests("GET", "/v2/"+p); n != 1 {
			t.Fatalf("the upstream was asked %d times, want once", n)
		}
	})

	t.Run("R-OLL-012 a tag moved at the upstream is served moved after the metadata period", func(t *testing.T) {
		e := e.at(t)
		p := manifestPath(ollamastub.ModelSmol, ollamastub.TagSmol)
		first := e.get("moving", p)
		read := time.Now()
		if first.Status != http.StatusOK {
			t.Fatalf("first read: %d %s", first.Status, first.Body)
		}
		moved, err := e.stub.MoveTag(ollamastub.ModelSmol, ollamastub.TagSmol)
		if err != nil {
			t.Fatal(err)
		}
		if a := e.get("moving", p); time.Since(read) < period && digestOf(a.Body) != digestOf(first.Body) {
			t.Fatalf("within the period the tag is served as %s, not as stored", digestOf(a.Body))
		}
		time.Sleep(time.Until(read.Add(period + 200*time.Millisecond)))
		if a := e.get("moving", p); a.Status != http.StatusOK || digestOf(a.Body) != moved {
			t.Fatalf("after the period: %d, %s, want %s", a.Status, digestOf(a.Body), moved)
		}
	})
}
