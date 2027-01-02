package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// Signals is the part of the cluster's signal path the queue uses: a wake-up
// after an enqueue commits, and the worker's subscription. *cluster.Signals
// implements it.
type Signals interface {
	Notify(tx meta.Tx, area, payload string)
	Publish(area, payload string)
}

// Queue enqueues jobs. Every role has one; only a [Worker] claims.
type Queue struct {
	db  q.DBTX
	reg *Registry
	sig Signals
	log *slog.Logger
}

// QueueOptions configure [NewQueue].
type QueueOptions struct {
	// DB runs enqueues outside a caller's transaction and the reads: the main pool.
	DB q.DBTX
	// Registry defaults to [Default].
	Registry *Registry
	// Signals wakes the workers after an enqueue commits; nil means workers
	// find the job by polling (jobs.poll_interval).
	Signals Signals
	Log     *slog.Logger
}

// NewQueue creates a queue.
func NewQueue(o QueueOptions) *Queue {
	if o.Registry == nil {
		o.Registry = Default
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Queue{db: o.DB, reg: o.Registry, sig: o.Signals, log: o.Log}
}

// EnqueueSpec describes one job to enqueue.
type EnqueueSpec struct {
	Kind string
	// Args is any JSON-encodable value; nil becomes {}.
	Args any
	// DedupKey is the job key. Empty uses the kind's name when the kind has a
	// dedup mode; a key on a kind without a mode is an error.
	DedupKey string
	// Delay postpones the first attempt, measured on the database's clock.
	Delay time.Duration
	// Priority overrides the kind's; zero keeps it. Lower runs first.
	Priority int
	// TargetKind and TargetKey name the object an API operation acts on (R-API-015).
	TargetKind, TargetKey string
	// CreatedBy is the principal's ID (a UUID); empty for system and scheduled runs.
	CreatedBy string
	// Traceparent is the W3C trace context of the enqueuing request or job. It
	// holds trace context only, never a credential. Empty takes the span of the
	// enqueue's context, if it has one.
	Traceparent string
	// MergeArgs, for a kind in the Coalesce mode only, is called with the arguments of the job that waits under the key when this
	// enqueue finds one, and returns the arguments the waiting job gets and whether they differ: the way a request for more work (a
	// full rebuild where an incremental one waits) upgrades the waiting job instead of queuing a second (Q-ARCH-384). It is not
	// called for a job that is running, and not for a waiting job of another kind. A kind in another mode refuses it.
	MergeArgs func(waiting json.RawMessage) (merged json.RawMessage, changed bool)
	// KeepRetry, for a kind in the Coalesce mode only, leaves the run time of a waiting job that failed and waits for its retry as it
	// is: the enqueue asks for the work, not for an earlier attempt against what failed. The decision is the statement's, under the
	// waiting job's row lock, so a job that fails between a caller's read and this enqueue keeps its backoff too. The parse a Debian
	// remote's gate queues per package request sets it (formats/debian.md Q-DEB-163). A kind in another mode refuses it.
	KeepRetry bool
	// MoveWaiting, for a kind in the Exclusive mode, moves the job that waits under the key to the run time of this enqueue where that is
	// earlier, as an enqueue of a kind in the Coalesce mode always does: the manual trigger of a task sets it (Q-OPS-12670).
	MoveWaiting bool
}

// Result is the outcome of an enqueue.
type Result struct {
	Job Job
	// Created is false when a conflicting job with the same key already
	// exists and Job is that job. The API answers 409 with it.
	Created bool
	// Moved is true when the job waited under the key and this enqueue moved its run time earlier: the work was
	// asked for sooner than the waiting job would have run (Q-ARCH-384). Job carries the new run time.
	Moved bool
	// Merged is true when the waiting job's arguments were replaced by EnqueueSpec.MergeArgs.
	Merged bool
}

func (qu *Queue) params(e EnqueueSpec) (q.InsertJobParams, KindSpec, error) {
	spec, ok := qu.reg.Kind(e.Kind)
	if !ok {
		return q.InsertJobParams{}, spec, fmt.Errorf("%w: %q", ErrUnknownKind, e.Kind)
	}
	p, err := paramsFor(spec, e)
	return p, spec, err
}

// paramsFor is the row of a job of the given kind spec: the one place that turns a spec and an enqueue request into the
// insert, whether the spec comes from the registry or from a declared kind.
func paramsFor(spec KindSpec, e EnqueueSpec) (q.InsertJobParams, error) {
	args := []byte("{}")
	if e.Args != nil {
		b, err := json.Marshal(e.Args)
		if err != nil {
			return q.InsertJobParams{}, fmt.Errorf("jobs: args of %q: %w", e.Kind, err)
		}
		args = storedtext.JSON(b) // a caller's name or user agent among them (Q-ARCH-1596)
	}
	key := e.DedupKey
	if spec.DedupMode != NoDedup && key == "" {
		key = e.Kind
	}
	if spec.DedupMode == NoDedup && key != "" {
		return q.InsertJobParams{}, kindError(e.Kind, "has no dedup mode, so an enqueue cannot carry a key")
	}
	if e.MergeArgs != nil && spec.DedupMode != Coalesce {
		return q.InsertJobParams{}, kindError(e.Kind, "is not a coalesce kind, so an enqueue cannot merge into a waiting job")
	}
	if e.KeepRetry && spec.DedupMode != Coalesce {
		return q.InsertJobParams{}, kindError(e.Kind, "is not a coalesce kind, so an enqueue cannot keep a waiting job's retry")
	}
	prio := spec.Priority
	if e.Priority != 0 {
		prio = e.Priority
	}
	return q.InsertJobParams{
		ID: newID(), Kind: e.Kind, Queue: spec.Queue, Args: string(args), Priority: int16(prio), //nolint:gosec // small
		DelaySecs: e.Delay.Seconds(), MaxAttempts: int32(spec.MaxAttempts), //nolint:gosec // small
		DedupKey: key, DedupMode: string(spec.DedupMode),
		TargetKind: e.TargetKind, TargetKey: e.TargetKey, CreatedBy: e.CreatedBy, Traceparent: e.Traceparent,
	}, nil
}

// EnqueueTx inserts a job of a declared kind in the caller's transaction, as [Queue.Enqueue] does, without the registry lookup
// and without the wake-up: the workers find the row by polling (jobs.poll_interval). It is for a caller that holds no queue, such
// as a replay handler of the restore commands, which build no job registry (Q-HA-180). The row is the declaration's, which every
// registry holds for the kind (Q-ARCH-1392), so it equals the one Enqueue and the scheduler write. e.Kind is the kind's name or
// empty. A conflicting key returns the existing job with Created false.
func EnqueueTx(ctx context.Context, tx meta.Tx, k Kind, e EnqueueSpec) (Result, error) {
	switch {
	case k.name == "":
		return Result{}, errors.New("jobs: EnqueueTx needs a kind of DeclareKind")
	case e.Kind == "":
		e.Kind = k.name
	case e.Kind != k.name:
		return Result{}, kindError(e.Kind, "enqueued as the declared kind %q", k.name)
	}
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return Result{}, errors.New("jobs: EnqueueTx needs a transaction of internal/meta/postgres")
	}
	p, err := paramsFor(k.spec, e)
	if err != nil {
		return Result{}, err
	}
	return insertJob(ctx, q.New(ptx), p, e)
}

