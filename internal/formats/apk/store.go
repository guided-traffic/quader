package apk

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/docstamp"
	"github.com/guided-traffic/quader/internal/formats/indexhold"
)

// Store is the format's data port (Q-ARCH-193): the table apk_packages and the remote's tables (RemoteStore), implemented by
// internal/formatdata/apk and bound by the composition root. The hooks write through it in the item's transaction; the publish and the
// screens read through it. Where a method takes a transaction, a nil one reads in a transaction of its own.
//
// The index build (R-APK-009) reads the live rows of a directory from it; the hooks name every directory a write changes (DirGains,
// DirsLose), the unit a build marks.
type Store interface {
	// Package reads the row of a path in any state; found is false for a path that holds no package file.
	Package(ctx context.Context, tx formats.Tx, repoID int64, path string) (p rows.Package, found bool, err error)
	// PutPackage records a stored package file as live in tx, with what it takes of its directory's indexes.
	PutPackage(ctx context.Context, tx formats.Tx, p rows.Package) error
	// TrashPackage marks the row of an item whose file went to the trash in tx; RestorePackage makes it live again. found is false for an
	// item without a row, takes what the package takes of its directory's indexes.
	TrashPackage(ctx context.Context, tx formats.Tx, repoID, itemID int64) (found bool, err error)
	RestorePackage(ctx context.Context, tx formats.Tx, repoID, itemID int64) (takes rows.Entries, found bool, err error)
	// RemovePackages drops the rows of items whose files were removed for good in tx. In PostgreSQL the item's foreign key has taken
	// them already; the call states it for every store.
	RemovePackages(ctx context.Context, tx formats.Tx, repoID int64, itemIDs []int64) error
	// Files counts the rows of a package version in the repository, live and in the trash, in tx: a version goes with its last file
	// (R-APK-014).
	Files(ctx context.Context, tx formats.Tx, repoID int64, name, version string) (live, trashed int, err error)
	// StoredVersions lists at most limit versions of a package that hold a live file, the newest publish first.
	StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// RecordPublished records package.published of a publish in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// DirTakes answers 409 apk_directory_full for a directory of a local repository whose indexes would hold more than Quader's own readers
	// take of one directory with added (dirindex.Bounds). It locks nothing: DirGains decides at the commit.
	DirTakes(ctx context.Context, tx formats.Tx, repoID int64, dir string, added rows.Entries) error
	// DirGains marks an architecture directory that live packages came to in tx: when tx commits, its change sequence is raised, the build
	// that publishes its indexes is enqueued after apk.index_delay (R-APK-009), and added is counted with its row; a directory past its
	// bounds ends tx with 409 apk_directory_full. raised, when not nil, is told the change sequence after the raise, before the commit.
	DirGains(ctx context.Context, tx formats.Tx, repoID int64, dir string, added rows.Entries, raised func(changeSeq int64)) error
	// DirsLose marks the architecture directories that live packages left in tx: as DirGains, but their rows are counted anew.
	DirsLose(ctx context.Context, tx formats.Tx, repoID int64, dirs []string) error
	// DirsLeft names the directories a package file left in tx: a restore's replay withholds their indexes until the next build published
	// them (Q-ARCH-1534), the running system does nothing.
	DirsLeft(ctx context.Context, tx formats.Tx, repoID int64, dirs []string) error
	// IndexHold reports whether a directory's indexes are withheld.
	indexhold.Port
	// DocumentDate dates a merged or cut index for every replica (Q-APK-45390).
	docstamp.Port
	// Keys returns the key files of a repository's signing keys a client fetches, the primary first and the next key during a rotation
	// (R-APK-011); none when the repository has neither.
	Keys(ctx context.Context, repoID int64) ([]rows.KeyFile, error)
	// Signers opens the keys that sign a repository's indexes, the primary first and the next key during a rotation (R-APK-010,
	// R-APK-012); none when the repository has no primary key. A virtual repository signs its merged indexes with them (R-APK-018). Each
	// Key signs and shows its public part and is no key type (Q-ARCH-1503): the format's code never holds a private key.
	Signers(ctx context.Context, repoID int64) ([]dirindex.Signer, error)
	// DirIdentities are the live packages of a directory: what a remote member stored of it, for a caller who may not fill the member
	// (R-APK-018).
	DirIdentities(ctx context.Context, repoID int64, dir string) ([]rows.Identity, error)
	// ViewRows are the live package rows of the versions, by version id, each version's by path: what the package screens show of them
	// (R-APK-022).
	ViewRows(ctx context.Context, versionIDs []int64) (map[int64][]rows.Package, error)
	// ScriptNames are the names of the scripts over the files of each version, in the order of apkfile.ScriptOrder, for a version whose every
	// file is read; any other is absent (R-APK-11560).
	ScriptNames(ctx context.Context, versionIDs []int64) (map[int64][]string, error)
	// FindVersions lists at most limit versions of the repositories (qualified names) whose package's description holds the text, in any
	// case, or, with origin set, whose package was built from that origin (R-APK-022).
	FindVersions(ctx context.Context, repos []string, text, origin string, limit int) ([]int64, error)
	RemoteStore
}

