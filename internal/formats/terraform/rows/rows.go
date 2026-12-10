// Package rows holds the values of the terraform format's data port (Q-ARCH-193): what the side tables tf_versions, tf_files and
// tf_tombstones keep of a version (formats/terraform.md R-TF-003, R-TF-004, R-TF-011) and what the package view reads back. The format
// (internal/formats/terraform) and its data package (internal/formatdata/terraform) share them; the package imports nothing but the
// standard library.
package rows

import "time"

// The kinds of a version (R-TF-001, Q-TF-1): one repository holds modules and providers.
const (
	KindModule   = "module"
	KindProvider = "provider"
)

// Version is the row of a stored version and its files.
type Version struct {
	RepoID int64
	// Name is the normalized package name: "<ns>/<name>/<system>" of a module in lower case.
	Name    string
	Version string
	Kind    string
	// SortKey is the precedence key of the version (internal/formats/terraform/version.Key).
	SortKey     []byte
	PublishedBy string
	PublishedAt time.Time
	Files       []File
}

// File is one stored file of a version: a module's archive.
type File struct {
	// Name is the last segment of the stored path: "archive.tar.gz".
	Name   string
	ItemID int64
	SHA256 [32]byte
	Size   int64
}

// Tombstone is the number of a deleted version (R-TF-003): it is never accepted again.
type Tombstone struct {
	Name, Version, Kind string
	// SHA256 is the digest of the deleted version's lead file.
	SHA256    [32]byte
	DeletedAt time.Time
	DeletedBy string
}

// VersionKey names a version the package screens ask about: the generic version's id with the repository, the package and the
// version it stands for.
type VersionKey struct {
	VersionID     int64
	RepoID        int64
	Name, Version string
}

// ViewRow is what the package screens read of a version, by the generic version's id.
type ViewRow struct {
	VersionID int64
	Version
}
