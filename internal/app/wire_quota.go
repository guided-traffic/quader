package app

import (
	"context"
	"sync"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/quota"
)

// The storage quotas (storage.md R-STOR-029, docs/developer/quota.md): one service per process, built at its first use; the request
// host of the formats and /files/ admit a client's upload with it, the API reads and writes a project's quota with it, and the task
// quota-watch (queue maintenance, every minute) records the transitions to and from a quota. The hosts whose writes are the product's
// own (a mirror's, the attestations', the management host) get none.

type quotaState struct {
	quotaOnce sync.Once
	quotaSvc  *quota.Service
}

// quotaService returns the process's quota service, nil on a process without the database (which then admits every upload).
func (a *App) quotaService() *quota.Service {
	a.quotaOnce.Do(func() {
		db := a.database()
		if db == nil {
			return
		}
		o := quota.Options{DB: db, Audit: a.auditRecorder(), Log: a.log.With("component", "quota")}
		if m := part[blobArea](a.parts).metrics; m != nil {
			o.Rejected = m.UploadRejected
		}
		a.quotaSvc = quota.New(o)
	})
	return a.quotaSvc
}

// registerQuotaJobs registers the task quota-watch with its kind (queue maintenance, exclusive, mutating: none is queued in the
// read-only maintenance mode).
func (a *App) registerQuotaJobs(r *jobs.Registry) {
	r.RegisterKind(quota.TaskWatch, jobs.KindSpec{
		Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 1,
		Handler: func(ctx context.Context, run *jobs.Run) error {
			svc := a.quotaService()
			if svc == nil {
				return nil
			}
			res, err := svc.Watch(ctx)
			if err != nil {
				return err
			}
			return run.SetResult(res)
		},
	})
	spec := jobs.TaskSpec{Schedule: quota.WatchSchedule, Mutating: true}
	if c, ok := a.cfg.Maintenance.Tasks[quota.TaskWatch]; ok && c.Schedule != "" {
		spec.Schedule, spec.Disabled = c.Schedule, !c.Enabled
	}
	r.RegisterTask(quota.TaskWatch, spec)
}
