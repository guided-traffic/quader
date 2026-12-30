package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// The wiring of the stored grades (api-and-ui.md Q-UI-373, docs/developer/vulnerabilities.md): the job vuln-grade, and what wakes it.
// The triggers of migration 00194 append the package rows whose grade may have changed to package_grade_due in the writing
// transaction; what is written here only wakes the job, so a lost wake-up delays a grade and loses none.

// gradeWakeDelay is how long a wake-up waits before the job runs, and how often one replica wakes it at most: the writes of a burst
// (a push of many tags, an import's batches) are graded by one run.
const gradeWakeDelay = 5 * time.Second

// gradeWaker wakes vuln-grade after a transaction that wrote what a stored grade follows, at most once per gradeWakeDelay per replica.
type gradeWaker struct {
	db      meta.Runner
	queue   *jobs.Queue
	log     *slog.Logger
	formats []string
	enabled bool
	// now and after are the clock and the timer; a test replaces them.
	now   func() time.Time
	after func(d time.Duration, f func())

	mu   sync.Mutex
	next time.Time
	// owed is true while a commit that came within gradeWakeDelay of the last enqueue waits for the enqueue at next.
	owed bool
}

// gradeWakeKey marks a transaction whose commit wakes the job already.
type gradeWakeKey struct{}

// newGradeWaker returns the waker of the replica; nil without a job queue. formats are the formats the scanning grades, every package of
// which is due after an import.
func newGradeWaker(db meta.Runner, queue *jobs.Queue, log *slog.Logger, formats []string, enabled bool) *gradeWaker {
	if queue == nil {
		return nil
	}
	return &gradeWaker{
		db: db, queue: queue, log: log, formats: formats, enabled: enabled, now: time.Now,
		after: func(d time.Duration, f func()) { time.AfterFunc(d, f) },
	}
}

// poke wakes the job once tx has committed.
func (w *gradeWaker) poke(tx meta.Tx) {
	if w == nil || tx == nil || tx.Value(gradeWakeKey{}) != nil {
		return
	}
	tx.SetValue(gradeWakeKey{}, true)
	tx.After(w.fire)
}

// fire enqueues the job in a transaction of its own, at most once per gradeWakeDelay. A commit within the delay is owed one enqueue at
// its end rather than none: the job that waits may have been enqueued earlier, by another replica or by the job itself, and have read
// the due pairs before this commit wrote its own (Q-ARCH-1391).
func (w *gradeWaker) fire() {
	now := w.now()
	w.mu.Lock()
	if now.Before(w.next) {
		if !w.owed {
			w.owed = true
			w.after(w.next.Sub(now), w.fireOwed)
		}
		w.mu.Unlock()
		return
	}
	w.next = now.Add(gradeWakeDelay)
	w.mu.Unlock()
	w.wake(gradeWakeDelay)
}

// fireOwed is the enqueue owed to the commits that came within the delay; they waited for it already, so the job runs at once.
func (w *gradeWaker) fireOwed() {
	w.mu.Lock()
	w.owed = false
	w.next = w.now().Add(gradeWakeDelay)
	w.mu.Unlock()
	w.wake(0)
}

func (w *gradeWaker) wake(delay time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := w.db.InTx(ctx, func(tx meta.Tx) error { return w.enqueue(ctx, tx, delay) }); err != nil {
		w.mu.Lock()
		w.next = time.Time{}
		w.mu.Unlock()
		w.log.Warn("waking the job that stores the packages' grades failed; the next write wakes it", "error", err)
	}
}

func (w *gradeWaker) enqueue(ctx context.Context, tx meta.Tx, delay time.Duration) error {
	_, err := w.queue.Enqueue(ctx, tx, jobs.EnqueueSpec{Kind: vuln.KindGrade, DedupKey: vuln.DedupGrade, Delay: delay})
	return err
}

// markDue makes every package of the graded formats due, of one repository when repoID is not 0, and wakes the job: after an advisory
// import and after a repository's rescan, whose evaluation can change a grade without writing a finding.
func (w *gradeWaker) markDue(ctx context.Context, repoID int64) error {
	if w == nil || !w.enabled {
		return nil
	}
	return w.db.InTx(ctx, func(tx meta.Tx) error {
		if _, err := store.MarkGradesDue(ctx, tx, w.formats, repoID); err != nil {
			return err
		}
		return w.enqueue(ctx, tx, gradeWakeDelay)
	})
}

// gradedFormats are the formats of the ecosystems the scanning evaluates.
func gradedFormats() []string {
	var out []string
	for _, e := range vulnEcosystems() {
		out = append(out, e.Formats...)
	}
	return out
}

// runtimeGradedFormats are the graded formats whose versions declare a runtime (R-VULN-038): their stored grades follow the end of life
// of the runtimes (R-VULN-056).
func runtimeGradedFormats() []string {
	var out []string
	for _, f := range gradedFormats() {
		if len(runtimes.ProductsOf(f)) > 0 {
			out = append(out, f)
		}
	}
	return out
}

