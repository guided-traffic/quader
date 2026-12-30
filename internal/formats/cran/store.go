package cran

import (
	"context"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
)

// Store is the format's data port (Q-ARCH-193): the tables cran_files, cran_names and cran_directories, implemented by
// internal/formatdata/cran and bound by the composition root. The hooks write through it in the item's transaction; the upload and the
// view read through it. Where a method takes a transaction, a nil one reads in a transaction of its own.
type Store interface {
	viewStore
	// VersionFile reads the file of a directory whose version of the name R holds equal to the canonical version given (R-CRAN-012), in
	// any state; found is false for none.
	VersionFile(ctx context.Context, tx formats.Tx, repoID int64, dir, name, canon string) (r rows.File, found bool, err error)
	// PutFile records a stored package file as live in tx and writes the dependency rows of the version its item is linked to, from the
	// DESCRIPTIONs of all of the version's live files (R-API-086).
	PutFile(ctx context.Context, tx formats.Tx, r rows.File) error
	// Spelling reads the spelling of a name, ignoring case, under which the repository keeps a file, live or in the trash; "" for none
	// (R-CRAN-003).
	Spelling(ctx context.Context, repoID int64, name string) (string, error)
	// TakeName takes the row of a name's folded spelling in tx and returns the spelling the repository holds after it: the name given
	// where it held none or its spelling keeps no file, else the spelling that keeps one. The row lock is held until tx ends, so the
	// commits of two spellings of one name run one after the other.
	TakeName(ctx context.Context, tx formats.Tx, repoID int64, name string) (string, error)
	// RaiseRevision raises the revision of a contrib directory in tx and returns it (R-CRAN-008). The row it writes is the one every
	// commit of the directory waits on in turn.
	RaiseRevision(ctx context.Context, tx formats.Tx, repoID int64, dir string) (rows.Revision, error)
	// StoredVersions lists at most limit versions of a package that hold a live file, the newest upload first; of versions R holds equal,
	// the one first stored.
	StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// Revision reads the revision of a contrib directory with one indexed query; the zero Revision for a directory nothing was ever
	// written to (R-CRAN-008).
	Revision(ctx context.Context, repoID int64, dir string) (rows.Revision, error)
	// Directory reads, in one transaction, the revision of a contrib directory (the zero Revision for none), handed to begin, then each
	// file of it whose item is live, by name and item, handed to file (R-CRAN-008, R-CRAN-009). A file's row is reused between calls.
	// begin is called at each start of the read, which may start over; file asks nothing of the database.
	Directory(ctx context.Context, repoID int64, dir string, begin func(rows.Revision) error, file func(*rows.File) error) error
	// NameFiles lists the files of a name in a contrib directory whose items are live, oldest first, without their DESCRIPTION
	// (R-CRAN-009).
	NameFiles(ctx context.Context, repoID int64, dir, name string) ([]rows.File, error)
	// RecordPublished records package.published of an upload or a copy in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// SetFileState sets the state of the rows of package files in tx, by their items: StateTrashed with the items' trash, StateLive with
	// their restore (R-CRAN-014).
	SetFileState(ctx context.Context, tx formats.Tx, repoID int64, items []int64, state string) error
	// RemoveFiles removes the rows of package files removed for good in tx, by their items; a row already gone is skipped (R-CRAN-014).
	RemoveFiles(ctx context.Context, tx formats.Tx, repoID int64, items []int64) error
	// VersionCounts counts the files of a version, by its canonical form, in every directory, live and in the trash (R-CRAN-014).
	VersionCounts(ctx context.Context, tx formats.Tx, repoID int64, name, canon string) (live, trashed int64, err error)
	// FileByItem reads the row of a package file by its item, in any state; found is false for none (R-CRAN-014).
	FileByItem(ctx context.Context, tx formats.Tx, repoID, itemID int64) (r rows.File, found bool, err error)
	// RemoteIndexes lists the package lists a remote stores, one per contrib directory, its PACKAGES.gz, else its PACKAGES (Q-CRAN-18), the
	// source list first, a copy its upstream deleted included (R-REPO-029) unless its bytes are lost as well; none for a remote that stores
	// no list (R-CRAN-019's shadowing check). OpenDocument reads one as it is stored, verified against its digest as it is read.
	RemoteIndexes(ctx context.Context, repoID int64) ([]rows.StoredDocument, error)
	OpenDocument(ctx context.Context, d rows.StoredDocument) (io.ReadCloser, error)
	// QueueIndexFill queues the background fill of a remote's source index where it stores none and of the lists whose bytes are lost, once
	// per repository while one waits (the job cran-remote-index, R-CRAN-019).
	QueueIndexFill(ctx context.Context, repoID int64) error
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "cran: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
