package app

import (
	"context"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	rubygemsdata "github.com/guided-traffic/quader/internal/formatdata/rubygems"
	"github.com/guided-traffic/quader/internal/formats"
	rubygemsformat "github.com/guided-traffic/quader/internal/formats/rubygems"
	"github.com/guided-traffic/quader/internal/jobs"
)

// The built index of a RubyGems repository (formats/rubygems.md R-GEMS-020): the job rubygems-index, whose handler builds through the
// format's code (rubygemsformat.RunIndex) and reads the repository through the repository model (rubygemsBuildSource), and the binding of
// the data port's queue and blob store.

// bindRubyGemsBuilds gives the RubyGems data port the queue its requests enqueue the builds in, the blob store the builds go to and
// rubygems.virtual_index_interval. A process without a queue (the restore's) enqueues no build.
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
	src := rubygemsBuildSource{a: a}
	interval := a.cfg.RubyGems.VirtualIndexInterval
	a.rubygemsIndex.set(func(ctx context.Context, run *jobs.Run) error {
		id, args, err := indexjob.Target(run)
		if err != nil {
			return err
		}
		return rubygemsformat.RunIndex(ctx, st, src, id, args.Full, interval, time.Now())
	})
}

// rubygemsBuildSource reads a RubyGems repository for a build from the repository model: its members, settings and claims of stored
// configuration, never of a caller.
type rubygemsBuildSource struct{ a *App }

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
