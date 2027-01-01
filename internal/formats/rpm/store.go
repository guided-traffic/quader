package rpm

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/indexhold"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
)

// Store is the format's data port (Q-ARCH-193): the tables rpm_packages, rpm_roots and rpm_root_files, implemented by
// internal/formatdata/rpm and bound by the composition root. The hooks write through it in the item's transaction; the handlers and the
// screens read through it. Where a method takes a transaction, a nil one reads in a transaction of its own.
//
// Every change of what a root lists raises the root's change_seq, the mark the index build (R-RPM-012) reads: a live row written,
// trashed, restored or removed for good with its item, an attached document written or removed. The store does it for every writer, the
// foreign key's cascade from the items included (the triggers of migration 00412), and each of its writes enqueues the build
// at the commit, so no caller can forget either.
type Store interface {
	// Package reads the row of a path in any state, without its frames; found is false for a path that holds no package.
	Package(ctx context.Context, tx formats.Tx, repoID int64, path string) (p rows.Package, found bool, err error)
	// PathVersions reads what the rows of a page of paths say of their packages in one statement: of a local repository's files, in any
	// state, and of a remote's as its parsed lists name them, a row per root; of a stored file without a row, a package the lists of a
	// remote name no longer, its version as stored. Any other path is not among them (R-RPM-029).
	PathVersions(ctx context.Context, repoID int64, paths []string) ([]rows.PathVersion, error)
	// NEVRAPath names the path of the live package of a root with a <NEVRA> (R-RPM-010), one that still moves there after a change of the
	// folder depth included; found is false when the root holds none.
	NEVRAPath(ctx context.Context, tx formats.Tx, repoID int64, root, nevra string) (path string, found bool, err error)
	// RootTakes answers 409 rpm_root_full for a root whose lists would pass the bounds of Quader's own readers with what a package adds
	// (Q-RPM-4250). It locks nothing: the commit step of PutPackage and of Restore decides.
	RootTakes(ctx context.Context, repoID int64, root string, added repodata.RootSums) error
	// PutPackage records a stored package file as live in tx, with its frames and sizes. A root it would take past the bounds of RootTakes
	// is refused as there, in the commit step of tx.
	PutPackage(ctx context.Context, tx formats.Tx, p rows.Package) error
	// Trash moves the row of an item whose file went to the trash to the trash in tx; found is false for an item without a row.
	Trash(ctx context.Context, tx formats.Tx, repoID, itemID int64) (found bool, err error)
	// Drop drops the rows of items whose files were removed for good in tx. In PostgreSQL the item's foreign key has taken them already;
	// the call states it for every store.
	Drop(ctx context.Context, tx formats.Tx, repoID int64, itemIDs []int64) error
	// Left names the package files that left in tx: a restore's replay withholds the metadata of their roots until the next build published
	// them (Q-ARCH-1534), the running system does nothing.
	Left(ctx context.Context, tx formats.Tx, repoID int64, paths []string) error
	// IndexHold reports whether a root's metadata are withheld.
	indexhold.Port
	// Trashed reads the row of an item in the trash, without its frames, in tx, with the root it lies in at the repository's folder depth;
	// Restore makes it live again in that root, and refuses a full one as RootTakes does, with what tx has changed counted.
	Trashed(ctx context.Context, tx formats.Tx, repoID, itemID int64) (p rows.Package, found bool, err error)
	Restore(ctx context.Context, tx formats.Tx, repoID, itemID int64) error
	// VersionFiles counts the rows of a package version (a name and an <EVR>, in every root and architecture), live and in the trash, in
	// tx: a version goes with its last file (R-RPM-013).
	VersionFiles(ctx context.Context, tx formats.Tx, versionID int64) (live, trashed int, err error)
	// StoredVersions lists at most limit versions of a package that hold a live file, the newest publish first.
	StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// Describe reads the live files of package versions without their frames, by version and then architecture and path (R-RPM-026). A
	// remote's file is among them once QueueDescribe's job read its header.
	Describe(ctx context.Context, versionIDs []int64) ([]rows.Package, error)
	// Frames reads the primary frames of the files that describe a version, by item, and with other their other frames.
	Frames(ctx context.Context, itemIDs []int64, other bool) (map[int64]rows.Frames, error)
	// ScriptNames are the names of the scripts over the files of each version, in the order of rpmfile.ScriptOrder, for a version whose
	// every live file is read; any other version is absent (R-RPM-8530).
	ScriptNames(ctx context.Context, versionIDs []int64) (map[int64][]string, error)
	// ScriptFiles lists the live package files of a version, each with its architecture as its header says it, empty where no header of
	// the file is read.
	ScriptFiles(ctx context.Context, repoID int64, name, version string) ([]rows.ScriptFile, error)
	// RecordPublished records package.published of a publish in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// RootSeq hands got the change_seq a root holds at the commit of tx, read in its pre-commit step: what an upload answers and a client
	// waits on (R-RPM-012, R-API-090).
	RootSeq(ctx context.Context, tx formats.Tx, repoID int64, root string, got func(changeSeq int64)) error
	// HoldDepth reads the repository's folder depth the write of tx goes by. A write that a change of the depth overtakes before its commit
	// runs again, and reads the new depth here (Q-RPM-45).
	HoldDepth(ctx context.Context, tx formats.Tx, repoID int64) (int, error)
	// Document reads an attached document of a root (R-RPM-011); found is false for a root that holds none of the name.
	Document(ctx context.Context, repoID int64, root, name string) (d rows.Document, found bool, err error)
	// PutDocument writes or replaces an attached document of a root in tx; created is false for a replacement.
	PutDocument(ctx context.Context, tx formats.Tx, repoID int64, root, name string, body []byte) (created bool, err error)
	// DeleteDocument removes an attached document of a root in tx; found is false for a root that holds none of the name.
	DeleteDocument(ctx context.Context, tx formats.Tx, repoID int64, root, name string) (found bool, err error)
}

