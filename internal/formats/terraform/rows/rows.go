// Package rows holds the values of the terraform format's data port (Q-ARCH-193): what the side tables tf_versions, tf_files and
// tf_tombstones keep of a version (formats/terraform.md R-TF-003, R-TF-004, R-TF-006, R-TF-011), the documentation set of a provider
// version in tf_doc_sets and tf_doc_pages (R-TF-023), what the package view reads back, the
// signing keys of tf_signing_keys without their private part (R-TF-008) and what their rotation stores (R-TF-021), and the rendering
// of a version's SHA256SUMS, which the publish signs and the data package's jobs compare with a stored one. The format
// (internal/formats/terraform) and its data package (internal/formatdata/terraform) share them; the package imports nothing but the
// standard library.
package rows

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"time"
)

// The kinds of a version (R-TF-001, Q-TF-1): one repository holds modules and providers.
const (
	KindModule   = "module"
	KindProvider = "provider"
)

// PropertySubdirectory is the property of a remote's module archive that names the module's subdirectory in it, "" for the repository's
// root (Q-TF-99): the fill records it from the stored download answer, and the download answer of the held version reads it, so neither
// that answer nor the upstream is needed once the archive is stored. An archive whose fill did not know the subdirectory carries none.
const PropertySubdirectory = "terraform.subdirectory"

// PropertyUnencryptedSource is the property of a remote's module archive that Quader fetched over HTTP without TLS, because the
// upstream's download answer named it so (Q-TF-109): "true". The version's details show it; an archive fetched over TLS carries none.
const PropertyUnencryptedSource = "terraform.unencryptedSource"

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
	// Readme is a module's README as the version was stored (R-TF-022); the zero value for none and for every provider. ViewRows fills
	// its text only when it is asked for.
	Readme Readme
	// Interface is what the module's root declares in its .tf files (R-TF-022, Q-TF-90): its inputs, outputs and required_version; nil
	// for a module without a .tf file the reader read and for every provider. ViewRows reads it only with the version's details.
	Interface *Interface
	// Views are the module's submodules and examples that the archive documents (R-TF-022, Q-TF-88), sorted by path; none for a provider.
	// ViewRows names them without their README's text and interface.
	Views []ModuleView
	Files []File
}

// ModuleView is a submodule or an example of a module version (R-TF-022, Q-TF-88): a directory modules/<name> or examples/<name> below
// the module's root, the path a client writes after "//" in a module source, with its README.
type ModuleView struct {
	// Path is "modules/<name>" or "examples/<name>".
	Path   string
	Readme Readme
	// Interface is what the view's .tf files declare; nil for none.
	Interface *Interface
}

// MaxModuleViews bounds the views of a version (Q-TF-88): the first submodules and examples the archive names are kept.
const MaxModuleViews = 64

// Interface is what the .tf files of a module's directory declare, read without evaluating anything (R-TF-022, Q-TF-90): its variable
// blocks as inputs and its output blocks as outputs, each sorted by name, the constraints of its terraform blocks' required_version as
// written, the files the reader skipped with the reason, and Cut when a bound of the reader left entries out. Stored as JSON
// (tf_versions.interface, tf_module_views.interface).
type Interface struct {
	Inputs           []Input   `json:"inputs"`
	Outputs          []Output  `json:"outputs"`
	RequiredVersions []string  `json:"requiredVersions,omitempty"`
	Skipped          []Skipped `json:"skipped,omitempty"`
	Cut              bool      `json:"cut,omitempty"`
}

// Input is a variable block: its type and default as the source writes them, its description where it is a literal text, whether it is
// sensitive and whether it accepts null (true unless nullable = false). Default is nil for a variable without one: a required input.
type Input struct {
	Name        string  `json:"name"`
	Type        string  `json:"type,omitempty"`
	Default     *string `json:"default,omitempty"`
	Description string  `json:"description,omitempty"`
	Sensitive   bool    `json:"sensitive,omitempty"`
	Nullable    bool    `json:"nullable"`
}

// Output is an output block: its description where it is a literal text, and whether it is sensitive.
type Output struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Sensitive   bool   `json:"sensitive,omitempty"`
}

// Skipped is a .tf file the reader did not read, and why.
type Skipped struct {
	File   string `json:"file"`
	Reason string `json:"reason"`
}

// RequiredVersion is the constraint every required_version of the interface sets together, joined with ", " as Terraform reads several
// (each must hold); "" for none and for a nil interface.
func (i *Interface) RequiredVersion() string {
	if i == nil {
		return ""
	}
	return strings.Join(i.RequiredVersions, ", ")
}

// RemoteSums is the SHA256SUMS a remote stores for a provider version it checked (R-TF-016): the SHA-256 of the stored document, the
// subject of the upstream's signature, and SignedBy, the key that verified the version, "" for an upstream that returned no keys.
type RemoteSums struct {
	SHA256   [32]byte
	SignedBy string
}

