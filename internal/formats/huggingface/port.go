package huggingface

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

// Store is the data port of the format (Q-ARCH-193): the format has no side tables, and the port reads the generic rows a remote's fill
// wrote, which a view adapter reaches only through a port (R-ARCH-008). It also holds the replica's cache of commit listings (Q-HF-18),
// because a format package keeps no state of its own (R-ARCH-032). internal/formatdata/huggingface implements it; the kit's tests bind
// an in-memory twin over the kit's rows.
type Store interface {
	LocalStore
	// Stored lists the commits of a model a repository holds, newest first by the time the first file of each was stored, at most limit.
	Stored(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// CachedListing is the value CacheListing kept under key, false when the replica's cache holds none.
	CachedListing(key string) (any, bool)
	// CacheListing keeps v under key, weighed at bytes; a port without a cache keeps nothing.
	CacheListing(key string, v any, bytes int64)
	// Documents reads the metadata documents that the remote repository holding the version (its row id) stores, whose path starts
	// with prefix and that want keeps, without a request to the upstream (R-HF-014): at most rows.MaxDocuments paths and variants are
	// looked at, and the content of those kept is read up to rows.MaxDocumentBytes in sum; past either bound it fails with
	// errs.TooLarge.
	Documents(ctx context.Context, versionID int64, prefix string, want func(path, variant string) bool) ([]rows.Document, error)
	// File reads the content of the version's live file at the stored path (a commit's model card, R-HF-018) when it is at most max
	// bytes; found is true with a nil body for a larger one, false when the version holds no file at path.
	File(ctx context.Context, versionID int64, path string, max int64) (body []byte, found bool, err error)
	// RepoDocuments reads as Documents does, outside every transaction, the documents of the remote repository repoID, for the fill's
	// inspection: the pages of a listing (R-HF-007), and for a commit's first file what the remote stored before it (R-HF-014). sum is what
	// RepoDocumentsDigest answers for them, also beside an error of a bound or of the read.
	RepoDocuments(ctx context.Context, repoID int64, prefix string, want func(path, variant string) bool) (docs []rows.Document, sum [32]byte, err error)
	// RepoDocumentsDigest is one digest over the documents RepoDocuments would read, in tx and from their rows alone: zero for none.
	RepoDocumentsDigest(ctx context.Context, tx formats.Tx, repoID int64, prefix string, want func(path, variant string) bool) ([32]byte, error)
	// RefDocuments reads, in one statement in a transaction of its own, the documents of the remote repository repoID at the paths of
	// each query that want keeps for its model, by model, as Documents reads them and within its bounds per model, past which it fails
	// with errs.TooLarge: what names the models' commits by a branch, a tag or a revision, for a cleanup run's protections of a page of
	// models (R-HF-004, storage.md Q-STOR-829). A port that reads no stored document fails.
	RefDocuments(ctx context.Context, repoID int64, rqs []rows.RefsQuery, want func(model, path, variant string) bool) (map[string][]rows.Document, error)
	// NameDocuments reads, in one statement in a transaction of its own, the documents of the remote repository repoID at the paths of
	// each query that want keeps for its model, by model, within the bounds of a rows.NameBudget over the call: a model past them, and one
	// with a document that cannot be read, is absent. What names the commits of a list's rows (R-HF-014).
	NameDocuments(ctx context.Context, repoID int64, rqs []rows.RefsQuery, want func(model, path, variant string) bool) (map[string][]rows.Document, error)
	// CommitAttributes reads, in one statement, the attributes of the given commits that the repository repoID stores, as OnCommit
	// recorded them; a commit without a live version row is absent.
	CommitAttributes(ctx context.Context, repoID int64, of []rows.Commit) (map[rows.Commit][]byte, error)
	// VersionAttributes reads the attributes of the given versions (their row ids), as OnCommit recorded them; a version without a row
	// is absent.
	VersionAttributes(ctx context.Context, versionIDs []int64) (map[int64][]byte, error)
	// LatestFacts reads, in one statement for all of them, what names the latest commit of the model of each queried version in the
	// repository that holds it (R-HF-014): the documents of the query the repository stores, read as Documents reads them, and its stored
	// commit with the newest recorded upstream date. A version without a row, and one of a model that has neither, is absent.
	LatestFacts(ctx context.Context, qs []rows.LatestQuery) (map[int64]rows.LatestFacts, error)
}

// LocalStore is the part of the port that holds a local repository's rows (R-HF-020, R-HF-045, migrations 00268 and 00318): a commit on
// its version row with its listing, and its package's branches and tags. A package is a model's ID or a dataset's datasets/{id}, so a
// model and a dataset of one ID never share a row. A commit is visible while its version row is live. Where a method takes a transaction,
// it runs in it; the reads run in a transaction of their own.
type LocalStore interface {
	// PutLocalCommit records a commit and its listing on its version row, in tx.
	PutLocalCommit(ctx context.Context, tx formats.Tx, c rows.NewLocalCommit) error
	// SetLocalRef points the branch or the tag name of a package at the commit of the version row versionID, in tx: a new name is
	// created, a name of the same kind moves; a name of the other kind stays as it is, which the caller refuses first.
	SetLocalRef(ctx context.Context, tx formats.Tx, repoID int64, pkg string, r rows.LocalRef) error
	// DeleteLocalRef deletes a branch or a tag of a package, in tx; found is false for a name the package does not have.
	DeleteLocalRef(ctx context.Context, tx formats.Tx, repoID int64, pkg, name string) (found bool, err error)
	// LocalCommit reads a live commit of a package by its ID.
	LocalCommit(ctx context.Context, repoID int64, pkg, commit string) (rows.LocalCommit, bool, error)
	// LocalFiles reads the listing of the commit of the version row versionID in the order of its paths, at most max files.
	LocalFiles(ctx context.Context, versionID int64, max int) ([]rows.LocalFile, error)
	// LocalRef reads a branch or a tag of a package by its name, when its commit is live.
	LocalRef(ctx context.Context, repoID int64, pkg, name string) (rows.LocalRef, bool, error)
	// LocalRefIn reads as LocalRef does, in tx: a write that holds the package row reads the head it moves (R-HF-025, R-HF-026).
	LocalRefIn(ctx context.Context, tx formats.Tx, repoID int64, pkg, name string) (rows.LocalRef, bool, error)
	// LocalFilesBySHA256 finds, in one statement whatever their number, a file of a live commit of a package for each of the sums whose
	// item at itemPrefix + commit + "/" + path is a live file: the commit, the path and the item's size; a sum no live file has is absent.
	// An LFS batch skips them (R-HF-027) and a commit's lfsFile takes them (R-HF-025, Q-HF-75); itemPrefix is FilePath's "models/{id}/" or
	// "datasets/{id}/".
	LocalFilesBySHA256(ctx context.Context, repoID int64, pkg, itemPrefix string, sums [][32]byte) (map[[32]byte]rows.StoredFile, error)
	// LocalRefs reads the branches and tags of a package whose commit is live, by kind and name, at most rows.MaxLocalRefs + 1.
	LocalRefs(ctx context.Context, repoID int64, pkg string) ([]rows.LocalRef, error)
	// CountLocalRefs counts, in tx, the branches and tags of a package whose commit is live: a write that holds the package row refuses a
	// name past rows.MaxLocalRefs (R-HF-026, Q-HF-185).
	CountLocalRefs(ctx context.Context, tx formats.Tx, repoID int64, pkg string) (int, error)
	// LocalPackageExists reports whether a package holds a live commit.
	LocalPackageExists(ctx context.Context, repoID int64, pkg string) (bool, error)
	// LocalNames reads, in tx, the branches and tags of the commits of the given version rows, by version row, each with its name, kind
	// and message: what a removal refuses and what a trashed commit keeps (R-HF-036).
	LocalNames(ctx context.Context, tx formats.Tx, versionIDs []int64) (map[int64][]rows.LocalRef, error)
	// LocalCommitViews reads what the screens name the commits of the given version rows by (R-HF-037): each local commit's summary and
	// the branches and tags that name it; a version row that holds no local commit is absent, so a remote's commits read none.
	LocalCommitViews(ctx context.Context, versionIDs []int64) (map[int64]rows.LocalView, error)
	// LocalCommitSizes sums, in one statement whatever their number, the sizes of the files of each local commit of the given version rows,
	// a file of two commits in each; a commit without files is absent.
	LocalCommitSizes(ctx context.Context, versionIDs []int64) (map[int64]int64, error)
	// LocalPackageNames reads the live commits the branches and tags of the given packages name, by package and name, at most
	// rows.MaxLocalRefs + 1 per package, in one statement: a cleanup run's protections of a page of packages (R-HF-004, storage.md
	// Q-STOR-829).
	LocalPackageNames(ctx context.Context, repoID int64, pkgs []string) (map[string][]rows.LocalRef, error)
	// LocalCommitNames reads, in one statement, what names each of the given live commits of the local repository repoID: at most maxRefs of
	// the branches and tags on it, defaultBranch first and then by kind and name, and its time, the one its version recorded, else when it
	// was made. A commit that is not live is absent. What names the folders of a page (R-HF-014).
	LocalCommitNames(ctx context.Context, repoID int64, of []rows.Commit, defaultBranch string, maxRefs int) (map[rows.Commit]rows.CommitName, error)
	// LiveVersionFiles reads, in tx, the paths of the live files of a version row, at most max: what a removal of some of a commit's
	// files leaves (R-HF-036).
	LiveVersionFiles(ctx context.Context, tx formats.Tx, versionID int64, max int) ([]string, error)
	// TrashedHistories reads, in tx, the histories of a package (the first commit each descends from, Q-HF-80) whose trashed commits hold
	// a trashed file: an empty commit of a deleted package of one of them goes to the trash, any other is deleted for good (Q-HF-126).
	TrashedHistories(ctx context.Context, tx formats.Tx, repoID int64, pkg string) ([]string, error)
	// RestoreEmptyCommits makes the trashed commits of a package that hold no file and descend from one of roots live again, in tx, with
	// the names on them; a restore of their history's files calls it (Q-HF-126). It returns their version rows.
	RestoreEmptyCommits(ctx context.Context, tx formats.Tx, repoID int64, pkg string, roots []string) ([]int64, error)
	// EmptyCommitsWithoutHistory reads, in tx, the version rows of the trashed commits of a package that hold no file and whose history
	// has no trashed commit with a file left: the purge that took the last of those deletes them (Q-HF-126).
	EmptyCommitsWithoutHistory(ctx context.Context, tx formats.Tx, repoID int64, pkg string) ([]int64, error)
	// RecordPublished records a commit of a package in tx, the commit's transaction (R-HF-022, Q-HF-117, R-REPO-048): package.published
	// of the commit with its files, with the guards of a first version on the package's create, and repository.remote_package_shadowed
	// when the create shadows a remote member's package on the strength of manage.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
}

// storeOf is the format's port among the bound ports.
func storeOf(ports formats.DataPorts) (Store, error) {
	st, ok := ports.FormatData(ID).(Store)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "huggingface: no data port is bound")
	}
	return st, nil
}

// listingKey is the key of a commit's listing in the replica's cache: the repository, the model and the commit.
func listingKey(repo, id, commit string) string { return repo + "\x00" + id + "\x00" + commit }

// cachedListing reads a commit's listing from the port's cache; a port that is not bound holds none.
func cachedListing(port any, key string) (*Listing, bool) {
	st, ok := port.(Store)
	if !ok {
		return nil, false
	}
	v, ok := st.CachedListing(key)
	if !ok {
		return nil, false
	}
	l, ok := v.(*Listing)
	return l, ok
}

// cacheListing keeps a commit's listing in the port's cache, weighed at what its pages held.
func cacheListing(port any, key string, l *Listing) {
	if st, ok := port.(Store); ok {
		st.CacheListing(key, l, l.bytes)
	}
}
