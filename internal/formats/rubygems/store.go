package rubygems

import (
	"context"
	"io"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// keyOf is the key of a gem's rows in a repository of the class (R-GEMS-003, Q-GEMS-38910): the name's fold in a local one, which holds one
// spelling of a name ignoring case, the name as written in a remote, which holds each name as its upstream writes it.
func keyOf(class formats.Class, name string) string {
	if class == formats.Remote {
		return name
	}
	return names.Fold(name)
}

// Store is the format's data port (Q-ARCH-193): the tables rubygems_gems and rubygems_files, implemented by internal/formatdata/rubygems
// and bound by the composition root. The commit of a push and the yank write through it in their transaction; the push, the compact
// index, the specs files, the .rz and the screens read through it. Where a method takes a transaction, a nil one reads in a transaction of its
// own. A fold it takes is the key of a gem's rows, keyOf.
type Store interface {
	// Gem reads the gem of a key (keyOf); found is false for a name the repository never took.
	Gem(ctx context.Context, tx formats.Tx, repoID int64, fold string) (g rows.Gem, found bool, err error)
	// LockGem takes the row of the fold in tx, inserting it with the spelling name when the repository never held the fold, and returns
	// the spelling it holds: a second push of another spelling waits for the first and then reads its spelling (R-GEMS-003).
	LockGem(ctx context.Context, tx formats.Tx, repoID int64, fold, name string) (held string, err error)
	// Files reads every file of a gem, in any state, without its specification.
	Files(ctx context.Context, tx formats.Tx, repoID int64, fold string) ([]rows.File, error)
	// PutFile records a stored file as live in tx; a tombstone of the same name, version and platform becomes live with it. A live file is
	// refused, unless it is these bytes and Quader had not read them (R-GEMS-017): the row then takes what a second read found.
	PutFile(ctx context.Context, tx formats.Tx, f rows.File) error
	// SetInfoMD5 writes the MD5 of the gem's info as served in tx ("" for a gem none of whose files is listed) and enqueues in tx the
	// builds of the virtual repositories that contain the repository (R-GEMS-020).
	SetInfoMD5(ctx context.Context, tx formats.Tx, repoID int64, fold, md5 string) error
	// SetYank sets the yank of the live files of a version that c names in tx, which holds the gem's lock, and records
	// package.metadata_changed with the change yank or unyank (R-GEMS-012). changed is false when each of them held the yank and the reason
	// already; nothing is recorded then.
	SetYank(ctx context.Context, tx formats.Tx, c rows.YankChange) (changed bool, err error)
	// Listed reads the files the repository lists, the live files that are not yanked and that Quader read, with their gems' spellings and MD5s, ordered by
	// the gem's name in bytes: what versions, names and the specs files are rendered from (R-GEMS-005, R-GEMS-006).
	Listed(ctx context.Context, repoID int64) ([]rows.Listed, error)
	// ListedSize is how many files Listed answers and how many bytes of texts they have, but for the MD5s: what a build charges to the
	// replica's memory before it reads them (Q-GEMS-38490).
	ListedSize(ctx context.Context, repoID int64) (files, texts int64, err error)
	// Spec reads a live file with its kept specification; found is false for a file the repository does not hold live, or did not read.
	Spec(ctx context.Context, repoID int64, fold, version, platform string) (f rows.File, found bool, err error)
	// ViewFiles reads the live files of package versions by their ids for the screens (R-GEMS-024): by version and platform, with the
	// kept specification of each where spec is true.
	ViewFiles(ctx context.Context, versionIDs []int64, spec bool) ([]rows.ViewFile, error)
	// AddressFiles reads the files at a content address of the versions given, a trashed one too, in the order of their publish and then of
	// their address: what names each of them (R-GEMS-024).
	AddressFiles(ctx context.Context, versions []rows.VersionRef) ([]rows.AddressFile, error)
	// ViewFind returns at most limit versions of the repositories (qualified names) a live file of which has a summary that holds the
	// text in any case (R-API-062).
	ViewFind(ctx context.Context, repos []string, text string, limit int) ([]int64, error)
	// PutVersionFacts writes in tx the rows of what a package version declares (package_dependencies, package_runtimes), read from the
	// kept specifications of the live files Quader read: at the commit of a .gem (a push's or a remote's fill), a removal that leaves the version a
	// file, a restore and a copy (R-GEMS-025).
	PutVersionFacts(ctx context.Context, tx formats.Tx, versionID, repoID int64, fold, version string) error
	// StoredVersions lists at most limit versions of a gem with a live file, the newest publish first.
	StoredVersions(ctx context.Context, repoID int64, fold string, limit int) ([]string, error)
	// RecordPublished records package.published of a push or a copy in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// RemoveFile moves a file's row to the trash (rows.StateTrashed) or to its tombstone (rows.StateDeleted) in tx (R-GEMS-013); a
	// tombstone stays one. found is false when the repository holds no row of the file that is not a tombstone.
	RemoveFile(ctx context.Context, tx formats.Tx, repoID int64, fold, version, platform, state string) (found bool, err error)
	// RestoreFile brings a trashed file's row back live, unchanged, in tx; found is false when none is in the trash.
	RestoreFile(ctx context.Context, tx formats.Tx, repoID int64, fold, version, platform string) (found bool, err error)
	// StoredDocument reads the document a remote stores at path (its gem's info file), outside every transaction, whole and verified against
	// its digest; found is false when none is stored or it is larger than limit (R-GEMS-017). sum is what HoldDocumentDigest answers for it.
	StoredDocument(ctx context.Context, repoID int64, path string, limit int64) (doc []byte, sum [32]byte, found bool, err error)
	// HoldDocumentDigest is the digest of the document a remote stores at path, in tx: zero when it is not stored. The document's row stays
	// held until tx ends, against its next fill, and is asked for before the package's row is locked (architecture.md Q-ARCH-150140).
	HoldDocumentDigest(ctx context.Context, tx formats.Tx, repoID int64, path string) ([32]byte, error)
	// CopyFile records the source's live row of a file in the target in tx (R-GEMS-013, Q-GEMS-39), its specification, info line and
	// publish time unchanged, with the yank given; found is false when the source holds no live row of it, or did not read the file.
	CopyFile(ctx context.Context, tx formats.Tx, c rows.CopiedFile) (found bool, err error)
	// SetAttestations notes in tx at the live row of f's file and bytes that its attestations are kept beside it; found is false when there is
	// no such row.
	SetAttestations(ctx context.Context, tx formats.Tx, f rows.File) (found bool, err error)

	// The built index of a virtual repository and of a remote with delivery rules (R-GEMS-020, build.go).

	// Build reads the build of a repository; found is false for a repository whose build was never asked for.
	Build(ctx context.Context, repoID int64) (b rows.Build, found bool, err error)
	// PutBuild stores a build: its row with b's state and cursors, each file given read whole from its reader, and the members of the
	// names given, in one commit. A file not given keeps the blob the build stored before, a name not given its member.
	PutBuild(ctx context.Context, b rows.Build, files map[string]io.Reader, names rows.NameMembers) error
	// BuildMember is the member the build of a virtual repository took a name from; ok is false for a name it does not list.
	BuildMember(ctx context.Context, repoID int64, name string) (member int64, ok bool, err error)
	// FailBuild records that the build of a state failed for reason; the build stored before stays served.
	FailBuild(ctx context.Context, repoID int64, fingerprint, reason string) error
	// RequestBuild enqueues the job rubygems-index of a repository for a read that found its members moved on: after the delay that keeps
	// rubygems.virtual_index_interval since its last build, without delay where now is set.
	RequestBuild(ctx context.Context, repoID int64, now bool) error
	// BuildPause enqueues the job rubygems-index of a repository for when as much time has passed since its last build as that one took, at
	// most rubygems.virtual_index_interval, and returns how long that is; zero, and no job, where it has passed.
	BuildPause(ctx context.Context, repoID int64) (rest time.Duration, err error)
	// ClaimsFingerprint is a digest of the claims that can change which member a name comes from: those of the repositories given and the
	// global ones of every RubyGems repository.
	ClaimsFingerprint(ctx context.Context, repos []int64) (string, error)
	// StoredBlob is the blob of the document a remote stores at path, unread; found is false when it stores none.
	StoredBlob(ctx context.Context, repoID int64, path string) (b rows.Blob, found bool, err error)
	// OpenBlob opens n bytes of a stored blob from off: the whole blob verified against its digest, a part of it unverified.
	OpenBlob(ctx context.Context, b rows.Blob, off, n int64) (io.ReadCloser, error)
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "rubygems: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
