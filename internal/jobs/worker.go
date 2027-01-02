package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// WorkerSignals is the signal path a worker needs: the wake-up subscription and
// what a [Queue] needs. *cluster.Signals implements it.
type WorkerSignals interface {
	Signals
	Subscribe(ctx context.Context, area string, h cluster.SignalHandler) (cancel func(), err error)
}

// Leaser holds the scheduler lease. *cluster.Leases implements it.
type Leaser interface {
	Hold(id cluster.LeaseID, work func(ctx context.Context, h *cluster.Held))
	Release(ctx context.Context, id cluster.LeaseID)
}

// WorkerOptions configure [NewWorker].
type WorkerOptions struct {
	// Role is the replica's role; only worker and all may claim.
	Role string
	// Instance is the replica's name, for logs.
	Instance string
	// UID is the replica's instance_uid (a UUID): the value of job.locked_by.
	UID string
	// Main is the request pool: claims, completions and handlers.
	Main q.DBTX
	// Control is the control connection: the job heartbeat (R-ARCH-016), so a
	// pool drained by busy handlers cannot make a live worker lose its jobs.
	Control q.DBTX

	Registry    *Registry
	Config      config.Jobs
	Maintenance config.Maintenance
	// Signals wakes the claim loop; nil means polling only.
	Signals WorkerSignals
	// Leases holds the scheduler lease; nil means this worker never schedules.
	Leases Leaser
	// Ready reports whether the replica is ready (every gating check of
	// R-OPS-001 passes). The claim loop claims only while it is (Q-OPS-12). Nil
	// means always.
	Ready func() bool
	// ReadOnly reports whether the installation is in read-only maintenance mode (R-OPS-024) and whether the replica knows that yet:
	// the scheduler enqueues no mutating task while it is read-only or not known, as at a first tick that comes before the replica
	// has built the store of the system state. An error reading a known store is no reason to skip a task, so the function answers
	// (false, true) for it. Nil means never read-only.
	ReadOnly func(ctx context.Context) (readOnly, known bool)

	Watchdog        cluster.Watchdog
	WatchdogTimeout time.Duration
	Log             *slog.Logger
	Metrics         prometheus.Registerer
	// Wrap lets the composition root put tracing and request-scoped logging
	// around a handler: it receives the job and the function that runs it.
	Wrap func(ctx context.Context, j Job, run func(context.Context) error) error
	// Sources are schedule sources besides the registered tasks, such as the
	// cleanup policies other pages keep in PostgreSQL.
	Sources []ScheduleSource
}

// Worker runs the claim loop, the heartbeat, the reaper and, while this replica
// holds the scheduler lease, the scheduler (R-ARCH-016). It implements the
// composition root's Component, Drainer, Settler and Quiescer.
type Worker struct {
	o   WorkerOptions
	q   *Queue
	log *slog.Logger
	m   *metrics

	queues []string       // queues with at least one slot, sorted
	max    map[string]int // the most slots per queue (jobs.workers), fixed at the start
	kinds  []string

	root   context.Context
	cancel context.CancelCauseFunc
	loops  sync.WaitGroup
	runs   runCount

	mu       sync.Mutex
	running  map[string]*runningJob
	perQueue map[string]int
	// chosen is the number of slots the instance administrator chose per long queue (SetSlots); a queue it does not name runs its
	// maximum. slots is what follows for this replica: the slots in force per queue.
	chosen map[string]int
	slots  map[string]int
	// quiesced is set by Quiesce under mu: a job registered after it is cancelled at once.
	quiesced bool

	draining atomic.Bool
	// drainCh is closed once, by the first of Drain, Quiesce and Stop (Run.Draining).
	drainCh   chan struct{}
	drainOnce sync.Once
	wake      chan struct{}
	started   atomic.Bool
	subMu     sync.Mutex
	stopSub   func()
	subWarned bool
	tasks     []scheduledTask
}

type runningJob struct {
	job    Job
	cancel context.CancelCauseFunc
	// validUntil is a point on the replica's monotonic clock before which the
	// database's locked_until is surely in the future: the time the last
	// extension was sent plus the lease duration. Replica clocks are never
	// compared with the database's, only measured.
	validUntil time.Time
	// result is what the handler set with Run.SetResult; guarded by Worker.mu.
	result string
	// trace is the trace ID of the run's context as the handler received it (WorkerOptions.Wrap's span, R-OPS-018): the lines that
	// settle the run name it. Written before the handler runs and read after it returned, on the run's goroutine.
	trace string
	// handsOver and waits are the kind's KindSpec.HandsOver and KindSpec.Waits, written before the handler runs.
	handsOver bool
	waits     func(error) Wait
}

