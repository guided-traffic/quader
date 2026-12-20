package conan

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
)

// Store is the format's data port (Q-ARCH-193): the tables conan_revisions and conan_files, implemented by internal/formatdata/conan and
// bound by the composition root. The commits of an upload write through it in their transactions; the upload's checks read through it.
// Where a method takes a transaction, a nil one reads in a transaction of its own.
type Store interface {
	// Revision reads the revision of a key; found is false for one the repository never took a file of.
	Revision(ctx context.Context, tx formats.Tx, k rows.Key) (r rows.Revision, found bool, err error)
	// TakeRevision locks the row of a revision in tx, writing it as pending when the repository never took a file of it, notes the arrival
	// of a file and returns the row. A complete revision the repository no longer holds (its files were removed) becomes pending again, so
	// that the upload that brings it back completes it anew (R-CONAN-013).
	TakeRevision(ctx context.Context, tx formats.Tx, k rows.Key) (rows.Revision, error)
	// PutFile records an item as the file at path of a revision in tx.
	PutFile(ctx context.Context, tx formats.Tx, revisionID, itemID int64, path string) error
	// Files reads the files a revision holds, by their path.
	Files(ctx context.Context, tx formats.Tx, revisionID int64) ([]rows.File, error)
	// Complete completes a revision in tx at its time, with the conaninfo.txt of a package revision (nil for a recipe revision).
	Complete(ctx context.Context, tx formats.Tx, revisionID int64, at time.Time, conaninfo []byte) error
	// Pending reports whether an item is a file of a revision that is not complete (R-CONAN-014).
	Pending(ctx context.Context, itemID int64) (bool, error)
	// StoredVersions lists at most limit versions of a package the repository holds a recipe revision of, the newest revision first.
	StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// RecordPublished records package.published of a completed revision in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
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
