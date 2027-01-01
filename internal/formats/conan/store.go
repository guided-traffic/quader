package conan

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
)

// Store is the format's data port (Q-ARCH-193): the tables conan_revisions and conan_files, implemented by internal/formatdata/conan and
// bound by the composition root. The commits of an upload, a removal, a restore and a copy write through it in their transactions; the
// upload's checks and the answers of the reads are made from it.
// Where a method takes a transaction, a nil one reads in a transaction of its own.
type Store interface {
	// Revision reads the revision of a key; found is false for one the repository never took a file of.
	Revision(ctx context.Context, tx formats.Tx, k rows.Key) (r rows.Revision, found bool, err error)
	// TakeRevision locks the row of a revision in tx, writing it as pending when the repository never took a file of it, notes the arrival
	// of a file and returns the row. A complete revision that is not held stays complete with its time: files that lie in the trash hold
	// it again at once when they are restored, a remote's once they are fetched again, and an upload completes it anew (Q-CONAN-53).
	TakeRevision(ctx context.Context, tx formats.Tx, k rows.Key) (rows.Revision, error)
	// PutFile records an item as the file at path of a revision in tx.
	PutFile(ctx context.Context, tx formats.Tx, revisionID, itemID int64, path string) error
	// Files reads the files a revision holds, by their path.
	Files(ctx context.Context, tx formats.Tx, revisionID int64) ([]rows.File, error)
	// Complete completes a revision in tx at its time, with the conaninfo.txt of a package revision or the facts of a recipe revision
	// (Q-CONAN-63; nil for none).
	Complete(ctx context.Context, tx formats.Tx, revisionID int64, at time.Time, conaninfo, recipe []byte) error
	// Pending reports whether an item is a file of a revision the repository does not hold (R-CONAN-014).
	Pending(ctx context.Context, itemID int64) (bool, error)
	// FilesBelow lists the live files of a revision and, of a recipe revision, of every binary below it, by their stored path.
	FilesBelow(ctx context.Context, tx formats.Tx, k rows.Key) ([]rows.FileBelow, error)
	// HeldRevisions lists the revisions of a reference the repository holds with their files, the oldest first (R-CONAN-015).
	HeldRevisions(ctx context.Context, tx formats.Tx, repoID int64, ref rows.Reference) ([]rows.HeldRevision, error)
	// CompleteCopy completes a revision a copy brought in tx at its time, with the conaninfo.txt of the source's revision.
	CompleteCopy(ctx context.Context, tx formats.Tx, revisionID, sourceID int64, at time.Time) error
	// DropEmptied removes in tx the revisions of a reference that keep no file, neither live nor in the trash.
	DropEmptied(ctx context.Context, tx formats.Tx, repoID int64, ref rows.Reference) error
	// Adopt links in tx the files a reference has in the trash to its version, which was made anew while they lay there.
	Adopt(ctx context.Context, tx formats.Tx, repoID int64, ref rows.Reference, versionID int64) error
	// EmptiedVersions lists the trashed versions of a reference that no item names any more.
	EmptiedVersions(ctx context.Context, tx formats.Tx, repoID int64, ref rows.Reference) ([]int64, error)
	// Revisions lists at most limit revisions the repository holds, the newest first and of two with one time the one whose text is later:
	// the recipe revisions of the key's reference, or with its PackageID the package revisions of that binary of the recipe revision RRev
	// (R-CONAN-005, R-CONAN-006).
	Revisions(ctx context.Context, tx formats.Tx, k rows.Key, limit int) ([]rows.Dated, error)
	// Binaries lists the binaries of the key's recipe revision the repository holds a package revision of, by package ID. It ends with the
	// first whose conaninfo.txt takes the sum past maxBytes, so a list past the bound is read no further.
	Binaries(ctx context.Context, k rows.Key, maxBytes int64) ([]rows.Binary, error)
	// References lists at most limit references the repository holds a recipe revision of, by name and version as text, that come
	// after the reference after and whose name is below to. An after without a version stands before every version of its name.
	References(ctx context.Context, repoID int64, after rows.Reference, to string, limit int) ([]rows.Reference, error)
	// StoredVersions lists at most limit versions of a package the repository holds a recipe revision of, the newest revision first.
	StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// RecordPublished records package.published of a completed revision in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	remoteStore
	viewStore
}

