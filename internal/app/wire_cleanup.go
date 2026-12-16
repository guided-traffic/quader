package app

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/cleanup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/repository"
)

// The cleanup rules (storage.md R-STOR-037 to R-STOR-042, docs/developer/cleanup.md): the engine over PostgreSQL, built at its first use
// in every role (a web replica answers the API and queues runs, a worker runs them); the job cleanup-run on the queue default, one
// attempt; the task cleanup-dispatch on the queue dispatch (Q-ARCH-1106). The engine removes through the item store, which the files
// area builds later, and asks the formats through the contract's optional VersionLiner and CleanupProtector (W82-B) and their view
// adapters, and reads the modules of a repository whose setting names a layout through formats.ModuleLayouter.

// cleanupState is the App's part of the engine, built once.
type cleanupState struct {
	cleanupOnce sync.Once
	cleanupSvc  *cleanup.Service
	cleanupErr  error
}

// cleanupEngine returns the engine of the process.
func (a *App) cleanupEngine() (*cleanup.Service, error) {
	a.cleanupOnce.Do(func() { a.cleanupSvc, a.cleanupErr = a.buildCleanup() })
	return a.cleanupSvc, a.cleanupErr
}

func (a *App) buildCleanup() (*cleanup.Service, error) {
	db := a.database()
	repos := a.Repositories()
	if db == nil || repos == nil {
		return nil, errors.New("app: the cleanup rules need the database and the repository snapshot")
	}
	o := cleanup.Options{
		Runner: db, Recorder: a.auditRecorder(), Repos: repos, Formats: cleanupFormats{a}, Log: a.log.With("component", "cleanup"),
		Remover: func() cleanup.Remover {
			if s, ok := a.itemStore.get(); ok {
				return s
			}
			return nil
		},
		Jobs:     a.cleanupJobs,
		Settings: func() config.Cleanup { return a.cfg.Cleanup },
	}
	if a.tele != nil {
		m := a.tele.metrics
		runs := m.NewCounterVec("quader_cleanup_runs_total", "Cleanup runs that ended, by their status (storage.md R-STOR-042).", "outcome")
		removed := m.NewCounterVec("quader_cleanup_versions_removed_total", "Versions (or files) cleanup runs removed (R-STOR-040).").WithLabelValues()
		freed := m.NewCounterVec("quader_cleanup_bytes_freed_total", "Logical bytes of content no other item held that cleanup runs removed; collection frees them after storage.gc.grace_period (R-STOR-042).").WithLabelValues()
		marked := m.NewGaugeVec("quader_cleanup_versions_marked", "Versions (or files) cleanup rules hold marked for a scheduled deletion, as the last dispatch counted them (R-STOR-041).").WithLabelValues()
		o.Metrics = cleanup.Metrics{
			RunFinished: func(status string) { runs.WithLabelValues(status).Inc() },
			Removed: func(n int, b int64) {
				removed.Add(float64(n))
				freed.Add(float64(b))
			},
			Marked: func(n int64) { marked.Set(float64(n)) },
		}
	}
	return cleanup.New(o)
}

// cleanupFormats answers the engine's questions about the formats: the catalog's facts, the format contract's optional
// formats.VersionLiner and formats.CleanupProtector (package W82-B) and the view adapters' Withheld.
type cleanupFormats struct{ a *App }

func (f cleanupFormats) Known(format string) bool {
	_, ok := catalog.Default().Lookup(format)
	return ok
}

func (f cleanupFormats) Versioned(format string) bool {
	e, ok := catalog.Default().Lookup(format)
	return ok && e.PackageNames
}

func (f cleanupFormats) For(format string) cleanup.Format {
	caps := formats.CapabilitiesFor(formats.ID(format))
	ports := part[formatPortsArea](f.a.parts)
	out := cleanupFormat{liner: caps.VersionLine, protector: caps.CleanupProtector, modules: caps.ModuleLayout}
	if ports.bindings != nil {
		out.ports = ports.bindings
	}
	if ports.views != nil {
		if v, ok := ports.views.For(format); ok {
			out.withheld = v.Withheld
		}
	}
	return out
}

// cleanupFormat is one format's part, each piece absent where the format has none.
type cleanupFormat struct {
	liner     formats.VersionLiner
	protector formats.CleanupProtector
	ports     formats.DataPorts
	withheld  func(ctx context.Context, repos []string) ([]int64, error)
	modules   formats.ModuleLayouter
}

// Modules is the layout of modules the repository's setting names (formats.ModuleLayouter, formats/generic.md R-GENERIC-012), nil for
// none.
func (f cleanupFormat) Modules(repo repository.Repository) cleanup.Modules {
	if f.modules == nil {
		return nil
	}
	return f.modules.ModuleLayout(repo.Config) // a nil layout converts to a nil Modules
}