// NewWorker creates a worker. A role that does not run workers gets
// [ErrNotWorker]: a web replica cannot construct a claimer (R-ARCH-001).
func NewWorker(o WorkerOptions) (*Worker, error) {
	if !meta.RunsWorkers(o.Role) {
		return nil, fmt.Errorf("%w (role %q)", ErrNotWorker, o.Role)
	}
	if o.Main == nil || o.Control == nil {
		return nil, errors.New("jobs: a worker needs the main pool and the control connection")
	}
	if o.UID == "" {
		return nil, errors.New("jobs: a worker needs the replica's instance_uid")
	}
	if o.Registry == nil {
		o.Registry = Default
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	m, err := newMetrics(o.Metrics)
	if err != nil {
		return nil, err
	}
	w := &Worker{
		o: o, log: o.Log.With("component", "jobs"), m: m,
		max: map[string]int{}, slots: map[string]int{}, running: map[string]*runningJob{}, perQueue: map[string]int{},
		wake: make(chan struct{}, 1), drainCh: make(chan struct{}),
	}
	w.q = NewQueue(QueueOptions{DB: o.Main, Registry: o.Registry, Signals: o.Signals, Log: o.Log})
	return w, nil
}

// Queue returns the worker's queue, for enqueues from the same replica.
func (w *Worker) Queue() *Queue { return w.q }

// Name implements the composition root's Component.
func (w *Worker) Name() string { return "jobs" }

// Start validates the registered kinds and the task schedules, subscribes the
// wake-up signal and starts the loops. A kind in a queue without worker slots
// and a bad task schedule are configuration errors (a plain error return).
func (w *Worker) Start(ctx context.Context) error {
	for _, k := range w.o.Registry.Kinds() {
		spec, _ := w.o.Registry.Kind(k)
		if _, known := w.o.Config.Workers.Count(spec.Queue); !known {
			return fmt.Errorf("jobs: kind %q uses queue %q, which is not one of %v", k, spec.Queue, w.o.Config.Workers.Queues())
		}
		// Every registered kind is claimable: which rows a process takes is decided by the queues it claims, so a row
		// an older release enqueued into the old queue of a kind that moved still runs (R-ARCH-016, Q-ARCH-296).
		w.kinds = append(w.kinds, k)
		w.m.exportOutcomes(k)
	}
	w.resolveQueues()
	sort.Strings(w.queues)
	tasks, err := w.resolveTasks()
	if err != nil {
		return err
	}
	w.tasks = tasks

	w.root, w.cancel = context.WithCancelCause(context.WithoutCancel(ctx))
	w.trySubscribe()
	if w.o.Leases != nil && (len(w.tasks) > 0 || len(w.o.Sources) > 0) {
		w.o.Leases.Hold(cluster.LeaseScheduler, w.schedulerWork)
	}
	w.started.Store(true)
	w.loops.Add(3)
	go w.claimLoop()
	go w.heartbeatLoop()
	go w.reaperLoop()
	return nil
}

// resolveQueues sets the queues this process claims (jobs.queues, jobs.exclude_queues) that have at least one slot. The
// slots of a queue the process does not claim are never started.
func (w *Worker) resolveQueues() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.queues, w.max = nil, map[string]int{}
	for _, name := range w.o.Config.ClaimedQueues() {
		if n, _ := w.o.Config.Workers.Count(name); n > 0 {
			w.queues = append(w.queues, name)
			w.max[name] = n
			w.m.setBusy(name, w.perQueue[name])
		}
	}
	w.applySlots()
}

// SetSlots puts the instance administrator's choice in force (R-ARCH-016, Q-HA-583): chosen names, per long queue, how many jobs a
// worker runs at once; this replica runs that many, at most its own maximum and at least one, and its maximum of a queue chosen
// does not name. It takes effect at the next claim, which a higher number brings on at once. A lower one starts no run above it and
// ends none: the runs in flight finish. A queue that is not a long one keeps its count whatever chosen says. It reports whether a
// number changed, and may be called before Start.
func (w *Worker) SetSlots(chosen map[string]int) bool {
	w.mu.Lock()
	w.chosen = map[string]int{}
	for _, name := range config.LongQueues() {
		if n, ok := chosen[name]; ok {
			w.chosen[name] = n
		}
	}
	changed := w.applySlots()
	w.mu.Unlock()
	if changed {
		w.kick()
	}
	return changed
}

