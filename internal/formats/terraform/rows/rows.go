// Package rows holds the values of the terraform format's data port (Q-ARCH-193): what the side tables tf_versions, tf_files and
// tf_tombstones keep of a version (formats/terraform.md R-TF-003, R-TF-004, R-TF-006, R-TF-011), what the package view reads back, and
// the signing keys of tf_signing_keys without their private part (R-TF-008). The format
// (internal/formats/terraform) and its data package (internal/formatdata/terraform) share them; the package imports nothing but the
// standard library.
package rows

import "time"

// The kinds of a version (R-TF-001, Q-TF-1): one repository holds modules and providers.
const (
	KindModule   = "module"
	KindProvider = "provider"
)

// Version is the row of a stored version and its files.
type Version struct {
	RepoID int64
	// Name is the normalized package name: "<ns>/<name>/<system>" of a module in lower case.
	Name    string
	Version string
	Kind    string
	// SortKey is the precedence key of the version (internal/formats/terraform/version.Key).
	SortKey     []byte
	PublishedBy string
	PublishedAt time.Time
	// Protocols are the plugin protocols of a provider version (its manifest's metadata.protocol_versions); nil for a module.
	Protocols []string
	// SignedBy is the fingerprint of the key that signed a provider version's SHA256SUMS; "" for a module.
	SignedBy string
	Files    []File
}

// File is one stored file of a version: a module's archive, or a file of a provider version.
type File struct {
	// Name is the stored path below the version's folder: "archive.tar.gz", "terraform-provider-inventory_0.3.0_linux_amd64.zip",
	// "publisher/terraform-provider-inventory_0.3.0_SHA256SUMS".
	Name   string
	ItemID int64
	SHA256 [32]byte
	Size   int64
	// H1 is the h1: hash of a provider zip as Terraform records it; "" for every other file.
	H1 string
}

// Tombstone is the number of a deleted version (R-TF-003): it is never accepted again.
type Tombstone struct {
	Name, Version, Kind string
	// SHA256 is the digest of the deleted version's lead file.
	SHA256    [32]byte
	DeletedAt time.Time
	DeletedBy string
}

// VersionKey names a version the package screens ask about: the generic version's id with the repository, the package and the
// version it stands for.
type VersionKey struct {
	VersionID     int64
	RepoID        int64
	Name, Version string
}

// ViewRow is what the package screens read of a version, by the generic version's id.
type ViewRow struct {
	VersionID int64
	Version
}

// The states of a signing key (R-TF-008); next and retired are the rotation's (R-TF-021).
const (
	KeyPrimary = "primary"
	KeyNext    = "next"
	KeyRetired = "retired"
)

// SigningKey is a signing key of a local repository without its private part (R-TF-008).
type SigningKey struct {
	// Fingerprint is the v4 fingerprint in 40 upper-case hexadecimal digits.
	Fingerprint string
	// Algorithm is the OpenPGP public-key algorithm number (1, RSA); Bits the modulus size.
	Algorithm, Bits int
	// KeyCreated is the key's own creation time, an hour before the transaction that generated it.
	KeyCreated time.Time
	State      string
	// PublicKey is the armored public key.
	PublicKey string
	CreatedAt time.Time
}

// Signature is what the data port's signing answers: the binary detached signature and the fingerprint of the key that made it.
type Signature struct {
	Signature   []byte
	Fingerprint string
}

// Published is what the audit event package.published of a publish names (R-TF-004, R-TF-006): the repository, the package, the
// version and its files at their stored paths.
type Published struct {
	RepoID           int64
	Package, Version string
	Actor            string
	Files            []PublishedFile
}

// PublishedFile is one stored file of a publish.
type PublishedFile struct {
	Path   string
	SHA256 [32]byte
	Size   int64
}