// Readme is the README of a module version (R-TF-022): the name of its file at the module's root as the archive spells it, and its
// text, at most MaxReadmeBytes of valid UTF-8 without a NUL. A Readme without a file is none.
type Readme struct {
	File, Text string
}

// MaxReadmeBytes bounds the stored text of a README, as an npm or a NuGet README and a Helm chart's are bounded (64 KiB); the rest is
// cut.
const MaxReadmeBytes = 64 << 10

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
	// Unencrypted is true for a remote's module archive that carries PropertyUnencryptedSource (Q-TF-109); ViewRows reads it.
	Unencrypted bool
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

// ViewWant is what ViewRows reads beyond the rows of a version: the README's text, and a module's views (R-TF-022).
type ViewWant struct {
	Readme, Views bool
}

// ViewRow is what the package screens read of a version, by the generic version's id.
type ViewRow struct {
	VersionID int64
	Version
	// HasReadme says that the version has a README, whether or not its text was read.
	HasReadme bool
	// Docs is the head of the version's documentation set (R-TF-023); nil when it has none.
	Docs *DocHead
}

// The kinds of a page of a provider's documentation (R-TF-023): the categories the public registries group a provider's pages by, as
// registry.terraform.io's API names them. DocKinds is the order of the index.
const (
	DocOverview           = "overview"
	DocGuides             = "guides"
	DocResources          = "resources"
	DocDataSources        = "data-sources"
	DocEphemeralResources = "ephemeral-resources"
	DocListResources      = "list-resources"
	DocActions            = "actions"
	DocFunctions          = "functions"
)

// DocKinds are the kinds of a page in the order of the index (R-TF-023).
func DocKinds() []string {
	return []string{DocOverview, DocGuides, DocResources, DocDataSources, DocEphemeralResources, DocListResources, DocActions, DocFunctions}
}

// DocKindOrder is the place of a kind in the order of the index; an unknown kind comes last.
func DocKindOrder(kind string) int {
	for i, k := range DocKinds() {
		if k == kind {
			return i
		}
	}
	return len(DocKinds())
}

// The sources of a documentation set (R-TF-023, R-TF-024): the archive of a publish, or an upstream registry's documentation of a
// remote's provider version. Nothing else of the set depends on its source.
const (
	DocSourcePublish  = "publish"
	DocSourceRegistry = "registry"
)

// DocPage is one page of a provider version's documentation (R-TF-023).
type DocPage struct {
	// Kind is one of DocKinds; Slug the page's name within its kind: the file name without the provider's prefix and the extension,
	// "index" for the overview.
	Kind, Slug string
	// Title, Subcategory and Description are the front matter's page_title, subcategory and description; "" where it has none.
	Title, Subcategory, Description string
	// Body is the Markdown without its front matter, cut at the bound of a page.
	Body string
	// Truncated says that Body was cut.
	Truncated bool
}

// DocSet is the documentation of a provider version as one source delivers it (R-TF-023).
type DocSet struct {
	// Source is DocSourcePublish or DocSourceRegistry.
	Source string
	// Pages are in the order of the index.
	Pages []DocPage
	// Ignored counts the files of the source that are no page: another folder, another extension, a second page of a name.
	Ignored int
}

// DocHead is what the package view announces of a set: its source, the number of its pages and the number its source lists. A set
// a remote fetches from its upstream holds fewer pages than it lists while it is fetched, after its attempts ran out, or when the
// upstream lists more than a set holds (R-TF-024); a publish's set holds every page it lists.
type DocHead struct {
	Source string
	Pages  int
	Listed int
	// FetchStopped says that a remote's set in part gets no further page until another zip of its version is stored: it holds the pages
	// a set holds, or its take-ups without progress are spent and no fetch of it is queued or running (R-TF-024, Q-TF-118).
	FetchStopped bool
}

// Partial says that the set holds fewer pages than its source lists.
func (h DocHead) Partial() bool { return h.Pages < h.Listed }

// DocEntry is a page in the index of a set: everything but its body.
type DocEntry struct {
	Kind, Slug, Title, Subcategory string
}

// DocIndex is the index of a set (R-TF-023): its head, when it was written, how many files its source held that are no page, and its
// pages in the order of the index.
type DocIndex struct {
	DocHead
	Ignored int
	BuiltAt time.Time
	Entries []DocEntry
	// License is what the upstream says of the licence of a registry set's source; empty for a publish (Q-TF-95).
	License DocLicense
}

// DocLicense is what an upstream says of the licence of a set's source (Q-TF-95).
type DocLicense struct {
	// SPDX are the identifiers joined by ", "; URL the address of the licence file, "" where the upstream names none.
	SPDX, URL string
}

// The states of a signing key (R-TF-008); next and retired are the rotation's (R-TF-021).
const (
	KeyPrimary = "primary"
	KeyNext    = "next"
	KeyRetired = "retired"
)

// The origins of a signing key (R-TF-021): Quader generated it, or an administrator imported it as the next key.
const (
	KeyGenerated = "generated"
	KeyImported  = "imported"
)