// viewStore is what the screens, the search and the dependencies read and write through the data port (view.go, R-CONAN-026, R-CONAN-027).
type viewStore interface {
	// ViewVersions reads, of each version a key names, its newest recipe revision the repository holds, with the facts of its recipe; a
	// version without one is absent. Each answer names its key's place in keys.
	ViewVersions(ctx context.Context, keys []rows.ViewKey) ([]rows.ViewVersion, error)
	// ViewBinaries reads at most limit binaries of the key's recipe revision the repository holds, by package ID, ending with the first
	// whose conaninfo.txt takes the sum past maxBytes; total counts every binary it holds.
	ViewBinaries(ctx context.Context, k rows.Key, limit int, maxBytes int64) (bs []rows.ViewBinary, total int, err error)
	// FolderBinaries reads at most limit binaries of the recipe revisions that keep a live file, by recipe revision and, within one, in the
	// order of their first package revision, ending with the first whose conaninfo.txt takes the sum past maxBytes.
	FolderBinaries(ctx context.Context, recipes []rows.RecipeRef, limit int, maxBytes int64) ([]rows.FolderBinary, error)
	// ViewPending reads at most limit unfinished uploads of the key's version: its pending revisions that hold a live file, the latest
	// first (R-CONAN-014).
	ViewPending(ctx context.Context, k rows.ViewKey, limit int) ([]rows.Pending, error)
	// ViewFind returns at most limit ids of live versions of the repositories (by key) whose newest recipe's description contains text in
	// any case or whose topics hold topic; one of the two is set.
	ViewFind(ctx context.Context, repos []string, text, topic string, limit int) ([]int64, error)
	// ViewDeprecated returns at most limit ids of live versions of the repositories (by key) whose newest recipe deprecates them.
	ViewDeprecated(ctx context.Context, repos []string, limit int) ([]int64, error)
	// PutDependencies writes in tx the rows of the dependencies of a version from the facts of its newest recipe revision (R-API-086).
	PutDependencies(ctx context.Context, tx formats.Tx, versionID int64) error
}

// remoteStore is what a remote reads and writes through the data port beyond a local's (fill.go, remove.go).
type remoteStore interface {
	// StoredDocument reads the upstream's document a remote stores at path, outside every transaction, whole and verified against its
	// digest; found is false when none is stored or it is larger than limit. sum is the digest of the stored document, zero for none.
	StoredDocument(ctx context.Context, repoID int64, path string, limit int64) (doc []byte, sum [32]byte, found bool, err error)
	// HoldDocumentDigest is DocumentDigest for a file's fill: the document's row stays held until tx ends, against the document's next
	// fill. It is called before the package's row is locked (architecture.md Q-ARCH-150140); a copy, which holds its target's by then,
	// takes DocumentDigest.
	HoldDocumentDigest(ctx context.Context, tx formats.Tx, repoID int64, path string) ([32]byte, error)
	// DocumentDigest is the digest of the document StoredDocument reads, from its row and in tx, zero for none.
	DocumentDigest(ctx context.Context, tx formats.Tx, repoID int64, path string) ([32]byte, error)
	// StoredMetadata lists the stored paths of the metadata/ files a remote stores below folder, the folder of a reference, in their order.
	StoredMetadata(ctx context.Context, tx formats.Tx, repoID int64, folder string) ([]string, error)
	// StoredFile reads the live file a repository holds at path, as StoredDocument reads a document.
	StoredFile(ctx context.Context, repoID int64, path string, limit int64) (data []byte, sum [32]byte, found bool, err error)
	// FileDigest is the digest of the live file at path, as DocumentDigest is a document's.
	FileDigest(ctx context.Context, tx formats.Tx, repoID int64, path string) ([32]byte, error)
	// VersionFiles reads the files the repository holds of every revision of a version, recipe and package revisions.
	VersionFiles(ctx context.Context, tx formats.Tx, repoID int64, name, version string) ([]rows.File, error)
	// TakeFetched is TakeRevision for a file a remote fetched (Q-CONAN-79): the row loses the mark that the upstream no longer lists the
	// revision, or with unlisted gets it, or keeps the one it has with its time.
	TakeFetched(ctx context.Context, tx formats.Tx, k rows.Key, unlisted bool) (rows.Revision, error)
	// UpstreamRevisions records in tx what the upstream said of the revisions of one level of a version (R-REPO-079, Q-CONAN-79): the key
	// names the recipe revisions of its version, or with PackageID the package revisions of that binary of the recipe revision RRev, and
	// with RRev of a recipe revision or PRev of a package revision that one alone. The revisions listed lose their mark; with gone every
	// other revision of the level gets one, which keeps the time it was first set.
	UpstreamRevisions(ctx context.Context, tx formats.Tx, k rows.Key, listed []string, gone bool) error
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "conan: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
