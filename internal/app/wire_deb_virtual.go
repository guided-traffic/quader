package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// debVirtualRepos reads a virtual Debian repository from the repository model for the build of its indexes (R-DEB-025). The members and
// the packages they may serve are those of stored configuration, never of a caller (Q-DEB-19).
type debVirtualRepos struct {
	indexSource
	st *debdata.Store
}

var _ debdata.VirtualRepos = debVirtualRepos{}

func (r debVirtualRepos) repo(ctx context.Context, id int64) (repository.Repository, bool, error) {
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
	if repo.Format != string(debformat.ID) || repo.Class != repository.Virtual {
		return repository.Repository{}, false, nil
	}
	return repo, true, nil
}

func debSettings(config []byte) debformat.Settings {
	var doc struct {
		Deb json.RawMessage `json:"deb"`
	}
	_ = json.Unmarshal(config, &doc) // a document the service did not write yields the defaults
	return debformat.SettingsOf(doc.Deb)
}

// Virtual implements [debdata.VirtualRepos].
func (r debVirtualRepos) Virtual(ctx context.Context, id int64) (debdata.VirtualRepo, bool, error) {
	repo, ok, err := r.repo(ctx, id)
	if err != nil || !ok {
		return debdata.VirtualRepo{}, false, err
	}
	routing := part[virtualArea](r.a.parts).routing
	if routing == nil {
		return debdata.VirtualRepo{}, false, fmt.Errorf("deb: this replica has no routing for virtual repositories")
	}
	route, err := routing.Route(ctx, repo, repository.RouteRequest{})
	if err != nil {
		return debdata.VirtualRepo{}, false, err
	}
	set := debSettings(repo.Config)
	label := set.Label
	if label == "" {
		label = repo.Name.Key
	}
	archs := append([]string(nil), set.Architectures...)
	out := debdata.VirtualRepo{
		Ref:     items.RepoRef{ID: repo.NumericID(), Name: repo.Name, Class: string(repo.Class), Format: repo.Format},
		Project: repo.Name.Project, Key: repo.Name.Key,
		Settings: index.Settings{Origin: set.Origin, Label: label, Architectures: archs, XZ: containsString(set.Compression, "xz")},
		Suites:   set.Suites, Components: set.Components, Architectures: archs,
	}
	claims, err := r.st.ClaimsFingerprint(ctx)
	if err != nil {
		return debdata.VirtualRepo{}, false, err
	}
	out.Fingerprint = virtualState(repo, route.Members) + "|claims:" + claims
	for _, m := range route.Members {
		vm := debdata.VirtualMember{
			ID: m.NumericID(), Key: m.Name.Key, Name: repository.MemberRef(repo.Name.Project, m.Name), Class: string(m.Class),
			Ref: items.RepoRef{ID: m.NumericID(), Name: m.Name, Class: string(m.Class), Format: m.Format},
		}
		if _, ok := m.Remote(); ok {
			// The merge drops the rows a remote member's delivery rules refuse (R-DEB-036, Q-CUR-9).
			vm.Delivery = m.Delivery()
		}
		out.Members = append(out.Members, vm)
	}
	return out, true, nil
}

// Allowed implements [debdata.VirtualRepos]: the members that serve a package name, by their full names (debdata.VirtualMember.Name).
func (r debVirtualRepos) Allowed(ctx context.Context, id int64, name string) (map[string]bool, error) {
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

// debMemberIndexes reads the generated index files of a local member through the item store.
type debMemberIndexes struct{ a *App }

var _ debdata.MemberIndexes = debMemberIndexes{}

// Open implements [debdata.MemberIndexes].
func (m debMemberIndexes) Open(ctx context.Context, repo items.RepoRef, path string) (io.ReadCloser, bool, error) {
	s, ok := m.a.itemStore.get()
	if !ok {
		return nil, false, fmt.Errorf("deb: this replica has no item store")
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

// debRepositoryHook enqueues the builds a change of a repository calls for, in the transaction of the change and without delay
// (R-DEB-026): the change of a virtual repository (its members, pin rules or settings), and the change of a member, which can change what
// the virtual repositories that list it may merge (its patterns, its upstream keys); none that leaves what the repository serves
// (repository.ServingChanged). A virtual repository that contains the changed one
// through nested virtual repositories merges its effective members (R-REPO-018), so it is built as well. A local repository whose indexes
// the change alters is built after deb.index_delay (R-DEB-008). A remote that stops taking releases past their Valid-Until judges the dates
// of those it holds again, and a remote with keys that is enabled verifies those a run left unverified while the engine refused to read
// them (Q-DEB-91000).
type debRepositoryHook struct{}

var _ repository.Hooks = debRepositoryHook{}

// OnUpdated implements [repository.Hooks].
func (debRepositoryHook) OnUpdated(ctx context.Context, tx meta.Tx, _ repository.Caller, before, after repository.Repository) error {
	st := debHook.store.Load()
	if after.Format != string(debformat.ID) || st == nil {
		return nil
	}
	if after.Class == repository.Local && !sameIndexSettings(debSettings(before.Config), debSettings(after.Config)) {
		if err := st.IndexSettingsChanged(ctx, tx, after.NumericID()); err != nil {
			return err
		}
	}
	if after.Class == repository.Remote && debSettings(before.Config).AcceptExpiredReleases && !debSettings(after.Config).AcceptExpiredReleases {
		if err := st.EnqueueReleaseDates(ctx, tx, after.NumericID()); err != nil {
			return err
		}
	}
	if after.Class == repository.Remote && before.Disabled && !after.Disabled && debSettings(after.Config).Keys().Set() {
		if err := st.EnqueueBuild(ctx, tx, after.NumericID(), 0); err != nil {
			return err
		}
	}
	if !repository.ServingChanged(before, after) {
		return nil
	}
	if after.Class == repository.Virtual {
		if err := st.EnqueueBuild(ctx, tx, after.NumericID(), 0); err != nil {
			return err
		}
	}
	return st.EnqueueVirtualBuilds(ctx, tx, after.NumericID(), false)
}

// sameIndexSettings says that two documents of a local repository give the same indexes.
func sameIndexSettings(a, b debformat.Settings) bool {
	return slices.Equal(a.Architectures, b.Architectures) && slices.Equal(a.Compression, b.Compression) && a.Origin == b.Origin && a.Label == b.Label
}

// OnDelete implements [repository.Hooks]: the rows of the repository go with it.
func (debRepositoryHook) OnDelete(context.Context, meta.Tx, repository.Caller, repository.Repository) error {
	return nil
}
