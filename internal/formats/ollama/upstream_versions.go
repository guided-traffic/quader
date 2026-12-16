package ollama

import "github.com/guided-traffic/quader/internal/formats"

var _ formats.VersionLister = remoteAdapter{}

// ListedVersions implements [formats.VersionLister]: a tag's manifest names its tag, which the registry offers
// (repositories-and-proxy.md R-REPO-079). The registry has no list of a model's tags a client reads, so nothing else names one.
func (remoteAdapter) ListedVersions(p formats.Path, _ string, data any) (formats.VersionListing, bool) {
	t, err := parseTarget(p)
	if _, ok := data.(*fillManifest); err != nil || !ok || t.kind != dirTags {
		return formats.VersionListing{}, false
	}
	return formats.VersionListing{Packages: []formats.ListedPackage{{Name: t.name, Versions: []string{t.tail}}}, Partial: true}, true
}

// DeletedVersions implements [formats.VersionLister]: the registry's 404 for a tag's manifest is the deletion of the tag.
func (remoteAdapter) DeletedVersions(p formats.Path, _ string) (string, string, bool) {
	t, err := parseTarget(p)
	if err != nil || t.kind != dirTags {
		return "", "", false
	}
	return t.name, t.tail, true
}
