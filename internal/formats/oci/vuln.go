package oci

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
)

// ImageEcosystem implements [formats.ImageScanned]: the content of an image is read by the image scanning (R-VULN-033), and nothing matches
// an advisory against an image by name and version, which is why the format has no vulnerability adapter.
func (*Format) ImageEcosystem() string { return advisory.EcosystemOCI }

// ImageManifest implements [formats.ImageScanned]: "<name>/_manifests/<digest>" and "<name>/_tags/<tag>" hold a manifest of the image.
func (*Format) ImageManifest(p formats.Path) (name string, ok bool) {
	name, kind, _, ok := splitLayout(p.Path)
	if !ok || (kind != dirManifests && kind != dirTags) {
		return "", false
	}
	return name, true
}
