// Package rows holds the values that cross the data port of the vsx format (formats/vsx.md R-VSX-013): what a remote writes of an
// extension, of its versions per target platform and of a stored .vsix, and what the format reads back. internal/formats/vsx (edge) and
// internal/formatdata/vsx (domain) import it, and it imports nothing of Quader, so neither reaches into the other.
package rows

import "time"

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
	// its .vsix is stored (R-REPO-079).
	Page string
}

// The results of the signature check of a stored .vsix (R-VSX-015).
const (
	SignatureVerified       = "verified"
	SignatureNotSigned      = "not_signed"
	SignatureKeyUnavailable = "key_unavailable"
)

// File is a .vsix a remote stored, with the outcome of its signature check and the key it was checked with.
type File struct {
	ItemID    int64
	Version   string
	Platform  string
	Signature string
	KeyID     string
}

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