// Enqueue inserts a job in the caller's transaction, so the job exists exactly
// if the change that causes it commits (R-ARCH-016). After the commit the
// workers are woken through the signal area `jobs`; a rollback drops the
// wake-up. A conflicting key returns the existing job with Created false.
func (qu *Queue) Enqueue(ctx context.Context, tx meta.Tx, e EnqueueSpec) (Result, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return Result{}, errors.New("jobs: Enqueue needs a transaction of internal/meta/postgres")
	}
	p, spec, err := qu.params(e)
	if err != nil {
		return Result{}, err
	}
	res, err := insertJob(ctx, q.New(ptx), p, e)
	if err != nil {
		return Result{}, err
	}
	if (res.Created || res.Moved) && qu.sig != nil {
		qu.sig.Notify(tx, "jobs", spec.Queue)
	}
	return res, nil
}

// Running returns the job that runs under a dedup key, read in the caller's transaction; ok is false when none runs. A caller that
// must tell a running job of a coalesce key from the one that waits behind it asks here (Q-ARCH-384): Enqueue reports the waiting one.
func (qu *Queue) Running(ctx context.Context, tx meta.Tx, key string) (j Job, ok bool, err error) {
	return runningTx(ctx, tx, key)
}

// DeclaredQueue is the queue of a process that builds no job registry and leaves the work to a replica: the journal replay of
// `quader backup restore` and `quader admin post-restore`, whose data ports queue a format's index build (Q-ARCH-1512), and the reconcile of
// `quader migrate`, which has a Debian preset's releases verified and the virtual repositories over it built again, and a preset with a new
// address scanned. Enqueue writes a declared kind's row in the caller's transaction, as [EnqueueTx] does, without the wake-up: the workers
// find it by polling (jobs.poll_interval). A kind that is not declared is refused, so only work whose spec the replicas share leaves the
// process.
type DeclaredQueue struct{}