// RemoteStore is the remote's part of the data port (R-APK-015 to R-APK-017): the tables apk_remote_indexes and apk_remote_entries, the
// record of every upstream index a remote stored and the packages it lists.
type RemoteStore interface {
	// RemoteIndex reads the record of a stored upstream index; found is false for an index the remote never recorded.
	RemoteIndex(ctx context.Context, tx formats.Tx, repoID int64, path string) (ix rows.RemoteIndex, found bool, err error)
	// PutRemoteIndex records an upstream index and replaces the entries it lists, in tx.
	PutRemoteIndex(ctx context.Context, tx formats.Tx, repoID int64, ix rows.RemoteIndex, entries []rows.RemoteEntry) error
	// SetRemoteIndexKeys records that the keys whose SHA-256 is keys verify the stored bytes doc of an index; nothing when the record is
	// of other bytes.
	SetRemoteIndexKeys(ctx context.Context, repoID int64, path string, doc, keys [32]byte) error
	// DropRemoteIndexes drops the records of upstream indexes and their entries, in tx.
	DropRemoteIndexes(ctx context.Context, tx formats.Tx, repoID int64, paths []string) error
	// RemoteFileEntries are the entries of a directory's stored indexes that name the package file of a name and version, in tx: those of
	// the indexes the keys whose SHA-256 is keys verified (R-APK-016).
	RemoteFileEntries(ctx context.Context, tx formats.Tx, repoID int64, keys [32]byte, dir, name, version string) ([]rows.RemoteEntry, error)
	// RemoteDirs are the directories of the stored upstream indexes, by name: the directories whose index the remote read (Q-UI-2394).
	RemoteDirs(ctx context.Context, repoID int64) ([]string, error)
	// RemoteIndexPaths are the paths of the stored upstream indexes, by name.
	RemoteIndexPaths(ctx context.Context, repoID int64) ([]string, error)
	// RemoteNames is a page of at most limit package names the stored indexes of the directories list, after the name after.
	RemoteNames(ctx context.Context, repoID int64, dirs []string, after string, limit int) ([]string, error)
	// RemoteSearch is a page of at most limit package names, after the name after, that hold every word (case folded), of the stored
	// indexes of the directories, of every stored index when dirs is empty.
	RemoteSearch(ctx context.Context, repoID int64, dirs, words []string, after string, limit int) ([]string, error)
	// RemoteNameEntries are the entries of a package name in the stored indexes of the directories, of every directory when dirs is
	// empty, by directory and version.
	RemoteNameEntries(ctx context.Context, repoID int64, name string, dirs []string) ([]rows.RemoteEntry, error)
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "apk: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
