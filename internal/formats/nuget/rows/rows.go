// Package rows holds the values that cross the data port of the NuGet format
// (Q-ARCH-193, D-1): the format, an edge package that runs no SQL, passes them to
// the store, and internal/formatdata/nuget, a domain package that may not import the
// format, receives them. Both import this leaf, which holds plain data and imports
// nothing of the module (the rule of WP3.0r: a format's rows leaf imports only
// internal/errs and the standard library).
//
// The store persists what the format decided. Every decision that needs the version
// order or the ID rules (the sort key, the URL form, the lowercased ID, SemVer 2.0.0
// classification) is the format's, so the values arrive computed.
package rows

import "time"

// Actor is who acts: the audit actor of the request, spelled with plain strings.
type Actor struct {
	// Kind is "user", "service_account", "ci", "break_glass", "anonymous" or, for a restore's replay, "system".
	Kind string
	// ID is the principal id, "" for none.
	ID         string
	Name       string
	TokenID    string
	AuthMethod string
}

// Audit is what an audit event of a write records beyond the write itself: the
// repository, the endpoint of the request and the actor.
type Audit struct {
	RepoKey  string
	Endpoint string
	Actor    Actor
}

// Origin values of nuget_version.origin.
const (
	OriginPush   = "push"
	OriginUpload = "upload"
	OriginCopy   = "copy"
	OriginCache  = "cache"
)

// Tombstone kinds of nuget_tombstone.kind.
const (
	TombstoneRemoved  = "removed"
	TombstoneReserved = "reserved"
)

// VersionInput is the NuGet row of one version to store in the transaction of a
// push, a copy or a remote cache fill (R-NUGET-005), with the package row locked and
// the core version row inserted by the core writer.
type VersionInput struct {
	RepoID    int64
	VersionID int64
	// LowerID is the normalized ID (packages.name), DeclaredID the casing of this
	// version's .nuspec, OriginalVersion the version string as the .nuspec has it and
	// LowerVersion the URL form (package_versions.version).
	LowerID, DeclaredID, OriginalVersion, LowerVersion string
	// SortKey is the order key of R-NUGET-003: byte order is version order.
	SortKey      []byte
	IsPrerelease bool
	IsSemver2    bool
	// PublishedAt is PostgreSQL's clock read after the row lock.
	PublishedAt time.Time
	// PackageTypes are the lowercased package type names, never empty.
	PackageTypes []string
	// Metadata is the extracted .nuspec metadata (R-NUGET-005), a JSON object.
	Metadata []byte
	// The parts of search_doc besides the ID, whose words the data port takes from DeclaredID
	// (id.Tokens); Tags are the tags, space separated.
	Title, Tags, Authors, Summary, Description string
	// Origin is one of the Origin values.
	Origin string
	// FullVersion is the full normalized form (package_versions.display_version, which the
	// core writer stores). The database store ignores it; the in-memory twin has no core
	// rows and reads it.
	FullVersion string
	// SHA512 is the digest of the .nupkg, hex-encoded in the journal entry of the
	// published event (R-NUGET-033). The blob holds the digest; the store does not
	// compare it, so the format passes what the spool computed.
	SHA512 []byte
	// Files are the stored files the event lists (R-OPS-016): the .nupkg.
	Files []File
	// Audit says who published and where; the event is written for every origin but
	// OriginCache, which no request wrote.
	Audit Audit
	// Claim is the outcome of the namespace auto claim of the first version
	// (R-REPO-023), "" for none.
	Claim string
	// Shadowing is what the shadowing check found of a first version (R-REPO-048).
	Shadowing Shadowing
}

// File is a stored file as the published event lists it.
type File struct {
	Path string
	// SHA256 is the hex digest.
	SHA256 string
	Size   int64
}

// ShadowPair is a virtual repository and the remote member it contains that serves the
// ID of a first push.
type ShadowPair struct{ Virtual, Remote string }

// Shadowing is what the shadowing check of a first push found: the pairs a push on the
// strength of manage shadows, and whether a remote member could not be asked
// (R-REPO-048).
type Shadowing struct {
	Shadowed     []ShadowPair
	Undetermined bool
}

