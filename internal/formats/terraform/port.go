package terraform

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// Store is the format's data port (Q-ARCH-193): the side tables tf_versions, tf_files and tf_tombstones, implemented by
// internal/formatdata/terraform and bound by the composition root. The hooks write through it in the item's transaction; the publish
// and the package view read through it.
type Store interface {
	// PutVersion writes the row of a version and of its files in tx.
	PutVersion(ctx context.Context, tx formats.Tx, v rows.Version) error
	// RemoveVersion records the number of a removed version as deleted in tx (R-TF-003, R-TF-011): t names the version, its kind, the
	// digest of its lead file and the principal; an existing tombstone stays as it is. With purge it deletes the version's row as well,
	// which a version in the trash keeps for its restore.
	RemoveVersion(ctx context.Context, tx formats.Tx, repoID int64, t rows.Tombstone, purge bool) error
	// Tombstoned reports whether the number of a version was deleted; tx may be nil for a read of its own.
	Tombstoned(ctx context.Context, tx formats.Tx, repoID int64, name, ver string) (bool, error)
	// ClearTombstone deletes the tombstone of a version in tx: a restore from the trash brings the version back (R-TF-011).
	ClearTombstone(ctx context.Context, tx formats.Tx, repoID int64, name, ver string) error
	// ViewRows reads the rows of the versions the keys name, each with the key's generic version id; a key without a row is absent.
	ViewRows(ctx context.Context, keys []rows.VersionKey) ([]rows.ViewRow, error)
	// Stored lists at most limit versions of a package a repository serves, newest first by the time they were published.
	Stored(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if p, ok := data.(Store); ok && p != nil {
		return p, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "terraform: the data port is not bound")
}

// hostPort is the data port of the host a handler runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