// Enqueue writes the job of a declared kind in tx; a conflicting key returns the existing job with Created false.
func (DeclaredQueue) Enqueue(ctx context.Context, tx meta.Tx, e EnqueueSpec) (Result, error) {
	k, ok := declaredKind(e.Kind)
	if !ok {
		return Result{}, fmt.Errorf("%w: %q is not declared (DeclareKind), so a process without a registry cannot enqueue it", ErrUnknownKind, e.Kind)
	}
	return EnqueueTx(ctx, tx, k, e)
}

// Running returns the job that runs under a dedup key, read in the caller's transaction, as [Queue.Running].
func (DeclaredQueue) Running(ctx context.Context, tx meta.Tx, key string) (Job, bool, error) {
	return runningTx(ctx, tx, key)
}

// runningTx reads the running job of a dedup key in tx.
func runningTx(ctx context.Context, tx meta.Tx, key string) (j Job, ok bool, err error) {
	ptx, isPG := postgres.Unwrap(tx)
	if !isPG {
		return Job{}, false, errors.New("jobs: Running needs a transaction of internal/meta/postgres")
	}
	rows, err := q.New(ptx).FindRunningJobByKey(ctx, key)
	if err != nil || len(rows) == 0 {
		return Job{}, false, err
	}
	return fromRow(rows[0]), true, nil
}

// DueTx reports whether a job of a dedup key runs, or waits to run within the given time by the database's clock, read in the caller's
// transaction: a caller that waits for what the job writes learns whether waiting that long can still bring it (Q-API-28600). Like
// [EnqueueTx] it needs no queue.
func DueTx(ctx context.Context, tx meta.Tx, key string, within time.Duration) (bool, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return false, errors.New("jobs: DueTx needs a transaction of internal/meta/postgres")
	}
	return q.New(ptx).JobKeyDue(ctx, q.JobKeyDueParams{DedupKey: key, WithinSecs: within.Seconds()})
}

// Active reports whether a job with the dedup key is queued or running (R-ARCH-016): a caller that would pay for an enqueue that
// finds one asks first (a probe's background download, R-REPO-065).
func (qu *Queue) Active(ctx context.Context, key string) (bool, error) {
	rows, err := q.New(qu.db).FindActiveJobByKey(ctx, key)
	return len(rows) > 0, err
}

// Waiting reports whether a job with the dedup key is queued: a run of a Coalesce kind learns that another run waits for its end.
func (qu *Queue) Waiting(ctx context.Context, key string) (bool, error) {
	rows, err := q.New(qu.db).FindWaitingJobByKey(ctx, key)
	return len(rows) > 0, err
}

