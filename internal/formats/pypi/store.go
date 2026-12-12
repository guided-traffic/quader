package pypi

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
)

// Store is the format's data port (Q-ARCH-193): the table pypi_files, implemented by internal/formatdata/pypi and bound by the
// composition root. The hooks write through it in the item's transaction; the upload and the package view read through it. Where a
// method takes a transaction, a nil one reads in a transaction of its own.
type Store interface {
	// File reads the row of a file name in any state; found is false for a name the repository never took.
	File(ctx context.Context, tx formats.Tx, repoID int64, project, filename string) (f rows.File, found bool, err error)
	// PutFile records a stored file as live in tx.
	PutFile(ctx context.Context, tx formats.Tx, f rows.File) error
	// RemoveFile moves a file's row to state (rows.StateTrashed or rows.StateDeleted) in tx and returns its version; found is false for a
	// name without a row that is not a tombstone already.
	RemoveFile(ctx context.Context, tx formats.Tx, repoID int64, project, filename, state string) (version string, found bool, err error)
	// RestoreFile brings a file's row back from the trash in tx and returns its version; found is false for a row not in the trash.
	RestoreFile(ctx context.Context, tx formats.Tx, repoID int64, project, filename string) (version string, found bool, err error)
	// LiveFiles counts the live files of a version.
	LiveFiles(ctx context.Context, tx formats.Tx, repoID int64, project, version string) (int, error)
	// StoredVersions lists at most limit versions of a project that have a live file, the newest upload first.
	StoredVersions(ctx context.Context, repoID int64, project string, limit int) ([]string, error)
	// RecordPublished records package.published of an upload in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "pypi: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
