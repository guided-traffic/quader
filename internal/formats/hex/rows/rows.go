// Package rows holds the values that cross the Hex format's data port (formats/hex.md R-HEX-010 to R-HEX-012): the format
// (internal/formats/hex) and its data port (internal/formatdata/hex) both import it, and it imports nothing of either. It is a leaf.
package rows

import "time"

// Release is a row of hex_releases as a publish or a deploy writes it (R-HEX-010, R-HEX-012): one release of a package in a
// repository. A write sets the publication and change times to the transaction's time.
type Release struct {
	RepoID int64
	// Name and Version are the package's name and the release's version as Hex writes them; Precedence is the version's place in
	// Elixir's order (hexver.Precedence), by which the releases of a package are listed.
	Name, Version string
	Precedence    []byte
	// ItemID is the tarball's item.
	ItemID int64
	// InnerChecksum and OuterChecksum are the tarball's two checksums (R-HEX-005).
	InnerChecksum, OuterChecksum [32]byte
	// Requirements are the release's dependencies in the tarball's order.
	Requirements []Requirement
	// Meta is what the screens and the package's information show of the release's metadata.config.
	Meta Meta
	// Readme is the README of contents.tar.gz, cut at 64 KiB; zero for none (Q-HEX-55).
	Readme Readme
}

// Held is what admitting a release reads of the row of its version (Q-HEX-12).
type Held struct {
	Version                      string
	InnerChecksum, OuterChecksum [32]byte
	// Stored is false for a row without a tarball of the repository: one whose tarball was removed for good.
	Stored bool
	// Trashed is true for a tarball in the trash.
	Trashed bool
}

// Served is a release as a package's Package renders it (R-HEX-004): the releases the repository serves, in Elixir's order.
type Served struct {
	Version                      string
	InnerChecksum, OuterChecksum [32]byte
	Requirements                 []Requirement
	// Retired is the release's retirement, nil for none (R-HEX-014).
	Retired *Retirement
	// PublishedAt is when the release was stored; ChangedAt when its row last changed.
	PublishedAt, ChangedAt time.Time
}

// Requirement is one dependency of a release, as Package's Dependency carries it (Q-HEX-7: without a repository).
type Requirement struct {
	Name        string `json:"name"`
	Requirement string `json:"requirement"`
	Optional    bool   `json:"optional,omitempty"`
	// App is the dependency's OTP application, "" when it is the package's name.
	App string `json:"app,omitempty"`
}

// Meta is what a release keeps of its metadata.config for the screens and the package's information (R-HEX-015, R-HEX-023): the JSON
// of hex_releases.meta. A field the file leaves out is empty.
type Meta struct {
	App         string   `json:"app,omitempty"`
	Description string   `json:"description,omitempty"`
	Licenses    []string `json:"licenses,omitempty"`
	Links       []Link   `json:"links,omitempty"`
	BuildTools  []string `json:"buildTools,omitempty"`
	Elixir      string   `json:"elixir,omitempty"`
}

// Link is one of a package's links: its name and address.
type Link struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Readme is the README a release keeps: the file's name at the root of contents.tar.gz, its text and whether it was cut.
type Readme struct {
	Name string
	Text []byte
	Cut  bool
}

// Retirement is a release's retirement as Package's RetirementStatus carries it: Hex's reason (0 other, 1 invalid, 2 security,
// 3 deprecated, 4 renamed) and the message.
type Retirement struct {
	Reason  int32
	Message string
}

// Listed is a live release as names and versions list it (R-HEX-012).
type Listed struct {
	Name, Version string
	Retired       bool
	// ChangedAt is when the release's row last changed.
	ChangedAt time.Time
}

// Published is the event package.published of a publish or a deploy that stored a release (R-HEX-010, R-HEX-011): the tarball, the
// auto claim's outcome and the shadowing check's for the package's first release.
type Published struct {
	RepoKey       string
	Name, Version string
	// Path is the tarball's path; SHA256 (its outer checksum) and Size are its.
	Path   string
	SHA256 [32]byte
	Size   int64
	Actor  string
	// Claim is the outcome of the name's auto claim, "" when the release is not the package's first.
	Claim string
	// ShadowUndetermined says that the shadowing check of the first release could not ask every remote; Shadowed are the pairs it
	// found.
	ShadowUndetermined bool
	Shadowed           []ShadowPair
}

// ShadowPair is a virtual repository and a remote member of it that serves the name of a package's first release (R-REPO-048).
type ShadowPair struct {
	Virtual, Remote string
}
