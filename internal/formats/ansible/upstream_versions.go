package ansible

import "github.com/guided-traffic/quader/internal/formats"

var _ formats.VersionLister = remoteAdapter{}

// ListedVersions implements [formats.VersionLister] (repositories-and-proxy.md R-REPO-079): the first page of a collection's version list
// that holds every version the list counts names all the Galaxy offers; another page names only its own, as does a version's document.
// A role's version list names only the versions whose archives the host rule admits (R-ANS-020), so it names none: a version it drops
// would read as deleted.
func (remoteAdapter) ListedVersions(_ formats.Path, _ string, data any) (formats.VersionListing, bool) {
	d, ok := data.(fillData)
	if !ok {
		return formats.VersionListing{}, false
	}
	switch d.kind {
	case kindVersions:
		return formats.VersionListing{Packages: []formats.ListedPackage{{Name: d.pkg, Versions: d.listed}}, Partial: !d.whole}, true
	case kindVersion:
		return formats.VersionListing{Packages: []formats.ListedPackage{{Name: d.pkg, Versions: []string{d.version}}}, Partial: true}, true
	}
	return formats.VersionListing{}, false
}

// DeletedVersions implements [formats.VersionLister]: the Galaxy's 404 for a collection's document is the deletion of the collection,
// every version with it, and for a version's document the deletion of that version.
func (remoteAdapter) DeletedVersions(p formats.Path, _ string) (string, string, bool) {
	t, err := parseTarget(p)
	if err != nil {
		return "", "", false
	}
	switch t.kind {
	case kindCollection:
		return t.pkg(), "", true
	case kindVersion:
		return t.pkg(), t.version, true
	}
	return "", "", false
}
