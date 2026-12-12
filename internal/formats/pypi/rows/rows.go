// Package rows holds the values that cross the PyPI format's data port (formats/pypi.md R-PYPI-009, R-PYPI-010): the format
// (internal/formats/pypi) and its data port (internal/formatdata/pypi) both import it, and it imports nothing of either. It is a leaf.
package rows

// The kinds of a distribution file (the column pypi_files.kind).
const (
	KindWheel = "wheel"
	KindSdist = "sdist"
)

// The states of a file's row (the column pypi_files.state).
const (
	// StateLive is a file the repository serves.
	StateLive = "live"
	// StateTrashed is a file whose item is in the trash: a restore brings it back.
	StateTrashed = "trashed"
	// StateDeleted is the tombstone of a deleted file's name: only the same bytes take the name again (R-PYPI-010).
	StateDeleted = "deleted"
)

// File is a row of pypi_files.
type File struct {
	RepoID int64
	// Project is the normalized name (R-PYPI-003), Filename the file's name, Version the canonical PEP 440 form (R-PYPI-004).
	Project, Filename, Version string
	Kind                       string
	SHA256                     [32]byte
	Size                       int64
	// RequiresPython is the specifier set of the file's metadata, "" for none.
	RequiresPython string
	// CoreMetadata is the SHA-256 of a wheel's METADATA (R-PYPI-008); nil for a source distribution.
	CoreMetadata *[32]byte
	// State is StateLive, StateTrashed or StateDeleted; a write records StateLive.
	State string
}

// Published is the event package.published of an upload that stored a file (R-PYPI-009): the file, the auto claim's outcome and the
// shadowing check's for the project's first version.
type Published struct {
	RepoKey string
	Project string
	Version string
	// Path is the file's canonical path.
	Path   string
	SHA256 [32]byte
	Size   int64
	Actor  string
	// Claim is the outcome of the name's auto claim, "" when the version is not the project's first.
	Claim string
	// ShadowUndetermined says that the shadowing check of the first version could not determine its answer; Shadowed are the pairs of a
	// virtual repository and its remote member whose project the upload shadows (R-REPO-048).
	ShadowUndetermined bool
	Shadowed           []ShadowPair
}

// ShadowPair names a virtual repository and its remote member, both "<project>/<key>".
type ShadowPair struct{ Virtual, Remote string }
