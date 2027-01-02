package rows

// ManifestName names a manifest of an image name in a repository, by the repository's qualified name.
type ManifestName struct {
	Repo, Name string
	Digest     [32]byte
}

// ManifestTag is a live tag that leads to a manifest: the manifest's own where Platform is empty, else a tag of an index that lists the
// manifest, and no other, for the platform.
type ManifestTag struct {
	ManifestName
	Tag, Platform string
}
