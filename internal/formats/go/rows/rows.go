// Package rows holds the values that cross the Go format's data port (formats/go.md R-GO-005, R-GO-007): the format
// (internal/formats/go) and its data port (internal/formatdata/go) both import it, and it imports nothing of either. It is a leaf.
package rows

import "time"

// The states of a version's row (the column gomod_versions.state).
const (
	// StateLive is a version the repository serves.
	StateLive = "live"
	// StateTrashed is a version whose files are in the trash: a restore brings it back.
	StateTrashed = "trashed"
	// StateDeleted is the tombstone of a deleted version: only its own files, by their h1: hashes, take the version again (R-GO-007).
	StateDeleted = "deleted"
)

// Version is a row of gomod_versions: one module version of a repository, live, in the trash or a tombstone.
type Version struct {
	RepoID int64
	// Module is the module path as written, the identity (R-GO-003); Folded its case fold, by which a path's case confusion is looked
	// up (Q-GO-2).
	Module, Folded string
	// Version is the canonical version (R-GO-004).
	Version string
	// ZipHash and ModHash are the h1: hashes of the version's files and of its .mod, the two lines of go.sum (R-GO-005).
	ZipHash, ModHash string
	// Facts is the JSON of what the version's go.mod says (R-GO-005), the version's attributes.
	Facts []byte
	// Readme is the module's README at its root, cut at 64 KiB; zero for none.
	Readme Readme
	// State is StateLive, StateTrashed or StateDeleted; a write records StateLive.
	State string
	// PublishedAt is when the version was stored; a write sets it to the transaction's time.
	PublishedAt time.Time
}

// Readme is a module's README as a version keeps it: the file's name, its text and whether it was cut.
type Readme struct {
	Name string
	Text []byte
	Cut  bool
}

// Published is the event package.published of a publish that stored a module version (R-GO-006): the zip, the folders and files left
// out of it, the auto claim's outcome and the shadowing check's for the module's first version.
type Published struct {
	RepoKey string
	Module  string
	Version string
	// Path is the zip's canonical path, ModPath the .mod's.
	Path, ModPath string
	SHA256        [32]byte
	Size          int64
	// ZipHash and ModHash are the version's h1: hashes.
	ZipHash, ModHash string
	// LeftOut are the folders and files the go command leaves out of a module zip that the publish held (R-GO-005).
	LeftOut []string
	Actor   string
	// Claim is the outcome of the path's auto claim, "" when the version is not the module's first.
	Claim string
	// ShadowUndetermined says that the shadowing check of the first version could not determine its answer; Shadowed are the pairs of a
	// virtual repository and its remote member whose module the publish shadows (R-REPO-048).
	ShadowUndetermined bool
	Shadowed           []ShadowPair
}

// ShadowPair names a virtual repository and its remote member, both "<project>/<key>".
type ShadowPair struct{ Virtual, Remote string }