// gradesFollow returns the hook of a write of findings (R-VULN-054) that also wakes vuln-grade.
func gradesFollow(changed func(tx meta.Tx, repoID int64), w *gradeWaker) func(tx meta.Tx, repoID int64) {
	if w == nil {
		return changed
	}
	return func(tx meta.Tx, repoID int64) {
		if changed != nil {
			changed(tx, repoID)
		}
		w.poke(tx)
	}
}

// gradeHooks wraps the storage hooks: a commit or a removal of a version wakes vuln-grade, since the newest version of its package
// may be another (the trigger of package_versions appended the package).
type gradeHooks struct {
	inner items.Hooks
	w     *gradeWaker
}

var (
	_ items.Hooks     = (*gradeHooks)(nil)
	_ items.CopyHooks = (*gradeHooks)(nil)
	_ items.Restorer  = (*gradeHooks)(nil)
)

// OnCommit implements [items.Hooks].
func (h *gradeHooks) OnCommit(ctx context.Context, tx meta.Tx, e items.CommitEvent) error {
	if err := h.inner.OnCommit(ctx, tx, e); err != nil {
		return err
	}
	h.w.poke(tx)
	return nil
}

// OnItemsRemoved implements [items.Hooks].
func (h *gradeHooks) OnItemsRemoved(ctx context.Context, tx meta.Tx, e items.RemovedEvent) error {
	if err := h.inner.OnItemsRemoved(ctx, tx, e); err != nil {
		return err
	}
	h.w.poke(tx)
	return nil
}

// VersionClosure implements [items.CopyHooks] by handing the call to the wrapped hooks.
func (h *gradeHooks) VersionClosure(ctx context.Context, repo items.RepoRef, v items.CopyVersionKey) ([]items.ClosurePath, bool, error) {
	return items.CopyHooksOf(h.inner).VersionClosure(ctx, repo, v)
}

// KeptByMove implements [items.CopyHooks]: the wrapped hooks' answer; a move's removal is the source format's to decide.
func (h *gradeHooks) KeptByMove(ctx context.Context, tx meta.Tx, repo items.RepoRef, paths []string) ([]string, error) {
	return items.CopyHooksOf(h.inner).KeptByMove(ctx, tx, repo, paths)
}

// OnItemsRestored implements [items.Restorer] by handing the call to the wrapped hooks.
func (h *gradeHooks) OnItemsRestored(ctx context.Context, tx meta.Tx, e items.RestoredEvent) error {
	return items.RestorerOf(h.inner).OnItemsRestored(ctx, tx, e)
}

// OnItemsCopied implements [items.CopyHooks]: a copy gives the target a version as a commit does, so it wakes vuln-grade too.
func (h *gradeHooks) OnItemsCopied(ctx context.Context, tx meta.Tx, e items.CopiedEvent) error {
	if err := items.CopyHooksOf(h.inner).OnItemsCopied(ctx, tx, e); err != nil {
		return err
	}
	h.w.poke(tx)
	return nil
}

// LockRemoval implements [items.RemovalLocker] by handing the call to the wrapped hooks when they implement it.
func (h *gradeHooks) LockRemoval(ctx context.Context, tx meta.Tx, repo items.RepoRef, paths []string) error {
	if l, ok := h.inner.(items.RemovalLocker); ok {
		return l.LockRemoval(ctx, tx, repo, paths)
	}
	return nil
}

// LockPackages implements [items.PackagesLocker] by handing the call to the wrapped hooks when they implement it.
func (h *gradeHooks) LockPackages(ctx context.Context, tx meta.Tx, repo items.RepoRef, paths []string) (func(context.Context) error, error) {
	return items.LockPackagesOf(ctx, h.inner, tx, repo, paths)
}

// registerVulnGradeJob registers vuln-grade. The handler finds the report and the read model at run time, on a replica that serves the
// management API or claims jobs (wireVulnAPI, wirePackagesAPI); pairs appended while it ran wake it again.
func (a *App) registerVulnGradeJob(r *jobs.Registry) {
	r.RegisterKind(vuln.KindGrade, jobs.KindSpec{
		Queue: vuln.QueueDefault, DedupMode: jobs.Coalesce, MaxAttempts: 3,
		Handler: func(ctx context.Context, run *jobs.Run) error {
			rep := part[vulnAPIArea](a.parts).services.Report
			pv := part[packagesAPIArea](a.parts).services.View
			if rep == nil || pv == nil {
				return run.SetResult(map[string]string{"skipped": "the report and the read model are not served on this replica"})
			}
			left, err := rep.RunGrades(ctx, run, pv)
			if err != nil || !left {
				return err
			}
			w := part[vulnArea](a.parts).grades
			if w == nil {
				return nil
			}
			return w.db.InTx(ctx, func(tx meta.Tx) error { return w.enqueue(ctx, tx, gradeWakeDelay) })
		},
	})
}

// rescanRepository reads the repository of a vuln-rescan's arguments; 0 when they name none.
func rescanRepository(args json.RawMessage) int64 {
	var ra vuln.RescanArgs
	if json.Unmarshal(args, &ra) != nil {
		return 0
	}
	return ra.RepositoryID
}
