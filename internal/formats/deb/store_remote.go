package deb

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// RemoteStore is the part of the data port that the remote class reads and writes (R-DEB-019 to R-DEB-023): the stored release
// documents, the files they list, the parsed index rows and the shadowing check's question. The rows are cache rows: a restore without
// remote caches deletes them (R-BAK-008) and keeps the rollback floors (Q-DEB-37510).
type RemoteStore interface {
	// RecordRelease records a release document in the fill transaction (OnFill) and decides the anti-rollback rule (R-DEB-019,
	// Q-DEB-35): a document older than the floor of its address and directory while keys are set is not stored (Decision.RolledBack).
	// The caller has compared its address with the one UpstreamNow read in tx (Q-DEB-45090). It also
	// records an 'absent' suite, replaces the files the directory's current release lists and enqueues the parse of the indexes the
	// new release changes.
	RecordRelease(ctx context.Context, tx formats.Tx, in rows.ReleaseRecord) (rows.ReleaseDecision, error)
	// RecordAbsent records that the upstream at the address has no such suite, as of the time it was asked, in a transaction of its own
	// (Q-DEB-41).
	RecordAbsent(ctx context.Context, repoID int64, dir, upstream string, asked time.Time) error
	// RecordVerified records a release a signature verified after it was stored (a Release with its Release.gpg, a release a key
	// change left unverified), in a transaction of its own and by the rules of RecordRelease. A signer that is no key of the
	// repository's set when the transaction reads it is not recorded (Q-DEB-133), nor is one found under deb.acceptExpiredKeys once the
	// setting is off (Q-DEB-7390). The stored document's address is the one it was fetched from: a release of an address the repository has
	// left moves no floor, and one that is not stored is not recorded (Decision.Moved, Q-DEB-45090).
	RecordVerified(ctx context.Context, in rows.ReleaseRecord) (rows.ReleaseDecision, error)
	// UpstreamNow reads remote.url, deb.upstreamKeys and deb.acceptExpiredKeys of a remote repository in the fill's transaction, under a
	// share lock of the repository's row: the keys a release is recorded under, whatever keys its fetch began with (R-DEB-020, Q-DEB-133),
	// and the address it must have been fetched from (R-DEB-019, Q-DEB-45090).
	UpstreamNow(ctx context.Context, tx formats.Tx, repoID int64) (rows.Upstream, error)
	// Release reads the stored release document that names a directory's index files; found is false when there is none.
	Release(ctx context.Context, repoID int64, dir string) (r rows.Release, found bool, err error)
	// Releases reads every stored document of the directories, 'absent' records in force included.
	Releases(ctx context.Context, repoID int64, dirs []string) ([]rows.Release, error)
	// StoredReleases lists the release directories the remote holds a release document of now, by name, each with the document that names its
	// index files (R-DEB-014): at most limit. A directory whose document the cache cleanup removed is none.
	StoredReleases(ctx context.Context, repoID int64, limit int) ([]rows.Release, error)
	// ListedFile reads what the current release of a directory lists for a path relative to it (R-DEB-021); found is false when it
	// lists none. tx is the fill's transaction, or nil.
	ListedFile(ctx context.Context, tx formats.Tx, repoID int64, dir, path string) (f rows.ReleaseFile, found bool, err error)
	// EntryDigest reads the digest and size the newest parsed index lists for a path (R-DEB-022); found is false when no parsed
	// index lists it. The item lookup reads the same fact with the item (servefacts.DebRemote).
	EntryDigest(ctx context.Context, repoID int64, path string) (e rows.Entry, found bool, err error)
	// ServesName answers the shadowing check in a scope (R-DEB-023, Q-DEB-37, Q-DEB-41): served when a parsed row of an index in the
	// scope lists the name; not known while a suite of the scope is neither settled by a stored release with parsed indexes nor
	// recorded absent.
	ServesName(ctx context.Context, q rows.NameScope) (rows.NameAnswer, error)
	// HoldsName reports whether the remote holds a live package file of the name that it recorded for a suite and component of the scope, or
	// for none (Q-DEB-301): a virtual repository lists such a file whatever the upstream lists now (R-DEB-025).
	HoldsName(ctx context.Context, q rows.NameScope) (bool, error)
	// ServesStoredName answers the check of an offline remote whose scope ServesName leaves unknown, from the indexes the remote stores
	// (Q-DEB-300): known is false while an index of the scope is being parsed or is stored without rows; served when one parsed meanwhile
	// lists the name.
	ServesStoredName(ctx context.Context, q rows.NameScope) (served, known bool, err error)
	// EnqueueParse enqueues deb-remote-parse for an index path of a release directory in the transaction tx (coalesced per
	// repository, directory and index path, Q-DEB-36).
	EnqueueParse(ctx context.Context, tx formats.Tx, repoID int64, dir, indexPath string) error
	// QueueDescribe queues, in tx, the job that writes the row of deb_binaries of every package file the remote cached of the package
	// from the file's control paragraph (R-DEB-037), coalesced per repository and package.
	QueueDescribe(ctx context.Context, tx formats.Tx, repoID int64, pkg string) error
	// QueueDescribeAgain queues the same job in a transaction of its own: a copy refused for a cached file without its row asks for it
	// (npm.md Q-NPM-132).
	QueueDescribeAgain(ctx context.Context, repoID int64, pkg string) error
	// RecordCoordinates records, in tx, the suites and components the parsed indexes list a package file the remote just cached in with
	// the digest it was stored with (R-DEB-025, Q-DEB-13): where a virtual repository lists the file after the upstream dropped it.
	RecordCoordinates(ctx context.Context, tx formats.Tx, repoID, itemID int64) error
	// DropIndexes deletes, in tx, the rows of the indexes whose removed copies gone names and of which no other copy is stored, with
	// their entries and descriptions (storage.md R-STOR-045, Q-STOR-788): the cache cleanup's removal of an index's last copy takes the
	// rows parsed from it.
	DropIndexes(ctx context.Context, tx formats.Tx, repoID int64, gone []rows.RemovedIndex) error
	// ForgetCached deletes, in tx, the rows of deb_binaries of package files the remote removed from its cache (R-DEB-037).
	ForgetCached(ctx context.Context, tx formats.Tx, repoID int64, itemIDs []int64) error
	// PackagesOfVersions reads, in tx, the names of the packages the versions of the repository belong to, each once and in order
	// (Q-DEB-17230); a version that is gone has none.
	PackagesOfVersions(ctx context.Context, tx formats.Tx, repoID int64, versionIDs []int64) ([]string, error)
	// FileParses lists the indexes that could list a package file of the scope and have no rows of the hash their directory's current
	// release names, in every release directory of the remote (R-DEB-022, Q-DEB-160), each with where its parse stands (Q-DEB-163).
	FileParses(ctx context.Context, sc rows.FileScope) ([]rows.IndexParse, error)
	// QueueParses enqueues deb-remote-parse for the indexes of the repository. The run fetches a release whose document is gone and the
	// index through the background path (R-DEB-023).
	QueueParses(ctx context.Context, repoID int64, list []rows.IndexParse) error
	// Offline reports whether the installation asks no upstream now: its offline mode (R-REPO-031), or read-only maintenance without cache
	// filling (R-OPS-024).
	Offline() bool
	// EnsureParsed enqueues the release fetch and the parse of every index of a scope that is not settled, through the background
	// path (R-DEB-023, Q-DEB-41), and reports whether any was enqueued.
	EnsureParsed(ctx context.Context, q rows.NameScope) (enqueued bool, err error)
	// RenewReleases enqueues, for the release directories dirs of a scope, the job EnsureParsed enqueues, which then has the remote renew the
	// directory's release documents before it goes by them (R-DEB-023).
	RenewReleases(ctx context.Context, q rows.NameScope, dirs []string) error
	// SignatureFailed counts a release that failed the verification against deb.upstreamKeys in the counter Bind gave the port, and
	// writes the security audit event at most once an hour for the repository and the release directory across the cluster (R-DEB-020,
	// Q-DEB-146); it reports whether it wrote one. The request's handler and the remote's jobs call it wherever they meet the failure.
	SignatureFailed(ctx context.Context, repoID int64, project, repoKey, dir, reason string) bool
	// BindSignatureCounter gives the port the counter of quader_deb_upstream_signature_failures_total of the replica it is bound to:
	// the jobs of the remote class have no Host to find the replica by.
	BindSignatureCounter(count func(repo, reason string))
	// ClearVerifiedBy clears verified_by of the releases that the fingerprints verified (R-DEB-020, Q-DEB-42) and returns how many.
	ClearVerifiedBy(ctx context.Context, tx formats.Tx, repoID int64, fingerprints []string) (int, error)
	// Covering reads the stored release documents whose parsed indexes list the file at a path with its digest (signatures.md
	// R-SIG-030): the releases that cover a package, in directory order. A package no parsed index lists has none.
	Covering(ctx context.Context, repoID int64, path string, sha256 [32]byte) ([]rows.Release, error)
}
