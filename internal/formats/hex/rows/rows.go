// Package rows holds the values that cross the Hex format's data port (formats/hex.md R-HEX-010 to R-HEX-015): the format
// (internal/formats/hex) and its data port (internal/formatdata/hex) both import it, and it imports nothing of either. It is a leaf.
package rows

import (
	"errors"
	"time"
)

// The refusals of the data port's SignRegistry (R-HEX-006, Q-HEX-117): the repository has no primary key, or its primary key is no longer
// the one whose public part the caller read.
var (
	ErrNoSigningKey      = errors.New("hex: the repository has no signing key")
	ErrSigningKeyChanged = errors.New("hex: the repository's signing key changed")
)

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
	// Retired is the release's retirement, nil for none (R-HEX-014).
	Retired *Retirement
	// DocsItem is the item of its documentation, 0 for none (R-HEX-013).
	DocsItem int64
}

// Live says that the repository serves the release's tarball: it holds it and it is not in the trash.
func (h Held) Live() bool { return h.Stored && !h.Trashed }

// Detail is a release as the package's information shows it (R-HEX-015): the releases of Served, with their metadata.
type Detail struct {
	Version       string
	OuterChecksum [32]byte
	Requirements  []Requirement
	Meta          Meta
	Retired       *Retirement
	// HasDocs says that the release's documentation is stored and not in the trash (R-HEX-013).
	HasDocs                bool
	PublishedAt, ChangedAt time.Time
}

// Served is a release as a package's Package renders it (R-HEX-004): the releases the repository serves, in Elixir's order.
type Served struct {
	Version                      string
	InnerChecksum, OuterChecksum [32]byte
	Requirements                 []Requirement
	// Retired is the release's retirement, nil for none (R-HEX-014).
	Retired *Retirement
	// PublishedAt is when the release was stored, for a remote's the time its upstream names, Unix time 0 for none; ChangedAt when its
	// row last changed.
	PublishedAt, ChangedAt time.Time
	// Unknown are the fields of the upstream's release Quader does not know, as they came (Q-HEX-44); empty for a local's.
	Unknown []byte
	// Held says that the repository stores the release's tarball: every release of a local, of a remote those it fetched.
	Held bool
}

// Withheld is a release whose tarball a repository stores and does not serve, because the malware gate found it infected and nobody
// released it (Q-HEX-59).
type Withheld struct {
	RepoID        int64
	Name, Version string
}

// Requirement is one dependency of a release, as Package's Dependency carries it (Q-HEX-7: without a repository).
type Requirement struct {
	Name        string `json:"name"`
	Requirement string `json:"requirement"`
	Optional    bool   `json:"optional,omitempty"`
	// App is the dependency's OTP application, "" when it is the package's name.
	App string `json:"app,omitempty"`
	// Unknown are the fields of the upstream's dependency Quader does not know (Q-HEX-44); empty for a local's.
	Unknown []byte `json:"unknown,omitempty"`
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

// RetireChange is one change of a release's retirement (R-HEX-014), with what its audit event names.
type RetireChange struct {
	RepoID        int64
	RepoKey       string
	Actor         string
	Name, Version string
	// Retired is the retirement to hold, nil to unretire; Text is it as the platform's yank reads it (api-and-ui.md R-API-085), the
	// event's reason.
	Retired *Retirement
	Text    string
}

// ViewVersion is a release as the package screens show it (R-HEX-023, R-HEX-024): the row of the generic version with the id. The
// registry's order and the item's state are not asked: a release in the trash describes itself too.
type ViewVersion struct {
	ID            int64
	Name          string
	InnerChecksum [32]byte
	// Readme is the release's README: its name always, its text when the read asked for it (R-HEX-023).
	Readme Readme
	Detail
}

// Listed is a live release as names and versions list it (R-HEX-012).
type Listed struct {
	Name, Version string
	Retired       bool
	// ChangedAt is when the release's row last changed.
	ChangedAt time.Time
}

// Published is the event package.published of a publish, a deploy or a copy that stored a release (R-HEX-010, R-HEX-011, R-HEX-014): the tarball, the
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
	// CopiedFrom is the source repository ("<project>/<key>") of a release a copy stored, "" for a publish.
	CopiedFrom string
}

// ShadowPair is a virtual repository and a remote member of it that serves the name of a package's first release (R-REPO-048).
type ShadowPair struct {
	Virtual, Remote string
}

// Upstream is an upstream's verified Package as a remote stores it (R-HEX-016): every release it lists that Quader can list too.
type Upstream struct {
	RepoID int64
	Name   string
	// Unknown are the fields of the Package Quader does not know, as they came (Q-HEX-44).
	Unknown  []byte
	Releases []UpstreamRelease
}

// UpstreamRelease is one release of an upstream's Package.
type UpstreamRelease struct {
	Version                      string
	Precedence                   []byte
	InnerChecksum, OuterChecksum [32]byte
	Requirements                 []Requirement
	Retired                      *Retirement
	Unknown                      []byte
	// PublishedAt is the time the upstream names, Unix time 0 for none.
	PublishedAt time.Time
}

// Replaced is a release whose tarball a remote holds and whose upstream's verified Package names another outer checksum since
// (formats/hex.md Q-HEX-108): the publisher replaced it.
type Replaced struct {
	Version string
	// Held is the outer checksum of the tarball the remote holds, Listed the one the upstream lists now.
	Held, Listed [32]byte
	ItemID       int64
}

// ReplacedEvent is the audit event of a release whose held tarball a remote removed because its upstream replaced it.
type ReplacedEvent struct {
	RepoKey, Name, Version, Path string
	Held, Listed                 [32]byte
}

// UpstreamPackage is what a remote keeps of an upstream's Package besides its releases.
type UpstreamPackage struct {
	ReadAt  time.Time
	Unknown []byte
}

// KeyLists are an upstream's key lists as they came, nil for one the remote does not hold (R-HEX-016).
type KeyLists struct {
	Intermediate, Signing []byte
}

// The names of the key lists, as hex_key_lists holds them.
const (
	ListIntermediate = "intermediate"
	ListSigning      = "signing"
)
