package app

import (
	"context"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
)

// The checksum files beside a stored file (storage.md R-STOR-010, docs/developer/files.md): the generic layer answers and checks
// them through the item store, which keeps a checksum file uploaded before its file for storage.sidecars.pending_ttl. The task
// sidecar-sweep removes what waited longer.

// registerSidecarJobs registers the task sidecar-sweep with its kind: queue maintenance, exclusive, mutating (none is queued in the
// read-only maintenance mode). The handler finds the item store at run time; a replica without one removes nothing.
func (a *App) registerSidecarJobs(r *jobs.Registry) {
	r.RegisterKind(items.SidecarSweepTask, jobs.KindSpec{
		Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 3,
		Handler: func(ctx context.Context, run *jobs.Run) error {
			s, ok := a.itemStore.get()
			if !ok {
				return nil
			}
			n, err := s.SweepPendingSidecars(ctx, a.cfg.Storage.Sidecars.PendingTTL)
			if err != nil {
				return err
			}
			return run.SetResult(map[string]int64{"removed": n})
		},
	})
	spec := jobs.TaskSpec{Schedule: items.SidecarSweepSchedule, Mutating: true}
	if c, ok := a.cfg.Maintenance.Tasks[items.SidecarSweepTask]; ok && c.Schedule != "" {
		spec.Schedule, spec.Disabled = c.Schedule, !c.Enabled
	}
	r.RegisterTask(items.SidecarSweepTask, spec)
}
