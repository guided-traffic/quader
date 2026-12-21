// Package rows holds the values that cross the data port of the vsx format (formats/vsx.md R-VSX-013): what a remote and a publish write
// of an extension, of its versions per target platform and of a stored .vsix, and what the format reads back. internal/formats/vsx (edge) and
// internal/formatdata/vsx (domain) import it, and it imports nothing of Quader, so neither reaches into the other.
package rows

import (
	"encoding/json"
	"time"
)

// Extension is an extension a repository knows: its ID folded (the identity, names.Fold) and as the upstream spells it, its display name
// and the facts of the upstream's document that the screens and the gallery's answers show (R-VSX-025), as JSON.
type Extension struct {
	Folded      string
	Namespace   string
	Name        string
	DisplayName string
	Facts       []byte
}

// Listed is an extension with every version and platform the repository's rows hold of it, as the gallery's answers are rendered from
// them (R-VSX-007).
type Listed struct {
	Extension
	Versions []Version
}

// Version is one version of an extension for one target platform, as the upstream's document lists it (R-VSX-013): its time is the
// upstream's timestamp, zero where the document names none.
type Version struct {
	Version  string
	Platform string
	// SortKey orders versions by SemVer's precedence (version.Key).
	SortKey     []byte
	PublishedAt time.Time
	// SeenAt is when the repository first wrote the row, which the minimum release age counts from where PublishedAt is zero (R-VSX-022);
	// zero for a row not read back from the store.
	SeenAt       time.Time
	PreRelease   bool
	Engine       string
	Dependencies []string
	Pack         []string
	Web          bool
	// SignatureListed and SHA256Listed say that the document names a .sigzip and a .sha256 of the version; KeyID is the ID of the key
	// its files.publicKey names, "" for none.
	SignatureListed bool
	SHA256Listed    bool
	KeyID           string
	// Page is the stored document that lists the version, "" for a version no stored document lists any more and that is held because
	// its .vsix is stored (R-REPO-079), and for every version of a local repository.
	Page string
	// Assets are the kinds of the documents the stored .vsix of the version holds (Asset* below), none where it is not stored.
	Assets []string
}

// The kinds of the documents of a .vsix a file's row lists (Version.Assets): the members of an Open VSX object's files.
const (
	AssetVSIXManifest = "vsixmanifest"
	AssetReadme       = "readme"
	AssetChangelog    = "changelog"
	AssetLicense      = "license"
	AssetIcon         = "icon"
)

// Contents is what a .vsix says of itself, as its row keeps it (Q-VSX-85): the ID as written, the texts of the extension and the facts of
// the version. The texts are bounded by the format that writes them.
type Contents struct {
	Namespace    string   `json:"namespace,omitempty"`
	Name         string   `json:"name,omitempty"`
	DisplayName  string   `json:"displayName,omitempty"`
	Description  string   `json:"description,omitempty"`
	License      string   `json:"license,omitempty"`
	Homepage     string   `json:"homepage,omitempty"`
	Repository   string   `json:"repository,omitempty"`
	Bugs         string   `json:"bugs,omitempty"`
	Categories   []string `json:"categories,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	Engine       string   `json:"engine,omitempty"`
	Dependencies []string `json:"dependencies,omitempty"`
	Pack         []string `json:"pack,omitempty"`
	PreRelease   bool     `json:"preRelease,omitempty"`
	Web          bool     `json:"web,omitempty"`
}

// Extension is the row of the extension a local repository keeps of its newest version's contents: the facts in the members the
// upstream's document has.
func (c Contents) Extension(folded string) Extension {
	facts, _ := json.Marshal(struct { //nolint:errchkjson // strings encode
		Description string   `json:"description,omitempty"`
		License     string   `json:"license,omitempty"`
		Homepage    string   `json:"homepage,omitempty"`
		Repository  string   `json:"repository,omitempty"`
		Bugs        string   `json:"bugs,omitempty"`
		Categories  []string `json:"categories,omitempty"`
		Tags        []string `json:"tags,omitempty"`
	}{c.Description, c.License, c.Homepage, c.Repository, c.Bugs, c.Categories, c.Tags})
	return Extension{Folded: folded, Namespace: c.Namespace, Name: c.Name, DisplayName: c.DisplayName, Facts: facts}
}

// The results of the signature check of a stored .vsix (R-VSX-015).
const (
	SignatureVerified       = "verified"
	SignatureNotSigned      = "not_signed"
	SignatureKeyUnavailable = "key_unavailable"
)

// File is a stored .vsix, with the outcome of its signature check and the key it was checked with (a local's is not signed), what it says
// of itself and the kinds of the documents it holds.
type File struct {
	ItemID    int64
	Version   string
	Platform  string
	Signature string
	KeyID     string
	Contents  Contents
	Assets    []string
}

// Held is the .vsix a repository stores of a version and platform: its digest, and whether it lies in the trash.
type Held struct {
	SHA256  [32]byte
	Trashed bool
}

// Source is the row of a live .vsix a copy reads: the extension's folded ID, the file and its digest.
type Source struct {
	Folded string
	File
	SHA256 [32]byte
}

// LiveFile is a live .vsix of an extension: its version, platform and path.
type LiveFile struct {
	Version, Platform, Path string
}

// Search is what a search asks of a local repository's extensions (R-VSX-030): each empty member asks for nothing.
type Search struct {
	Text, Category, Tag, Platform string
}

// Hit is an extension a search found, with what the answer orders it by.
type Hit struct {
	Folded      string
	DisplayName string
	PublishedAt time.Time
}

// Published is what a publish records in the audit log.
type Published struct {
	// RepoKey names the repository, "<project>/<key>".
	RepoKey, Name, Version, Path string
	SHA256                       [32]byte
	Size                         int64
	// Actor is the principal's ID.
	Actor string
	// Claim is the outcome of the namespace auto claim of a name's first version, "" for a later one.
	Claim string
	// ShadowUndetermined says the shadowing check could not decide; Shadowed are the packages of remote members the version shadows.
	ShadowUndetermined bool
	Shadowed           []ShadowPair
	// CopiedFrom is the repository a copy took the version from, "" for a publish.
	CopiedFrom string
}

// ShadowPair is a virtual repository in which a published name shadows a remote member's.
type ShadowPair struct{ Virtual, Remote string }

// ViewFile is a live .vsix of a version as an extension's page reads it (R-VSX-025): its platform, its signature's check and key, and the
// stored item, whose readme and icon the page reads out of it.
type ViewFile struct {
	VersionID int64
	Platform  string
	Signature string
	KeyID     string
	Path      string
	Size      int64
	SHA256    []byte
}

// Asset is a member of a stored .vsix its manifest names for an asset type (the readme, the icon), at most the bound it was read with.
type Asset struct {
	Name string
	Data []byte
	Cut  bool
}