// CountActive counts the jobs of a kind for a target that are queued or running.
func (qu *Queue) CountActive(ctx context.Context, kind, targetKey string) (int, error) {
	n, err := q.New(qu.db).CountActiveJobsOfKindForTarget(ctx, q.CountActiveJobsOfKindForTargetParams{Kind: kind, TargetKey: targetKey})
	return int(n), err
}

// EnqueueNow inserts a job in a transaction of its own, for callers that have no
// change to commit with it. It refuses MergeArgs: outside a transaction the waiting
// job may be claimed before it has the merged arguments.
func (qu *Queue) EnqueueNow(ctx context.Context, e EnqueueSpec) (Result, error) {
	if e.MergeArgs != nil {
		return Result{}, kindError(e.Kind, "enqueued outside a transaction, which cannot merge into a waiting job")
	}
	p, spec, err := qu.params(e)
	if err != nil {
		return Result{}, err
	}
	res, err := insertJob(ctx, q.New(qu.db), p, e)
	if err != nil {
		return Result{}, err
	}
	if (res.Created || res.Moved) && qu.sig != nil {
		qu.sig.Publish("jobs", spec.Queue)
	}
	return res, nil
}

// enqueueTurns is how often an enqueue looks for the job it met before it takes the form that needs no further look.
const enqueueTurns = 3

// insertJob inserts the job, or resolves the conflict on its dedup key to the existing one. No mode fails because the key's jobs are
// claimed or end while it runs, however often (Q-ARCH-131450).
//
// A conflict in the Exclusive mode returns the job it met, unchanged unless the enqueue asks for the move (enqueueExclusive). A conflict in the Coalesce mode finds the waiting
// job and adjusts it (Q-ARCH-384): an enqueue that asks for an earlier run time moves the job there, and an enqueue with MergeArgs
// replaces the job's arguments with the merged ones. Nothing is ever moved later, and a job that is running is never touched: the
// work that arrives during a run waits as the one job behind it. An enqueue without MergeArgs shares the waiting job's row
// (enqueueCoalesced, Q-ARCH-1310); one that merges locks it (insertOrLock).
func insertJob(ctx context.Context, qs *q.Queries, p q.InsertJobParams, e EnqueueSpec) (Result, error) {
	if p.Traceparent == "" {
		p.Traceparent = observability.Traceparent(ctx) // the run continues the trace of its enqueue (R-OPS-018, Q-OPS-500)
	}
	switch {
	case p.DedupKey != "" && DedupMode(p.DedupMode) == Coalesce && e.MergeArgs == nil:
		return enqueueCoalesced(ctx, qs, p, e)
	case p.DedupKey != "" && DedupMode(p.DedupMode) == Coalesce:
		return insertOrLock(ctx, qs, p, e)
	case p.DedupKey != "":
		return enqueueExclusive(ctx, qs, p, e)
	}
	rows, err := qs.InsertJob(ctx, p)
	if err != nil {
		return Result{}, err
	}
	if len(rows) == 0 {
		return Result{}, errors.New("jobs: the insert was refused without a dedup key")
	}
	return Result{Job: fromRow(rows[0]), Created: true}, nil
}

