//go:build integration

package ollamaremote

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/ollamastub"
)

// TestR_OLL_014_APullThroughTheHuggingFaceView: a remote of the preset huggingface-gguf's shape serves what Ollama pulls of a GGUF
// repository of the Hub: the manifest of a quantisation, the config the Hub generates, the template it serves itself and the GGUF it
// redirects through resolve to its CDN, which receives no credential.
func TestR_OLL_014_APullThroughTheHuggingFaceView(t *testing.T) {
	e := newEnv(t)
	e.remote("hub", e.hub(), nil)
	name := strings.ToLower(ollamastub.HubModel)
	m := e.manifest(ollamastub.HubModel, "Q8_0")

	t.Run("R-OLL-014 the manifest, the config and every layer are served as the Hub serves them", func(t *testing.T) {
		e := e.at(t)
		a := e.get("hub", manifestPath(name, "q8_0"))
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, m.Body) {
			t.Fatalf("manifest: %d %s", a.Status, a.Body)
		}
		for _, d := range append([]ollamastub.Descriptor{m.Config}, m.Layers...) {
			b := e.get("hub", blobPath(name, d.Digest))
			if b.Status != http.StatusOK || !bytes.Equal(b.Body, e.blob(d.Digest)) {
				t.Fatalf("%s %s: %d, %d bytes", d.MediaType, d.Digest, b.Status, len(b.Body))
			}
		}
		if n, auth := e.onHost(ollamastub.DefaultCDNHost), e.withAuth(ollamastub.DefaultCDNHost); n == 0 || auth != 0 {
			t.Fatalf("the CDN had %d requests, %d of them with an Authorization", n, auth)
		}
	})
}
