// Package rows holds the values that cross the Cargo format's data port (formats/cargo.md R-CARGO-006, R-CARGO-010 to R-CARGO-012,
// R-CARGO-014): the format (internal/formats/cargo) and its data port (internal/formatdata/cargo) both import it, and it imports nothing of
// either. It is a leaf.
package rows

import "time"

// The states of a version's row (the column cargo_versions.state).
const (
	// StateLive is a version the repository serves.
	StateLive = "live"
	// StateTrashed is a version whose .crate is in the trash: a restore brings it back.
	StateTrashed = "trashed"
	// StateDeleted is the tombstone of a deleted version: only its own .crate, by its checksum, takes the version again (R-CARGO-011).
	StateDeleted = "deleted"
)

// Version is a row of cargo_versions: one crate version of a repository, live, in the trash or a tombstone.
type Version struct {
	RepoID int64
	// Canonical is the crate's canonical name (R-CARGO-004), the identity; Name its spelling, the name of the first publish.
	Canonical, Name string
	// VersionCanon is the version without its build metadata, the identity of a version within its crate (R-CARGO-005); Version the
	// version as published.
	VersionCanon, Version string
	// Cksum is the SHA-256 of the .crate, the line's cksum.
	Cksum [32]byte
	// Line is the version's line of the index file as served, with its "\n" (R-CARGO-006): written at the publish, rewritten only
	// for its yanked (R-CARGO-012).
	Line []byte
	// Yanked is the line's yanked; YankReason the reason the platform's operation gave, "" for none (R-API-085). A write records
	// Yanked as given: false for a publish, the upstream's for a remote's fill.
	Yanked     bool
	YankReason string
	// Facts is the JSON of what the screens show of the version, kept from the publish or the remote's fill (Facts).
	Facts []byte
	// Readme is the README's text, the publish's or the .crate's, cut at 64 KiB; zero for none.
	Readme Readme
	// State is StateLive, StateTrashed or StateDeleted; a write records StateLive.
	State string
	// PublishedAt is when the version was stored, ChangedAt when its line last changed; a write sets both to the transaction's time.
	PublishedAt, ChangedAt time.Time
}

// Readme is the README a version keeps: its text and whether it was cut.
type Readme struct {
	Text []byte
	Cut  bool
}

// Facts is what a version keeps for the screens of its publish (formats/cargo.md R-CARGO-007) or, in a remote, of its line and its .crate
// (R-CARGO-015): the JSON of cargo_versions.facts and of the version's attributes. A member the publish did not send is absent; ReadmeFile
// is the README's path in the package. Unread says that a remote's .crate was not read, so its line alone speaks for the version.
type Facts struct {
	Name          string   `json:"name"`
	Version       string   `json:"version"`
	Description   string   `json:"description,omitempty"`
	License       string   `json:"license,omitempty"`
	LicenseFile   string   `json:"licenseFile,omitempty"`
	Keywords      []string `json:"keywords,omitempty"`
	Categories    []string `json:"categories,omitempty"`
	Authors       []string `json:"authors,omitempty"`
	Homepage      string   `json:"homepage,omitempty"`
	Documentation string   `json:"documentation,omitempty"`
	Repository    string   `json:"repository,omitempty"`
	RustVersion   string   `json:"rustVersion,omitempty"`
	Links         string   `json:"links,omitempty"`
	ReadmeFile    string   `json:"readmeFile,omitempty"`
	// BuildScripts are the files of the crate's build script, empty for a crate without one, nil for one whose .crate was not read;
	// ProcMacro says that it is a procedural macro.
	BuildScripts []string `json:"buildScripts,omitzero"`
	ProcMacro    bool     `json:"procMacro,omitempty"`
	Unread       bool     `json:"unread,omitempty"`
}

// Line is a live version's line as an index file lists it, in the order of the publishes.
type Line struct {
	// Name is the crate's spelling the version's row holds; Version is the version as published.
	Name    string
	Version string
	Line    []byte
	// ChangedAt is when the line last changed: its publish or its last yank or unyank.
	ChangedAt time.Time
}

// RemoteLine is a remote's version as its upstream's index file now lists it (R-CARGO-016): the line as it came and its yanked.
type RemoteLine struct {
	VersionCanon string
	Line         []byte
	Yanked       bool
}

// Crate is a crate a search of a local repository found (R-CARGO-014): its canonical name and spelling, and its live versions in the
// order of their publishes with whether each is yanked and the description its publish sent.
type Crate struct {
	Canonical, Name string
	Versions        []CrateVersion
}

// CrateVersion is one live version of a [Crate].
type CrateVersion struct {
	Version string
	Yanked  bool
	// Copied marks a copy of an upstream's version (formats.VersionRow.Upstream).
	Copied      bool
	Description string
}

// ViewVersion is what the screens show of a live crate version (formats/cargo.md R-CARGO-024): the facts its publish sent (Facts), its
// yank and the reason, its line where asked, and its README: the text where asked, whether one is kept and whether it was cut.
type ViewVersion struct {
	// ID is the package version's.
	ID         int64
	Facts      []byte
	Yanked     bool
	YankReason string
	Line       []byte
	Readme     Readme
	HasReadme  bool
}

// YankChange is one change of a version's yank (R-CARGO-012): the version, its line with the new yanked, and the reason; Yanked false
// unyanks and clears the reason.
type YankChange struct {
	RepoID int64
	// RepoKey ("<project>/<key>") and Actor name the change in its audit event.
	RepoKey, Actor string
	// Canonical and Name are the crate's canonical name and spelling, VersionCanon and Version the version's.
	Canonical, Name       string
	VersionCanon, Version string
	Yanked                bool
	Reason                string
	Line                  []byte
}

// Published is the event package.published of a publish or a copy that stored a crate version (R-CARGO-010, R-CARGO-013): the .crate,
// the auto claim's outcome and the shadowing check's for the crate's first version.
type Published struct {
	RepoKey string
	// Canonical is the crate's canonical name, Name its spelling; Version the version as published.
	Canonical, Name, Version string
	// Path is the .crate's path; SHA256 and Size are its.
	Path   string
	SHA256 [32]byte
	Size   int64
	Actor  string
	// Claim is the outcome of the name's auto claim, "" when the version is not the crate's first.
	Claim string
	// ShadowUndetermined says that the shadowing check of the first version could not determine its answer; Shadowed are the pairs of
	// a virtual repository and its remote member whose crate the publish shadows (R-REPO-048).
	ShadowUndetermined bool
	Shadowed           []ShadowPair
	// CopiedFrom is the source repository ("<project>/<key>") of a version a copy stored, "" for a publish.
	CopiedFrom string
}

// ShadowPair names a virtual repository and its remote member, both "<project>/<key>".
type ShadowPair struct{ Virtual, Remote string }
