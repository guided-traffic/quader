// Package oci is the data port of the OCI format (Q-ARCH-193, D-1): the statements on the OCI tables
// (internal/meta/postgres/queries/oci.sql and oci_lists.sql), behind the Store interface that internal/formats/oci declares. The
// format runs no SQL; this package holds it, and the composition root binds one value per replica.
//
// It is a domain package: it imports neither the format nor the edge, so the values that cross the port are those of
// internal/formats/oci/rows, a leaf both import. It owns the tables of migration 00055_oci and registers them with the
// backup (tables.go), so that the package must be linked wherever the migrated schema is checked against the registry
// (cmd/quader/registry.go).
//
// The listings are in store_lists.go, the sweep of unreferenced blobs in store_sweep.go and sweep.go. A backup's replay goes through the item
// store and the format's hooks and has nothing here (R-OCI-033).
package oci

import (
	"context"
	"io"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages"
)

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Recorder records the events of the writes in their transactions (oci.manifest.deleted, package.published).
	Recorder audit.Recorder
	// Source gives the source of an audit event for the request in ctx; nil gives none.
	Source func(ctx context.Context) audit.Source
	// Actor gives the actor of the request in ctx. A hook that learns of a removal from the item store knows the principal's id
	// and nothing else; the actor of the request completes the event. nil keeps what the hook passed.
	Actor func(ctx context.Context) audit.Actor
	// Signatures queues the background fetch of a remote's signatures (signatures.md R-SIG-026); nil queues nothing.
	Signatures SignatureFetchQueue
	// Blobs opens a stored blob by its digest: the configuration and a chart's content layer the job oci-describe reads (R-OCI-040,
	// R-OCI-042), and the first bytes of the layers a manifest waits for (signatures.md R-SIG-063). Nil opens none: the job then fails for good.
	Blobs BlobOpener
	// Jobs queues the job oci-describe (describe.go) in the transaction of a commit; nil queues none (a restore stores nothing).
	Jobs Jobs
	// Registry reads the host of a chart's dependency against the installation's endpoints (dependencies.go, R-API-086); nil records no
	// dependency (a restore, whose versions the task describe reads).
	Registry Registry
	// Raised is called in the transaction that raised a package's revision because a stored manifest was described ([packages.Describe]): the
	// composition root attaches the signal of the change. nil sends none.
	Raised packages.Raised
	// DeclaredUntaggedRetention is oci.untagged_manifest_retention: a positive value is declared by the configuration and wins over the
	// administrator's setting, which is then read-only (store_settings.go); 0 declares nothing.
	DeclaredUntaggedRetention time.Duration
}

// BlobOpener opens a stored blob by its SHA-256 and size: whole and verified as it is read, or n bytes from off, unverified (R-STOR-013).
type BlobOpener interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
	OpenRange(ctx context.Context, sha256 [32]byte, size, off, n int64) (io.ReadCloser, error)
}

// SignatureFetchQueue is the queue of the background fetch of a remote's signatures; *fetch.Queue of internal/signatures/fetch
// implements it.
type SignatureFetchQueue interface {
	Enqueue(ctx context.Context, tx meta.Tx, repoID int64, format, target string, subject [32]byte, refresh bool) error
}

// Store implements the data port of the format.
type Store struct{ o Options }

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "oci: the data port needs a database")
	}
	if o.Recorder == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "oci: the data port needs an audit recorder")
	}
	return &Store{o: o}, nil
}

// stamp renders a time for a statement that casts it to timestamptz.
func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// digestOf copies a stored digest into the array the port speaks; ok is false for a value that is not 32 bytes.
func digestOf(b []byte) (d [32]byte, ok bool) {
	if len(b) != len(d) {
		return d, false
	}
	copy(d[:], b)
	return d, true
}
