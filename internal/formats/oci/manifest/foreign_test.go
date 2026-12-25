package manifest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_OCI_056_AManifestWithAForeignLayerIsRefused: a layer, a config or an index entry of one of the five non-distributable media types
// makes the manifest MANIFEST_INVALID, and the refusal names the descriptor and says why (Q-OCI-344). urls make nothing foreign: a
// distributable layer, a config and an index entry with urls are accepted and named as references the repository must hold, their urls
// kept as the pusher's text (Q-OCI-315).
func TestR_OCI_056_AManifestWithAForeignLayerIsRefused(t *testing.T) {
	urls := `"urls":["https://example.com/l"]`
	cfg := fmt.Sprintf(`{"mediaType":"application/vnd.oci.image.config.v1+json","digest":%q,"size":2}`, dg("c"))
	for _, mt := range []string{
		MediaTypeDockerForeignLayer,
		"application/vnd.docker.image.rootfs.foreign.diff.tar",
		"application/vnd.oci.image.layer.nondistributable.v1.tar",
		"application/vnd.oci.image.layer.nondistributable.v1.tar+gzip",
		"application/vnd.oci.image.layer.nondistributable.v1.tar+zstd",
	} {
		layer := fmt.Sprintf(`{"mediaType":%q,"digest":%q,"size":4,%s}`, mt, dg("f"), urls)
		docs := map[string][2]string{
			"a layer": {MediaTypeImageManifest, fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"config":%s,"layers":[`+
				`{"mediaType":"application/vnd.oci.image.layer.v1.tar+gzip","digest":%q,"size":3},%s]}`, MediaTypeImageManifest, cfg, dg("l"), layer)},
			"the config":     {MediaTypeImageManifest, fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"config":%s,"layers":[]}`, MediaTypeImageManifest, layer)},
			"an index entry": {MediaTypeImageIndex, fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"manifests":[%s]}`, MediaTypeImageIndex, layer)},
		}
		for what, d := range docs {
			_, err := Parse([]byte(d[1]), d[0], limits())
			e, ok := errs.As(err)
			if !ok || e.Kind != errs.Invalid || e.Code != errs.CodeOCIManifestInvalid {
				t.Errorf("%s of the type %s: err = %v, want MANIFEST_INVALID", what, mt, err)
				continue
			}
			if !strings.Contains(e.Detail, dg("f")) || !strings.Contains(e.Detail, mt) || !strings.Contains(e.Detail, "outside the registry") {
				t.Errorf("%s of the type %s: %q names neither the descriptor, its type nor why", what, mt, e.Detail)
			}
		}
	}

	img := fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,`+
		`"config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":%q,"size":2,%s},"layers":[`+
		`{"mediaType":"application/vnd.oci.image.layer.v1.tar+gzip","digest":%q,"size":3,%s}]}`,
		MediaTypeImageManifest, dg("c"), urls, dg("l"), urls)
	m, err := Parse([]byte(img), MediaTypeImageManifest, limits())
	if err != nil {
		t.Fatalf("a distributable layer with urls: %v", err)
	}
	if refs := m.References(); len(refs) != 2 || refs[0].Digest != dg("c") || refs[1].Digest != dg("l") {
		t.Errorf("refs = %+v: want the config and the distributable layer with urls, which the repository must hold", refs)
	}
	if m.Layers[0].Foreign() || len(m.Layers[0].URLs) != 1 {
		t.Errorf("a distributable layer with urls keeps its urls and is no foreign layer: %+v", m.Layers[0])
	}
	idx := fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"manifests":[{"mediaType":%q,"digest":%q,"size":400,%s}]}`,
		MediaTypeImageIndex, MediaTypeImageManifest, dg("child"), urls)
	m, err = Parse([]byte(idx), MediaTypeImageIndex, limits())
	if err != nil {
		t.Fatal(err)
	}
	if refs := m.References(); len(refs) != 1 || refs[0].Kind != KindManifest {
		t.Errorf("an index entry with urls: %+v, want a child manifest the repository must hold", refs)
	}
}
