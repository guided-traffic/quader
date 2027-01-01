// Package deb is the data port of the Debian (APT) format (Q-ARCH-193, D-1): the statements on the Debian tables
// (internal/meta/postgres/queries/deb_*.sql), behind the Store interface that internal/formats/deb declares. The format runs no SQL;
// this package holds it, and the composition root binds one value per replica.
//
// It is a domain package: it imports neither the format nor the edge, so the values that cross the port are those of
// internal/formats/deb/rows, a leaf both import. It owns the tables of the migrations 00060_deb and
// 00062_deb_remote and registers them with the backup (tables_deb.go), so that the package must be linked wherever the migrated
// schema is checked against the registry (cmd/quader/registry.go).
//
// The port is composed of one group per work package (T-17's plan, 2.2), each in a file of its own: local_store.go,
// keys_store.go, build_store.go, remote_store.go, mirror_store.go, virtual_store.go, view_store.go and journal_store.go. A group that
// is not built yet answers not_implemented, so nothing is silently empty; the package that builds a group replaces its file and no
// other. The job handlers are build.go (deb-index), remote_parse.go (deb-remote-parse) and refresh.go (deb-index-refresh).
package deb

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages"
)

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Recorder records the events of the writes in their transactions (deb.package.deleted, deb.coordinates.changed, ...).
	Recorder audit.Recorder
	// Source gives the source of an audit event for the request in ctx; nil gives none.
	Source func(ctx context.Context) audit.Source
	// Actor gives the actor of the request in ctx. A hook that learns of a removal from the item store knows the principal's id and
	// nothing else; the actor of the request completes the event. nil keeps what the hook passed.
	Actor func(ctx context.Context) audit.Actor
	// Keys is the platform's custody of the signing keys (internal/repokeys, R-REPO-080), which signing-key.asc and the index build read.
	// nil: both answer an internal error.
	Keys KeyCustody
	// Jobs enqueues the index build (enqueue.go): after a key change (KeysChanged) and for a reindex. nil enqueues nothing.
	Jobs Jobs
	// Blobs reads the stored package files a remote cached, for the job deb-remote-describe (R-DEB-037). nil: no cached file is described.
	Blobs BlobRanges
	// IndexDelay is deb.index_delay: the time a change waits before its build starts. Zero means DefaultIndexDelay.
	IndexDelay time.Duration
	// Raised is called in the transaction that raised a package's revision because a cached file was described ([packages.Describe]): the
	// composition root attaches the signal of the change. nil sends none.
	Raised packages.Raised
	// Replay says that the store works in a restore's replay: a file that leaves a suite then withholds the suite's index files until the
	// next build (indexjob.Raiser.Left, Q-ARCH-1534).
	Replay bool
	// Offline reports whether the installation asks no upstream now, as the remote engine decides it (R-REPO-031, R-OPS-024); nil is never.
	Offline func() bool
	// Log receives what a mirror pass's index step logs (a release no key verifies); nil discards it. The replica's logger, so the
	// line carries the replica's fields.
	Log *slog.Logger
}

// Store implements the data port of the format: the groups, each embedded from the file of the package that builds it.
type Store struct {
	o Options
	indexjob.Holds
	localStore
	keysStore
	buildStore
	remoteStore
	mirrorStore
	virtualStore
	viewStore
	eventStore
}

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "deb: the data port needs a database")
	}
	if o.Recorder == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "deb: the data port needs an audit recorder")
	}
	st := &Store{}
	g := &group{o: o}
	*st = Store{
		o: o, Holds: indexjob.Holds{DB: o.DB}, localStore: localStore{g}, keysStore: keysStore{g}, buildStore: buildStore{g}, remoteStore: remoteStore{g},
		mirrorStore: mirrorStore{g}, virtualStore: virtualStore{g}, viewStore: viewStore{g}, eventStore: eventStore{g},
	}
	return st, nil
}

// group is what every group of the port shares: the options. A group embeds a pointer to it, so the composition is one value.
type group struct {
	o Options
	// sigCount is the replica's counter of failed verifications of a remote's release, which the format binds (remote_audit.go).
	sigCount atomic.Pointer[func(repo, reason string)]
	// indexCount is the replica's counter of the indexes its parses took on (CountIndexes).
	indexCount atomic.Pointer[func(result string)]
	// parses is how the parses run where a test changed it (TuneParses).
	parses atomic.Pointer[ParseTuning]
	// sigClaims bounds how often this replica asks for the claim of a failed verification's security event (remote_audit.go).
	sigClaims signatureClaims
}

// errNotBuilt is the answer of a method whose work package has not landed.
func errNotBuilt(what string) error {
	return errs.E(errs.NotImplemented, errs.CodeNotImplemented, "deb: "+what+" is not built yet.")
}
