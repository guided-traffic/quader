package rpm

import (
	"context"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// IndexJobKind builds the metadata of every changed root of a local rpm repository on the shared frame (indexjob: queue index,
// coalesce, key "index:<repository id>", R-RPM-012). Its handler is [Indexer.Build] (build.go).
const IndexJobKind = "rpm-index"

// indexKind is IndexJobKind, declared: the fix-up of a restore writes it outside the registry (Q-ARCH-1392).
var indexKind = indexjob.DeclareKind(IndexJobKind)

// DefaultIndexDelay is rpm.index_delay's default, used when Options.IndexDelay is zero; DefaultMetadataKeep is rpm.metadata_keep's,
// used when Indexer.MetadataKeep is zero.
const (
	DefaultIndexDelay   = 2 * time.Second
	DefaultMetadataKeep = time.Hour
)

// rootSeq is a root's numbers as the transaction left them.
type rootSeq struct{ change, built int64 }

// raiser is the frame's raise of the rpm roots (indexjob.Raiser): in the pre-commit step of the repository's rows it makes the triggers of
// rpm_packages and rpm_root_files run, which raise the roots' change_seq and count their packages (Q-RPM-72130), reads the numbers back,
// and enqueues the build after rpm.index_delay.
func (s *Store) raiser() indexjob.Raiser[rootSeq] {
	return indexjob.Raiser[rootSeq]{
		Slot: "rpm", Replay: s.o.Replay,
		RaiseAbove: raiseVirtuals,
		Settle:     settleDepth,
		Count: func(ctx context.Context, tx meta.Tx) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			return qs.RpmSettleRoots(ctx)
		},
		Raise: func(ctx context.Context, tx meta.Tx, repoID int64, roots []string) (map[string]rootSeq, error) {
			qs, err := txQueries(tx)
			if err != nil {
				return nil, err
			}
			rs, err := qs.RpmRootSeqs(ctx, q.RpmRootSeqsParams{RepoID: repoID, Roots: roots})
			if err != nil {
				return nil, err
			}
			out := make(map[string]rootSeq, len(rs))
			for _, r := range rs {
				out[r.Root] = rootSeq{change: r.ChangeSeq, built: r.BuiltSeq}
			}
			return out, nil
		},
		Enqueue: func(ctx context.Context, tx meta.Tx, repoID int64) error {
			delay := s.o.IndexDelay
			if delay <= 0 {
				delay = DefaultIndexDelay
			}
			return indexjob.Enqueue(ctx, tx, s.o.Jobs, IndexJobKind, repoID, delay)
		},
	}
}

// raiseVirtuals raises change_seq of the roots virtual repositories have, whose merged metadata a restore withholds
// (indexjob.Raiser.RaiseAbove).
func raiseVirtuals(ctx context.Context, tx meta.Tx, virtuals []int64, roots []string) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	return qs.RpmRaiseVirtualRoots(ctx, q.RpmRaiseVirtualRootsParams{RepoIds: virtuals, Roots: roots})
}

// HoldPendingIndexes withholds, in tx, the metadata of every root whose build was outstanding in the database a restore brought back, a
// virtual repository's merge of an earlier generation of a member included, and enqueues the builds (indexjob.HoldPending, Q-ARCH-1535).
func HoldPendingIndexes(ctx context.Context, tx meta.Tx) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	rs, err := qs.RpmPendingRoots(ctx)
	if err != nil {
		return err
	}
	members, err := memberGenerations(ctx, qs, 0)
	if err != nil {
		return err
	}
	var pending []indexjob.PendingUnit
	for _, r := range rs {
		if r.Merge && mergedMembers(r.Inputs) == members[r.RepoID][r.Root] {
			continue
		}
		pending = append(pending, indexjob.PendingUnit{RepoID: r.RepoID, Unit: r.Root, Merge: r.Merge})
	}
	return indexjob.HoldPending(ctx, tx, indexKind, pending, raiseVirtuals)
}

// RootSeq reports the change_seq a root holds at the commit of tx, read in the transaction's pre-commit step: the number an upload
// answers and a client waits on (R-RPM-012, R-API-090).
func (s *Store) RootSeq(_ context.Context, tx meta.Tx, repoID int64, root string, got func(changeSeq int64)) error {
	s.raiser().Add(tx, repoID, []string{root}, false, func(_ context.Context, _ meta.Tx, seqs map[string]rootSeq) error {
		if v, ok := seqs[root]; ok {
			got(v.change)
		}
		return nil
	})
	return nil
}

// ReindexKind is the kind of the job Reindex enqueues, of every build of an rpm repository's metadata (R-REPO-016). It implements
// api/v1.Reindexer.
func (s *Store) ReindexKind() string { return IndexJobKind }

// KeepsIndex reports that a local rpm repository keeps the metadata it builds from its rows and a virtual one its merged and signed
// roots (R-RPM-012, R-RPM-021), which their reindex builds again; a remote serves the upstream's (R-REPO-016, Q-REPO-681). It implements
// api/v1.OwnIndexer.
func (s *Store) KeepsIndex(r *repository.Repository) bool {
	return r.Class == repository.Local || r.Class == repository.Virtual
}

// Reindex enqueues the full build of every root the reindex endpoint asks for on the shared frame (indexjob.Reindex, R-RPM-012,
// R-REPO-016), in the caller's transaction: a virtual repository's merges its members again, whether or not its inputs changed (R-RPM-021).
func (s *Store) Reindex(ctx context.Context, tx meta.Tx, repoID int64, by string) (job jobs.Job, conflict bool, err error) {
	if s.o.Jobs == nil {
		return jobs.Job{}, false, errs.E(errs.Unavailable, errs.CodeUnavailable, "rpm: this replica runs no index build queue")
	}
	return indexjob.Reindex(ctx, tx, s.o.Jobs, IndexJobKind, repoID, by)
}

