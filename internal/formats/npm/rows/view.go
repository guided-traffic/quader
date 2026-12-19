package rows

// The values of the package view (R-API-029) that cross the data port: what the
// screens show of a version beyond the generic rows. The format reads them through
// its port and turns them into formats.ViewData.

// ViewSummary is the description and the keywords of a version's manifest, and its deprecation message ("" for none, R-API-085).
type ViewSummary struct {
	VersionID   int64
	Description string
	Keywords    []string
	Deprecated  string
}

// ViewDetail is a version as the details page shows it. Readme and ReadmeFilename
// are filled only when the read asked for them.
type ViewDetail struct {
	VersionID int64
	// Undescribed says that the version has no row of npm_versions yet (a remote's whose describe job has not run or failed,
	// R-NPM-050): only TarballSHA256 is set.
	Undescribed bool
	// TarballSHA256 is the SHA-256 of the version's stored tarball, nil when none is stored: it names the version's content.
	TarballSHA256  []byte
	Manifest       []byte
	Deprecated     string
	HasReadme      bool
	Readme         string
	ReadmeFilename string
	// FileCount, UnpackedSize and HasInstallScript are what Quader read of the
	// version's tarball (R-NPM-007; for a version a remote cached, R-NPM-050).
	FileCount        int64
	UnpackedSize     int64
	HasInstallScript bool
	// DistTags are the dist-tags of the package the version belongs to, in that
	// repository.
	DistTags map[string]string
}
