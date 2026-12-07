package nuget

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// What brings a symbol package to its indexing job besides its push (formats/nuget.md R-NUGET-021, R-NUGET-025, Q-NUGET-181):
//
//   - the reindex of a local repository (POST …/reindex, R-REPO-016): the job nuget-reindex clears index_error of every symbol
//     package that ended with one and queues the indexing job of it and of every package that waits; the rebuild of the version rows
//     from the stored packages, which R-NUGET-025 names too, is not built;
//   - the task describe (SymbolIndexPort): every symbol package that waits and has no indexing job queued or running, because it was
//     stored before the job existed or its job failed after its attempts;
//   - and what the gauge quader_nuget_symbol_index_lag_seconds reads: per local repository the age of the oldest package that waits.

// ReindexJobKind is the reindex of a NuGet repository (queue index, coalesce, key "index:<repository id>", the key R-REPO-016 uses for a
// reindex, so a reindex that waits or runs is the conflict of the next request).
const ReindexJobKind = "nuget-reindex"

// ReindexDedupKey is the dedup key of the reindex job of a repository.
func ReindexDedupKey(repoID int64) string { return "index:" + strconv.FormatInt(repoID, 10) }

const (
	// reindexBatch is the number of symbol packages one step of the reindex clears and queues, in one transaction.
	reindexBatch    = 100
	reindexAttempts = 5
	reindexTimeout  = 30 * time.Minute
)

// RegisterReindexJob registers the kind nuget-reindex; a nil handler answers the permanent failure of a job this replica cannot run.
func RegisterReindexJob(r *jobs.Registry, run jobs.Handler) {
	if run == nil {
		run = func(context.Context, *jobs.Run) error {
			return jobs.Permanent(errors.New("nuget-reindex: this replica does not reindex"))
		}
	}
	r.RegisterKind(ReindexJobKind, jobs.KindSpec{
		Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: reindexAttempts, Timeout: reindexTimeout, Handler: run,
	})
}

// Reindex enqueues the reindex the endpoint asks for (R-REPO-016, R-NUGET-025), in the caller's transaction. It implements
// api/v1.Reindexer. A reindex that waits or runs enqueues nothing and is reported as the conflict with that job.
func (s *Store) Reindex(ctx context.Context, tx meta.Tx, repoID int64, by string) (job jobs.Job, conflict bool, err error) {
	key := ReindexDedupKey(repoID)
	if running, ok, err := s.o.Jobs.Running(ctx, tx, key); err != nil {
		return jobs.Job{}, false, err
	} else if ok {
		return running, true, nil
	}
	res, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: ReindexJobKind, DedupKey: key, TargetKind: "repository", TargetKey: strconv.FormatInt(repoID, 10), CreatedBy: by,
	})
	if err != nil {
		return jobs.Job{}, false, err
	}
	return res.Job, !res.Created, nil
}

// ReindexResult is what the reindex records: the symbol packages whose index_error it cleared and the indexing jobs it queued (a
// package whose job waits already is not queued again).
type ReindexResult struct {
	Cleared int `json:"cleared"`
	Queued  int `json:"queued"`
}

// reindexCheckpoint is where a reindex is: the last version id it handled and what it did so far, so that a run released at a drain
// resumes after it on another worker (R-HA-011) and records the whole count.
type reindexCheckpoint struct {
	After int64 `json:"after"`
	ReindexResult
}

// ReindexStep is one step of the reindex: the next packages after the cursor.
type ReindexStep struct {
	ReindexResult
	// Next is the cursor to continue from and Done says the step reached the last package.
	Next int64
	Done bool
}

// ReindexHandler is the handler of nuget-reindex over the data port. A repository that is not a local NuGet repository has no symbol
// packages: the job ends with nothing done.
func ReindexHandler(s *Store) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		repoID, err := strconv.ParseInt(run.TargetKey, 10, 64)
		if err != nil {
			return jobs.Permanent(errors.New("nuget-reindex: the job names no repository"))
		}
		local, err := s.isLocal(ctx, repoID)
		if err != nil {
			return err
		}
		var cp reindexCheckpoint
		if _, err := run.LoadCheckpoint(&cp); err != nil {
			return err
		}
		if local {
			step := func(ctx context.Context, after int64) (ReindexStep, error) {
				return s.ReindexSymbols(ctx, repoID, after, reindexBatch)
			}
			if err := reindexPass(ctx, step, &cp, func(c reindexCheckpoint) error { return run.SaveCheckpoint(ctx, c) }); err != nil {
				return err
			}
		}
		return run.SetResult(cp.ReindexResult)
	}
}

// reindexPass runs the steps from the checkpoint to the last package, saving the checkpoint after every step.
func reindexPass(ctx context.Context, step func(ctx context.Context, after int64) (ReindexStep, error), cp *reindexCheckpoint,
	save func(reindexCheckpoint) error,
) error {
	for {
		res, err := step(ctx, cp.After)
		if err != nil {
			return err
		}
		cp.After = res.Next
		cp.Cleared += res.Cleared
		cp.Queued += res.Queued
		if err := save(*cp); err != nil {
			return err
		}
		if res.Done {
			return nil
		}
	}
}

