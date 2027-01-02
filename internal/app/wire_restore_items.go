package app

import (
	"context"
	"errors"
	"io"
	"log/slog"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	nugetdata "github.com/guided-traffic/quader/internal/formatdata/nuget"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
)

// RestoreItems is the storage delete path of `quader backup restore` (R-BAK-008, R-BAK-021 step 7): the item store composed with
// the storage hooks of every format, over the restore's session, without a replica around it. It builds what the removal of
// cached files needs and nothing that serves, loops or talks to Valkey: the format data ports and their hooks, with signals that
// publish nothing (the restore holds no Valkey credential and no replica runs, R-BAK-022), a blob store that refuses every call
// (a removal releases references in the database; the objects of an emptied cache were never copied), and a job queue that
// refuses (removing cached files enqueues nothing). The vulnerability hook is left out: the advisory tables are empty after a restore,
// so nothing is evaluated (R-VULN-026).
func RestoreItems(cfg *config.Config, log *slog.Logger) func(ctx context.Context, db meta.Runner, rec audit.Recorder) (fixup.CacheEraser, error) {
	return func(_ context.Context, db meta.Runner, rec audit.Recorder) (fixup.CacheEraser, error) {
		return restoreItemStore(cfg, db, rec, refusedJobs{}, log)
	}
}

// ReplayContent is the item store the replay of the revocation journal withholds files and brings them back through, for the restore and `quader
// admin post-restore` (storage.md Q-STOR-792, journal.Env.Content): the restore's item store, whose storage hooks cascade through it.
// A file that leaves or returns changes an index RPM and Alpine build, so its job queue writes declared kinds in the entry's transaction
// (jobs.DeclaredQueue, Q-ARCH-1512), as the replay's hooks do.
func ReplayContent(cfg *config.Config, log *slog.Logger) func(ctx context.Context, db meta.Runner, rec audit.Recorder) (journal.Content, error) {
	return func(_ context.Context, db meta.Runner, rec audit.Recorder) (journal.Content, error) {
		return restoreItemStore(cfg, db, rec, jobs.DeclaredQueue{}, log)
	}
}

// restoreItemStore builds the item store of RestoreItems and ReplayContent over the job queue each needs. A storage hook's cascade (a
// Helm chart's provenance file) removes through the store itself, in the removing transaction. db is the restore's session or the
// database of `quader admin post-restore`; both read outside a transaction, as the item store's lookup does (items.Runner). Its ports
// bind nothing of the process (Q-ARCH-1511): they live over a session that ends with the restore, and a process that runs a replica
// keeps the replica's hooks.
func restoreItemStore(cfg *config.Config, db meta.Runner, rec audit.Recorder, queue nugetdata.Jobs, log *slog.Logger) (*items.Store, error) {
	run, ok := db.(items.Runner)
	if !ok {
		return nil, errRestoreRunner
	}
	ports, _, err := formatPorts(db, rec, nil, queue, nil, replayConfigs(), signaturePorts{}, log, nil)
	if err != nil {
		return nil, err
	}
	bindings, err := bindFormatPorts(formats.List(), ports)
	if err != nil {
		return nil, err
	}
	var store *items.Store
	hooks := formathost.NewHooks(formathost.Deps{
		Bindings: bindings, Signals: silentSignals{}, Log: log.With("component", "restore-items"),
		Remover: func() formathost.ItemRemover { return store },
	})
	store, err = items.New(items.Options{
		Runner: run, Blobs: refusedBlobs{}, Recorder: rec, Hooks: hooks, Storage: cfg.Storage, Log: log.With("component", "restore-items"),
		Units: changeUnits, StoredJournal: storedJournal,
	})
	return store, err
}

// restoreActor is the actor of the events the data ports of a restore record, as the item store's own are.
func restoreActor(context.Context) audit.Actor { return audit.Actor{Kind: "system", Name: "restore"} }

// replayConfigs are the configurations of the data ports a restore and the journal's replay remove and bring back through.
func replayConfigs() formatConfigs { return formatConfigs{Replay: true, Actor: restoreActor} }

var (
	errRestoreOnly   = errors.New("the restore's item store only removes cached files")
	errRestoreRunner = errors.New("the restore's item store needs a session that reads outside a transaction")
)

// silentSignals publishes no change signal: no replica listens during a restore, and replicas that start afterwards read the
// database (R-ARCH-018).
type silentSignals struct{}

func (silentSignals) Notify(meta.Tx, string, string) {}

// refusedJobs is the job queue of the restore's removal of cached files (RestoreItems): nothing it does enqueues a job.
type refusedJobs struct{}

func (refusedJobs) Enqueue(context.Context, meta.Tx, jobs.EnqueueSpec) (jobs.Result, error) {
	return jobs.Result{}, errRestoreOnly
}

func (refusedJobs) Running(context.Context, meta.Tx, string) (jobs.Job, bool, error) {
	return jobs.Job{}, false, errRestoreOnly
}

// refusedBlobs is the blob store of the restore's item store: it reads and writes no object.
type refusedBlobs struct{}

func (refusedBlobs) Ingest(context.Context, io.Reader, blob.IngestOptions) (*blob.Spooled, error) {
	return nil, errRestoreOnly
}

func (refusedBlobs) Bound(io.Reader, blob.IngestOptions) (io.Reader, error) {
	return nil, errRestoreOnly
}

func (refusedBlobs) CommitAll(context.Context, []*blob.Spooled, blob.LinkFunc) ([]blob.CommitResult, error) {
	return nil, errRestoreOnly
}

func (refusedBlobs) LinkExisting(context.Context, blob.Digest, blob.LinkFunc) error {
	return errRestoreOnly
}

func (refusedBlobs) Open(context.Context, blob.Digest, int64, blob.OpenOptions) (io.ReadCloser, error) {
	return nil, errRestoreOnly
}
func (refusedBlobs) RecheckMissing(context.Context, blob.Digest, int64) bool { return false }