// applySlots computes the slots in force from the maxima and the choice. The caller holds mu.
func (w *Worker) applySlots() bool {
	changed := false
	next := make(map[string]int, len(w.max))
	for name, most := range w.max {
		n := most
		if c, ok := w.chosen[name]; ok {
			n = max(1, min(c, most))
		}
		next[name] = n
		changed = changed || w.slots[name] != n
		w.m.setSlots(name, n)
	}
	w.slots = next
	return changed
}

// Slots returns the slots in force per queue this process claims.
func (w *Worker) Slots() map[string]int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return maps.Clone(w.slots)
}

// trySubscribe subscribes the wake-up signal once. The wake-up is an
// optimisation and jobs.poll_interval bounds pick-up, so a failure (the keyspace
// ID is not known yet) is retried by the claim loop instead of being final.
func (w *Worker) trySubscribe() {
	w.subMu.Lock()
	defer w.subMu.Unlock()
	if w.o.Signals == nil || w.stopSub != nil || w.root.Err() != nil {
		return
	}
	stop, err := w.o.Signals.Subscribe(w.root, cluster.AreaJobs, func([]string, bool) { w.kick() })
	if err != nil {
		if !w.subWarned {
			w.subWarned = true
			w.log.Warn("job wake-ups not subscribed; relying on jobs.poll_interval until they are", "error", err)
		}
		return
	}
	w.stopSub = stop
}

func (w *Worker) kick() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// callTimeout is the deadline of every call a watched loop makes: below
// health.watchdog_timeout (R-ARCH-016).
func (w *Worker) callTimeout() time.Duration { return cluster.CallTimeout(w.o.WatchdogTimeout) }

// Drain stops claiming at once and gives up the scheduler lease, so another
// worker schedules from its next retry instead of after this drain
// (R-ARCH-024 step 1). It does not wait for running jobs.
func (w *Worker) Drain(ctx context.Context) {
	w.startDraining()
	if w.o.Leases != nil && w.started.Load() {
		w.o.Leases.Release(ctx, cluster.LeaseScheduler)
	}
}

// startDraining stops the claims and tells the handlers that watch Run.Draining.
func (w *Worker) startDraining() {
	w.draining.Store(true)
	w.drainOnce.Do(func() { close(w.drainCh) })
}

// settleLogAfter is how long the shutdown waits for running jobs before it says in the log which ones it waits for (Q-ARCH-502).
var settleLogAfter = 5 * time.Second

// Settle waits for the running jobs to finish (R-ARCH-024 step 3). A wait longer than settleLogAfter is logged once with the
// kind and ID of every job still running, so a stop that takes the whole server phase says what held it.
func (w *Worker) Settle(ctx context.Context) error {
	done := w.runs.idleCh()
	t := time.NewTimer(settleLogAfter)
	defer t.Stop()
	for {
		select {
		case <-done:
			return nil
		case <-ctx.Done():
			return nil // the jobs are cancelled and released by Quiesce
		case <-t.C:
			if names := w.runningNames(); names != "" {
				w.log.Info("shutdown waits for the running jobs; those still running at the release are released and resume on another worker",
					"running", names, "waited", settleLogAfter.String())
			}
		}
	}
}

// QuiescesFirst says that the shutdown quiesces the worker before the engines its handlers use (Q-ARCH-318).
func (w *Worker) QuiescesFirst() {}

// Quiesce cancels the handlers still running (5 s before the shutdown deadline,
// R-ARCH-024 step 4). Each persists its checkpoint and returns, and its job is
// released without counting the attempt (R-ARCH-016).
func (w *Worker) Quiesce(ctx context.Context) {
	w.startDraining()
	w.mu.Lock()
	// A claim that was in flight when the drain began returns its rows after this loop; register (below) cancels those at once,
	// under the same lock, so no handler starts after the quiesce with nothing to stop it before the end of the shutdown.
	w.quiesced = true
	released := make([]string, 0, len(w.running))
	for _, rj := range w.running {
		rj.cancel(ErrReleased)
		released = append(released, rj.job.Kind+" "+rj.job.ID)
	}
	w.mu.Unlock()
	if len(released) > 0 {
		sort.Strings(released)
		w.log.Info("running jobs released for shutdown", "jobs", strings.Join(released, ", "))
	}
	select {
	case <-w.runs.idleCh():
	case <-ctx.Done():
	}
}

