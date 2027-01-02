package app

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/authz"
	_ "github.com/guided-traffic/quader/internal/formats/all" // registers every format (R-ARCH-010)
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
)

// wireRepository is the repository area: the snapshot reader and the service at
// step 8 of the bootstrap (docs/developer/architecture.md "Wiring order"). The
// delete hook records the rules a deletion takes with it (Q-EP-25), so the
// exposure area comes first.
func (a *App) wireRepository(_ context.Context, in infra, ex exposureArea) (repositoryArea, error) {
	if err := requireInputs(AreaRepository, given("exposure rule service", ex.rules)); err != nil {
		return repositoryArea{}, err
	}
	log := a.log.With("component", "repository")
	reader, err := repository.NewReader(repository.ReaderOptions{
		Runner: in.db, Catalog: catalog.Default(), Caches: in.caches, Poller: in.changes,
		SafetyTTL: a.cfg.Cache.SnapshotSafetyTTL, UnknownKeys: a.cfg.Cache.UnknownRepoKeys,
		LookupWait: a.cfg.Repositories.LookupWait, Log: log,
		// The metrics label cap follows the snapshot (R-OPS-007, Q-OPS-10).
		OnLoad: a.updateRepoLabels,
	})
	if err != nil {
		return repositoryArea{}, err
	}
	svc, err := repository.NewService(repository.Options{
		Runner: in.db, Catalog: catalog.Default(), Recorder: in.rec, Notifier: in.changes, Jobs: in.queue,
		DeleteBatch: a.cfg.Storage.Delete.BatchSize, Log: log, PublicAvailable: a.publicAvailable,
		MaxVirtualMembers: a.cfg.Repositories.MaxVirtualMembers, MaxVirtualDepth: a.cfg.Repositories.MaxVirtualDepth, BatchLimit: a.cfg.Repositories.BatchLimit, UpstreamAccounts: configuredAccounts(a.cfg),
		MalwareEnabled: a.cfg.Malware.Enabled, RequestCut: httpserver.BoundDeadline,
		// The evaluation's own key rule, so that a change of a claim queues what the evaluation matches (Q-VULN-32400).
		ClaimKeys: evaluate.NewClaimKeys(vulnEcosystems()),
		// The authorization area records authz.settings.changed in the transaction of an update
		// (R-AUTHZ-031) and endpoint.exposure.deleted for the rules a deletion takes with it (Q-EP-25);
		// the policy hook moves the epoch and the policy versions the deletion changes (R-AUTHZ-028);
		// the ownership hook removes the ownership rows of the deleted repository (wire_ownership.go).
		// The scanning's hook enqueues a vuln-rescan in the transaction of a change of a repository's scanning inputs (R-VULN-002).
		// The identity hook ends the repository's service accounts before the row goes (R-AUTH-046, wire_identity.go).
		// The sync hook moves the syncs' next runs forward when the interval is lowered (R-CUR-027, wire_remote_downloads.go).
		// The key hook gives a preset that signs what it serves its first key when it is switched on (Q-REPO-249560, wire_repokeys.go).
		Hooks: repository.MultiHooks(slices.Concat(
			[]repository.Hooks{authz.NewSettingsHook(in.rec), authz.NewExposureHook(ex.rules), authz.NewPolicyHook(in.changes), ownershipHook()},
			servingHooks(),
			[]repository.Hooks{evaluate.NewRepositoryHook(in.queue), repositoryAccountsHook(in), syncIntervalHook{}, presetKeyHook{}},
		)...),
	})
	if err != nil {
		return repositoryArea{}, err
	}
	a.repoSvc.set(svc)
	return repositoryArea{reader: reader, snapshot: reader, service: svc}, nil
}

// servingHooks are the repository hooks that queue the builds of what clients read, one per format that builds an index: a replica's
// service and the reconcile of quader migrate ([reconcileHooks]) run the same ones. Each follows its format's data port (debHook, rpmHook,
// rubygemsHook). RPM's also takes a change of a local repository's folder depth (formats/rpm.md R-RPM-002).
func servingHooks() []repository.Hooks {
	return []repository.Hooks{debRepositoryHook{}, rpmRepositoryHook{}, rubygemsRepositoryHook{}}
}

// updateRepoLabels hands the repositories of a rebuilt snapshot, in creation order, to the metrics label cap.
func (a *App) updateRepoLabels(repos []repository.Repository) {
	labels := make([]observability.RepoLabel, len(repos))
	for i, r := range repos {
		labels[i] = observability.RepoLabel{
			Name: r.Name.String(), Project: r.Name.Project, Key: r.Name.Key, Class: string(r.Class), Format: r.Format,
		}
	}
	a.tele.metrics.Repos().UpdateRepositories(labels)
}

// registerRepositoryJobs registers the deletion job of R-REPO-013 in the replica's
// job registry. The handler finds the service through a late value, because the
// registry is built (and frozen) before the repository area is wired; a job
// claimed before that is retried.
func (a *App) registerRepositoryJobs(r *jobs.Registry) {
	a.registerFilesJobs(r)
	r.Register(repository.DeleteKind,
		a.repoSvc.handler("repository service", func(ctx context.Context, svc *repository.Service, run *jobs.Run) error {
			return svc.RunDeleteJob(ctx, run)
		}))
	// The purge of a retired well-known repository, enqueued by the reconcile of quader migrate (R-REPO-067 step 5).
	r.Register(repository.UpstreamPurgeKind,
		a.repoSvc.handler("repository service", func(ctx context.Context, svc *repository.Service, run *jobs.Run) error {
			return svc.RunUpstreamPurgeJob(ctx, run.Args, run)
		}))
	// The names whose automatic claims a first publish set, enqueued by its pre-commit step (Q-VULN-401).
	r.RegisterKind(vuln.KindClaimedNames, jobs.KindSpec{
		Queue: vuln.QueueDefault, DedupMode: jobs.Exclusive,
		Handler: a.repoSvc.handler("repository service", func(ctx context.Context, svc *repository.Service, run *jobs.Run) error {
			return svc.RunClaimedNamesJob(ctx, run)
		}),
	})
}
