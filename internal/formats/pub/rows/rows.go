// Package rows holds the values that cross the data port of the pub format (Q-ARCH-193, formats/pub.md R-PUB-007, R-PUB-009, R-PUB-010,
// R-PUB-012, R-PUB-013): the package a local repository holds with its discontinuation, a version with its pubspec as JSON, its SHA-256,
// its retraction and the texts kept of its archive, the changes of a retraction and a discontinuation, a copied version, and the
// published event. The format (internal/formats/pub) declares the port and
// internal/formatdata/pub implements it; both import this leaf, so that neither imports the other.
//
//	pub_packages  (repo, fold)         the spelling, the discontinuation and its replacement
//	pub_versions  (repo, fold, canon)  the version as recorded, the SHA-256, the pubspec, the texts, the retraction, the state
//
// It is a leaf: it imports the standard library only.
package rows

import "time"

// The states of a version's row (R-PUB-010, R-PUB-013): served, in the trash with its archive, or the tombstone of a deleted version,
// which keeps its SHA-256 so that the same version takes no other bytes for 90 days.
const (
	StateLive    = "live"
	StateTrashed = "trashed"
	StateDeleted = "deleted"
)

// Package is a package name a local repository holds or held: its spelling, the key that keeps one spelling per name ignoring case
// (R-PUB-003, Q-PUB-5), and its discontinuation (R-PUB-012).
type Package struct {
	RepoID int64
	// Fold is the name's key (names.Fold), Name its spelling.
	Fold, Name   string
	Discontinued bool
	// ReplacedBy is the package a discontinued package names as its replacement, "" for none.
	ReplacedBy string
}

// Text is a text file kept of a version's archive: README.md, CHANGELOG.md or the license file, cut at 512 KiB (Q-PUB-34).
type Text struct {
	// Name is the file's name at the root of the package.
	Name string
	Text []byte
	// Size is the file's size in the archive; Cut says that Text holds its first 512 KiB.
	Size int64
	Cut  bool
}

// Version is a version of a package: one archive.
type Version struct {
	RepoID int64
	// Fold is the package's key, Name its spelling.
	Fold, Name string
	// Version is the version as the repository records it: a publish in its canonical form, a remote as its listing spells it, a copy as
	// its source holds it (Q-PUB-60, Q-PUB-61). Canonical is its canonical form (pubver.Version.Canonical), which keeps one version per
	// value (R-PUB-003); SortKey its place in pub's order (pubver.Key).
	Version, Canonical string
	SortKey            []byte
	SHA256             [32]byte
	Size               int64
	// Pubspec is the pubspec as JSON, the listing's pubspec (Q-PUB-7); SDK and Flutter its environment's constraints as written.
	Pubspec      []byte
	SDK, Flutter string
	// Readme, Changelog and License are the texts kept of the archive, nil where it holds none; set where they are written, nil where
	// the rows are read for a listing.
	Readme, Changelog, License *Text
	Retracted                  bool
	// RetractReason is the reason a retraction keeps for the screens (R-PUB-012).
	RetractReason string
	State         string
	PublishedAt   time.Time
	// RemovedAt is when the version went to the trash or became a tombstone; zero for a live one.
	RemovedAt time.Time
}

// ShadowPair is a virtual repository and the remote member of it whose package a first version shadows (R-REPO-048).
type ShadowPair struct {
	Virtual, Remote string
}

// Published is what package.published of a publish or a copy records.
type Published struct {
	RepoKey, Name, Version, Path string
	SHA256                       [32]byte
	Size                         int64
	Actor                        string
	// Claim is the auto claim's outcome of a first version, "" otherwise; ShadowUndetermined and Shadowed what its shadowing check found.
	Claim              string
	ShadowUndetermined bool
	Shadowed           []ShadowPair
	// CopiedFrom is the source repository ("<project>/<key>") of a version a copy stored, "" for a publish.
	CopiedFrom string
}

// Retraction is one change of the retraction of a local repository's live version (R-PUB-012): retracted with a reason, its reason
// changed, or undone. package.metadata_changed records it with the change yank or unyank.
type Retraction struct {
	RepoID  int64
	RepoKey string
	// Fold is the package's key, Name its spelling; Version is the version as recorded, Canonical the key of its row.
	Fold, Name, Version, Canonical string
	Retracted                      bool
	// Reason is kept for the screens; "" for none, and for an undone retraction.
	Reason string
	Actor  string
}

// Discontinuation is one change of the discontinuation of a package (R-PUB-012): discontinued with the package that replaces it ("" for
// none), its replacement changed, or cleared. package.metadata_changed records it with the change deprecate or undeprecate; Actor "" is
// the format's own clearing of a mark older than 90 days that a package without versions left behind (R-PUB-013).
type Discontinuation struct {
	RepoID       int64
	RepoKey      string
	Fold, Name   string
	Discontinued bool
	ReplacedBy   string
	Actor        string
}

// CopiedVersion is a version a copy stores in a target repository (R-PUB-013): the source's live row of the canonical version, written
// under the target with its pubspec, texts, retraction and publish time.
type CopiedVersion struct {
	FromRepoID, ToRepoID int64
	Fold, Canonical      string
}

// Listed is what an upstream's listing says of a package a remote stores (formats/pub.md R-PUB-015): the package's discontinuation and
// the versions it names, with those it marks retracted, which the remote mirrors into the rows of the versions it holds.
type Listed struct {
	Discontinued bool
	ReplacedBy   string
	Versions     []string
	Retracted    []string
}
