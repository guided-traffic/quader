//go:build integration

package ollamaremote

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/ollamastub"
)

// TestR_OLL_013_Blobs: a blob the registry redirects to its object store is fetched there without a credential, verified and stored, so
// it is served while the upstream is down; a blob with one wrong byte is never stored; and a blob above the remote's artifact limit is
// refused by the size the object store announces: the client gets the refusal, not a cut body, and nothing is stored. That the remote's
// token stays with the registry is TestR_OLL_011_TheRemotesOwnKey's.
func TestR_OLL_013_Blobs(t *testing.T) {
	e := newEnv(t)
	e.remote("reg", e.registry(), nil)
	e.remote("corrupt", e.registry(), nil)
	e.remote("small", e.registry(), map[string]any{"limits": map[string]any{"maxArtifactBytes": ollamastub.GGUFSize - 1}})
	smol := e.manifest(ollamastub.ModelSmol, ollamastub.TagSmol)
	gguf := layer(smol, ollamastub.MediaModel)

	t.Run("R-OLL-013 a blob is fetched through the 307 to a second host without a credential, verified, stored and served", func(t *testing.T) {
		e := e.at(t)
		a := e.get("reg", blobPath(ollamastub.ModelSmol, gguf.Digest))
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, e.blob(gguf.Digest)) {
			t.Fatalf("blob: %d, %d bytes", a.Status, len(a.Body))
		}
		if n, auth := e.onHost(ollamastub.DefaultR2Host), e.withAuth(ollamastub.DefaultR2Host); n == 0 || auth != 0 {
			t.Fatalf("the object store had %d requests, %d of them with an Authorization", n, auth)
		}
		e.stub.SetMode(ollamastub.Mode{Down: true})
		t.Cleanup(func() { e.stub.SetMode(ollamastub.Mode{}) })
		if a := e.get("reg", blobPath(ollamastub.ModelSmol, gguf.Digest)); a.Status != http.StatusOK || !bytes.Equal(a.Body, e.blob(gguf.Digest)) {
			t.Fatalf("the stored blob while the upstream is down: %d", a.Status)
		}
	})

	t.Run("R-OLL-013 a blob with one wrong byte is never stored", func(t *testing.T) {
		e := e.at(t)
		e.stub.SetMode(ollamastub.Mode{Corrupt: []string{gguf.Digest}})
		t.Cleanup(func() { e.stub.SetMode(ollamastub.Mode{}) })
		a := e.get("corrupt", blobPath(ollamastub.ModelSmol, gguf.Digest))
		if a.Status == http.StatusOK && bytes.Equal(a.Body, e.blob(gguf.Digest)) {
			t.Fatal("the corrupt blob was served as the right one")
		}
		if n := e.stored("corrupt", gguf.Digest); n != 0 {
			t.Fatalf("the corrupt blob is stored as %d items", n)
		}
		e.stub.SetMode(ollamastub.Mode{})
		if a := e.get("corrupt", blobPath(ollamastub.ModelSmol, gguf.Digest)); a.Status != http.StatusOK || !bytes.Equal(a.Body, e.blob(gguf.Digest)) {
			t.Fatalf("the blob once the upstream serves it right: %d", a.Status)
		}
	})

	t.Run("R-OLL-013 a blob above the remote's limit is refused before its first byte, naming the remote", func(t *testing.T) {
		e := e.at(t)
		a := e.get("small", blobPath(ollamastub.ModelSmol, gguf.Digest))
		if a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "larger than the limit of "+project+"/small") {
			t.Fatalf("a blob above the limit: %d %s", a.Status, a.Body)
		}
		if n := e.stored("small", gguf.Digest); n != 0 {
			t.Fatalf("the blob above the limit is stored as %d items", n)
		}
	})
}
