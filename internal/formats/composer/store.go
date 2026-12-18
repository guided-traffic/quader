package composer

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
)

// Store is the format's data port (Q-ARCH-193): the tables composer_versions and composer_abandoned, implemented by
// internal/formatdata/composer and bound by the composition root. The storage, removal, restore and copy hooks write through it in the
// items' transaction; the upload, the documents and the package view read through it. Where a method takes a transaction, a nil one
// reads in a transaction of its own.
type Store interface {
	// Version reads the row of a version by the package's name and the normalized version, in any state; found is false for a version
	// the repository never took.
	Version(ctx context.Context, tx formats.Tx, repoID int64, name, normalized string) (v rows.Version, found bool, err error)
	// PutVersion records a stored version as live in tx. The repository never took the version: the hook checked it under the package's
	// lock, so no row of it, live or removed, is there.
	PutVersion(ctx context.Context, tx formats.Tx, v rows.Version) error
	// Entries calls visit with each live version of a package, the newest first by the sort key, one row at a time (R-COMPOSER-005): a
	// document is rendered while the rows are read, never with all of them in memory. An error of visit ends the read and is returned.
	Entries(ctx context.Context, repoID int64, name string, visit func(*rows.Version) error) error
	// StoredVersions lists at most limit live versions of a package as written, the newest upload first.
	StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// RecordPublished records package.published of an upload or a copy in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// RemoveVersion moves a version's row to state (rows.StateTrashed or rows.StateDeleted) in tx; a tombstone stays one. found is false
	// when the repository holds no live or trashed row of the version (R-COMPOSER-013).
	RemoveVersion(ctx context.Context, tx formats.Tx, repoID int64, name, normalized, state string) (found bool, err error)
	// RestoreVersion brings a trashed version's row back unchanged in tx (R-COMPOSER-013); found is false for none in the trash.
	RestoreVersion(ctx context.Context, tx formats.Tx, repoID int64, name, normalized string) (found bool, err error)
	// CopyVersion writes the live row of a version of fromRepo as a live row of toRepo in tx, with its entry, digests and dates
	// (R-COMPOSER-013). The copier checked under the package's lock that toRepo never took the version; found is false when fromRepo
	// holds no live row of it.
	CopyVersion(ctx context.Context, tx formats.Tx, fromRepo, toRepo int64, name, normalized string) (found bool, err error)
	// Abandoned reads a package's abandoned mark (R-COMPOSER-012); found is false for a package that is not abandoned.
	Abandoned(ctx context.Context, tx formats.Tx, repoID int64, name string) (a rows.Abandoned, found bool, err error)
	// SetAbandoned sets, changes or, for a nil a, clears a package's abandoned mark in tx and records package.metadata_changed by actor
	// of the repository repoKey; changed is false, and nothing is recorded, when the package held that mark already.
	SetAbandoned(ctx context.Context, tx formats.Tx, repoID int64, repoKey, name string, a *rows.Abandoned, actor string) (changed bool, err error)
	// AbandonedOf reads the abandoned marks of the packages keys names; a package that is not abandoned has no entry.
	AbandonedOf(ctx context.Context, keys []rows.PackageKey) (map[rows.PackageKey]rows.Abandoned, error)
	// ViewAbandoned lists at most limit stored versions of the repositories (by key) whose package is abandoned (R-API-085).
	ViewAbandoned(ctx context.Context, repos []string, limit int) ([]int64, error)
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "composer: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
