package gomod

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
)

// Store is the format's data port (Q-ARCH-193): the table gomod_versions, implemented by internal/formatdata/go and bound by the
// composition root. The hooks write through it in the item's transaction; the publish and the package view read through it. Where a
// method takes a transaction, a nil one reads in a transaction of its own.
type Store interface {
	// Version reads the row of a module version in any state; found is false for a version the repository never took.
	Version(ctx context.Context, tx formats.Tx, repoID int64, module, version string) (v rows.Version, found bool, err error)
	// LockFolded takes, in tx, the lock of a module path's case fold in the repository, held until tx ends: every commit of a path of
	// the same fold waits on it in turn, so that the check of the case confusion after it runs alone among them (Q-GO-2).
	LockFolded(ctx context.Context, tx formats.Tx, repoID int64, folded string) error
	// Confused returns a module path of the repository with a live version that differs from module only by case (Q-GO-2); found is
	// false for none.
	Confused(ctx context.Context, tx formats.Tx, repoID int64, module, folded string) (held string, found bool, err error)
	// PutVersion records a stored version as live in tx; a tombstone of the version becomes live with the new row's facts.
	PutVersion(ctx context.Context, tx formats.Tx, v rows.Version) error
	// RemoveVersion moves a version's row in tx to state, rows.StateTrashed or rows.StateDeleted (R-GO-009): a tombstone keeps the
	// version's hashes, and a row that is one already stays one. found is false for a version without a row or one deleted before.
	RemoveVersion(ctx context.Context, tx formats.Tx, repoID int64, module, version, state string) (found bool, err error)
	// RestoreVersion brings a version's row back from the trash in tx; found is false for a row that is not in the trash.
	RestoreVersion(ctx context.Context, tx formats.Tx, repoID int64, module, version string) (found bool, err error)
	// StoredVersions lists at most limit live versions of a module, the newest publish first.
	StoredVersions(ctx context.Context, repoID int64, module string, limit int) ([]string, error)
	// RecordPublished records package.published of a publish in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// Facts are the screens' and the dependencies' reads and writes (view.go).
	Facts
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "go: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