// Stop ends the loops and releases whatever still runs.
func (w *Worker) Stop(ctx context.Context) error {
	if !w.started.Load() {
		return nil
	}
	w.startDraining()
	w.cancel(ErrReleased)
	w.subMu.Lock()
	stopSub := w.stopSub
	w.subMu.Unlock()
	if stopSub != nil {
		stopSub()
	}
	done := make(chan struct{})
	go func() { w.loops.Wait(); <-w.runs.idleCh(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("jobs: %d handlers still running at the end of the shutdown: %s", w.runningCount(), w.runningNames())
	}
}

// runningNames names the jobs still running, kind and ID, sorted, for the shutdown error.
func (w *Worker) runningNames() string {
	w.mu.Lock()
	names := make([]string, 0, len(w.running))
	for _, rj := range w.running {
		names = append(names, rj.job.Kind+" "+rj.job.ID)
	}
	w.mu.Unlock()
	sort.Strings(names)
	return strings.Join(names, ", ")
}

func (w *Worker) runningCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.running)
}

func (w *Worker) ready() bool { return w.o.Ready == nil || w.o.Ready() }

// claimLoop claims jobs while the replica is ready and not draining. It records
// watchdog progress at the end of every iteration, also while every worker is
// busy or the replica is unready, so liveness never fails because readiness does
// (R-ARCH-016, Q-OPS-12). The wait for a wake-up ends after jobs.poll_interval.
func (w *Worker) claimLoop() {
	defer w.loops.Done()
	loop := cluster.WatchLoop(w.o.Watchdog, "jobs.claim", w.o.WatchdogTimeout)
	defer loop.Stop()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		w.trySubscribe()
		if !w.draining.Load() && w.ready() {
			w.claim()
		}
		loop.Beat()
		timer.Reset(w.o.Config.PollInterval)
		select {
		case <-w.root.Done():
			return
		case <-w.wake:
		case <-timer.C:
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
	}
}

// claim claims jobs into the free worker slots of every queue with one
// statement (the claim of R-ARCH-016, FOR NO KEY UPDATE SKIP LOCKED).
func (w *Worker) claim() {
	queues, slots := w.freeSlots()
	if len(queues) == 0 || len(w.kinds) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(w.root, w.callTimeout())
	defer cancel()
	sent := time.Now()
	rows, err := q.New(w.o.Main).ClaimJobs(ctx, q.ClaimJobsParams{
		LockedBy: w.o.UID, LeaseSecs: w.o.Config.LeaseDuration.Seconds(), Queues: queues, Kinds: w.kinds, Slots: slots,
	})
	if err != nil {
		if w.root.Err() == nil {
			w.m.claimErrs.Inc()
			w.log.Warn("claim failed", "error", err)
		}
		return
	}
	for _, r := range rows {
		w.start(fromRow(r), sent)
	}
}

// freeSlots are the queues with a free slot and how many each has: the slots in force less the jobs that run. A queue whose slots were
// lowered below what runs has none until enough of its runs have ended.
func (w *Worker) freeSlots() (queues []string, slots []int32) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, name := range w.queues {
		if free := w.slots[name] - w.perQueue[name]; free > 0 {
			queues = append(queues, name)
			slots = append(slots, int32(free)) //nolint:gosec // small
		}
	}
	return queues, slots
}

func (w *Worker) start(j Job, claimSent time.Time) {
	ctx, rj := w.register(j, claimSent)
	w.runs.add()
	w.m.claimed.WithLabelValues(j.Kind).Inc()
	w.m.running.WithLabelValues(j.Kind).Inc()
	panics.Go(w.log, "the run of a job", func() { w.execute(ctx, rj) }, func(error) {
		// After a panic beside the handler the job's end is not written: its lease expires and the reaper returns it (R-ARCH-016).
		w.forget(rj)
		w.m.running.WithLabelValues(j.Kind).Dec()
		w.kick() // a freed slot may take the next queued job at once
		w.runs.done()
	})
}

