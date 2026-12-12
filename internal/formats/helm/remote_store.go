package helm

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
)

// RemoteStore is the remote's part of the data port (R-HELM-013, Q-HELM-13): the table helm_remote_entries, the rows of a remote's
// upstream index, which the fill of `index.yaml` writes where an entry changed and the remote's index is rendered from. Where a method
// takes a transaction, a nil one reads in a transaction of its own.
type RemoteStore interface {
	// RemoteEntrySums reads the sum of every row of the remote's upstream index.
	RemoteEntrySums(ctx context.Context, tx formats.Tx, repoID int64) (map[rows.EntryKey][32]byte, error)
	// PutRemoteEntries writes the entries in tx, a row that exists replaced, in statements of a batch of entries each.
	PutRemoteEntries(ctx context.Context, tx formats.Tx, repoID int64, es []rows.RemoteEntry) error
	// DropRemoteEntries deletes the rows of the keys in tx, in statements of a batch of keys each.
	DropRemoteEntries(ctx context.Context, tx formats.Tx, repoID int64, keys []rows.EntryKey) error
	// RemoteEntry reads the row of one version (its canonical form); found is false for a version the upstream's index does not list.
	RemoteEntry(ctx context.Context, tx formats.Tx, repoID int64, name, version string) (e rows.RemoteEntry, found bool, err error)
	// RemoteChartEntries reads the rows of one chart of the upstream's index, in no particular order.
	RemoteChartEntries(ctx context.Context, repoID int64, name string) ([]rows.RemoteEntry, error)
	// RemoteIndexRows reads the versions of a remote's index in one statement, and so one snapshot, as the rows arrive (R-HELM-013):
	// begin with the revision, then row for each version the upstream lists or the remote stored, a stored one as stored, by chart name
	// byte for byte. A row without a digest has a zero SHA256, one without a time a zero UploadedAt. As IndexRows otherwise.
	RemoteIndexRows(ctx context.Context, repoID int64, begin func(rows.Revision) error, row func(*rows.IndexRow) error) error
}
