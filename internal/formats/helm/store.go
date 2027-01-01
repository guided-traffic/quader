package helm

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
)

// Store is the format's data port (Q-ARCH-193): the tables helm_versions and helm_index_revisions, implemented by
// internal/formatdata/helm and bound by the composition root. The hooks write through it in the item's transaction; the upload and the
// package view read through it. Where a method takes a transaction, a nil one reads in a transaction of its own.
type Store interface {
	// Facts are what the screens, the extractors and the deprecation read and write (view.go).
	Facts
	// Version reads the row of a chart version (its canonical form) in any state; found is false for a version the repository never
	// took.
	Version(ctx context.Context, tx formats.Tx, repoID int64, name, version string) (v rows.Version, found bool, err error)
	// Confused returns a live chart of the repository whose name differs from name only by case (Q-HELM-3); found is false for none.
	Confused(ctx context.Context, tx formats.Tx, repoID int64, name, folded string) (held string, found bool, err error)
	// PutVersion records a stored version as live in tx; a tombstone or a trashed row of the version becomes live with the new facts.
	PutVersion(ctx context.Context, tx formats.Tx, v rows.Version) error
	// ArchiveRead says whether an upload or a fill read the archive of a live version as an upload reads it (Q-HELM-901); found is false
	// for a version without a live row.
	ArchiveRead(ctx context.Context, tx formats.Tx, repoID int64, name, version string) (r rows.ArchiveRead, found bool, err error)
	// CopyVersion records in tx, under the repository toRepoID, the live row of a version the repository fromRepoID holds, as its index
	// writes it (R-HELM-012, Q-HELM-38): a copy's row; a tombstone of the version in the target becomes live with it. found is false
	// when the source holds no live row of the version, and then nothing is written.
	CopyVersion(ctx context.Context, tx formats.Tx, fromRepoID, toRepoID int64, name, version string) (found bool, err error)
	// RemoveVersion moves a version's row to state (rows.StateTrashed or rows.StateDeleted) in tx; found is false for a version without
	// a row that is not a tombstone already.
	RemoveVersion(ctx context.Context, tx formats.Tx, repoID int64, name, version, state string) (found bool, err error)
	// RestoreVersion brings a version's row back from the trash in tx; found is false for a row not in the trash.
	RestoreVersion(ctx context.Context, tx formats.Tx, repoID int64, name, version string) (found bool, err error)
	// RaiseRevision raises the repository's index revision in tx and returns it (R-HELM-006). The row it writes is the one every commit
	// of the repository waits on in turn (H-3307), so whatever runs after it in tx runs alone among the repository's commits.
	RaiseRevision(ctx context.Context, tx formats.Tx, repoID int64) (rows.Revision, error)
	// Revision reads the repository's index revision (R-HELM-006) with one indexed query; the zero Revision for a repository that never
	// stored a version.
	Revision(ctx context.Context, repoID int64) (rows.Revision, error)
	// IndexRows reads the live versions of the repository in one statement, and so one snapshot, as the rows arrive (R-HELM-006): begin
	// with the revision the rows were read at (the zero Revision for none), then row for each version, by chart name byte for byte and
	// each chart's newest upload first. A read that is retried calls begin again, and row with the rows from the start; an error of
	// either ends the read with it. row must not keep its argument. begin is called at each start; row asks nothing of the database, since
	// the read holds a connection.
	IndexRows(ctx context.Context, repoID int64, begin func(rows.Revision) error, row func(*rows.IndexRow) error) error
	// StoredVersions lists at most limit live versions of a chart (their canonical forms), the newest upload first.
	StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// StoredFile finds the item of the live file the repository holds at path, in tx; found is false for none.
	StoredFile(ctx context.Context, tx formats.Tx, repoID int64, path string) (item int64, found bool, err error)
	// StoredProvenance reads a stored provenance file by its digest and size, for a copy that brings it (Q-HELM-900); the caller asks for
	// at most chartarchive.MaxProvenanceBytes.
	StoredProvenance(ctx context.Context, sha256 [32]byte, size int64) ([]byte, error)
	// RecordPublished records package.published of an upload in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	RemoteStore
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "helm: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
