package deb

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// LocalStore is the part of the data port that the local class writes and reads (R-DEB-006, R-DEB-008, R-DEB-009, R-DEB-013). Built
// by the work package of the local class.
type LocalStore interface {
	// RecordUpload records a package file in the transaction that writes its item: the row of the file, its coordinates (the suites
	// are created as they are first named) and the raise of change_seq of every suite the file is listed in, so the next build
	// reflects it. The identical bytes stored already add the coordinates and change nothing else (UploadResult.Created false);
	// other bytes for a stored package, version and architecture are refused with deb_version_exists by the caller, which asks
	// Binary first, and a unique violation here is the same refusal (Q-DEB-4). The raise and the enqueue of the build are the
	// transaction's pre-commit step (Q-DEB-157), and so are the numbers of the result's Suites: they are read once the transaction
	// committed. A file it creates queues the reading of its data archive (deb-contents, R-DEB-039).
	RecordUpload(ctx context.Context, tx formats.Tx, in rows.UploadInput) (*rows.UploadResult, error)
	// SetCoordinates replaces the coordinates of a stored file (R-DEB-009) and raises change_seq of every suite that gained or
	// lost it, in the pre-commit step as RecordUpload does. It returns what was added and removed, so the caller can decide `deploy`
	// and `delete` per side, record the change (R-DEB-009) and report the suites, whose numbers are read once the transaction
	// committed. The caller has authorized both sides before it calls (the fine check of R-DEB-004).
	SetCoordinates(ctx context.Context, tx formats.Tx, in rows.CoordinatesChange) (*rows.CoordinatesChanged, error)
	// Removed runs for the removal of an item, which the item store has deleted already for a permanent removal (so the path and the digest
	// come from the event): it raises change_seq of the file's suites (a removal narrows what clients get) and, when
	// purge is set, deletes the file's row and coordinates; the rows of a file in the trash stay until the item is removed for good,
	// as NuGet's do. found is false for an item that is no package file.
	Removed(ctx context.Context, tx formats.Tx, repoID, itemID int64, path string, sha256 [32]byte, purge bool) (rows.RemovedFile, bool, error)
	// Restored runs for an item restored from the trash: the file's row is live again and change_seq of its suites is raised. found
	// is false for an item that is no package file.
	Restored(ctx context.Context, tx formats.Tx, repoID, itemID int64) (found bool, err error)
	// RewriteDependencies writes the dependency rows of a generic version again from the control paragraphs of its live files
	// (R-API-086): a file that went to the trash or for good no longer adds its relations, a restored one adds them again.
	RewriteDependencies(ctx context.Context, tx formats.Tx, versionID int64) error
	// Binary reads the row of a stored file by its canonical path, with its coordinates; found is false for a path that is not
	// a stored package file of the repository.
	Binary(ctx context.Context, repoID int64, path string) (b rows.Binary, found bool, err error)
	// BinaryOf reads the row of the file stored for a package, version and architecture; found is false when there is none. The
	// immutability check of an upload (Q-DEB-4) asks it.
	BinaryOf(ctx context.Context, tx formats.Tx, repoID int64, pkg, version, architecture string) (b rows.Binary, found bool, err error)
	// IndexTakes refuses a new file at b.Coordinates that the pre-commit step of RecordUpload would refuse for the suites' bounds and the
	// size of their indexes (R-DEB-009): asked before the file is stored, without a lock. In a transaction it counts what the transaction
	// recorded already.
	IndexTakes(ctx context.Context, tx formats.Tx, b rows.Binary) error
	// CopyFiles lists the live files of a version of a local or a remote repository in path order, each with the identity its row
	// gives: the closure of a copy (R-STOR-019, Q-DEB-158). A file a remote cached that the describe job has not read yet comes without
	// its row (Described false).
	CopyFiles(ctx context.Context, repoID int64, pkg, version string) ([]rows.CopyFile, error)
	// CopySource reads, in tx, the row of a live package file of a local or a remote repository by its item, with the coordinates it
	// is listed in there: a local file's own, a cached file's the suites and components its upstream's indexes list it in (R-DEB-025).
	// found is false for an item without a row.
	CopySource(ctx context.Context, tx formats.Tx, repoID, itemID int64) (b rows.Binary, found bool, err error)
}