// register books a claimed job as running and returns its context. After Quiesce the context is cancelled at once (F-124): the
// handler of a job claimed by a claim that was in flight at the drain stops at its first call that observes the context, and the job
// is released without counting the attempt.
func (w *Worker) register(j Job, claimSent time.Time) (context.Context, *runningJob) {
	ctx, cancel := context.WithCancelCause(w.root)
	rj := &runningJob{job: j, cancel: cancel, validUntil: claimSent.Add(w.o.Config.LeaseDuration)}
	w.mu.Lock()
	w.running[j.ID] = rj
	w.perQueue[j.Queue]++
	w.m.setBusy(j.Queue, w.perQueue[j.Queue])
	if w.quiesced {
		cancel(ErrReleased)
	}
	w.mu.Unlock()
	return ctx, rj
}

func (w *Worker) setResult(rj *runningJob, result string) {
	w.mu.Lock()
	rj.result = result
	w.mu.Unlock()
}

// execute runs one attempt and settles the job.
func (w *Worker) execute(ctx context.Context, rj *runningJob) {
	j := rj.job
	started := time.Now()
	spec, _ := w.o.Registry.Kind(j.Kind)
	rj.handsOver, rj.waits = spec.HandsOver, spec.Waits
	if spec.Timeout > 0 {
		var stop context.CancelFunc
		ctx, stop = context.WithTimeoutCause(ctx, spec.Timeout, ErrTimeout)
		defer stop()
	}
	run := &Run{Job: j, w: w, rj: rj}
	// The handler's code that has no logger of its own (a format's fill run by a job) logs through the worker's.
	ctx = observability.ContextWithLogger(ctx, w.log)
	// The removals a system actor makes in the run name the job, so the audit log shows them as one row (R-OPS-056).
	ctx = audit.WithJob(ctx, j.ID)
	call := func(ctx context.Context) (err error) {
		defer func() {
			if r := recover(); r != nil {
				w.log.Error("panic in a job's handler", "job", j.ID, "kind", j.Kind, "attempt", j.Attempt, "trace_id", rj.trace,
					"panic", fmt.Sprint(r), "stack", string(debug.Stack()))
				err = fmt.Errorf("handler panicked: %v", r)
			}
		}()
		rj.trace = observability.RequestID(ctx)
		return spec.Handler(ctx, run)
	}
	err := w.awaitEnqueuers(ctx, j)
	switch {
	case err != nil:
	case w.o.Wrap != nil:
		err = w.o.Wrap(ctx, j, call)
	default:
		err = call(ctx)
	}
	cause := context.Cause(ctx)
	if cause == nil && errors.Is(err, ErrReleased) && w.draining.Load() {
		// The handler gave its job up at the drain (Run.Draining, Q-ARCH-501). Outside a drain the same error is a failure.
		cause = ErrReleased
	}
	w.settle(rj, err, cause, time.Since(started))
}

// awaitEnqueuers waits, before the handler of a job with a dedup key reads anything, for the enqueues that shared the job's row
// before the claim took it (AwaitJobEnqueuers, Q-ARCH-1313): the claim does not wait for them, so the run does, and its handler reads
// what each of them committed. A coalesced enqueue shares the waiting job of its key whatever that job's mode, so every run with a key
// waits, not only a coalesce one (Q-ARCH-1361). The wait outlives the handler's context (a drain, the kind's timeout): a job
// released before it ended could be superseded by the waiting job that the enqueues after the claim queued, whose run does not wait
// for these. Each statement ends at database.lock_timeout and the next one waits on; only the end of the worker stops it.
func (w *Worker) awaitEnqueuers(ctx context.Context, j Job) error {
	if j.DedupKey == "" {
		return nil
	}
	wait, backoff := context.WithoutCancel(ctx), settleBackoff
	for {
		err := q.New(w.o.Main).AwaitJobEnqueuers(wait, j.ID)
		if err == nil {
			return nil
		}
		if w.root.Err() != nil {
			return fmt.Errorf("jobs: waiting for the enqueues that share the job: %w", err)
		}
		w.log.Warn("the run waits on for the enqueues that share its job", "job", j.ID, "kind", j.Kind, "error", err)
		select {
		case <-w.root.Done():
			return fmt.Errorf("jobs: waiting for the enqueues that share the job: %w", err)
		case <-time.After(backoff):
		}
		backoff = min(2*backoff, 2*time.Second)
	}
}

