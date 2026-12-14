package app

import (
	"context"
	"encoding/json"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/buildinfo"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/support"
)

// The support bundles (operations-and-observability.md R-OPS-027): the store on every role, the collector of this replica's part on
// every role that has a registry row, the trigger that hands it the changes of the area support, and the collection job and the task
// support-bundle-expiry where jobs are claimed.

// AreaSupport is the support bundles' store, collector, job and task.
const AreaSupport Area = "support"

// supportArea is what the management API's handlers of the support bundles take.
type supportArea struct{ store *support.Store }

// supportJobTimeout bounds one attempt of the collection job beyond support.collect_timeout: the cluster part's reads and the
// final state's write.
const supportJobTimeout = time.Minute

// wireSupport builds the store and this replica's collector, which every change of the area support reaches through a hook of the
// cache registry (the commit's own notice, Valkey's message, the poll), and a flush of the area makes it look for the bundles that
// still wait for its part. Where jobs are claimed it sets the collection job's runtime.
func (a *App) wireSupport(_ context.Context, in infra) (supportArea, error) {
	if err := requireInputs(AreaSupport, given("database", in.db), given("blob store", in.blobs)); err != nil {
		return supportArea{}, err
	}
	store, err := support.NewStore(support.StoreOptions{
		DB: in.db, Queue: in.queue, Changes: in.changes, Blobs: in.blobs, Recorder: in.rec,
		Support: a.cfg.Support, System: a.cfg.System, Installation: a.installationID,
	})
	if err != nil {
		return supportArea{}, err
	}
	log := a.log.With("component", "support")
	col, err := support.NewCollector(support.CollectorOptions{Store: store, Blobs: in.blobs, Sources: a.replicaSources(in), Log: log})
	if err != nil {
		return supportArea{}, err
	}
	if in.caches != nil {
		cache.Register(in.caches, "support_bundle_trigger", cache.Options[struct{}, struct{}]{
			MaxEntries: 1, SafetyTTL: time.Hour, Areas: []string{cluster.AreaSupport},
			OnChange: func(_ *cache.Cache[struct{}, struct{}], _ string, _ int, payload json.RawMessage) { col.Heard(payload) },
			OnFlush:  func(string) { col.Resync() },
		})
	}
	if in.queue != nil {
		a.supportJob.set(support.Collection{Store: store, Blobs: in.blobs, Sources: a.clusterSources(in), Log: log})
	}
	return supportArea{store: store}, a.startComponent(context.Background(), col)
}

// installationID is the installation's ID for a bundle's manifest; empty before this replica read system_state.
func (a *App) installationID(context.Context) string {
	if sf, ok := a.systemFacts(); ok {
		return sf.InstallationID
	}
	return ""
}

// replicaSources are what this replica's part holds: the ring buffer, the metrics, readiness, the pools and the Valkey client.
func (a *App) replicaSources(in infra) support.ReplicaSources {
	bi := buildinfo.Get()
	src := support.ReplicaSources{
		Name: a.id.Instance, Role: a.id.Role, Version: bi.Version, Revision: bi.Commit,
		Readiness: func(context.Context) (any, error) {
			snap := a.health.Snapshot()
			return map[string]any{"state": snap.State, "degraded": snap.Degraded, "checks": a.replicaChecks(snap.Checks)}, nil
		},
		Pools: func(context.Context) (any, error) { return in.db.Stats(), nil },
		Valkey: func(context.Context) (any, error) {
			return map[string]any{"view": a.valkeyView(), "errorsByKind": a.valkeyErrorsByKind()}, nil
		},
	}
	if a.tele.logging != nil && a.tele.logging.Ring() != nil {
		src.Logs = a.tele.logging.Ring().Records
	}
	if a.tele.metrics != nil {
		src.Metrics = a.tele.metrics.Registry()
	}
	return src
}

