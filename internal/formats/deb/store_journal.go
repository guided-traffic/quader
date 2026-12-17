package deb

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// JournalStore is the part of the data port that writes the journaled events of files and applies their replay (R-DEB-032, Q-DEB-22,
// Q-DEB-34). Built by the work package of the local class. The replay only restricts: it withholds a file and removes coordinates,
// and deletes no content. The journaled events of the signing keys are the custody's (internal/repokeys, R-REPO-080).
type JournalStore interface {
	// RecordPackageDeleted writes the audit event deb.package.deleted with the journal entry a restore's replay withholds the file by.
	RecordPackageDeleted(ctx context.Context, tx formats.Tx, in rows.PackageDeleted) error
	// RecordPackageRestored writes deb.package.restored with the journal entry whose replay lifts the mark a backup's replay of the
	// deletion wrote, for the same digest only (storage.md Q-STOR-777).
	RecordPackageRestored(ctx context.Context, tx formats.Tx, in rows.PackageRestored) error
	// RecordPublished writes the audit event package.published of a package file an upload stored, with the outcome of the name's
	// auto claim and of its shadowing check, and the security event repository.remote_package_shadowed when the upload shadows a
	// remote member's name on the strength of manage (R-REPO-048).
	RecordPublished(ctx context.Context, tx formats.Tx, in rows.Published) error
	// RecordCoordinatesRemoved writes deb.coordinates.removed with its journal entry, beside deb.coordinates.changed.
	RecordCoordinatesRemoved(ctx context.Context, tx formats.Tx, in rows.CoordinatesRemoved) error
	// RecordCoordinatesChanged writes deb.coordinates.changed (R-DEB-009); the removal of any coordinate is also recorded with
	// RecordCoordinatesRemoved.
	RecordCoordinatesChanged(ctx context.Context, tx formats.Tx, in rows.CoordinatesChangedEvent) error
	// Withhold writes the mark of a file the replay withheld (R-DEB-032) and raises change_seq of its suites; a mark that is there
	// stays (already in effect), a file the repository does not hold with that digest is subject unknown.
	Withhold(ctx context.Context, tx formats.Tx, in rows.Tombstone) (rows.ReplayResult, error)
	// ReinstateFile removes the mark of a withheld file, only while the file is stored with that digest, and writes deb.reinstate; it
	// reports whether a mark was there (`quader admin deb reinstate`).
	ReinstateFile(ctx context.Context, tx formats.Tx, repoID int64, path string, sha256 [32]byte) (bool, error)
	// Tombstone reads the mark of a path; found is false when there is none. The serve check reads the same fact with the item
	// (servefacts.DebLocal) and asks the port only when the lookup did not.
	Tombstone(ctx context.Context, repoID int64, path string) (t rows.Tombstone, found bool, err error)
	// RemoveCoordinatesByJournal is the replay of deb.coordinates.removed: when the restored repository holds the file at that path
	// with that digest the coordinates are removed from it, and a file left without coordinates is withheld by a mark, never deleted.
	RemoveCoordinatesByJournal(ctx context.Context, tx formats.Tx, in rows.CoordinatesRemoved) (rows.ReplayResult, error)
}