// isLocal reports whether the repository is a local NuGet repository.
func (s *Store) isLocal(ctx context.Context, repoID int64) (bool, error) {
	var classes []string
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		classes, err = qs.NuGetReindexRepositoryClass(ctx, repoID)
		return err
	})
	return len(classes) == 1 && classes[0] == "local", err
}

// ReindexSymbols is one step of the reindex of a local repository (R-NUGET-025), in one transaction: it clears index_error (and
// indexed_at) of the next symbol packages after the cursor that ended with one, so that they wait again from now on, and queues the
// indexing job of each of them and of every package after the cursor that waits, at most limit packages.
func (s *Store) ReindexSymbols(ctx context.Context, repoID, after int64, limit int) (ReindexStep, error) {
	var out ReindexStep
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out = ReindexStep{Next: after}
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		list, err := qs.NuGetSymbolReindexBatch(ctx, q.NuGetSymbolReindexBatchParams{
			RepositoryID: repoID, After: after, RowLimit: int32(min(limit, 1<<20)), //nolint:gosec // bounded above
		})
		if err != nil {
			return err
		}
		out.Done = len(list) < limit
		for _, r := range list {
			created, err := s.enqueueIndex(ctx, tx, r.VersionID, repoID, 0)
			if err != nil {
				return err
			}
			if r.Failed {
				out.Cleared++
			}
			if created {
				out.Queued++
			}
			out.Next = r.VersionID
		}
		return nil
	})
	return out, err
}

// SymbolIndexPort is the NuGet symbol entry of the task describe (remotedescribe.Port, Q-NUGET-181): it queues the indexing job of
// every symbol package that waits for it and has none queued or running, because it was stored before the job existed (Q-NUGET-60) or
// its job failed after its attempts. A worker that starts queues the task while such a package exists, and the scheduler runs it once a
// day, so no package waits forever and quader_nuget_symbol_index_lag_seconds cannot rise without bound. A package that ended with
// index_error is not selected: only a reindex tries it again.
type SymbolIndexPort struct{ S *Store }

// QueueUndescribed implements remotedescribe.Port: the packages after the cursor (by version id), at most limit, at the priority given.
func (p SymbolIndexPort) QueueUndescribed(ctx context.Context, after int64, limit, priority int) (next int64, queued int, done bool, err error) {
	err = p.S.o.DB.InTx(ctx, func(tx meta.Tx) error {
		next, queued, done = after, 0, false
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		list, err := qs.NuGetSymbolPackagesUnreached(ctx, q.NuGetSymbolPackagesUnreachedParams{
			After: after, RowLimit: int32(min(limit, 1<<20)), //nolint:gosec // bounded above
		})
		if err != nil {
			return err
		}
		done = len(list) < limit
		for _, r := range list {
			created, err := p.S.enqueueIndex(ctx, tx, r.VersionID, r.RepositoryID, priority)
			if err != nil {
				return err
			}
			if created {
				queued++
			}
			next = r.VersionID
		}
		return nil
	})
	return next, queued, done, err
}

// HasUndescribed implements remotedescribe.Port: whether a symbol package waits without a job.
func (p SymbolIndexPort) HasUndescribed(ctx context.Context) (bool, error) {
	var left bool
	err := p.S.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		list, err := qs.NuGetSymbolPackagesUnreached(ctx, q.NuGetSymbolPackagesUnreachedParams{After: 0, RowLimit: 1})
		left = len(list) > 0
		return err
	})
	return left, err
}

// SymbolIndexLag is the age of the oldest symbol package of one local repository that waits for its indexing (R-NUGET-028).
type SymbolIndexLag struct {
	Repo    qname.Repo
	Seconds float64
}

// SymbolIndexLags reads quader_nuget_symbol_index_lag_seconds: one row per local NuGet repository, 0 where nothing waits. A package
// that ended with index_error does not wait.
func (s *Store) SymbolIndexLags(ctx context.Context) ([]SymbolIndexLag, error) {
	var out []SymbolIndexLag
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		list, err := qs.NuGetSymbolIndexLag(ctx)
		if err != nil {
			return err
		}
		out = make([]SymbolIndexLag, len(list))
		for i, r := range list {
			out[i] = SymbolIndexLag{Repo: qname.Repo{Project: r.ProjectKey, Key: r.RepositoryKey}, Seconds: r.LagSeconds}
		}
		return nil
	})
	return out, err
}

// LagByLabel folds the rows into one value per label value, the largest: label maps a repository to the value of its series (the
// capped repository label of R-OPS-007, under which repositories beyond the cap share "_other").
func LagByLabel(rows []SymbolIndexLag, label func(qname.Repo) string) map[string]float64 {
	out := make(map[string]float64, len(rows))
	for _, r := range rows {
		l := label(r.Repo)
		if v, ok := out[l]; !ok || r.Seconds > v {
			out[l] = r.Seconds
		}
	}
	return out
}
