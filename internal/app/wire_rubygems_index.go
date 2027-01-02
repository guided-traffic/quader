package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	rubygemsdata "github.com/guided-traffic/quader/internal/formatdata/rubygems"
	"github.com/guided-traffic/quader/internal/formats"
	rubygemsformat "github.com/guided-traffic/quader/internal/formats/rubygems"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// The built index of a RubyGems repository (formats/rubygems.md R-GEMS-020): the job rubygems-index, whose handler builds through the
// format's code (rubygemsformat.RunIndex) and reads the repository through the repository model (rubygemsBuildSource), the binding of
// the data port's queue and blob store, and the hooks that ask for a build when a repository is created or its settings, delivery rules
// or claims change (Q-GEMS-19940).

// bindRubyGemsBuilds gives the RubyGems data port the queue its changes and requests enqueue the builds in, the blob store the builds go
// to and rubygems.virtual_index_interval. A process without a queue (the restore's) enqueues no build.
func (a *App) bindRubyGemsBuilds(in infra, ports map[formats.ID]any) {
	st, ok := ports[rubygemsformat.ID].(*rubygemsdata.Store)
	if !ok {
		return
	}
	b := rubygemsdata.Builds{Interval: a.cfg.RubyGems.VirtualIndexInterval}
	if in.queue != nil {
		b.Jobs = in.queue
	}
	if in.blobs != nil {
		b.Blobs = in.blobs
	}
	st.BindBuilds(b)
}

// startRubyGemsIndex builds the handler of the job rubygems-index on a replica that claims jobs; the kind is registered earlier, with a
// handler that finds this one when a run starts. A reindex's job (indexjob.Args Full) rewrites the build whole (R-REPO-016).
func (a *App) startRubyGemsIndex(ports map[formats.ID]any) {
	st, ok := ports[rubygemsformat.ID].(*rubygemsdata.Store)
	if !ok {
		return
	}
	a.rubygemsIndex.set(func(ctx context.Context, run *jobs.Run) error {
		id, args, err := indexjob.Target(run)
		if err != nil {
			return err
		}
		return rubygemsformat.RunIndex(ctx, st, rubygemsBuildSource{indexSource: indexSource{a}, jobID: run.ID}, id, args.Full, time.Now())
	})
}

// rubygemsBuildSource reads a RubyGems repository for a build from the repository model: its members, settings and claims of stored
// configuration, never of a caller. jobID is the run's, which a fetch from a member's upstream is logged and counted with.
type rubygemsBuildSource struct {
	indexSource
	jobID string
}

var _ rubygemsformat.BuildSource = rubygemsBuildSource{}

// BuildRepository implements [rubygemsformat.BuildSource]; a virtual repository's KeepsPackage is the routing's: the claims, the pin rules
// and the patterns of the virtual repository for a member and a name (R-REPO-019 to R-REPO-023).
func (s rubygemsBuildSource) BuildRepository(ctx context.Context, id int64) (rubygemsformat.BuildRepo, bool, error) {
	rd := part[repositoryArea](s.a.parts).reader
	if rd == nil {
		return rubygemsformat.BuildRepo{}, false, fmt.Errorf("rubygems: this replica has no repository reader")
	}
	repo, err := rd.ByID(ctx, id)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
			return rubygemsformat.BuildRepo{}, false, nil
		}
		return rubygemsformat.BuildRepo{}, false, err
	}
	if repo.Format != string(rubygemsformat.ID) {
		return rubygemsformat.BuildRepo{}, false, nil
	}
	out := rubygemsformat.BuildRepoOf(&formats.Request{Repo: &repo})
	out.Fetch = func(ctx context.Context, member formats.RepoRef) error {
		up, err := debBackground{s.a}.Upstream(ctx, member.ID, s.jobID)
		if err != nil {
			return err
		}
		_, _, err = up.Document(ctx, rubygemsformat.VersionsPath, "")
		return err
	}
	if repo.Class != formats.Virtual {
		return out, true, nil
	}
	routing := part[virtualArea](s.a.parts).routing
	if routing == nil {
		return rubygemsformat.BuildRepo{}, false, fmt.Errorf("rubygems: this replica has no routing for virtual repositories")
	}
	members := repo.Members()
	out.KeepsPackage = func(ctx context.Context, member formats.RepoRef, name string) (bool, error) {
		for i := range members {
			if members[i].NumericID() == member.ID {
				return routing.KeepsPackage(ctx, repo, members[i], name)
			}
		}
		return true, nil
	}
	return out, true, nil
}

