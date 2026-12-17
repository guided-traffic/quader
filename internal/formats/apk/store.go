package apk

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
)

// Store is the format's data port (Q-ARCH-193): the table apk_packages, implemented by internal/formatdata/apk and bound by the
// composition root. The hooks write through it in the item's transaction; the publish and the screens read through it. Where a method
// takes a transaction, a nil one reads in a transaction of its own.
//
// The index builds (R-APK-009, package APK-3) read the live rows of a directory from it; every write below names the directory it
// changes, which is the unit a build marks.
type Store interface {
	// Package reads the row of a path in any state; found is false for a path that holds no package file.
	Package(ctx context.Context, tx formats.Tx, repoID int64, path string) (p rows.Package, found bool, err error)
	// PutPackage records a stored package file as live in tx.
	PutPackage(ctx context.Context, tx formats.Tx, p rows.Package) error
	// TrashPackage marks the row of an item whose file went to the trash in tx; RestorePackage makes it live again. found is false for an
	// item without a row.
	TrashPackage(ctx context.Context, tx formats.Tx, repoID, itemID int64) (found bool, err error)
	RestorePackage(ctx context.Context, tx formats.Tx, repoID, itemID int64) (found bool, err error)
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
