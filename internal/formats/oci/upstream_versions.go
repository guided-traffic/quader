package oci

import "github.com/guided-traffic/quader/internal/formats"

var _ formats.VersionLister = remoteAdapter{}

// listedTags is what PrepareFill read of an image's tags list.
type listedTags struct {
	name string
	list storedTaglist
}

// ListedVersions implements [formats.VersionLister] (repositories-and-proxy.md R-REPO-079): a tag's manifest names its tag, which the
// upstream offers; an image's tags list names every tag of the image, unless the upstream cut it into pages, of which a remote stores the
// first (R-OCI-024): such a list only names tags again.
func (remoteAdapter) ListedVersions(p formats.Path, _ string, data any) (formats.VersionListing, bool) {
	t, err := parseTarget(p)
	if err != nil {
		return formats.VersionListing{}, false
	}
	switch t.kind {
	case dirTags:
		if _, ok := data.(*fillManifest); !ok {
			return formats.VersionListing{}, false
		}
		return formats.VersionListing{Packages: []formats.ListedPackage{{Name: t.name, Versions: []string{t.tail}}}, Partial: true}, true
	case fileTaglist:
		l, ok := data.(*listedTags)
		if !ok {
			return formats.VersionListing{}, false
		}
		return formats.VersionListing{Packages: []formats.ListedPackage{{Name: l.name, Versions: l.list.Tags}}, Partial: l.list.Truncated}, true
	}
	return formats.VersionListing{}, false
}

// DeletedVersions implements [formats.VersionLister]: the registry's 404 for a tag's manifest is the deletion of the tag. A 404 for the
// tags list says nothing of a tag: a registry may not answer the list at all (a pull-only mirror).
func (remoteAdapter) DeletedVersions(p formats.Path, _ string) (string, string, bool) {
	t, err := parseTarget(p)
	if err != nil || t.kind != dirTags {
		return "", "", false
	}
	return t.name, t.tail, true
}