// rubygemsHook holds the RubyGems data port the process's hooks take a repository's change through, registered once like debHook and
// following the port of the replica composed last.
var rubygemsHook struct {
	once  sync.Once
	store atomic.Pointer[rubygemsdata.Store]
}

// rubygemsHookStore is the port the hooks use.
func rubygemsHookStore() (*rubygemsdata.Store, error) {
	st := rubygemsHook.store.Load()
	if st == nil {
		return nil, errors.New("formats: the RubyGems data port is not composed")
	}
	return st, nil
}

// bindRubyGemsHooks makes the hooks of a new repository and of changed claims follow a data port. A new virtual repository's first
// build runs at once, and so does a new remote's, which finds nothing to do where the remote has no delivery rules (R-GEMS-020). A change
// of a member's claims enqueues the builds of the virtual repositories that contain it, a change of a global claim those of every one
// (R-REPO-023): a claim decides which member a name comes from.
func bindRubyGemsHooks(s *rubygemsdata.Store) {
	rubygemsHook.store.Store(s)
	rubygemsHook.once.Do(func() {
		repository.RegisterCreateHook(string(rubygemsformat.ID), func(ctx context.Context, tx meta.Tx, repo repository.CreatedRepo, class string) error {
			if class == string(repository.Local) {
				return nil
			}
			st, err := rubygemsHookStore()
			if err != nil {
				return err
			}
			return st.EnqueueBuild(ctx, tx, repo.ID)
		})
		repository.RegisterClaimsChangedHook(string(rubygemsformat.ID), func(ctx context.Context, tx meta.Tx, repo repository.CreatedRepo, global bool) error {
			st, err := rubygemsHookStore()
			if err != nil {
				return err
			}
			if global {
				return st.EnqueueVirtuals(ctx, tx)
			}
			return st.EnqueueAbove(ctx, tx, repo.ID)
		})
	})
}

// bindMigrationRubyGemsHooks is bindMigrationRPMHooks for RubyGems (R-GEMS-020). It registers no hook of a new repository: a preset the
// reconcile creates is switched off and listed by no virtual repository, so nothing reads a build of it.
func bindMigrationRubyGemsHooks(db meta.Runner) error {
	if rubygemsHook.store.Load() != nil {
		return nil
	}
	s, err := rubygemsdata.New(rubygemsdata.Options{DB: db})
	if err != nil {
		return fmt.Errorf("formats: the RubyGems hook of the migration: %w", err)
	}
	s.BindBuilds(rubygemsdata.Builds{Jobs: jobs.DeclaredQueue{}})
	rubygemsHook.store.CompareAndSwap(nil, s)
	return nil
}

// rubygemsRepositoryHook enqueues the builds a change of a RubyGems repository's settings calls for, in its transaction: its own, for a
// virtual repository (its members, pin rules, patterns) and a remote (its delivery mode), and those of the virtual repositories that
// contain it; none for a change that leaves what the repository serves (repository.ServingChanged).
type rubygemsRepositoryHook struct{}

var _ repository.Hooks = rubygemsRepositoryHook{}

// OnUpdated implements [repository.Hooks].
func (rubygemsRepositoryHook) OnUpdated(ctx context.Context, tx meta.Tx, _ repository.Caller, before, after repository.Repository) error {
	if after.Format != string(rubygemsformat.ID) || !repository.ServingChanged(before, after) {
		return nil
	}
	return rubygemsChanged(ctx, tx, after.NumericID(), after.Class != repository.Local)
}

// OnDelete implements [repository.Hooks]: a repository's build goes with it by its foreign key.
func (rubygemsRepositoryHook) OnDelete(context.Context, meta.Tx, repository.Caller, repository.Repository) error {
	return nil
}

// rubygemsChanged enqueues in tx the builds a changed repository is part of, its own where own is set.
func rubygemsChanged(ctx context.Context, tx meta.Tx, repoID int64, own bool) error {
	st, err := rubygemsHookStore()
	if err != nil {
		return err
	}
	if own {
		if err := st.EnqueueBuild(ctx, tx, repoID); err != nil {
			return err
		}
	}
	return st.EnqueueAbove(ctx, tx, repoID)
}
