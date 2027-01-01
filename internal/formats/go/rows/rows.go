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

// Published is the event package.published of a publish or a copy that stored a module version (R-GO-006, R-GO-009): the zip, the
// folders and files left out of it, the auto claim's outcome and the shadowing check's for the module's first version, and the
// repository a copy took it from.
type Published struct {
	RepoKey string
	Module  string
	Version string
	// Path is the zip's canonical path, ModPath the .mod's; SHA256 and Size are the zip's, ModSHA256 and ModSize the .mod's.
	Path, ModPath string
	SHA256        [32]byte
	Size          int64
	ModSHA256     [32]byte
	ModSize       int64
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
	// CopiedFrom is the source repository ("<project>/<key>") of a version a copy stored, "" for a publish.
	CopiedFrom string
}

// ShadowPair names a virtual repository and its remote member, both "<project>/<key>".
type ShadowPair struct{ Virtual, Remote string }

// Facts is what a version keeps of its go.mod (formats/go.md R-GO-005): the JSON of gomod_versions.facts and of the version's attributes,
// which the format writes at a publish and the data port's extractor and the screens read. A member the go.mod does not have is absent.
type Facts struct {
	Module     string    `json:"module"`
	Version    string    `json:"version"`
	Go         string    `json:"go,omitempty"`
	Toolchain  string    `json:"toolchain,omitempty"`
	Deprecated string    `json:"deprecated,omitempty"`
	Requires   []Require `json:"requires,omitempty"`
	Retracts   []Retract `json:"retracts,omitempty"`
	ZipHash    string    `json:"zipHash"`
	ModHash    string    `json:"modHash"`
}

// Require is one `require` line of a go.mod: a module path, its minimum version, and whether the line says `// indirect`.
type Require struct {
	Path     string `json:"path"`
	Version  string `json:"version"`
	Indirect bool   `json:"indirect,omitempty"`
}

// Retract is one `retract` line of a go.mod: the closed interval of versions it retracts (Low = High for one version) and its rationale.
type Retract struct {
	Low       string `json:"low"`
	High      string `json:"high"`
	Rationale string `json:"rationale,omitempty"`
}

// ViewVersion is what the package screens read of one version (R-GO-019): its facts and its module's README.
type ViewVersion struct {
	VersionID int64
	// Facts is the JSON of the version's Facts.
	Facts []byte
	// Readme is the module's README: Text only when the caller asked for it, Name and Cut always; zero for a version without a row.
	Readme Readme
	// SumDB is the version's state against the checksum database (R-GO-012) as the store keeps it, "" while it keeps none; SumDatabase
	// is the identity of that database (SumRecord.Database), "" for none.
	SumDB, SumDatabase string
}

// Mark is what decides the marks of a module's versions on the screens (R-GO-009, Q-GO-21): a stored version with the retractions and
// the deprecation its own go.mod declares. The newest version of the module decides for all of them (Q-GO-29).
type Mark struct {
	VersionID, PackageID int64
	Version              string
	Retracts             []Retract
	Deprecated           string
}

// The states of a remote's version against its checksum database (formats/go.md R-GO-012; the column gomod_sumdb_records.state and the
// view's member checksumDatabase).
const (
	// SumVerified is a version whose h1: lines the database's log proves; its files were stored only with those hashes.
	SumVerified = "verified"
	// SumAbsent is a version the database answered 404 or 410 for, stored under verify-if-available (H-3380).
	SumAbsent = "notInDatabase"
	// SumUnchecked is a version stored without a lookup: the policy ignore or pass-through, no database, or a private path.
	SumUnchecked = "notChecked"
)

// SumRecord is what a remote recorded of a version against its checksum database (R-GO-012): a row of gomod_sumdb_records. It stands
// for the plan it was taken under; a lookup under another plan replaces it (Q-GO-45).
type SumRecord struct {
	// State is SumVerified, SumAbsent or SumUnchecked.
	State string
	// ZipHash and ModHash are the log's h1: lines of the version's files and of its go.mod; empty unless State is SumVerified.
	ZipHash, ModHash string
	// Database is the identity of the database asked (Q-GO-23370): the known name the remote named it by, or its whole verifier key; ""
	// for SumUnchecked.
	Database string
	// RecordedAt is when it was recorded, as the store read it; a record to write leaves it zero.
	RecordedAt time.Time
}

// SumServed is what decides whether a remote serves a stored file of a version (R-GO-012, Q-GO-10790): its settings as the repository's row
// holds them, "" for one that is not set, and what it holds of the version.
type SumServed struct {
	// Policy is remote.integrity.checksumPolicy, Database go.checksumDatabase and Private go.privatePaths.
	Policy, Database, Private string
	// Record is the version's record, its State "" for none.
	Record SumRecord
	// ZipHash is the h1: hash of the version's stored zip, "" for a version whose zip was never stored.
	ZipHash string
}

// TileCache keeps the tiles of checksum databases on a replica (R-GO-012): a tile at a path never changes, so an entry is dropped only
// for room.
type TileCache interface {
	Get(key string) ([]byte, bool)
	Put(key string, data []byte)
}