// RemoteStore is the part of the data port the remote class reads and writes (R-RPM-015 to R-RPM-018): the snapshot of a root's
// repomd.xml and its signature in rpm_remote_roots, and the rows of the packages its primary lists in rpm_remote_packages, which the
// job rpm-remote-parse writes. Where a method takes a transaction, a nil one runs in a transaction of its own.
type RemoteStore interface {
	// RemoteRoot reads the snapshot of a root; found is false for a root the remote never served.
	RemoteRoot(ctx context.Context, tx formats.Tx, repoID int64, root string) (r rows.RemoteRoot, found bool, err error)
	// PutRemoteRoot stores a verified pair as the root's snapshot and, when its repomd.xml is not the one the rows were parsed of,
	// enqueues the parse, both in tx. stored is false when the stored pair was fetched later, which stays (R-REPO-026). upstream is the
	// address the pair was fetched from: one the repository has left since is refused with 503 for a new try (R-RPM-018).
	// It decides whether the upstream went back to older metadata, by the pair's MadeAt (R-RPM-017), and counts a root that did.
	PutRemoteRoot(ctx context.Context, tx formats.Tx, repoID int64, upstream string, r rows.RemoteRoot) (stored bool, err error)
	// BindRollbackCounter gives the port the counter of quader_rpm_index_rollbacks_total of the replica it is bound to: a job that takes a
	// snapshot has no Host. A port nobody bound counts nothing.
	BindRollbackCounter(count func(repo string))
	// RefuseRemoteRoot records why the last fetched pair of a root was not taken; the stored pair stays (R-RPM-017).
	RefuseRemoteRoot(ctx context.Context, repoID int64, root string, why rows.Refusal) error
	// ClearRemoteRootRefusal takes the refusal back: the upstream answers the stored pair, whose repomd.xml has the SHA-256 repomd, again.
	ClearRemoteRootRefusal(ctx context.Context, repoID int64, root string, repomd [32]byte) error
	// SetRemoteRootKeys records that the keys with the SHA-256 keys verify the stored pair whose repomd.xml has the SHA-256 repomd.
	SetRemoteRootKeys(ctx context.Context, repoID int64, root string, repomd, keys [32]byte, signedBy string) error
	// DropRemoteRoots drops the snapshots of roots and their rows in tx (R-STOR-045).
	DropRemoteRoots(ctx context.Context, tx formats.Tx, repoID int64, roots []string) error
	// DropRemoteTree drops every snapshot of the remote with its rows, and every record of a root its upstream does not serve, in tx.
	DropRemoteTree(ctx context.Context, tx formats.Tx, repoID int64) error
	// RemotePackageAt reads the rows that name a path, at most one per root.
	RemotePackageAt(ctx context.Context, tx formats.Tx, repoID int64, path string) ([]rows.RemotePackage, error)
	// RemoteNameRows reads at most limit rows of a name, of the roots named, of every root when none is named.
	RemoteNameRows(ctx context.Context, repoID int64, name string, roots []string, limit int) ([]rows.RemotePackage, error)
	// RemoteSearch reads at most limit names after after, by name, that hold every word (every name for none), of the roots named, of
	// every root when none is named.
	RemoteSearch(ctx context.Context, repoID int64, roots, words []string, after string, limit int) ([]string, error)
	// RemoteRootsParsed says of the roots named, of every root when none is named, whether each has a snapshot with parsed rows,
	// and whether it serves that name, which is "" where none is asked about: a row lists it, or the parse left out a package of it.
	RemoteRootsParsed(ctx context.Context, repoID int64, roots []string, name string) ([]rows.RootParsed, error)
	// RemoteStoresAny reports whether the remote stores a file at one of the paths, whichever way it was fetched (Q-RPM-200).
	RemoteStoresAny(ctx context.Context, repoID int64, paths []string) (bool, error)
	// RemoteHoldsName reports whether the remote holds a live package file of the name below one of the roots (Q-RPM-201).
	RemoteHoldsName(ctx context.Context, repoID int64, name string, roots []string) (bool, error)
	// EnqueueRemoteParse enqueues the job rpm-remote-parse of the repository in tx: it fetches the snapshots of the roots named that have
	// none, then parses every root whose rows are not of its snapshot.
	EnqueueRemoteParse(ctx context.Context, tx formats.Tx, repoID int64, fetch []string) error
	// RenewRemoteRoots enqueues the same job, which asks for the repomd.xml of the roots named although a snapshot is stored.
	RenewRemoteRoots(ctx context.Context, repoID int64, roots []string) error
	// QueueDescribe enqueues in tx the job that reads the header of a package file the remote stored, the item of the package named, for
	// the version screens (Describe).
	QueueDescribe(ctx context.Context, tx formats.Tx, repoID, itemID int64, name string) error
}

