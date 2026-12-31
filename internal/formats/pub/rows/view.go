package rows

// VersionKey names a generic version for a statement that meets its row: its id and the fold of its package's name (names.Fold), which Go
// computes and the database never does (R-HA-013).
type VersionKey struct {
	ID   int64
	Fold string
}

// ViewVersion is what the package screens read of a version by its generic id (formats/pub.md R-PUB-021, R-PUB-026): its live row with
// the package's discontinuation.
type ViewVersion struct {
	// ID is the generic version's id (package_versions.id).
	ID int64
	// Package is the version's package with its discontinuation (R-PUB-012).
	Package Package
	// Version is the version as recorded.
	Version string
	SHA256  [32]byte
	Size    int64
	// Pubspec is the pubspec as the listing carries it.
	Pubspec []byte
	// Hooks are the archive's build hooks as the version's attributes name them, nil for none and for an archive Quader did not read.
	Hooks []string
	// HasReadme says that the archive kept a README; Readme, Changelog and License are the texts kept of the archive, nil where it holds
	// none or where they were not asked for.
	HasReadme                  bool
	Readme, Changelog, License *Text
	Retracted                  bool
	RetractReason              string
}
