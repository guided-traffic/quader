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

	// The upstream's charts by name: the search, the mirror and the shadowing check (R-HELM-014 to R-HELM-016).

	// RemoteChartNames reads at most limit names of the charts of the upstream's index that sort after after, byte for byte.
	RemoteChartNames(ctx context.Context, repoID int64, after string, limit int) ([]string, error)
	// RemoteSearch reads at most limit names after after, byte for byte, of the charts of the upstream's index with a version whose name,
	// description or keywords (whose name alone with namesOnly) hold every word, compared in lower case.
	RemoteSearch(ctx context.Context, repoID int64, words []string, namesOnly bool, after string, limit int) ([]string, error)
	// RemoteServesName reports whether the remote serves a chart of the name: the upstream's index lists it or the remote holds a live
	// version of it (R-REPO-029); known is false while the remote holds no upstream index.
	RemoteServesName(ctx context.Context, repoID int64, name string) (served, known bool, err error)
	// QueueIndexFill queues the background fill of the remote's upstream index, once per repository while one waits.
	QueueIndexFill(ctx context.Context, repoID int64) error
}