// forget removes a finished run from the books. The entry in w.running is
// deleted only if it is still this run's: a job released and claimed again by
// this worker while the settle ran has a new entry, which stays.
func (w *Worker) forget(rj *runningJob) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.running[rj.job.ID] == rj {
		delete(w.running, rj.job.ID)
	}
	w.perQueue[rj.job.Queue]--
	w.m.setBusy(rj.job.Queue, w.perQueue[rj.job.Queue])
}

// SettleDeadline is the time the writes that end an attempt (completion,
// failure, cancellation and the release at a shutdown) get together, retries
// included. The shutdown plan cancels the worker this long before its close
// deadline, so a release write at a shutdown has all of it (R-ARCH-024 step 4,
// Q-ARCH-329).
const SettleDeadline = 15 * time.Second

// The settle writes retry on a failed statement: a few attempts with a short
// backoff, inside the settle's own deadline.
const (
	settleAttempts = 4
	settleBackoff  = 250 * time.Millisecond
)

// writeWithRetry runs one settle write, retrying a failed statement (not a
// write that matched no row, which is a verdict) up to settleAttempts times. It
// returns the last error when it gives up; the caller logs what the failure
// costs.
func (w *Worker) writeWithRetry(ctx context.Context, log *slog.Logger, what string, write func() error) error {
	var err error
	backoff := settleBackoff
	for attempt := 1; attempt <= settleAttempts; attempt++ {
		if err = write(); err == nil {
			return nil
		}
		if attempt == settleAttempts {
			break
		}
		log.Warn("job write failed; retrying", "write", what, "attempt", attempt, "of", settleAttempts, "error", err)
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w (retries cut short: %w)", err, ctx.Err())
		case <-time.After(backoff):
		}
		backoff *= 2
	}
	return err
}

// settle writes the end of an attempt with a fresh context: the handler's is
// cancelled on a release. Every write names the worker and the attempt as the
// owner, so a worker that lost the job, or ran an older attempt of it, writes
// nothing. A failed write is retried a few times; when it still fails the lease
// is left to expire and the reaper returns the job.
func (w *Worker) settle(rj *runningJob, err error, cause error, took time.Duration) {
	j := rj.job
	ctx, cancel := context.WithTimeout(context.WithoutCancel(w.root), SettleDeadline)
	defer cancel()
	qs := q.New(w.o.Main)
	outcome := OutcomeSucceeded
	log := w.log.With("job", j.ID, "kind", j.Kind, "attempt", j.Attempt)
	if rj.trace != "" {
		log = log.With("trace_id", rj.trace) // the run's trace (R-OPS-018): the settle's context carries none
	}
	attempt := int32(j.Attempt) //nolint:gosec // attempts are small

	switch {
	case err == nil:
		w.mu.Lock()
		result := rj.result
		w.mu.Unlock()
		var n int64
		e := w.writeWithRetry(ctx, log, "complete", func() (e error) {
			n, e = qs.CompleteJob(ctx, q.CompleteJobParams{Result: result, ID: j.ID, LockedBy: w.o.UID, Attempt: attempt})
			return e
		})
		if e != nil {
			log.Error("job completion not written after retries; giving up, the lease will expire and the job run again", "error", e)
		} else if n == 0 {
			outcome = OutcomeLost
			log.Warn("job finished but this worker no longer owns it")
		}
	case errors.Is(cause, ErrLeaseLost):
		outcome = OutcomeLost
		log.Warn("job stopped: the lease was lost", "error", err)
	case errors.Is(cause, ErrCancelRequested):
		outcome = OutcomeCancelled
		e := w.writeWithRetry(ctx, log, "cancel", func() error {
			_, e := qs.EndJobCancelled(ctx, q.EndJobCancelledParams{Error: `{"code":"cancelled"}`, ID: j.ID, LockedBy: w.o.UID, Attempt: attempt})
			return e
		})
		if e != nil {
			log.Error("job cancellation not written after retries; giving up, the lease will expire", "error", e)
		}
	case errors.Is(cause, ErrReleased):
		outcome = OutcomeReleased
		var states []string
		e := w.writeWithRetry(ctx, log, "release", func() (e error) {
			states, e = qs.ReleaseJob(ctx, q.ReleaseJobParams{HandOver: rj.handsOver, ID: j.ID, LockedBy: w.o.UID, Attempt: attempt})
			return e
		})
		if e != nil {
			log.Error("job not released after retries; giving up, the lease will expire and the reaper returns it", "error", e)
		} else if len(states) == 1 && states[0] == StateCancelled {
			outcome = OutcomeCancelled
		}
	default:
		outcome = w.settleFailure(ctx, log, rj, err, errors.Is(cause, ErrTimeout), took)
	}
	w.m.completed.WithLabelValues(j.Kind, outcome).Inc()
	w.m.duration.WithLabelValues(j.Kind).Observe(took.Seconds())
}

