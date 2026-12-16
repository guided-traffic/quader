package npm

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/remote"
)

var _ formats.VersionLister = remoteAdapter{}

// ListedVersions implements [formats.VersionLister]: a package's full document names every version the registry offers of it
// (repositories-and-proxy.md R-REPO-079); its keys and attestations name none.
func (remoteAdapter) ListedVersions(_ formats.Path, variant string, data any) (formats.VersionListing, bool) {
	doc, ok := data.(*remote.Doc)
	if !ok || variant != documentVariant {
		return formats.VersionListing{}, false
	}
	vs := make([]string, len(doc.Versions))
	for i, v := range doc.Versions {
		vs[i] = v.Version
	}
	return formats.VersionListing{Packages: []formats.ListedPackage{{Name: doc.Name, Versions: vs}}}, true
}

// DeletedVersions implements [formats.VersionLister]: the registry's 404 for a package's document is the deletion of the package, every
// version with it (npm unpublish of the last version, a takedown).
func (a remoteAdapter) DeletedVersions(p formats.Path, variant string) (string, string, bool) {
	if _, _, _, sig := signaturePath(p.Path); sig || variant != documentVariant {
		return "", "", false
	}
	n, document, err := a.target(p)
	if err != nil || !document {
		return "", "", false
	}
	return n.String(), "", true
}