// valkeyErrorsByKind reads quader_valkey_errors_total of this replica by its label kind: the client's errors since its start.
func (a *App) valkeyErrorsByKind() map[string]float64 {
	out := map[string]float64{}
	if a.tele.metrics == nil {
		return out
	}
	families, err := a.tele.metrics.Registry().Gather()
	if err != nil {
		return out
	}
	for _, f := range families {
		if f.GetName() != "quader_valkey_errors_total" {
			continue
		}
		for _, m := range f.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "kind" {
					out[l.GetValue()] += m.GetCounter().GetValue()
				}
			}
		}
	}
	return out
}

// clusterSources are what the cluster part holds beyond the store's own reads: the system information, the effective configuration,
// the registry, the locks, the backup runs of the last 30 days and the tasks.
func (a *App) clusterSources(in infra) support.ClusterSources {
	return support.ClusterSources{
		SystemInfo: func(ctx context.Context) (any, error) { return configFacts{cfg: a.cfg, a: a}.Facts(ctx) },
		EffectiveConfig: func(context.Context) (any, error) {
			if a.o.Loaded == nil {
				return nil, support.Absent("this replica holds no loaded configuration")
			}
			return a.o.Loaded.Effective(), nil
		},
		Replicas: func(ctx context.Context) (any, error) { return replicaSource{a: a}.Replicas(ctx) },
		Locks: func(ctx context.Context) (any, error) {
			return cluster.LockSource{DB: in.db, Sys: a.cfg.System}.Locks(ctx, "")
		},
		BackupRuns: func(ctx context.Context) (any, error) {
			return backup.NewPGStore(in.db).List(ctx, backup.ListFilter{StartedFrom: time.Now().AddDate(0, 0, -30), Limit: 1000})
		},
		Tasks: func(context.Context) (any, error) {
			reg, err := a.jobRegistry()
			if err != nil {
				return nil, err
			}
			tasks, err := reg.ResolveTasks(a.cfg.Maintenance)
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, 0, len(tasks))
			for _, t := range tasks {
				out = append(out, map[string]any{
					"name": t.Name, "kind": t.Kind, "schedule": t.Schedule, "enabled": t.Enabled, "manualOnly": t.ManualOnly, "mutating": t.Mutating,
				})
			}
			return out, nil
		},
		Database: func(ctx context.Context) (any, error) { return in.db.SchemaState(ctx) },
	}
}

// registerSupportJobs registers the collection job and the task support-bundle-expiry (R-OPS-027, R-OPS-019): one collection per
// bundle, bounded by support.collect_timeout and a minute; the expiry daily, not mutating, because a bundle is no content and read-only
// maintenance mode lets bundles be made and deleted (R-OPS-024).
func (a *App) registerSupportJobs(r *jobs.Registry) {
	r.RegisterKind(support.CollectKind, jobs.KindSpec{
		Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 5, Timeout: a.cfg.Support.CollectTimeout + supportJobTimeout,
		Handler: a.supportJob.handler("the support bundles' collection", func(ctx context.Context, c support.Collection, run *jobs.Run) error {
			return c.Run(ctx, run)
		}),
	})
	r.RegisterKind(support.ExpiryTask, jobs.KindSpec{
		Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 3,
		Handler: a.supportJob.handler("the support bundles' expiry", func(ctx context.Context, c support.Collection, run *jobs.Run) error {
			return c.Expire(ctx, run)
		}),
	})
	task := jobs.TaskSpec{Schedule: support.ExpirySchedule}
	if c, ok := a.cfg.Maintenance.Tasks[support.ExpiryTask]; ok && c.Schedule != "" {
		task.Schedule, task.Disabled = c.Schedule, !c.Enabled
	}
	r.RegisterTask(support.ExpiryTask, task)
}

// supportBundlesAPI is the store behind the management API's support bundles; nil (503) on a replica without the area.
func (a *App) supportBundlesAPI() v1.SupportBundles {
	st := part[supportArea](a.parts).store
	if st == nil {
		return nil
	}
	return st
}