// CodeWaiting is the code of the error of a job that waits for the object store (KindSpec.Waits): its attempt was not counted. The error
// names the reason, since when the job waits and how often it was tried.
const CodeWaiting = "waiting_for_store"

// settleFailure writes the end of an attempt whose handler failed and returns its outcome. An error the kind waits for (KindSpec.Waits)
// spends no attempt, unless it is permanent or the run reached its timeout, whatever its chain holds; every other one ends the job or
// returns it to the queue after the backoff. A job whose cancellation was asked for while it ran ends cancelled, whatever the error.
func (w *Worker) settleFailure(ctx context.Context, log *slog.Logger, rj *runningJob, err error, timedOut bool, took time.Duration) string {
	j, qs := rj.job, q.New(w.o.Main)
	attempt := int32(j.Attempt) //nolint:gosec // attempts are small
	code, perm := "job_failed", IsPermanent(err)
	if timedOut {
		code = "job_timeout"
	}
	detail := truncate(jobDetail(err), 2000)
	body := func(m map[string]any) string {
		b, _ := json.Marshal(m)
		return string(storedtext.JSON(b))
	}
	failed := body(map[string]any{"code": code, "detail": detail, "attempt": j.Attempt})
	var wait Wait
	if rj.waits != nil && !perm && !timedOut {
		wait = rj.waits(err)
	}
	// What the row became, as the statement says it.
	var became []string
	e := w.writeWithRetry(ctx, log, "fail", func() (e error) {
		if wait.Reason != "" {
			became, e = qs.WaitJob(ctx, q.WaitJobParams{
				WaitingError: body(map[string]any{"code": CodeWaiting, "reason": wait.Reason, "detail": detail}), FailedError: failed,
				AtMostSecs: wait.AtMost.Seconds(), TookSecs: took.Seconds(), Was: string(j.Error),
				HandOver: rj.handsOver, ID: j.ID, LockedBy: w.o.UID, Attempt: attempt,
			})
			return e
		}
		rows, e := qs.FailOrRetryJob(ctx, q.FailOrRetryJobParams{Error: failed, Permanent: perm, HandOver: rj.handsOver, ID: j.ID, LockedBy: w.o.UID, Attempt: attempt})
		if len(rows) > 0 {
			became = []string{rows[0].Outcome}
		}
		return e
	})
	switch {
	case e != nil:
		log.Error("job failure not written after retries; giving up, the lease will expire", "error", e, "cause", err)
		return OutcomeFailed
	case len(became) == 0:
		log.Warn("job attempt failed after the lease was lost; the failure is not written", "error", err)
		return OutcomeLost
	case became[0] == OutcomeWaited:
		log.Warn("job attempt failed for a reason outside the job; the job waits and the attempt does not count", "reason", wait.Reason, "error", err)
		return OutcomeWaited
	case became[0] == StateQueued || became[0] == OutcomeRetried:
		log.Warn("job attempt failed; it will run again after the backoff", "error", err)
		return OutcomeRetried
	case became[0] == OutcomeCancelled:
		log.Info("job cancelled as asked; its run had failed meanwhile", "error", err)
		return OutcomeCancelled
	}
	log.Error("job failed", "error", err, "outcome", became[0])
	return OutcomeFailed
}

// jobDetail is what a failed job tells the readers of GET /api/v1/system/jobs/{id} (Q-STOR-193): the error's text as its producer
// wrote it, except that the first *errs.Error in the chain, wherever it is, shows its code and its detail, which are written for a
// caller, and never its operation or its cause, which can hold a database's text. A wrapper's own words before it stay. The whole
// chain goes to the log. The text passes the log scrubber (R-OPS-013) here, where every job kind's error is written, so that a URL
// with user information, a signed address's query or a Quader token that a handler left in its error never reaches the stored row
// that the job API and the UI show.
func jobDetail(err error) string { return observability.Scrub(CallerDetail(err)) }

