package oci

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_VULN_015_TheManifestPathsNameTheirImage: the two paths a manifest is stored under, by its digest and by a tag, name the image the
// block is asked for; a layer, the tags list and a path outside the layout name none. Unit tier, microseconds, no data.
func TestR_VULN_015_TheManifestPathsNameTheirImage(t *testing.T) {
	const digest = "sha256:0000000000000000000000000000000000000000000000000000000000000001"
	for path, want := range map[string]string{
		ManifestPath("team/app", digest): "team/app",
		TagPath("team/app", "1.0"):       "team/app",
		BlobPath("team/app", digest):     "",
		TaglistPath("team/app"):          "",
		"loose.txt":                      "",
	} {
		if name, ok := New().ImageManifest(formats.Path{Path: path}); name != want || ok != (want != "") {
			t.Errorf("%s names %q, %t, want %q", path, name, ok, want)
		}
	}
}
