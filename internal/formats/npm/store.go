package npm

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
)

// Store is the data port of the npm format (Q-ARCH-193, D-1): everything the
// format needs of its own tables, behind an interface the format declares and
// internal/formatdata/npm implements. The format runs no SQL (R-ARCH-008); the
// composition root binds the implementation per format ID and refuses to start
// without it ([Format.Descriptor] names the type).
//
// The store persists what the format decided: the format holds the SemVer order, so
// it computes the dist-tags (the latest rule and the latest guard of R-NPM-016)
// and hands the store the complete map. The methods that take a transaction use it
// for every statement, and the package row of the write is locked by then: the writes
// of one package serialize on that lock (R-NPM-007 step 5, R-NPM-016).
//
// The rows are the values of package rows, a leaf the format and the
// implementation share. Reads that serve documents are added in the marked block
// by the work package that renders them.
type Store interface {
	// EnqueueSignatureFetch queues the background fetch of a remote's signatures (signatures.md R-SIG-026): the target is
	// "<name>@<version>" for a stored tarball whose version names attestations, with the tarball's digest as subject, or "keys"
	// for the remote's keys document, with the zero subject. A target fetched before is fetched again only with refresh. tx nil
	// runs a transaction of the port's own.
	EnqueueSignatureFetch(ctx context.Context, tx formats.Tx, repoID int64, target string, subject [32]byte, refresh bool) error
	// EnqueueSignatureFetchAgain queues the fetch of a version's signatures for a tarball the remote stored, whatever an earlier fetch
	// says, and forgets that fetch: the tarball may be a fill after an eviction that took the attestations with it (R-SIG-026).
	EnqueueSignatureFetchAgain(ctx context.Context, tx formats.Tx, repoID int64, target string, subject [32]byte) error
	// KeysStored has the signatures the remote attaches that its registry's keys may decide checked again, in the transaction of the fill
	// that stores the keys document with other content (signatures.md R-SIG-006).
	KeysStored(ctx context.Context, tx formats.Tx, repoID int64) error
	// Repositories reads, in tx, the repository member of the stored manifests of versions of a local repository (signatures.md
	// R-SIG-084). A version without a stored manifest is absent.
	Repositories(ctx context.Context, tx formats.Tx, repoID int64, versions []rows.NameVersion) ([]rows.VersionRepository, error)
	// RemoteRepositories reads, in tx, the normalized repository the stored package documents of a remote repository name for versions
	// (signatures.md R-SIG-084). A version no stored document lists, or whose entry names no repository, is absent.
	RemoteRepositories(ctx context.Context, tx formats.Tx, repoID int64, versions []rows.NameVersion) ([]rows.RemoteRepository, error)
	// RegistryKeys answers the keys of a local repository (signatures.md R-SIG-050): Quader's own, the same for every local
	// repository; none while no signing identity is current (R-SIG-045).
	RegistryKeys(ctx context.Context) ([]rows.RegistryKey, error)
	// ServedIdentities answers the signing identities whose signatures the documents of a local repository carry, ascending, as the
	// replica's snapshot of the identities knows them (signatures.md R-SIG-045): what a document's validator needs before its rows
	// are read. The rows name the identities their own statement read (rows.LocalPackage).
	ServedIdentities(ctx context.Context) ([]int64, error)

	// VersionFacts reads, outside a transaction, what the immutability and the
	// acknowledged-retry rules need of a version (R-NPM-007 step 4, R-NPM-008). It
	// returns the zero value for a version that was never published.
	VersionFacts(ctx context.Context, repoID int64, name, version string) (rows.VersionFacts, error)
	// RecordMismatch records npm.publish.manifest_mismatch, outside any
	// transaction: a publish that is refused for it leaves no other record (R-NPM-044).
	RecordMismatch(ctx context.Context, in rows.MismatchInput) error

	// Tags reads the dist-tags of a package under its row lock; a package without an
	// npm row holds none.
	Tags(ctx context.Context, tx formats.Tx, packageID int64) (map[string]string, error)
	// Publish stores the npm rows of a new version in the publish transaction
	// (R-NPM-007 step 5): the package's npm row (the unique name_fold refuses a
	// look-alike with 400 npm_invalid_name), the version, the dist-tags,
	// modified_at, and the npm.publish audit event. A tombstone of the number is 409
	// npm_version_unpublished.
	Publish(ctx context.Context, tx formats.Tx, in rows.PublishInput) error
	// CopySource reads, in tx, the row of npm_versions of a version a copy takes (storage.md R-STOR-019, Q-NPM-97); found is false for
	// a version without one (a remote's cached version the describe job has not written yet, R-NPM-050).
	CopySource(ctx context.Context, tx formats.Tx, versionID int64) (src rows.CopySource, found bool, err error)
	// RecordRetry writes the audit event of an acknowledged publish retry and
	// changes nothing else.
	RecordRetry(ctx context.Context, tx formats.Tx, in rows.RetryInput) error
	// SetTag and DeleteTag store the dist-tags a change of a tag produced and record
	// npm.dist_tag.set and npm.dist_tag.delete (R-NPM-016).
	SetTag(ctx context.Context, tx formats.Tx, in rows.SetTagInput) error
	DeleteTag(ctx context.Context, tx formats.Tx, in rows.DeleteTagInput) error
	// Deprecated reads the deprecation message of a version of a locked package, "" for none.
	Deprecated(ctx context.Context, tx formats.Tx, versionID int64) (string, error)
	// SetDeprecated stores the deprecation message of a version, or clears it ("" message), moves the package's modified_at and
	// records npm.deprecate (R-NPM-018, R-API-085).
	SetDeprecated(ctx context.Context, tx formats.Tx, in rows.DeprecateInput) error
	// Tombstone writes the tombstone of a live version, stores the dist-tags the
	// package holds without it and records npm.unpublish with its journal entry
	// (R-NPM-008, R-NPM-016, R-NPM-017). It returns the integrity of the version.
	// The version row itself is removed by the core writer afterwards.
	Tombstone(ctx context.Context, tx formats.Tx, in rows.TombstoneInput) (integrity string, err error)

	// >>> M2 npm-read

	// LocalDocument reads, outside a transaction and in one statement, the rows a
	// package document renders from: the revision, the tags, the versions that are
	// neither trashed nor tombstoned and the README of the version latest points to
	// (R-NPM-010). found is false for a package that holds no such version.
	LocalDocument(ctx context.Context, repoID int64, name string) (rows.LocalPackage, bool, error)
	// LocalVersion reads the one version a document holds under a number or, when
	// version is empty, under the dist-tag tag (R-NPM-014); the package it returns
	// holds that version alone.
	LocalVersion(ctx context.Context, repoID int64, name, version, tag string) (rows.LocalPackage, bool, error)
	// DistTags reads the dist-tags of a package with the revision they were read at;
	// found is false when the package holds no version (R-NPM-016).
	DistTags(ctx context.Context, repoID int64, name string) (rows.LocalTags, bool, error)
	// DistTagsOf reads the dist-tags of the named packages in one statement, by package name: a cleanup run's protections of a page
	// of packages (storage.md Q-STOR-829). A package that holds no version is absent.
	DistTagsOf(ctx context.Context, repoID int64, names []string) (map[string]map[string]string, error)
	// LiveVersions lists the versions of a package under its row lock that its
	// document holds, in publish order. Unpublish and the tag writes decide on them.
	LiveVersions(ctx context.Context, tx formats.Tx, packageID int64) ([]rows.LiveVersion, error)
	// Tombstoned reports whether a version number was unpublished or moved out, also
	// by a restore's replay: the serve-time check (R-NPM-015, R-NPM-047).
	Tombstoned(ctx context.Context, repoID int64, name, version string) (bool, error)
	// ClearTombstone removes the tombstone of a version row that is stored again with
	// the integrity the tombstone holds (a restore from the trash can, R-NPM-008), and
	// records npm.version.restored with its journal entry (R-NPM-047). It does nothing
	// where no such tombstone is.
	ClearTombstone(ctx context.Context, tx formats.Tx, in rows.ClearTombstoneInput) error
	// SignRestored writes, in the restore's transaction, the work of Quader's registry signature of the restored tarballs that carry no
	// served signature (signatures.md R-SIG-050, Q-SIG-507), at a publish's priority: a retirement or the first identity passed them by
	// while they lay in the trash.
	SignRestored(ctx context.Context, tx formats.Tx, itemIDs []int64) error
	// <<< M2 npm-read

	// >>> M2 npm-remote

	// ApplyFill records the document a fill of a remote repository stores, in the fill
	// transaction and under the lock of the package's record: the facts of its versions,
	// the removal marks and npm.remote.version_removed for each version that went from
	// listed to unlisted (R-NPM-024, R-NPM-026). A document older than the stored one is
	// a stale copy: RemoteApplied.Stale is set and nothing changed.
	ApplyFill(ctx context.Context, tx formats.Tx, f rows.RemoteFill) (rows.RemoteApplied, error)
	// TarballFacts reads, outside a transaction and in one statement, what serving a
	// tarball of a remote repository decides on: the version's record, the state of the
	// package document's cache entry and npm.serveRemovedVersions (R-NPM-025, R-NPM-026).
	TarballFacts(ctx context.Context, repoID int64, name, version string) (rows.TarballFacts, error)
	// HeldRemoved reads, outside a transaction and in one statement, the versions of a package
	// that the upstream's document no longer lists and that the remote repository holds, in
	// version order: the served document keeps them (R-NPM-026, Q-REPO-494).
	HeldRemoved(ctx context.Context, repoID int64, name string) ([]rows.HeldVersion, error)
	// AuditNames reads, outside a transaction and in one statement for the whole request,
	// what decides the forwarded set of an audit (R-NPM-038): one row per distinct name.
	// remoteID is the forwarding remote, virtualID the requesting virtual repository whose
	// pin rules apply, 0 for a request addressed to the remote itself.
	AuditNames(ctx context.Context, remoteID, virtualID int64, names []string) ([]rows.AuditName, error)
	// QueueDescribe queues, in tx, the job that writes the row of npm_versions of every version a remote repository cached of the
	// package from the stored document and the cached tarball (R-NPM-050). With ifHeld it queues only while the repository holds a
	// live version of the package.
	QueueDescribe(ctx context.Context, tx formats.Tx, repoID int64, name string, ifHeld bool) error
	// QueueDescribeAgain queues the same job in a transaction of its own: a copy refused for a cached version without its row asks
	// for it, whose refusal rolls back what it wrote (Q-NPM-132).
	QueueDescribeAgain(ctx context.Context, repoID int64, name string) error
	// DropDocuments drops, in tx, the records of the package documents of a remote repository that the cache cleanup removes (storage.md
	// R-STOR-045, Q-STOR-787): the facts of each version and the package's record with its search columns. The facts of a version whose
	// tarball the repository holds stay, and with them the record of their package (Q-STOR-788): the offline serving of the tarball,
	// the held versions of a later document and the provenance check read them.
	DropDocuments(ctx context.Context, tx formats.Tx, repoID int64, names []string) error
	// <<< M2 npm-remote

	// >>> FC-1 npm-search

	// Search reads, outside a transaction and in one statement, one page of the matches of a search of one repository (R-NPM-037):
	// a local repository's packages by the version latest names, a remote's stored documents, in the order of the score and the
	// name, each with the number of matches.
	Search(ctx context.Context, q rows.SearchQuery) ([]rows.SearchMatch, error)
	// SearchHits reads, outside a transaction and in one statement, what the hits of a page show of the named packages of one
	// repository; a name the repository no longer finds is absent.
	SearchHits(ctx context.Context, repoID int64, remote bool, names []string) ([]rows.SearchHit, error)
	// SearchVersions reads, outside a transaction and in one statement, the versions of the named packages of one repository, for the
	// packages whose latest the caller may not see (Q-NPM-114): a local package's live versions, a remote's listed ones.
	SearchVersions(ctx context.Context, repoID int64, remote bool, names []string) ([]rows.SearchVersion, error)
	// <<< FC-1 npm-search

	// >>> FC-3 npm-lookup

	// StoredVersions reads, outside a transaction and in one statement, the version in each of the repositories that stores it live with
	// its tarball (R-NPM-039, Q-NPM-104): one row per such repository, in no order; a repository that does not is absent.
	StoredVersions(ctx context.Context, repoIDs []int64, name, version string) ([]rows.StoredVersion, error)
	// <<< FC-3 npm-lookup
}
