package app

import (
	"context"
	"sync"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/quota"
	"github.com/guided-traffic/quader/internal/repository"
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
		o := quota.Options{
			DB: db, Audit: a.auditRecorder(), Log: a.log.With("component", "quota"), CapacityBytes: a.cfg.Storage.StatedCapacity(),
			DeclaredWarnPercent: a.cfg.Storage.Capacity.WarnPercent, DeclaredLimitPercent: a.cfg.Storage.Capacity.LimitPercent,
		}
		if m := part[blobArea](a.parts).metrics; m != nil {
			o.Rejected = m.UploadRejected
		}
		a.quotaSvc = quota.New(o)
	})
	return a.quotaSvc
}

// registerCapacityGauge adds quader_storage_quota_used_ratio to the gauges read from PostgreSQL on every replica with the main pool.
func (a *App) registerCapacityGauge() {
	if a.sub.Shell || !a.sub.MainPool {
		return
	}
	a.tele.metrics.DBGauges().Add(quota.GaugeSource(a.quotaService))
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

// backgroundBounds are the storage bounds of a remote's background additions (storage.md R-STOR-029, repositories-and-proxy.md
// R-REPO-052, remote-curation.md R-CUR-010, R-CUR-027) over the quota service: the repository's quota (none on a remote), the
// project's, and the capacity guard's warning level, named by the mirror's bound kinds.
type backgroundBounds struct{ svc *quota.Service }

// Bound implements mirror.StorageBounds.
func (b backgroundBounds) Bound(ctx context.Context, repo repository.Repository, size int64) (string, int64, int64, error) {
	r, err := b.svc.Background(ctx, repository.QuotaTarget(repo), size)
	return boundKind(r.Scope), r.Used, r.Limit, err
}

// boundKind names a quota's scope as the bound of a background addition: a quota, or the capacity; "" for none.
func boundKind(s quota.Scope) string {
	switch s {
	case "":
		return ""
	case quota.ScopeSystem:
		return mirror.BoundCapacity
	}
	return mirror.BoundQuota
}
