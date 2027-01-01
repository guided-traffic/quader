// Package rows holds the values that cross the data port of the npm format
// (Q-ARCH-193, D-1): the format, an edge package that runs no SQL, passes them to
// the store, and internal/formatdata/npm, a domain package that may not import the
// format, receives them. Both import this leaf, which holds plain data and
// imports nothing of the module.
//
// The store persists what the format decided. Every decision that needs the
// SemVer order (which version latest points to, whether the latest guard keeps
// it) is the format's, so the dist-tags travel as the complete map the package
// holds after the write.
package rows

import "time"

// Actor is who acts: the audit actor of the request, spelled with plain strings.
type Actor struct {
	// Kind is "user", "service_account", "ci", "break_glass" or "anonymous".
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

// PublishInput is one version to store in the transaction of a publish
// (R-NPM-007 step 5), with the package row locked and the version row inserted by
// the core writer.
type PublishInput struct {
	RepoID    int64
	PackageID int64
	VersionID int64
	// ItemID is the item of the version's tarball: the store writes the work of Quader's registry signature of it in the publish's
	// transaction (signatures.md R-SIG-049, R-SIG-050).
	ItemID int64
	// Name is the normalized package name, NameFold its look-alike fold
	// (name.Fold), Version the canonical version.
	Name, NameFold, Version string
	// Manifest is the stored manifest (R-NPM-007), a JSON object.
	Manifest         []byte
	Integrity        string // sha512-<base64>
	Shasum           string // SHA-1, 40 hex characters
	FileCount        int64
	UnpackedSize     int64
	HasInstallScript bool
	HasShrinkwrap    bool
	// Readme and ReadmeFilename are the README of the tarball; the store bounds
	// the text to what the column takes.
	Readme, ReadmeFilename string
	// Tag is the dist-tag the request carried. Tags are the dist-tags the package
	// holds after the publish, LatestKept says that the latest guard kept latest
	// where it was although the request carried it (R-NPM-016).
	Tag        string
	Tags       map[string]string
	LatestKept bool
	// At is PostgreSQL's clock read after the row lock (PackageWriter.BumpRevision).
	At time.Time
	// PublishedBy is the principal id of the publisher, "" for none.
	PublishedBy string
	// Claim is the outcome of the namespace auto claim, for the audit event.
	Claim string
	// Shadowing is what the shadowing check found of a first version (R-REPO-048).
	Shadowing Shadowing
	Audit     Audit
	// CopiedFrom names the repository a copy took the version from, "" for a publish: its npm.publish event then has the reason
	// "copied" and names the source (Q-NPM-97).
	CopiedFrom string
}

// CopySource is what a copy reads of the source's row of npm_versions (storage.md R-STOR-019, Q-NPM-97): the stored manifest and the
// facts of the tarball, which the target's row repeats; the bytes are the same.
type CopySource struct {
	Manifest                        []byte
	Integrity, Shasum               string
	FileCount, UnpackedSize         int64
	HasInstallScript, HasShrinkwrap bool
	Readme, ReadmeFilename          string
}

// VersionFacts are what the acknowledged-retry rule and the immutability rule read
// about a version (R-NPM-007 step 4, R-NPM-008), from PostgreSQL alone.
type VersionFacts struct {
	// Live is true when the version is stored and not trashed.
	Live bool
	// Tombstoned is true when the version was unpublished or moved out.
	Tombstoned bool
	// Integrity, PublishTag and PublishedBy are those of the live version.
	Integrity, PublishTag, PublishedBy string
	// PublishedAt is when the version was published and Age the time since, both on
	// PostgreSQL's clock.
	PublishedAt time.Time
	Age         time.Duration
}

// RetryInput records the acknowledgement of a publish retry (R-NPM-007 step 4): an
// audit event and no other change.
type RetryInput struct {
	Name, Version, Integrity, Tag string
	Audit                         Audit
}

// MismatchInput records that the manifest of a publish request differs from the
// package.json of its tarball (npm.publish.manifest_mismatch). Fields names the
// compared fields that differ; Mode is "reject" or "warn".
type MismatchInput struct {
	Name, Version string
	Fields        []string
	Mode          string
	Audit         Audit
}

// SetTagInput records the change of a dist-tag (R-NPM-016): Tags are the dist-tags
// after it, Previous the version Tag pointed to before ("" for none).
type SetTagInput struct {
	RepoID    int64
	PackageID int64
	Name      string
	Tag       string
	Version   string
	Previous  string
	Tags      map[string]string
	// ByRestore is true for the latest a restore from the trash can gives a package that has none: the change carries no journal entry,
	// because the replay of the restore gives it again (R-NPM-047).
	ByRestore bool
	// At is PostgreSQL's clock read after the row lock.
	At    time.Time
	Audit Audit
}

// DeprecateInput records a change of a version's deprecation (R-NPM-018, R-API-085): Message "" clears it.
type DeprecateInput struct {
	RepoID    int64
	PackageID int64
	VersionID int64
	Name      string
	Version   string
	Message   string
	// At is PostgreSQL's clock read after the row lock.
	At    time.Time
	Audit Audit
}

// DeleteTagInput records the removal of a dist-tag other than latest.
type DeleteTagInput struct {
	RepoID    int64
	PackageID int64
	Name      string
	Tag       string
	Previous  string
	Tags      map[string]string
	At        time.Time
	Audit     Audit
}

// TombstoneInput writes the tombstone of a live version, reading its integrity
// from the version row, stores the dist-tags the package holds without it and
// records npm.unpublish with its journal entry (R-NPM-008, R-NPM-016, R-NPM-017,
// R-NPM-047). Source is "unpublish" or "move".
type TombstoneInput struct {
	RepoID    int64
	PackageID int64
	VersionID int64
	Name      string
	Version   string
	Source    string
	// By is the principal id of the actor; a tombstone needs one.
	By   string
	Tags map[string]string
	At   time.Time
	// Audit is the audit context of the request; the journal entry names By.
	Audit Audit
}

// ClearTombstoneInput names the version a restore from the trash can brings back (R-NPM-008, storage.md R-STOR-023).
type ClearTombstoneInput struct {
	RepoID    int64
	VersionID int64
	Name      string
	Version   string
	// By is the principal id of the actor; the journal entry names it.
	By    string
	Audit Audit
}

// LocalPackage is what a package document renders from (R-NPM-010): the rows of
// one package read in one statement, so the revision, the dist-tags and the
// versions are those of one snapshot. Versions lists the versions the document
// holds, those that are neither trashed nor tombstoned.
type LocalPackage struct {
	PackageID int64
	// RevSeq is packages.rev_seq as the statement read it.
	RevSeq int64
	// CreatedAt is packages.created_at and ModifiedAt npm_packages.modified_at,
	// both from PostgreSQL's clock (R-NPM-012).
	CreatedAt, ModifiedAt time.Time
	Tags                  map[string]string
	Versions              []LocalVersion
	// Readme and ReadmeFilename are those of the version the latest tag points to.
	Readme, ReadmeFilename string
	// Served are the signing identities whose registry signatures the statement read, ascending (signatures.md R-SIG-045, R-SIG-050):
	// what Signatures of a version depends on besides the revision.
	Served []int64
}

// LocalVersion is one version of a document: its stored manifest (R-NPM-007), the
// deprecation message ("" for none), the publish time, and Quader's registry signatures
// of its tarball whose identity is listed, as the JSON array dist.signatures carries
// (signatures.md R-SIG-050; nil for none).
type LocalVersion struct {
	Version     string
	Manifest    []byte
	Deprecated  string
	PublishedAt time.Time
	Signatures  []byte
	// Copied marks a copy of an upstream's version (formats.VersionRow.Upstream).
	Copied bool
}

// RegistryKey is an entry of the keys document of a local npm repository
// (signatures.md R-SIG-050): Quader's keys, the same for every local repository of the
// installation. Expires is "" for a key that signs or is about to, else the moment its
// identity stopped signing in npm's form (ISO 8601 UTC with milliseconds).
type RegistryKey struct {
	KeyID, KeyType, Scheme, Key, Expires string
}

// LiveVersion is a version a document holds, with the id of its version row.
type LiveVersion struct {
	ID      int64
	Version string
}

// LocalTags are the dist-tags of a package with the revision they were read at.
type LocalTags struct {
	RevSeq int64
	Tags   map[string]string
}

// ShadowPair names a virtual repository and the remote member of it that serves the
// name a publish gives its local repository (R-REPO-048).
type ShadowPair struct{ Virtual, Remote string }

// Shadowing is what the shadowing check found when the publish proceeded: the pairs
// (V, R) that serve the name, for repository.remote_package_shadowed, and whether a
// remote member could not be asked (the publish event records shadowCheck:
// undetermined).
type Shadowing struct {
	Shadowed     []ShadowPair
	Undetermined bool
}

// RemoteVersion is the record of one version a stored upstream document lists
// (npm_remote_versions, R-NPM-024): what tarball serving needs, so that no tarball
// request parses a document. Integrity and Shasum are the upstream's dist values
// ("" for none) and PublishedAt its time[version] (zero for none). Repository is the
// version's repository member normalized as a local version's is (manifest.RepositoryURL,
// "" for one not so read), the publisher statement its provenance is held to; NamesRepository
// is false for an entry without the member, whose provenance is held to nothing
// (signatures.md R-SIG-084).
type RemoteVersion struct {
	Version, Integrity, Shasum string
	PublishedAt                time.Time
	Repository                 string
	NamesRepository            bool
}

// NameVersion names one version of a package.
type NameVersion struct{ Name, Version string }

// VersionRepository is the repository member of a local version's stored manifest as
// JSON (a string or an object with url), nil when it names none (signatures.md
// R-SIG-084).
type VersionRepository struct {
	NameVersion
	Repository []byte
}

// RemoteRepository is the normalized repository a remote's stored package document
// names for a version (npm_remote_versions.repository, signatures.md R-SIG-084).
type RemoteRepository struct {
	NameVersion
	URL string
}

// RemoteFill is the document a metadata fill of a remote repository stores, as the
// fill transaction records it (R-NPM-024). DocModified is its time.modified, zero
// when it has none or none that parses; FetchedAt is the time the core stores the
// document with, on PostgreSQL's clock, which caps the stored DocModified.
type RemoteFill struct {
	RepoID      int64
	Name        string
	DocSHA256   [32]byte
	DocModified time.Time
	FetchedAt   time.Time
	// Upstream is remote.url as the document was asked with it: time.modified orders documents of one address alone.
	Upstream string
	Versions []RemoteVersion
	// Search is what the search finds the document by and what its hit shows (R-NPM-037).
	Search SearchSource
	Audit  Audit
}

// RemoteApplied is what applying a fill did. Stale says that the document is a stale
// copy of the stored one (older time.modified), Superseded that the stored entry was
// fetched later than a document of the same or an unknown time.modified (the core keeps
// the later one, R-REPO-026): in both cases nothing was changed and the caller keeps
// the stored document. Newer says that the document has a later time.modified than the
// stored one although the stored entry was fetched later, so the entry takes it. Removed
// are the versions that went from listed to unlisted; Relisted those that came back.
type RemoteApplied struct {
	Stale, Superseded, Newer bool
	Removed                  []RemoteVersion
	Relisted                 []string
}

// TarballFacts is everything the serving of one tarball of a remote repository
// reads in one statement (R-NPM-025, R-NPM-026): the version's record, the state of
// the package document's cache entry and the settings that decide.
type TarballFacts struct {
	// Known says that a stored document listed the version at some time: a record exists.
	Known  bool
	Listed bool
	// Integrity and Shasum are the upstream's digests of the version.
	Integrity, Shasum string
	// DocStored says that the package document is stored (variant full); DocGone is
	// when it was marked gone upstream, zero for not gone.
	DocStored bool
	DocGone   time.Time
	// DocCurrent says that the document is not expired on PostgreSQL's clock and was
	// validated (a 200 or a 304) after the last restore of the installation: a cached
	// tarball waits for such a document (Q-NPM-13).
	DocCurrent bool
	// RefuseRemoved is npm.serveRemovedVersions set to false on the repository; the zero value is the default, which serves
	// removed versions (Q-REPO-494).
	RefuseRemoved bool
}

// HeldVersion is a version the upstream's document no longer lists and that the remote
// repository holds (it cached the tarball): the served document keeps it while the
// repository serves removed versions (R-NPM-026, Q-REPO-494). Manifest is the version's
// entry the stored document had (npm_versions, R-NPM-050), Integrity and Shasum are the
// digests of the cached tarball, Published is the version's time in the form of the
// document's time map.
type HeldVersion struct {
	Version, Manifest, Integrity, Shasum, Published string
}

// AuditName is what decides whether one name of an audit request is forwarded to the
// advisory provider (R-NPM-038), read in one statement for the whole request: Proxied
// says that the forwarding remote holds a stored upstream document of the name; Local
// that a local npm repository of the installation holds the package or a tombstone of
// it; Claimed that a namespace claim of any scope of a local npm repository covers it;
// Pinned that a pin rule of the requesting virtual repository selects it.
type AuditName struct {
	Name                            string
	Proxied, Local, Claimed, Pinned bool
}

// SearchSource is what a remote's stored document is found by and what a hit of it shows (R-NPM-037): the document's top-level
// description and keywords, which a registry writes from the version latest names, that version, its time, its publisher
// (`_npmUser.name`) and the maintainers' names. Every field may be empty.
type SearchSource struct {
	Latest, Description string
	Keywords            []string
	Date                time.Time
	Publisher           string
	Maintainers         []string
}

// SearchQuery is one search of one repository's packages (R-NPM-037, Q-NPM-99), its text already folded by the format: TSQuery is the
// tsquery text of the free words, each a prefix ("" for none: every package matches), Exact the free text as sent (a name equal to it
// scores 1), Scopes and Keywords the folded values of the qualifiers (empty for none). Remote searches the stored documents of a remote
// repository; WithGone keeps the documents of packages the upstream deleted (npm.serveRemovedVersions). Offset and Limit cut the page of
// the matches in their order: the score, then the name in byte order.
type SearchQuery struct {
	RepoID           int64
	Remote, WithGone bool
	TSQuery, Exact   string
	Scopes, Keywords []string
	Offset, Limit    int
}

// SearchMatch is one match of a search: the package, the version its latest tag names and the score in (0, 1]. Total is the number
// of matches of the query, the same on every match of a page.
type SearchMatch struct {
	Name, Version string
	// Copied says that Version is a local repository's copy of an upstream's.
	Copied bool
	Score  float64
	Total  int
}

// SearchHit is what a search's answer shows of a package (R-NPM-037): the version latest names, its description, keywords, time and
// publisher, and the maintainers' names.
type SearchHit struct {
	Name, Version, Description string
	Keywords                   []string
	Date                       time.Time
	Publisher                  string
	Maintainers                []string
}

// SearchVersion is a version of a package whose latest the caller may not see, which a search reads to answer the package with the
// newest version the caller may see (R-NPM-037, Q-NPM-114): a local version's description, keywords, time and publisher from its
// manifest; a remote's version its time alone, its stored document keeping no other text of it.
type SearchVersion struct {
	Name, Version, Description string
	Copied                     bool // as SearchMatch.Copied
	Keywords                   []string
	Date                       time.Time
	Publisher                  string
}

// StoredVersion is what the build tool's lookup answers of a version one repository stores (R-NPM-039): the digests and the size of the
// stored tarball, the time the version was published and the name its manifest's _npmUser carries ("" for none).
type StoredVersion struct {
	RepoID               int64
	SHA256, SHA512, SHA1 []byte
	Size                 int64
	PublishedAt          time.Time
	PublishedBy          string
}