// CallerDetail is the text of err with the first *errs.Error in its chain reduced to its code and detail. A job that stores an error's
// text itself, for readers who are no administrators, stores this one.
func CallerDetail(err error) string {
	full := err.Error()
	var e *errs.Error
	if !errors.As(err, &e) {
		return full
	}
	safe := e.Code
	if e.Detail != "" {
		safe += ": " + e.Detail
	}
	raw := e.Error()
	if raw == safe {
		return full
	}
	if i := strings.Index(full, raw); i >= 0 {
		return full[:i] + safe + full[i+len(raw):]
	}
	// A wrapper that reworded the error's text: nothing of it can be shown without risking the cause.
	return safe
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// heartbeatLoop extends the leases of the jobs this worker runs with one
// statement per jobs.heartbeat_interval, on the control connection (R-ARCH-016).
// A listed job the statement no longer returns was lost; one in state cancelling
// was cancelled. A failing extension cancels a handler only once its lease could
// have run out.
func (w *Worker) heartbeatLoop() {
	defer w.loops.Done()
	t := time.NewTicker(w.o.Config.HeartbeatInterval)
	defer t.Stop()
	for {
		select {
		case <-w.root.Done():
			return
		case <-t.C:
		}
		w.heartbeat()
	}
}

// heartbeat extends and judges exactly the runs it snapshots under w.mu: a job
// claimed while the statement is in flight is not in the snapshot, so it is
// neither extended nor judged lost by this beat, and a row this worker holds
// without running it (a claim whose result never arrived) is never extended: it
// expires and the reaper returns it.
func (w *Worker) heartbeat() {
	w.mu.Lock()
	snap := make(map[string]*runningJob, len(w.running))
	ids := make([]string, 0, len(w.running))
	attempts := make([]int32, 0, len(w.running))
	for id, rj := range w.running {
		snap[id] = rj
		ids = append(ids, id)
		attempts = append(attempts, int32(rj.job.Attempt)) //nolint:gosec // attempts are small
	}
	w.mu.Unlock()
	if len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(w.root, w.callTimeout())
	defer cancel()
	sent := time.Now()
	rows, err := q.New(w.o.Control).HeartbeatJobs(ctx, q.HeartbeatJobsParams{
		LockedBy: w.o.UID, LeaseSecs: w.o.Config.LeaseDuration.Seconds(), Ids: ids, Attempts: attempts,
	})
	w.mu.Lock()
	defer w.mu.Unlock()
	// A run that settled while the statement ran, or was replaced by a new
	// claim of the same job, is not judged by this answer.
	current := func(id string, rj *runningJob) bool { return w.running[id] == rj }
	if err != nil {
		if w.root.Err() != nil {
			return
		}
		w.log.Warn("job heartbeat failed", "error", err)
		for id, rj := range snap {
			if current(id, rj) && time.Until(rj.validUntil) < w.o.Config.HeartbeatInterval {
				rj.cancel(ErrLeaseLost)
			}
		}
		return
	}
	owned := make(map[string]string, len(rows))
	for _, r := range rows {
		owned[r.ID.String()] = r.State
	}
	for id, rj := range snap {
		if !current(id, rj) {
			continue
		}
		state, ok := owned[id]
		switch {
		case !ok:
			rj.cancel(ErrLeaseLost)
		case state == StateCancelling:
			rj.cancel(ErrCancelRequested)
		default:
			rj.validUntil = sent.Add(w.o.Config.LeaseDuration)
		}
	}
}

// runCount counts the attempts that run; the channel idleCh returns is closed while none runs (R-ARCH-024). A sync.WaitGroup
// cannot hold this count: a claim that was in flight when the drain began starts its job while Settle or Quiesce may be returning
// from Wait, and a WaitGroup refuses an Add from zero during that return with a panic ("WaitGroup is reused before previous Wait
// has returned", Test and Release 45300439644, area vulnimage).
type runCount struct {
	mu   sync.Mutex
	n    int
	idle chan struct{}
}

// add books one more running attempt.
func (c *runCount) add() {
	c.mu.Lock()
	if c.n == 0 {
		c.idle = make(chan struct{})
	}
	c.n++
	c.mu.Unlock()
}

// done books the end of a running attempt.
func (c *runCount) done() {
	c.mu.Lock()
	c.n--
	if c.n == 0 {
		close(c.idle)
	}
	c.mu.Unlock()
}

// idleCh returns a channel that is closed once no attempt runs: at once when none runs now.
func (c *runCount) idleCh() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n == 0 {
		ch := make(chan struct{})
		close(ch)
		return ch
	}
	return c.idle
}
