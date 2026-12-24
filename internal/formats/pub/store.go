package pub

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// Store is the format's data port (Q-ARCH-193): the tables pub_packages and pub_versions, implemented by internal/formatdata/pub and bound
// by the composition root. The commit of a publish writes through it in its transaction; the publish's checks, the listing and the version
// document read through it; the retraction, the discontinuation, a removal, a restore and a copy write through it in theirs; a remote's
// fills read and write through remoteStore (fill.go). Where a method takes a transaction, a nil one
// reads in a transaction of its own.
type Store interface {
	remoteStore
	viewStore
	// Package reads the package of a fold (names.Fold); found is false for a name the repository never took.
	Package(ctx context.Context, tx formats.Tx, repoID int64, fold string) (p rows.Package, found bool, err error)
	// LockPackage takes the row of the fold in tx, inserting it with the spelling name when the repository never held the fold, and
	// returns the spelling it holds: a second publish of another spelling waits for the first and then reads its spelling (R-PUB-003).
	LockPackage(ctx context.Context, tx formats.Tx, repoID int64, fold, name string) (held string, err error)
	// Versions reads every version of a package, in any state, in pub's order, the oldest first, without the texts kept of its
	// archives: the publish's checks (R-PUB-010) and the listing (R-PUB-007).
	Versions(ctx context.Context, tx formats.Tx, repoID int64, fold string) ([]rows.Version, error)
	// PutVersion records a stored archive as a live version in tx; a row of the same canonical version that is no longer live (a
	// tombstone the format checked under the package's lock) becomes live with it.
	PutVersion(ctx context.Context, tx formats.Tx, v rows.Version) error
	// StoredVersions lists at most limit live versions of a package, the newest publish first.
	StoredVersions(ctx context.Context, repoID int64, fold string, limit int) ([]string, error)
	// RecordPublished records package.published of a publish or a copy in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// SetRetracted writes the retraction of a live version in tx and records package.metadata_changed (R-PUB-012); changed is false for
	// a row that says it already, or no live row of the version.
	SetRetracted(ctx context.Context, tx formats.Tx, c rows.Retraction) (changed bool, err error)
	// SetDiscontinued writes the discontinuation of a package in tx and records package.metadata_changed (R-PUB-012); changed is false
	// for a row that says it already.
	SetDiscontinued(ctx context.Context, tx formats.Tx, c rows.Discontinuation) (changed bool, err error)
	// RemoveVersion moves the row of the version as recorded to state, trashed or deleted (the tombstone), in tx (R-PUB-013); a
	// tombstone stays one. found is false for no such row.
	RemoveVersion(ctx context.Context, tx formats.Tx, repoID int64, fold, canonical, version, state string) (found bool, err error)
	// RestoreVersion brings the trashed row of the version as recorded back to live, unchanged, in tx (R-PUB-013).
	RestoreVersion(ctx context.Context, tx formats.Tx, repoID int64, fold, canonical, version string) (found bool, err error)
	// CopyVersion writes the source's live row of a version under the target in tx (R-PUB-013); a row of the target of the same
	// canonical version, which the copier checked under the package's lock, becomes live with it. found is false when the source holds
	// no live row of it.
	CopyVersion(ctx context.Context, tx formats.Tx, c rows.CopiedVersion) (found bool, err error)
	// DiscontinuedVersions lists at most limit stored versions of the repositories (by key) whose package is discontinued: the package
	// list's filter deprecated (R-API-085).
	DiscontinuedVersions(ctx context.Context, repos []string, limit int) ([]int64, error)
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "pub: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
