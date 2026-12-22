package view

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// currentTopo is a virtual of the remote npm-remote, the local npm-a and the remote npm-secret, in this order.
func currentTopo() Topology {
	a, first, second := repoOf("npm-a", repository.Local), repoOf("npm-remote", repository.Remote), repoOf("npm-secret", repository.Remote)
	all := repository.Assemble(repoOf("npm-all", repository.Virtual), []repository.Repository{first, a, second}, nil, 0)
	return NewTopology([]repository.Repository{a, first, second, all})
}

// TestR_CRAN_024_AVirtualIsAnsweredByOneMember: a request through a virtual is answered from its local member that holds the package,
// also behind a remote in the order; without one from the first remote whose index lists it or that holds it; a member the caller does
// not read is not named, and a virtual no member answers names none. A physical repository answers itself (Q-CRAN-120). Values only.
func TestR_CRAN_024_AVirtualIsAnsweredByOneMember(t *testing.T) {
	topo := currentTopo()
	a, first, second := idOf(topo, "npm-a"), idOf(topo, "npm-remote"), idOf(topo, "npm-secret")
	all := []int64{a, first, second}
	for name, tc := range map[string]struct {
		id             int64
		held, readable []int64
		current        map[int64]string
		want           int64
	}{
		"the local that holds it":            {idOf(topo, "npm-all"), all, all, map[int64]string{a: "1.0.0", first: "3.0.0"}, a},
		"the first remote that lists it":     {idOf(topo, "npm-all"), []int64{second}, all, map[int64]string{first: "3.0.0", second: "2.0.0"}, first},
		"the remote that holds it unlisted":  {idOf(topo, "npm-all"), []int64{second}, all, map[int64]string{}, second},
		"a local the caller does not read":   {idOf(topo, "npm-all"), all, []int64{first, second}, map[int64]string{a: "1.0.0", second: "2.0.0"}, first},
		"no member":                          {idOf(topo, "npm-all"), nil, all, map[int64]string{}, 0},
		"a remote itself, whatever it lists": {second, []int64{second}, all, map[int64]string{first: "3.0.0"}, second},
	} {
		if got, ok := answering(topo, tc.id, tc.held, tc.readable, tc.current); got != tc.want || ok != (tc.want != 0) {
			t.Errorf("%s: answered by %d (%v), want %d", name, got, ok, tc.want)
		}
	}
}

// TestR_CRAN_024_AVersionsStateIsItsCopies: a local's highest version is current and its older one archived; a remote's is current where
// it is the version its index lists, and has no state otherwise, also where the remote stores no index; one current copy makes the
// version current, and a current version names the repositories whose copy is current, each once (Q-UI-2576, H-4660); a copy outside the
// repositories the list is about says nothing (Q-CRAN-120). Values only.
func TestR_CRAN_024_AVersionsStateIsItsCopies(t *testing.T) {
	topo := currentTopo()
	a, first, second := idOf(topo, "npm-a"), idOf(topo, "npm-remote"), idOf(topo, "npm-secret")
	current := map[int64]string{a: "1.2.0", first: "4.0.5", second: "1.2.0"}
	all := []int64{a, first, second}
	for name, tc := range map[string]struct {
		version string
		in      []int64
		from    []int64
		want    string
		wantIn  []string
	}{
		"a local's highest":                     {"1.2.0", []int64{a}, all, StateCurrent, []string{"it/npm-a"}},
		"a local's older one":                   {"1.1.0", []int64{a}, all, StateArchived, nil},
		"the entry of a remote's index":         {"4.0.5", []int64{first}, all, StateCurrent, []string{"it/npm-remote"}},
		"a remote's version its index left":     {"3.5.2", []int64{first}, all, "", nil},
		"a remote whose index lists another":    {"4.0.5", []int64{second}, all, "", nil},
		"current in a remote, older in a local": {"4.0.5", []int64{a, first}, all, StateCurrent, []string{"it/npm-remote"}},
		"left by a remote, older in a local":    {"1.0.0", []int64{first, a}, all, StateArchived, nil},
		"current in a local and in a remote":    {"1.2.0", []int64{a, second, a}, all, StateCurrent, []string{"it/npm-a", "it/npm-secret"}},
		"a copy the narrowed list is not about": {"4.0.5", []int64{first}, []int64{a}, "", nil},
	} {
		var rows []q.PackageViewVersionsRow
		for _, id := range tc.in {
			rows = append(rows, q.PackageViewVersionsRow{RepoID: id, Version: tc.version})
		}
		got, in := currentState(topo, rows, tc.from, current)
		var names []string
		for _, n := range in {
			names = append(names, n.String())
		}
		if got != tc.want || !slices.Equal(names, tc.wantIn) {
			t.Errorf("%s: state %q in %v, want %q in %v", name, got, names, tc.want, tc.wantIn)
		}
	}
}
