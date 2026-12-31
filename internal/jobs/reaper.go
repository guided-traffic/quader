package jobs

import (
	"context"
	"runtime/debug"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

const (
	reapBatch      = 100
	retentionBatch = 500
)

// reaperLoop runs on every worker replica, every jobs.schedule_tick (the
// reaper is part of the scheduler tick, R-HA-005, but needs no lease):
// expired running jobs go back to queued with backoff, or to failed once
// max_attempts is used up, whose kind is then told (KindSpec.Reaped), and finished jobs older than jobs.retention are
// deleted (R-ARCH-016). It is watched as jobs.reaper.
func (w *Worker) reaperLoop() {
	defer w.loops.Done()
	loop := cluster.WatchLoop(w.o.Watchdog, "jobs.reaper", w.o.WatchdogTimeout)
	defer loop.Stop()
	t := time.NewTicker(w.o.Config.ScheduleTick)
	defer t.Stop()
	for {
		w.reap()
		loop.Beat()
		select {
		case <-w.root.Done():
			return
		case <-t.C:
		}
	}
}

// Reap runs one reaper pass. The loop calls it; tests and the first start-up
// call it directly.
func (w *Worker) Reap(ctx context.Context) (reaped int, err error) {
	ctx, cancel := context.WithTimeout(ctx, w.callTimeout())
	defer cancel()
	rows, err := q.New(w.o.Main).ReapJobs(ctx, q.ReapJobsParams{Batch: reapBatch, HandOverKinds: w.o.Registry.handingOver()})
	if err != nil {
		return 0, err
	}
	for _, r := range rows {
		w.m.completed.WithLabelValues(r.Kind, OutcomeReaped).Inc()
		w.log.Warn("expired job reaped", "job", r.ID.String(), "kind", r.Kind, "state", r.State, "attempt", r.Attempt)
	}
	w.tellReaped(ctx, rows)
	return len(rows), nil
}

// tellReaped calls the hooks of the jobs that ended failed ([KindSpec.Reaped]), all of them within the rest of the pass.
func (w *Worker) tellReaped(ctx context.Context, rows []q.Job) {
	for _, r := range rows {
		spec, _ := w.o.Registry.Kind(r.Kind)
		if r.State != StateFailed || spec.Reaped == nil {
			continue
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					w.log.Error("the hook of a reaped job panicked", "job", r.ID.String(), "kind", r.Kind, "panic", p, "stack", string(debug.Stack()))
				}
			}()
			spec.Reaped(ctx, fromRow(r))
		}()
	}
}

func (w *Worker) reap() {
	if _, err := w.Reap(w.root); err != nil && w.root.Err() == nil {
		w.log.Warn("reaper failed", "error", err)
	}
	ctx, cancel := context.WithTimeout(w.root, w.callTimeout())
	defer cancel()
	n, err := q.New(w.o.Main).DeleteFinishedJobs(ctx, q.DeleteFinishedJobsParams{
		RetentionSecs: w.o.Config.Retention.Seconds(), Batch: retentionBatch,
	})
	if err != nil && w.root.Err() == nil {
		w.log.Warn("job retention failed", "error", err)
		return
	}
	if n > 0 {
		w.log.Debug("finished jobs deleted", "count", n)
	}
}