// EnqueueFullBuilds enqueues a full build of every local and virtual rpm repository, in tx: the fix-up of a restore. It needs no queue: the restore
// holds none, and the workers find the rows by polling.
func EnqueueFullBuilds(ctx context.Context, tx meta.Tx) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	ids, err := qs.RpmIndexedRepositories(ctx)
	if err != nil {
		return err
	}
	return indexjob.EnqueueFull(ctx, tx, indexKind, ids)
}

// Roots lists the roots of a repository at its folder depth with their index state (R-RPM-012, R-API-090).
func (s *Store) Roots(ctx context.Context, repoID int64) ([]rows.Root, error) {
	return s.rootStates(ctx, repoID, nil)
}

func (s *Store) rootStates(ctx context.Context, repoID int64, root *string) ([]rows.Root, error) {
	var out []rows.Root
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		arg := q.RpmRootStatesParams{RepoID: repoID}
		if root != nil {
			arg.Root.String, arg.Root.Valid = *root, true
		}
		rs, err := qs.RpmRootStates(ctx, arg)
		if err != nil {
			return err
		}
		out = make([]rows.Root, 0, len(rs))
		for _, r := range rs {
			out = append(out, rows.Root{
				Root: r.Root, ChangeSeq: r.ChangeSeq, BuiltSeq: r.BuiltSeq, Generation: r.Generation,
				PublishedAt: indexjob.MicrosTime(r.PublishedUs), State: indexjob.StateOf(r.State, r.ChangeSeq, r.BuiltSeq),
				Reason: r.Reason, SignedBy: r.SignedBy,
			})
		}
		return nil
	})
	return out, err
}

// WaitRoot returns a root once its published number has reached seq, or with the state it has reached when the shared wait ends
// (indexjob.Wait); found is false for a root the repository does not have. It holds no transaction.
func (s *Store) WaitRoot(ctx context.Context, repoID int64, root string, seq int64, maxWait time.Duration) (rows.Root, bool, error) {
	read := func(ctx context.Context) (rows.Root, bool, error) {
		rs, err := s.rootStates(ctx, repoID, &root)
		if err != nil || len(rs) == 0 {
			return rows.Root{}, false, err
		}
		return rs[0], true, nil
	}
	return indexjob.Wait(ctx, read, func(r rows.Root) (change, built int64, state string) { return r.ChangeSeq, r.BuiltSeq, r.State },
		indexjob.BuildDue(s.o.DB, repoID), seq, maxWait)
}

// failRoot records a failed build of a root: its published generation stays, its state says why (R-REPO-081). refused is the fingerprint of
// the inputs a virtual root's merge refused, "" for any other failure.
func (s *Store) failRoot(ctx context.Context, repoID int64, root string, readSeq int64, reason, refused string) error {
	return s.runTx(ctx, nil, func(tx meta.Tx, qs *q.Queries) error {
		if err := qs.RpmFailRoot(ctx, q.RpmFailRootParams{Reason: reason, RefusedInputs: refused, RepoID: repoID, Root: root, ReadSeq: readSeq}); err != nil {
			return err
		}
		return indexjob.Failed(ctx, tx, repoID, root, reason)
	})
}

var errNoBuilder = errors.New("rpm: this process builds no indexes")

// RefreshTaskName is the periodic task that enqueues the build of every virtual rpm repository whose last build or check is older than
// rpm.virtual_index_interval (R-RPM-021): queue dispatch, every minute, exclusive. It builds nothing itself.
const RefreshTaskName = "rpm-index-refresh"

// RefreshSchedule is the cron expression of the task: every minute; maintenance.tasks.rpm-index-refresh overrides it (R-STOR-025).
const RefreshSchedule = "* * * * *"

// refreshTimeout bounds one run of the task, which only enqueues.
const refreshTimeout = 2 * time.Minute

// RegisterJobs registers the kinds rpm-index and rpm-remote-parse and the task rpm-index-refresh in the registry the composition root
// freezes. indexer gives the builder of the replica, which holds the remote's parse, asked when a job runs; nil, or a nil result, fails
// the job permanently.
func RegisterJobs(r *jobs.Registry, indexer func() *Indexer) {
	r.Register(remoteParseKind, remoteParseHandler(indexer))
	r.RegisterKind(RefreshTaskName, jobs.KindSpec{
		Queue: "dispatch", DedupMode: jobs.Exclusive, MaxAttempts: 3, Timeout: refreshTimeout,
		Handler: func(ctx context.Context, _ *jobs.Run) error {
			var x *Indexer
			if indexer != nil {
				x = indexer()
			}
			if x == nil {
				return jobs.Permanent(errNoBuilder)
			}
			interval := x.VirtualInterval
			if interval <= 0 {
				interval = DefaultVirtualInterval
			}
			return x.Store.EnqueueVirtualsDue(ctx, interval)
		},
	})
	r.RegisterTask(RefreshTaskName, jobs.TaskSpec{Schedule: RefreshSchedule})
	r.Register(indexKind, func(ctx context.Context, run *jobs.Run) error {
		var x *Indexer
		if indexer != nil {
			x = indexer()
		}
		if x == nil {
			return jobs.Permanent(errNoBuilder)
		}
		repoID, args, err := indexjob.Target(run)
		if err != nil {
			return err
		}
		return x.Build(ctx, repoID, args)
	})
}
