package view

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// fillCurrent sets the state of the listed versions of a format whose client installs one version unless told another (Currenter,
// formats/cran.md R-CRAN-024, Q-CRAN-120), for a caller that asks for it:
//
//	copy in a local repository    ─▶ the highest version the caller reads there: current; every other: archived
//	copy in a remote repository   ─▶ the current entry of the upstream's index it stores: current; every other: no state
//	list narrowed to a virtual    ─▶ the copies of the member that answers it alone (answering)
//
// A version is current when one of its copies is. One statement for the local repositories and one call of the adapter per page.
func (s *Service) fillCurrent(ctx context.Context, sc Scope, a Adapter, format, name string, hs []q.PackageViewHoldersRow, withheld []int64,
	groupOf map[string]versionGroup, page []VersionSummary, f VersionFilter,
) error {
	c, ok := a.(Currenter)
	if !ok || !f.WithState || len(page) == 0 {
		return nil
	}
	held := make([]int64, len(hs))
	for i, h := range hs {
		held[i] = h.RepoID
	}
	current, ok, err := c.CurrentOf(ctx, name, remotesOf(sc, held, f))
	if err != nil || !ok {
		return err
	}
	if current == nil {
		current = map[int64]string{}
	}
	if err := s.addLocals(ctx, sc, a, format+"\x1f"+name, held, withheld, current); err != nil {
		return err
	}
	from := held
	if f.HasRepositories {
		from = answeringFilter(sc, f, held, current)
	}
	for i := range page {
		page[i].State, page[i].CurrentIn = currentState(sc.topo, groupOf[page[i].Version].rows, from, current)
	}
	return nil
}

// addLocals adds the current version of each local repository of held: the highest version of the package the caller reads there.
func (s *Service) addLocals(ctx context.Context, sc Scope, a Adapter, key string, held, withheld []int64, current map[int64]string) error {
	var locals []int64
	for _, id := range held {
		if class, _ := sc.topo.Class(id); class == repository.Local {
			locals = append(locals, id)
		}
	}
	if len(locals) == 0 {
		return nil
	}
	rows, err := s.latestCandidates(ctx, sc, []string{key}, withheld, true, locals)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if v, ok := current[r.RepoID]; !ok || a.Compare(r.Version, v) > 0 {
			current[r.RepoID] = r.Version
		}
	}
	return nil
}

// remotesOf are the remote repositories the caller reads whose index the list asks: those that hold the package, and the members of a
// virtual repository the list is narrowed to.
func remotesOf(sc Scope, held []int64, f VersionFilter) []Repo {
	out := []Repo{}
	for _, id := range sc.Repos() {
		if class, _ := sc.topo.Class(id); class == repository.Remote && (slices.Contains(held, id) || behindFilter(sc, f, id)) {
			out = append(out, Repo{ID: id, Name: sc.topo.Name(id), Class: class})
		}
	}
	return out
}

// behindFilter reports whether the repository is a member of a virtual one the caller reads and the list is narrowed to: its index may
// list the name before a member that holds it.
func behindFilter(sc Scope, f VersionFilter, id int64) bool {
	return slices.ContainsFunc(sc.topo.IDs(f.Repositories), func(v int64) bool {
		return sc.virtualReadable[v] && slices.Contains(sc.topo.Members(v), id)
	})
}

// answeringFilter are the repositories whose copies a request through each repository the list is narrowed to is answered from; a virtual
// repository the caller does not read stands for nothing, as in [Topology.ExpandFor].
func answeringFilter(sc Scope, f VersionFilter, held []int64, current map[int64]string) []int64 {
	var from []int64
	for _, id := range sc.topo.IDs(f.Repositories) {
		if class, _ := sc.topo.Class(id); class == repository.Virtual && !sc.virtualReadable[id] {
			continue
		}
		if m, ok := answering(sc.topo, id, held, sc.Repos(), current); ok {
			from = append(from, m)
		}
	}
	return from
}

// answering is the repository whose copies a request for the package through id is answered from: a local or a remote repository
// itself, and of a virtual one the member that gives it the name (formats/cran.md R-CRAN-020): the first local member that holds it,
// whose claim keeps the remotes away from the name (R-REPO-023), else the first remote member whose index lists it or that holds it.
// Only members the caller reads count; ok is false where none answers.
func answering(topo Topology, id int64, held, readable []int64, current map[int64]string) (int64, bool) {
	if class, _ := topo.Class(id); class != repository.Virtual {
		return id, true
	}
	first := func(class repository.Class) (int64, bool) {
		for _, m := range topo.Members(id) {
			if c, _ := topo.Class(m); c != class || !slices.Contains(readable, m) {
				continue
			}
			if _, lists := current[m]; lists || class == repository.Remote && slices.Contains(held, m) {
				return m, true
			}
		}
		return 0, false
	}
	if m, ok := first(repository.Local); ok {
		return m, true
	}
	return first(repository.Remote)
}

// currentState is the state of a version from its copies in the repositories of from: current, archived, or "" for none; with current,
// the repositories whose copy is current, so that a page whose current versions differ names whose each is (Q-UI-2576, H-4660).
func currentState(topo Topology, rows []q.PackageViewVersionsRow, from []int64, current map[int64]string) (string, []qname.Repo) {
	state := ""
	var in []qname.Repo
	for _, r := range rows {
		if !slices.Contains(from, r.RepoID) {
			continue
		}
		if v, ok := current[r.RepoID]; ok && v == r.Version {
			if n := topo.Name(r.RepoID); !slices.Contains(in, n) {
				in = append(in, n)
			}
			continue
		}
		if class, _ := topo.Class(r.RepoID); class == repository.Local {
			state = StateArchived
		}
	}
	if in != nil {
		return StateCurrent, in
	}
	return state, nil
}