// VersionFacts are what the acknowledged-retry rule and the immutability rule read
// about a stored version (R-NUGET-006), from PostgreSQL alone.
type VersionFacts struct {
	// Listed is the listing state.
	Listed bool
	// SHA512 is the digest of the stored .nupkg.
	SHA512 []byte
	// PublishedBy is the principal id of the publisher, "" for none.
	PublishedBy string
	// PublishedAt is when the version was published and Now PostgreSQL's clock
	// when it was read.
	PublishedAt, Now time.Time
}

// Tombstone is the tombstone of a version number (R-NUGET-006).
type Tombstone struct {
	// SHA512 is the digest of the removed .nupkg, or for a reserved number the
	// journaled one (Q-NUGET-10).
	SHA512 []byte
	// Kind is TombstoneRemoved or TombstoneReserved.
	Kind string
}

// SymbolFile is one PDB a symbol key names in a repository (R-NUGET-021): the version that holds it, the path of the
// extracted file, its kind and, for a Portable PDB, its checksum.
type SymbolFile struct {
	LowerID, LowerVersion string
	// Path is the canonical path of the extracted PDB, "{lower_id}/{lower_version}/.symbols/<entry path>".
	Path string
	// Kind is "portable" or "windows".
	Kind string
	// Checksum is the SHA-256 of a Portable PDB with its PDB ID zeroed; nil for a Windows PDB.
	Checksum []byte
}

// SymbolPackageInput is the symbol package of a version to store (R-NUGET-020).
type SymbolPackageInput struct {
	VersionID int64
	// ItemID is the .snupkg item.
	ItemID int64
	// RepositoryID is the repository that holds the version; the indexing job's arguments
	// name it (Q-NUGET-11).
	RepositoryID int64
	// First is set for the symbols that make an ID held only as copies of an upstream's versions the repository's own: what
	// package.published and repository.remote_package_shadowed record of them, nil for every other symbol package.
	First *FirstSymbols
}

// FirstSymbols is the publish of a symbol package that is the first own file of its ID (R-REPO-023).
type FirstSymbols struct {
	LowerID, LowerVersion string
	File                  File
	Audit                 Audit
	// Claim is the outcome of the namespace auto claim, and Shadowing what the shadowing check found.
	Claim     string
	Shadowing Shadowing
}

// CopySource is what a copy decides on of the source's version (storage.md R-STOR-019, R-NUGET-005): the ID and the version as its
// .nuspec declares them, the frameworks its dependency groups name, and the SHA-512 of its .nupkg, which a reserved number of the
// target compares (R-NUGET-006).
type CopySource struct {
	DeclaredID, OriginalVersion string
	Frameworks                  []string
	SHA512                      []byte
}

// CopyInput is a version a copy stores in a local repository from the source's rows (R-STOR-019, R-NUGET-005), with the target's
// package row locked and its core version row inserted.
type CopyInput struct {
	// SourceVersionID is the source's version row; VersionID and RepoID are the target's.
	SourceVersionID, VersionID, RepoID int64
	LowerID, LowerVersion              string
	// PublishedAt is PostgreSQL's clock read after the target's row lock.
	PublishedAt time.Time
	// Items maps each source item the copy linked anew in the target to its target item: the symbol package and the extracted PDBs
	// among them take their rows along (R-NUGET-020, R-NUGET-021).
	Items map[int64]int64
	// SHA512 is the digest of the .nupkg for the journal entry of package.published (R-NUGET-033); Files the files the event lists.
	SHA512 []byte
	Files  []File
	Audit  Audit
	// Claim is the outcome of the namespace auto claim of the target's first version, "" for none.
	Claim string
	// CopiedFrom is the source repository ("<projectKey>/<repoKey>"), which package.published names.
	CopiedFrom string
	// ExtractNuspec says that the copy took no .nuspec along (a remote's version): the store queues the job nuget-nuspec-extract of the
	// target's version in the copy's transaction, which stores the .nuspec out of the copied .nupkg, and the copy's request does so itself
	// for its first versions once the transaction committed (Q-NUGET-193).
	ExtractNuspec bool
}

// ExtractedNuspec is the payload of the .nuspec the job nuget-nuspec-extract stores out of a copied version's .nupkg (Q-NUGET-193): the
// format's commit hook links it to the version, as it links a push's.
type ExtractedNuspec struct {
	VersionID             int64
	LowerID, LowerVersion string
}
