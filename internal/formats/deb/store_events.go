package deb

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// EventStore is the part of the data port that records the events of package files in the transactions that change them (R-DEB-033).
// The files themselves follow the platform's journal (storage.md Q-STOR-792); of these events only deb.coordinates.changed carries an
// entry, because the platform knows no suites and components (R-DEB-032, Q-DEB-302). The events of the signing keys are the custody's
// (internal/repokeys, R-REPO-080).
type EventStore interface {
	// RecordPackageDeleted writes the audit event deb.package.deleted.
	RecordPackageDeleted(ctx context.Context, tx formats.Tx, in rows.PackageDeleted) error
	// RecordPublished writes the audit event package.published of a package file an upload stored, with the outcome of the name's
	// auto claim and of its shadowing check, and the security event repository.remote_package_shadowed when the upload shadows a
	// remote member's name on the strength of manage (R-REPO-048).
	RecordPublished(ctx context.Context, tx formats.Tx, in rows.Published) error
	// RecordCoordinatesChanged writes deb.coordinates.changed (R-DEB-009) with the journal entry whose replay sets the coordinates the
	// file has after the change.
	RecordCoordinatesChanged(ctx context.Context, tx formats.Tx, in rows.CoordinatesChangedEvent) error
}
