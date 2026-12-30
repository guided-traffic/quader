package restore

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/secrets"
)

// Session is the restore's one database connection, which holds the migration lock (R-BAK-021 step 1).
// *postgres.RestoreSession implements it.
type Session interface {
	meta.Runner
	Read(ctx context.Context, fn func(q.DBTX) error) error
	DBTX() q.DBTX

	Lock(ctx context.Context, wait time.Duration) error
	Close(ctx context.Context)
	Schema() string
	Inspect(ctx context.Context) (postgres.RestoreInspection, error)
	ServerCheck(ctx context.Context) error
	Steps() ([]postgres.RestoreStep, error)
	SetAnchor(ctx context.Context, backupID string) error
	MigrateTo(ctx context.Context, m postgres.RestoreMigration) (postgres.Result, error)
	Load(ctx context.Context, plan postgres.LoadPlan, src postgres.LoadSource) (postgres.LoadResult, error)
	Fix(ctx context.Context, fn func(meta.Tx) error) error
	Finish(ctx context.Context, fn func(meta.Tx) error) error
	EnsureAuditPartitions(ctx context.Context) error
	PendingSteps(ctx context.Context) ([]postgres.StepInfo, error)
	LiveBlobs(ctx context.Context, fn func(digest []byte) error) error
	SecretCanaries(ctx context.Context) (map[string]string, error)
}

var _ Session = (*postgres.RestoreSession)(nil)

// BlobStore is the new installation's object store as the restore uses it: the sink of step 3 plus the listing of check 5
// and the probe of check 7. internal/blob/s3/s3target.BlobSink implements it.
type BlobStore interface {
	backup.BlobSink
	// CopyAs copies a pool object server-side to key, keeping the source's metadata (an encrypted pool object's record, which src's
	// Metadata repeats for a multipart copy). It returns target.ErrServerCopyUnavailable when it cannot (R-BAK-031).
	CopyAs(ctx context.Context, src target.ObjectRef, key string) error
	// FirstForeign returns the first key below the blob prefix that is neither a probe object nor the connection's marker
	// <prefix>/_connection, nor below one of the allowed top-level names ("sha256/", "keyed/", …); empty when there is none
	// (R-BAK-020 check 5, R-BAK-025).
	FirstForeign(ctx context.Context, allowed ...string) (string, error)
	// Matches reads the object of a digest on a plain connection and reports whether it is size bytes that hash to the digest
	// (R-BAK-025 --deep); an absent object is false.
	Matches(ctx context.Context, d format.Digest, size int64) (bool, error)
	// Marker reads the connection's marker <prefix>/_connection: found is false when there is none, an object there that is
	// no marker is blob.ErrNotMarker (storage.md R-STOR-051, R-BAK-030 check 5).
	Marker(ctx context.Context) (m blob.Marker, found bool, err error)
	// ClaimMarker writes incarnation into the connection's marker when it names installation, this connection and another
	// incarnation; an absent marker stays absent (blob.ClaimMarker, backup-and-restore.md Q-BAK-133).
	ClaimMarker(ctx context.Context, installation, connection, incarnation string, now time.Time) (claimed bool, err error)
	// Probe writes and deletes <prefix>/_probe/<name> (R-BAK-020 check 7).
	Probe(ctx context.Context, name string) error
}

// Connection is one connection of the restoring installation's configuration as the restore uses it (R-BAK-030): its id, its
// bucket and prefix as resolved from the configuration (the fix-up records them), its drain flag and its store. The first
// connection without drain is the sink of step 3; every connection's prefix is checked (check 5) and probed (check 7).
type Connection struct {
	ID             string
	Bucket, Prefix string
	Drain          bool
	Store          BlobStore
	// Encrypted and KeyedNames are the connection's fixed properties (storage.md R-STOR-075, R-STOR-086), which the fix-up records;
	// Writer is an encrypted connection's writer and naming function over its client, through which step 3 writes into it
	// (R-BAK-031). Nil on a plain connection.
	Encrypted, KeyedNames bool
	Writer                *blob.Connection
}

// JournalEnv is what the journal needs to be built for one restore.
type JournalEnv struct {
	// Runner is the restore's session: the replay handlers apply in transactions on it, as the owner.
	Runner meta.Runner
	// Sources are manifest.source.connections, below whose prefixes the journal lives (R-BAK-030).
	Sources []format.ConnectionRef
	// Installation is the backup's installation id, which the entries of its journal are signed with (ha-and-helm.md Q-HA-588).
	Installation string
	// Keys is the restore's key ring, whose keys authenticate the entries.
	Keys *secrets.KeyRing
	// CredentialsFile is --journal-credentials-file, empty to use the blob-store credentials.
	CredentialsFile string
	// Recorder writes the audit events of the replay, in transactions of the restore's session.
	Recorder audit.Recorder
}

// AdoptEnv is what the adoption walk of a restore onto existing blob stores runs with (R-BAK-025).
type AdoptEnv struct {
	// DB is the restore's session: the walk reads and writes the copy rows in transactions on it.
	DB meta.Runner
	// Installation is the backup's installation id, which every walked connection's marker must name (storage.md R-STOR-051).
	Installation string
	// Incarnation is the restored installation's incarnation, which the walked markers name since the claim (Q-BAK-133).
	Incarnation string
	// Observe is called with every object the walk lists in a connection's blob family (sha256/, keyed/), for the writer check.
	Observe func(connection string, o object.Info)
}

// AdoptReport is what the walk did per connection, in the order of the configuration.
type AdoptReport struct {
	Connections []blob.SweepConnectionResult
	// Skipped names the connections the walk could not walk to their end, and why (blob.SweepSkip).
	Skipped []blob.SweepSkip
}

// Journal is the revocation journal of the source as the restore needs it.
type Journal interface {
	// Check reads the entries a replay would apply with the credentials and the key ring of the restore, and returns the objects it
	// would leave out and the records of completed backups (R-BAK-020 check 8). A *journal.KeysError says that the key ring cannot
	// authenticate all of them.
	Check(ctx context.Context, opts journal.ReplayOptions) (journal.CheckResult, error)
	journal.Replayer
}
