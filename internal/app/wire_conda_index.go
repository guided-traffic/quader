package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	condadata "github.com/guided-traffic/quader/internal/formatdata/conda"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	condaformat "github.com/guided-traffic/quader/internal/formats/conda"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/repository"
)

// The built classic index of a Conda repository (formats/conda.md R-CONDA-018): the job conda-index, whose handler builds through the
// format's code (condaformat.RunIndex) and reads the members through the repository model (condaBuildSource), and the binding of the data
// port's queue and blob store.

// bindCondaBuilds gives the Conda data port the queue its requests enqueue the builds in, the blob store the builds go to and
// conda.virtual_index_interval. A process without a queue (the restore's) enqueues no build.
func (a *App) bindCondaBuilds(in infra, ports map[formats.ID]any) {
	st, ok := ports[condaformat.ID].(*condadata.Store)
	if !ok {
		return
	}
	b := condadata.Builds{Interval: a.cfg.Conda.VirtualIndexInterval}
	if in.queue != nil {
		b.Jobs = in.queue
	}
	if in.blobs != nil {
		b.Blobs = in.blobs
	}
	st.BindBuilds(b)
}

// boundCondaIndexes tells the Conda format how large an index the rendition cache of the budget keeps, so that it holds no filtered index the
// cache would drop (formats/conda.md Q-CONDA-78090).
func boundCondaIndexes(budget int64) {
	if f, ok := formats.Lookup(string(condaformat.ID)); ok {
		if conda, ok := f.(*condaformat.Format); ok {
			conda.SetKeptIndex(int(formathost.LargestRendition(budget)))
		}
	}
}

// startCondaIndex builds the handler of the job conda-index on a replica that claims jobs; the kind is registered earlier, with a handler
// that finds this one when a run starts.
func (a *App) startCondaIndex(ports map[formats.ID]any) {
	st, ok := ports[condaformat.ID].(*condadata.Store)
	if !ok {
		return
	}
	src := condaBuildSource{a: a}
	interval := a.cfg.Conda.VirtualIndexInterval
	a.condaIndex.set(func(ctx context.Context, run *jobs.Run) error {
		var args condadata.IndexJobArgs
		if err := json.Unmarshal(run.Args, &args); err != nil {
			return jobs.Permanent(fmt.Errorf("conda-index: the arguments do not read: %w", err))
		}
		id, err := strconv.ParseInt(run.TargetKey, 10, 64)
		if err != nil {
			return jobs.Permanent(fmt.Errorf("conda-index: the target %q is no repository id", run.TargetKey))
		}
		return condaformat.RunIndex(ctx, st, src, id, args.Subdirs, args.Reindex, interval)
	})
}

// condaBuildSource reads a Conda repository for a build from the repository model: the members and the claims of stored configuration,
// never of a caller (formats/conda.md Q-CONDA-56).
type condaBuildSource struct{ a *App }

var _ condaformat.BuildSource = condaBuildSource{}

// BuildRepository implements [condaformat.BuildSource]: a virtual repository's members are those R-REPO-019 routes the subdir's shard
// index to (its patterns, the pin rules and claims of a request without a name), of its own members the local and remote ones that are
// switched on and active, as a request's view takes them.
func (s condaBuildSource) BuildRepository(ctx context.Context, id int64, subdir string) (condaformat.BuildRepo, bool, error) {
	rd := part[repositoryArea](s.a.parts).reader
	if rd == nil {
		return condaformat.BuildRepo{}, false, fmt.Errorf("conda: this replica has no repository reader")
	}
	repo, err := rd.ByID(ctx, id)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
			return condaformat.BuildRepo{}, false, nil
		}
		return condaformat.BuildRepo{}, false, err
	}
	if repo.Format != string(condaformat.ID) {
		return condaformat.BuildRepo{}, false, nil
	}
	out := condaformat.BuildRepo{Ref: condaRef(repo), Serving: repo.Serving, Rules: repo.Delivery()}
	if repo.Class != repository.Virtual || subdir == "" {
		return out, true, nil
	}
	routing := part[virtualArea](s.a.parts).routing
	if routing == nil {
		return condaformat.BuildRepo{}, false, fmt.Errorf("conda: this replica has no routing for virtual repositories")
	}
	route, err := routing.Route(ctx, repo, repository.RouteRequest{Path: subdir + "/" + condaformat.FileShardIndex})
	if err != nil {
		return condaformat.BuildRepo{}, false, err
	}
	out.Admitted, out.Nested, out.Rules = route.Admitted, condaformat.NestedServing(&formats.Request{Repo: &repo}), nil
	own := map[string]repository.Repository{}
	for _, m := range repo.Members() {
		own[m.Name.String()] = m
	}
	byID := map[int64]repository.Repository{}
	for _, m := range route.Members {
		d, ok := own[m.Name.String()]
		if !ok || d.Disabled || string(d.Lifecycle) != "active" || (m.Class != repository.Local && m.Class != repository.Remote) {
			continue
		}
		byID[m.NumericID()] = m
		out.Members = append(out.Members, condaformat.BuildMember{Ref: condaRef(m), Serving: m.Serving, Rules: m.Delivery()})
	}
	out.KeepsPackage = func(ctx context.Context, member formats.RepoRef, name string) (bool, error) {
		m, ok := byID[member.ID]
		if !ok {
			return true, nil
		}
		return routing.KeepsPackage(ctx, repo, m, name)
	}
	return out, true, nil
}

func condaRef(r repository.Repository) formats.RepoRef {
	return formats.RepoRef{ID: r.NumericID(), Name: r.Name, Class: r.Class, Format: formats.ID(r.Format)}
}
