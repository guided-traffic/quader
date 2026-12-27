package oci

import (
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
)

// TestR_API_086_ATagsCommitSettlesWhatItsVersionDependsOn: a push by tag settles the dependencies of the tag's version, whatever the tag
// held before, and the manifest of a chart, which is recorded after its tag, those of every tag that holds it; an image's manifest names
// none, a push by digest gives no version, and an attachment tag is none (Q-OCI-13060). Unit, the in-memory host, manifests of bytes.
func TestR_API_086_ATagsCommitSettlesWhatItsVersionDependsOn(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{})
	fx.blob("app", seedConfig)
	fx.blob("app", seedLayer)
	chart := signatureManifest("", descOf(manifest.MediaTypeHelmConfig, seedConfig), nil, nil, descOf(manifest.MediaTypeHelmContent, seedLayer))
	for _, c := range []struct {
		what, ref string
		body      []byte
		want      []string
	}{
		{"a chart by tag", "1.0.0", chart, []string{"1 app:1.0.0", "1 app:"}},
		{"an image over the chart's tag", "1.0.0", seedManifest, []string{"1 app:1.0.0"}},
		{"an attachment tag", "sha256-" + sha(seedConfig)[len("sha256:"):] + ".sig", seedManifest, nil},
	} {
		fx.twin.depends = nil
		fx.wantStatus(fx.put("app/manifests/"+c.ref, c.body, manifest.MediaTypeImageManifest), http.StatusCreated, "")
		if !slices.Equal(fx.twin.depends, c.want) {
			t.Errorf("%s settled %q, want %q", c.what, fx.twin.depends, c.want)
		}
	}
}