// Lines answers the contract's refusal (formats.NoVersionLine) for a format without release lines.
func (f cleanupFormat) Lines() (bool, string) {
	if f.liner == nil {
		return false, formats.NoVersionLine
	}
	return true, ""
}

func (f cleanupFormat) VersionLine(version string) (major, minor, patch, line string, ok bool) {
	if f.liner == nil {
		return "", "", "", "", false
	}
	return f.liner.VersionLine(version)
}

// Protected is, of the named packages, every version the format names at least one protection of (a dist-tag, the newest of a suite, a
// ref), by package, with the protections as the run's reasons (Q-STOR-790), ordered by kind and detail so a report reads the same each
// run; one call of the format for all of them (Q-STOR-829).
func (f cleanupFormat) Protected(ctx context.Context, repo repository.Repository, names []string) (map[string]map[string][]cleanup.Reason, error) {
	if f.protector == nil || f.ports == nil || len(names) == 0 {
		return nil, nil
	}
	ref := formats.RepoRef{ID: repo.NumericID(), Name: repo.Name, Class: repo.Class, Format: formats.ID(repo.Format)}
	got, err := f.protector.CleanupProtected(ctx, f.ports, ref, names)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string][]cleanup.Reason, len(got))
	for name, versions := range got {
		for v, ps := range versions {
			if len(ps) == 0 {
				continue
			}
			rs := make([]cleanup.Reason, len(ps))
			for i, p := range ps {
				rs[i] = cleanup.Reason{Kind: p.Kind, Detail: p.Detail}
			}
			slices.SortFunc(rs, func(a, b cleanup.Reason) int {
				return cmp.Or(strings.Compare(a.Kind, b.Kind), strings.Compare(a.Detail, b.Detail))
			})
			if out[name] == nil {
				out[name] = map[string][]cleanup.Reason{}
			}
			out[name][v] = slices.CompactFunc(rs, func(a, b cleanup.Reason) bool { return a == b })
		}
	}
	return out, nil
}

func (f cleanupFormat) Withheld(ctx context.Context, repo string) (map[int64]bool, error) {
	if f.withheld == nil {
		return nil, nil
	}
	ids, err := f.withheld(ctx, []string{repo})
	if err != nil {
		return nil, err
	}
	out := make(map[int64]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// registerCleanupJobs registers the kind cleanup-run (queue default, exclusive per run, one attempt: a lost worker fails the run) and
// the task cleanup-dispatch with its kind (queue dispatch, Q-ARCH-1106; exclusive, mutating: none is queued in the read-only maintenance
// mode).
func (a *App) registerCleanupJobs(r *jobs.Registry) {
	r.RegisterKind(cleanup.JobKind, jobs.KindSpec{DedupMode: jobs.Exclusive, MaxAttempts: 1, Handler: func(ctx context.Context, run *jobs.Run) error {
		svc, err := a.cleanupEngine()
		if err != nil {
			return err
		}
		return svc.RunJob(ctx, run)
	}})
	r.RegisterKind(cleanup.TaskDispatch, jobs.KindSpec{
		Queue: "dispatch", DedupMode: jobs.Exclusive, MaxAttempts: 1,
		Handler: func(ctx context.Context, run *jobs.Run) error {
			svc, err := a.cleanupEngine()
			if err != nil {
				return err
			}
			res, err := svc.Dispatch(ctx)
			if err != nil {
				return err
			}
			return run.SetResult(res)
		},
	})
	spec := jobs.TaskSpec{Schedule: cleanup.DispatchSchedule, Mutating: true}
	if c, ok := a.cfg.Maintenance.Tasks[cleanup.TaskDispatch]; ok && c.Schedule != "" {
		spec.Schedule, spec.Disabled = c.Schedule, !c.Enabled
	}
	r.RegisterTask(cleanup.TaskDispatch, spec)
}

// cleanupAPI is the services of the cleanup rules' operations; a process without the engine answers them with 503.
func (a *App) cleanupAPI() v1.CleanupServices {
	svc, err := a.cleanupEngine()
	if err != nil {
		a.log.Warn("the cleanup rules are not available; their operations answer 503", "error", err)
		return v1.CleanupServices{}
	}
	return v1.CleanupServices{Service: svc, Reader: a.Repositories()}
}

// cleanupJobs is the replica's job queue for the engine; nil on a replica without one (a nil *jobs.Queue in the interface would not be
// nil).
func (a *App) cleanupJobs() cleanup.Enqueuer {
	qu := a.Queue()
	if qu == nil {
		return nil
	}
	return qu
}
