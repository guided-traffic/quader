package rows

// ManifestName names a manifest of a name in a repository, by the repository's qualified name.
type ManifestName struct {
	Repo, Name string
	Digest     [32]byte
}

// ManifestTag is a live tag that names a manifest.
type ManifestTag struct {
	ManifestName
	Tag string
}
