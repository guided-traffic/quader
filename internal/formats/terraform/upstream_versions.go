package terraform

import "github.com/guided-traffic/quader/internal/formats"

var _ formats.VersionLister = remoteAdapter{}

// listedVersions is what PrepareFill read of a version list: a module's of the registry protocol, or a provider's of a mirror.
type listedVersions struct {
	pkg      string
	versions []string
}

// ListedVersions implements [formats.VersionLister]: a module's and a provider's version list name every version the registry offers
// (repositories-and-proxy.md R-REPO-079).
func (remoteAdapter) ListedVersions(_ formats.Path, _ string, data any) (formats.VersionListing, bool) {
	l, ok := data.(listedVersions)
	if !ok {
		return formats.VersionListing{}, false
	}
	return formats.VersionListing{Packages: []formats.ListedPackage{{Name: l.pkg, Versions: l.versions}}}, true
}

// DeletedVersions implements [formats.VersionLister]: the registry's 404 for a version list is the deletion of the module or provider,
// every version with it; for a version's download answer, the deletion of that version.
func (remoteAdapter) DeletedVersions(p formats.Path, _ string) (string, string, bool) {
	if s, ok := ParsePath(p.Path); ok && (s.Document == fileVersions || s.Document == fileDownload || s.Document == fileLocation) {
		return s.Package, s.Version, true
	}
	if s, ok := ParseMirrorPath(p.Path); ok && s.Document == fileVersions {
		return s.Package, "", true
	}
	return "", "", false
}