// enqueueExclusive inserts the job unless one of the key is queued or runs, and returns that one. A job that ended between the refusal
// and the lookup lets the insert run again. When that happens at every turn, the answer is the newest job of the key: the enqueue came
// while it was active, as if it had been read a moment earlier. With MoveWaiting a job that waits is moved as one of a coalesce key is.
func enqueueExclusive(ctx context.Context, qs *q.Queries, p q.InsertJobParams, e EnqueueSpec) (Result, error) {
	for range enqueueTurns {
		rows, err := qs.InsertJob(ctx, p)
		if err != nil {
			return Result{}, err
		}
		if len(rows) == 1 {
			return Result{Job: fromRow(rows[0]), Created: true}, nil
		}
		existing, err := qs.FindActiveJobByKey(ctx, p.DedupKey)
		if err != nil {
			return Result{}, err
		}
		if len(existing) == 0 {
			continue
		}
		if e.MoveWaiting && existing[0].State == StateQueued {
			if res, ok, err := adjustWaiting(ctx, qs, existing[0], p, e); ok || err != nil {
				return res, err
			}
			continue // it was claimed meanwhile
		}
		return Result{Job: fromRow(existing[0])}, nil
	}
	last, err := qs.LastJobByKey(ctx, p.DedupKey)
	if err != nil {
		return Result{}, err
	}
	if len(last) == 0 {
		return Result{}, errors.New("jobs: the insert was refused and the dedup key has no job")
	}
	return Result{Job: fromRow(last[0])}, nil
}

// enqueueCoalesced is the enqueue of a coalesce kind that merges no arguments (Q-ARCH-1310): it inserts the waiting job, or takes the
// waiting job's row FOR KEY SHARE and returns it. The run of the job takes the row FOR UPDATE before its handler (Q-ARCH-1313), so it
// waits for this transaction's end and reads what the enqueuer committed, as under the row lock of Q-ARCH-384; enqueuers of one key
// share the row and wait for no other's commit, which every upload into one Debian repository did for the repository's index job and
// every upload on the instance for the malware scan's. Only an enqueue that asks for an earlier run time updates the row, which a
// second such enqueue waits for.
//
// The statement may return a job that was claimed while it ran, whose run may have passed its wait. So the state is read once more after
// the row is shared (Q-ARCH-131440): a job that still waits runs after this transaction, and for one that does not the next turn queues
// the next job. That turn may wait for another enqueue that queues it first, and then find no row in its snapshot, and the turn after it
// may meet that job claimed again. So after the last turn insertOrLock ends the search.
func enqueueCoalesced(ctx context.Context, qs *q.Queries, p q.InsertJobParams, e EnqueueSpec) (Result, error) {
	for range enqueueTurns {
		rows, err := qs.EnqueueCoalesced(ctx, q.EnqueueCoalescedParams{
			ID: p.ID, Kind: p.Kind, Queue: p.Queue, Args: p.Args, Priority: p.Priority, DelaySecs: p.DelaySecs, MaxAttempts: p.MaxAttempts,
			DedupKey: p.DedupKey, TargetKind: p.TargetKind, TargetKey: p.TargetKey, CreatedBy: p.CreatedBy, Traceparent: p.Traceparent,
		})
		if err != nil {
			return Result{}, err
		}
		if len(rows) == 0 {
			continue // the insert met a waiting job this statement's snapshot does not hold, or one that ended meanwhile
		}
		r := rows[0]
		job := jobOfCoalesced(r)
		if r.Created {
			return Result{Job: fromRow(job), Created: true}, nil
		}
		if r.Earlier {
			if res, ok, err := adjustWaiting(ctx, qs, job, p, e); ok || err != nil {
				return res, err
			}
			continue
		}
		shared := fromRow(job)
		if queued, err := qs.JobIsQueued(ctx, shared.ID); queued || err != nil {
			return Result{Job: shared}, err
		}
	}
	return insertOrLock(ctx, qs, p, e)
}

