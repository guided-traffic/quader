package maven

import "github.com/guided-traffic/quader/internal/formats"

var _ formats.VersionLister = remoteAdapter{}

// listedArtifact is what PrepareFill read of an artifact level's maven-metadata.xml: the artifact as a package name and its versions.
type listedArtifact struct {
	pkg      string
	versions []string
}

// ListedVersions implements [formats.VersionLister]: an artifact level's maven-metadata.xml names every version the repository offers of
// the artifact (repositories-and-proxy.md R-REPO-079); a group's and a snapshot version's level name none.
func (remoteAdapter) ListedVersions(_ formats.Path, _ string, data any) (formats.VersionListing, bool) {
	l, ok := data.(listedArtifact)
	if !ok {
		return formats.VersionListing{}, false
	}
	return formats.VersionListing{Packages: []formats.ListedPackage{{Name: l.pkg, Versions: l.versions}}}, true
}

// DeletedVersions implements [formats.VersionLister]: a 404 for a maven-metadata.xml says nothing of a version, because a repository may
// publish its files without the documents (a static layout that never wrote them), and a file's 404 says only that the file is absent
// (a classifier the version never had).
func (remoteAdapter) DeletedVersions(formats.Path, string) (string, string, bool) {
	return "", "", false
}