// SigningKey is a signing key of a local repository without its private part (R-TF-008).
type SigningKey struct {
	// Fingerprint is the v4 fingerprint in 40 upper-case hexadecimal digits.
	Fingerprint string
	// Algorithm is the OpenPGP public-key algorithm number (1, RSA); Bits the modulus size.
	Algorithm, Bits int
	// KeyCreated is the key's own creation time: for a generated key an hour before the transaction that generated it.
	KeyCreated time.Time
	State      string
	// Origin is KeyGenerated or KeyImported.
	Origin string
	// PublicKey is the armored public key.
	PublicKey string
	CreatedAt time.Time
	// PromotedAt is when a next key became the primary one; RetiredAt when the key was retired. Nil while it did not happen.
	PromotedAt, RetiredAt *time.Time
	// Unsigned counts, for the next key, the provider versions the repository serves that it has not signed yet: the promotion waits
	// until it is 0 (R-TF-021). 0 for every other key.
	Unsigned int64
}

// NewKey is the next key an administrator creates (R-TF-021): generated by Quader, or imported from Armored, an ASCII-armored secret
// key that Passphrase opens. The caller clears both after the call.
type NewKey struct {
	RepoID   int64
	Generate bool
	Armored  []byte
	// Passphrase opens a protected Armored; it is used once and never stored.
	Passphrase []byte
	// Actor is the principal's id, "" for none.
	Actor string
}

// Signature is what the data port's signing answers: the binary detached signature and the fingerprint of the key that made it.
type Signature struct {
	Signature   []byte
	Fingerprint string
}

// ServedKey is the key a provider version's download answer names (R-TF-007, R-TF-021, Q-TF-55): the primary key when the version has
// its signature, else the key that signed the version at its publish.
type ServedKey struct {
	Fingerprint string
	// PublicKey is the key's armored public key.
	PublicKey string
	// Stored says the key's signature is a row of tf_signatures, served at the name with the key's ID (ResignedSigName); false names
	// the file the publish stored. A copied version has no such file: every signature of it is a row (Q-TF-84).
	Stored bool
}

// CopyInput is a version a copy gives a target repository (R-TF-011, storage.md R-STOR-019): the source's rows of the version, its
// files and its documentation set are written again under the target, the files on the target items the copy linked.
type CopyInput struct {
	SourceRepoID, TargetRepoID int64
	Name, Version              string
	PublishedBy                string
	// SignedBy is the fingerprint of the target's key that signed a copied provider version; "" for a module.
	SignedBy string
	// Items maps each copied source item to the target item linked to its blob; a source file without an entry (the publish's signature
	// of the source) gets no row in the target.
	Items map[int64]int64
}

// RenderSHA256SUMS renders a provider version's SHA256SUMS from Quader's own digests (R-TF-007, storage.md Q-STOR-640): one line
// "<hex>  <file>" per zip, sorted by file name, each ended by LF, as the release tooling of the public registries writes it. sums maps a
// zip's file name to its SHA-256. The publish signs what it renders, and the reindex and the job terraform-resign compare a stored
// SHA256SUMS with it (R-TF-011, R-TF-021).
func RenderSHA256SUMS(sums map[string][]byte) []byte {
	names := make([]string, 0, len(sums))
	for n := range sums {
		names = append(names, n)
	}
	sort.Strings(names)
	var b bytes.Buffer
	for _, n := range names {
		fmt.Fprintf(&b, "%x  %s\n", sums[n], n)
	}
	return b.Bytes()
}

// ResignedSigName is the file name of a stored signature of a version's SHA256SUMS by a key other than the publish's (Q-TF-55): the
// name of SHA256SUMS with the key's 64-bit ID in upper-case hexadecimal before ".sig", as the public registries name a signature by one
// of several keys. sums is the name of the version's SHA256SUMS.
func ResignedSigName(sums, keyID string) string { return sums + "." + keyID + ".sig" }

// Published is what the audit event package.published of a publish names (R-TF-004, R-TF-006): the repository, the package, the
// version and its files at their stored paths; for a first version the outcome of its auto claim and of its shadowing check
// (R-REPO-023, R-REPO-048, R-TF-020).
type Published struct {
	RepoID           int64
	Package, Version string
	Actor            string
	Files            []PublishedFile
	// Claim is the auto claim's outcome for the event ("" when none was asked); ShadowUndetermined says that the shadowing check could
	// not decide and the publish went on as manage allows; Shadowed are the pairs (virtual, remote) whose remote member serves the name,
	// for repository.remote_package_shadowed.
	Claim              string
	ShadowUndetermined bool
	Shadowed           []ShadowPair
	// CopiedFrom is the source repository ("<projectKey>/<repoKey>") of a version a copy gave the repository, "" for a publish.
	CopiedFrom string
}

// ShadowPair names a virtual repository and the remote member of it that serves a name a publish shadows (R-REPO-048).
type ShadowPair struct {
	Virtual, Remote string
}

// PublishedFile is one stored file of a publish.
type PublishedFile struct {
	Path   string
	SHA256 [32]byte
	Size   int64
}