// remotePortOf asserts the remote part of a data port.
func remotePortOf(data any) (RemoteStore, error) {
	if st, ok := data.(RemoteStore); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "rpm: the data port has no remote part")
}

// KeyStore is the part of the data port that reads the repository's public signing keys from the platform's custody (R-REPO-080): the
// armoured block of the primary and, while one exists, the next key, and its SHA-256 (R-RPM-006). An empty block is a repository whose
// keys are withheld.
type KeyStore interface {
	PublicKeys(ctx context.Context, repoID int64) (block []byte, sum [32]byte, err error)
}

// ExposedStore is the part of the data port an endpoint with exposure rules reads of a local or a virtual repository (R-RPM-029,
// Q-RPM-93): the content-addressed files of a root's retained generations, the newest first, each a map of a path below the root to its
// SHA-256, and the signature of a repomd.xml the format built from them, made with the repository's signing keys, which the format never
// holds (docs/security/repository-signing-keys.md). A repository without a key to sign with answers 404.
//
// On an endpoint that does not fill, a virtual repository's cut lists a remote member's package only where the member caches it
// (Q-RPM-96): CacheState is a short text that changes whenever a package file below the root enters or leaves a member's cache, part of
// the cut's key, and CachedPackages the files themselves, by member, each path with its SHA-256 in hex; each is one statement for every
// member.
type ExposedStore interface {
	Generations(ctx context.Context, repoID int64, root string) ([]map[string]string, error)
	SignRepoMD(ctx context.Context, repoID int64, repomd []byte, at time.Time) ([]byte, error)
	CacheState(ctx context.Context, memberIDs []int64, root string) (string, error)
	CachedPackages(ctx context.Context, memberIDs []int64, root string) (map[int64]map[string]string, error)
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "rpm: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