// insertOrLock inserts the waiting job of a coalesce key or locks the one that waits, in one statement, and adjusts it. The claim passes a
// locked job by, so in the caller's transaction the job still waits when it is adjusted, and it runs after the commit. Any other
// enqueue of the key waits for this one's end, which is why an enqueue that merges nothing tries to share the job first.
func insertOrLock(ctx context.Context, qs *q.Queries, p q.InsertJobParams, e EnqueueSpec) (Result, error) {
	rows, err := qs.InsertOrLockWaitingJob(ctx, q.InsertOrLockWaitingJobParams{
		ID: p.ID, Kind: p.Kind, Queue: p.Queue, Args: p.Args, Priority: p.Priority, DelaySecs: p.DelaySecs, MaxAttempts: p.MaxAttempts,
		DedupKey: p.DedupKey, TargetKind: p.TargetKind, TargetKey: p.TargetKey, CreatedBy: p.CreatedBy, Traceparent: p.Traceparent,
	})
	if err != nil {
		return Result{}, err
	}
	if len(rows) != 1 {
		return Result{}, fmt.Errorf("jobs: the insert or lock of a waiting job returned %d rows, not one", len(rows))
	}
	job := fromRow(rows[0])
	if job.ID == p.ID {
		return Result{Job: job, Created: true}, nil
	}
	res, ok, err := adjustWaiting(ctx, qs, rows[0], p, e)
	if err != nil || ok {
		return res, err
	}
	return Result{Job: job}, nil // EnqueueNow only: the lock ended with its statement, and the job's run began after it
}

// jobOfCoalesced is the job row of EnqueueCoalesced.
func jobOfCoalesced(r q.EnqueueCoalescedRow) q.Job {
	return q.Job{
		ID: r.ID, Kind: r.Kind, Queue: r.Queue, Args: r.Args, State: r.State, Priority: r.Priority, RunAt: r.RunAt, Attempt: r.Attempt,
		MaxAttempts: r.MaxAttempts, DedupKey: r.DedupKey, DedupMode: r.DedupMode, Task: r.Task, ScheduledFor: r.ScheduledFor,
		TargetKind: r.TargetKind, TargetKey: r.TargetKey, LockedBy: r.LockedBy, LockedUntil: r.LockedUntil, ProgressDone: r.ProgressDone,
		ProgressTotal: r.ProgressTotal, ProgressUnit: r.ProgressUnit, Checkpoint: r.Checkpoint, Result: r.Result, Error: r.Error,
		CreatedBy: r.CreatedBy, Traceparent: r.Traceparent, CreatedAt: r.CreatedAt, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt,
		RanBy: r.RanBy,
	}
}

// adjustWaiting moves the waiting job of a key to the run time of the enqueue when that is earlier, unless KeepRetry asks to
// leave a job that waits for its retry, and merges the enqueue's arguments into it. ok is false when the job was claimed meanwhile.
func adjustWaiting(ctx context.Context, qs *q.Queries, waiting q.Job, p q.InsertJobParams, e EnqueueSpec) (res Result, ok bool, err error) {
	old := fromRow(waiting)
	args, merged := json.RawMessage(nil), false
	if e.MergeArgs != nil && old.Kind == p.Kind {
		args, merged = e.MergeArgs(old.Args)
		args = storedtext.JSON(args)
	}
	rows, err := qs.AdjustWaitingJob(ctx, q.AdjustWaitingJobParams{
		ID: old.ID, DelaySecs: p.DelaySecs, KeepRetry: e.KeepRetry, SetArgs: merged, Args: string(args),
	})
	if err != nil || len(rows) == 0 {
		return Result{}, false, err
	}
	job := fromRow(rows[0])
	return Result{Job: job, Moved: job.RunAt.Before(old.RunAt), Merged: merged}, true, nil
}

// Get returns a job; ok is false if it does not exist.
func (qu *Queue) Get(ctx context.Context, id string) (j Job, ok bool, err error) {
	rows, err := q.New(qu.db).GetJob(ctx, id)
	if err != nil || len(rows) == 0 {
		return Job{}, false, err
	}
	return fromRow(rows[0]), true, nil
}

// Cancel cancels a job: a queued job ends cancelled at once, a running one
// becomes cancelling and its handler ends it at the next checkpoint
// (R-ARCH-016). ok is false if the job is not queued or running.
func (qu *Queue) Cancel(ctx context.Context, id string) (j Job, ok bool, err error) {
	rows, err := q.New(qu.db).CancelJob(ctx, id)
	if err != nil || len(rows) == 0 {
		return Job{}, false, err
	}
	return fromRow(rows[0]), true, nil
}
