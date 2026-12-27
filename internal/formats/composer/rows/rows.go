// Package rows holds the values that cross the Composer format's data port (formats/composer.md R-COMPOSER-005, R-COMPOSER-009,
// R-COMPOSER-011 to R-COMPOSER-013): the format (internal/formats/composer) and its data port (internal/formatdata/composer) both import it, and it imports
// nothing of either. It is a leaf.
package rows

import "time"

// The states of a version's row (the column composer_versions.state).
const (
	// StateLive is a version the repository serves.
	StateLive = "live"
	// StateTrashed is a version whose archive is in the trash: a restore brings it back.
	StateTrashed = "trashed"
	// StateDeleted is the tombstone of a deleted version, which keeps the archive's SHA-256 (R-COMPOSER-011).
	StateDeleted = "deleted"
)

// Version is a row of composer_versions: one version of a package of a local repository, live, in the trash or a tombstone.
type Version struct {
	RepoID int64
	// Name is the package's name, in lower case (R-COMPOSER-003).
	Name string
	// Normalized is the version normalized by Composer's rule, the version's identity within its package (R-COMPOSER-004); Version the
	// version as the upload's path wrote it, which names the archive and the entry's version.
	Normalized, Version string
	// SortKey is the version's sort key (semver.Key): a document lists the versions in its descending order, the newest first.
	SortKey []byte
	// SHA1 is the SHA-1 of the archive, the dist's reference and shasum (R-COMPOSER-006); SHA256 its SHA-256, the item's digest.
	SHA1   [20]byte
	SHA256 [32]byte
	// Entry is the JSON object of the composer.json members the version's entry keeps (Q-COMPOSER-15) in composer.json's order, without
	// name, and time in UTC (R-COMPOSER-005).
	Entry []byte
	// Readme is the README read out of the archive (R-COMPOSER-025), zero for none; a read of the row leaves it out.
	Readme Readme
	// State is StateLive, StateTrashed or StateDeleted; a write records StateLive.
	State string
	// PublishedAt is when the version was stored, the entry's published-time; a write sets it to the transaction's time.
	PublishedAt time.Time
}

// Published is the event package.published of an upload or a copy: the version, its archive, and for a first version what the claim
// and the shadowing check decided (audit.PublishGuards, R-REPO-048).
type Published struct {
	RepoKey, Name, Version, Path string
	SHA256                       [32]byte
	Size                         int64
	// Actor is the principal's id.
	Actor string
	// Claim is the auto claim's outcome of a first version, "" for a later one.
	Claim string
	// CopiedFrom is the source repository (<project>/<key>) of a version a copy stored, "" for an upload (R-COMPOSER-013).
	CopiedFrom string
	// ShadowUndetermined says that the shadowing check of a first version could not ask every remote member.
	ShadowUndetermined bool
	// Shadowed are the virtual repositories and remote members whose name the first version shadows on the strength of manage.
	Shadowed []ShadowPair
}

// ShadowPair names a virtual repository and its remote member that serves the name a first version shadows (R-REPO-048).
type ShadowPair struct{ Virtual, Remote string }

// Abandoned is a package's abandoned mark (R-COMPOSER-012): Composer's abandoned, the platform's deprecation of the whole package.
type Abandoned struct {
	// Replacement is the package to use instead, in lower case; "" for abandoned without one (Composer's abandoned: true).
	Replacement string
	// By is the id of the principal who set it.
	By string
}

// Named is the version of a row, normalized and as written.
type Named struct{ Normalized, Version string }

// PackageKey names a package of a repository.
type PackageKey struct {
	RepoID int64
	Name   string
}

// ViewVersion is what the package screens read of a version's live row (R-COMPOSER-025): its generic version's id, its entry, its
// archive's SHA-1, and whether a README is kept, whose text is read where asked.
type ViewVersion struct {
	ID        int64
	Entry     []byte
	SHA1      [20]byte
	Readme    Readme
	HasReadme bool
}

// Readme is a version's README read from its archive: at most 64 KiB of the file's bytes, and its name below the package's root.
type Readme struct {
	Text []byte
	File string
}
