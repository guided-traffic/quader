package oci

import (
	"os"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
)

// TestR_OCI_054_BothWasmLayoutsAreKindWasm: the manifests wkg v0.16.3 pushed in the recording of R-OCI-054 (a component and a core
// module, testdata/wasm) and wasm-to-oci's layout (written from its sources) are the kind wasm by their config, and none is an image to
// scan. Unit, milliseconds, three manifests of about 450 bytes.
func TestR_OCI_054_BothWasmLayoutsAreKindWasm(t *testing.T) {
	for _, file := range []string{"wkg-component.manifest.json", "wkg-module.manifest.json", "wasm-to-oci.manifest.json"} {
		b, err := os.ReadFile("testdata/wasm/" + file)
		if err != nil {
			t.Fatal(err)
		}
		m := parsed(t, b, ctImage)
		in := manifestInput(1, "wasm/greeter", m, nil, manifest.CacheConfigUnread, manifest.LayersUnread)
		if IsImage(m, manifest.CacheConfigUnread, manifest.LayersUnread) || in.Image {
			t.Errorf("%s: an image to scan", file)
		}
		if !manifest.IsWasm(in.ArtifactType) {
			t.Errorf("%s: the row's artifact type %q", file, in.ArtifactType)
		}
		if got := artifactKind(m.MediaType, in.ArtifactType, "", in.Image); got != kindWasm {
			t.Errorf("%s: kind %q, want %q", file, got, kindWasm)
		}
	}
}
