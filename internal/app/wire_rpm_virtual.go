package app

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/guided-traffic/quader/internal/errs"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
	rpmformat "github.com/guided-traffic/quader/internal/formats/rpm"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// rpmVirtualRepos reads a virtual RPM repository from the repository model for the build of its metadata (formats/rpm.md R-RPM-019,
// R-RPM-021). The members and the packages they may serve are those of stored configuration, never of a caller.
type rpmVirtualRepos struct {
	indexSource
	st *rpmdata.Store
}

var _ rpmdata.VirtualRepos = rpmVirtualRepos{}

func (r rpmVirtualRepos) repo(ctx context.Context, id int64) (repository.Repository, bool, error) {
	rd := part[repositoryArea](r.a.parts).reader
	if rd == nil {
		return repository.Repository{}, false, nil
	}
	repo, err := rd.ByID(ctx, id)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
			return repository.Repository{}, false, nil
		}
		return repository.Repository{}, false, err
	}
	if repo.Format != string(rpmformat.ID) || repo.Class != repository.Virtual {
		return repository.Repository{}, false, nil
	}
	return repo, true, nil
}

// Virtual implements [rpmdata.VirtualRepos].
func (r rpmVirtualRepos) Virtual(ctx context.Context, id int64) (rpmdata.VirtualRepo, bool, error) {
	repo, ok, err := r.repo(ctx, id)
	if err != nil || !ok {
		return rpmdata.VirtualRepo{}, false, err
	}
	routing := part[virtualArea](r.a.parts).routing
	if routing == nil {
		return rpmdata.VirtualRepo{}, false, fmt.Errorf("rpm: this replica has no routing for virtual repositories")
	}
	route, err := routing.Route(ctx, repo, repository.RouteRequest{})
	if err != nil {
		return rpmdata.VirtualRepo{}, false, err
	}
	out := rpmdata.VirtualRepo{
		Ref:   items.RepoRef{ID: repo.NumericID(), Name: repo.Name, Class: string(repo.Class), Format: repo.Format},
		Paths: rpmformat.SettingsOf(repo.Config).Paths, Fingerprint: virtualState(repo, route.Members),
	}
	for _, m := range route.Members {
		vm := rpmdata.VirtualMember{
			ID: m.NumericID(), Key: m.Name.Key, Name: repository.MemberRef(repo.Name.Project, m.Name), Class: string(m.Class),
			Ref: items.RepoRef{ID: m.NumericID(), Name: m.Name, Class: string(m.Class), Format: m.Format},
		}
		if _, ok := m.Remote(); ok {
			// The merge leaves out the packages a remote member's delivery rules refuse (remote-curation.md R-CUR-001).
			vm.Delivery = m.Delivery()
		}
		out.Members = append(out.Members, vm)
	}
	return out, true, nil
}

// Allowed implements [rpmdata.VirtualRepos]: the members that serve a package name, by their full names.
func (r rpmVirtualRepos) Allowed(ctx context.Context, id int64, name string) (map[string]bool, error) {
	repo, ok, err := r.repo(ctx, id)
	if err != nil || !ok {
		return nil, err
	}
	route, err := part[virtualArea](r.a.parts).routing.Route(ctx, repo, repository.RouteRequest{Name: name})
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	if !route.Admitted {
		return out, nil
	}
	for _, m := range route.Members {
		out[repository.MemberRef(repo.Name.Project, m.Name)] = true
	}
	return out, nil
}

// rpmMemberFiles reads the generated metadata files of a local member through the item store.
type rpmMemberFiles struct{ a *App }

var _ rpmdata.MemberFiles = rpmMemberFiles{}

// Open implements [rpmdata.MemberFiles].
func (m rpmMemberFiles) Open(ctx context.Context, repo items.RepoRef, path string) (io.ReadCloser, bool, error) {
	s, ok := m.a.itemStore.get()
	if !ok {
		return nil, false, fmt.Errorf("rpm: this replica has no item store")
	}
	it, found, err := s.Live(ctx, repo, path)
	if err != nil || !found {
		return nil, false, err
	}
	rc, err := s.Open(ctx, it, nil)
	if err != nil {
		return nil, false, err
	}
	return rc, true, nil
}

// rpmClaimsHook registers once per process that a change of an RPM repository's claims enqueues the build of the virtual repositories
// that list it, a change of a global claim the build of every virtual RPM repository (R-REPO-023, formats/rpm.md R-RPM-019): a claim
// decides which member a name comes from. It follows the data port of the replica composed last, as rpmRepositoryHook does.
var rpmClaimsHook sync.Once

func bindRPMClaimsHook() {
	rpmClaimsHook.Do(func() {
		repository.RegisterClaimsChangedHook(string(rpmformat.ID), func(ctx context.Context, tx meta.Tx, repo repository.CreatedRepo, global bool) error {
			return enqueueRPMVirtuals(ctx, tx, repo.ID, global)
		})
	})
}

// enqueueRPMVirtuals enqueues in tx the builds of the virtual RPM repositories over a repository, or of every one, through the data port of
// the replica composed last.
func enqueueRPMVirtuals(ctx context.Context, tx meta.Tx, repoID int64, all bool) error {
	st := rpmHook.store.Load()
	if st == nil {
		return fmt.Errorf("formats: the RPM data port is not composed")
	}
	return st.EnqueueVirtualBuilds(ctx, tx, repoID, all)
}
