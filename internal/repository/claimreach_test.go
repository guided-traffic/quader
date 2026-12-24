package repository

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// R-VULN-010, R-REPO-023: a claim of scope members reaches the local repositories that are effective members of one virtual repository
// of the format with its own, nested ones included; a virtual repository of the files protocol, which routes by no claim, joins none.
func TestR_VULN_010_TheReachOfAClaimIsASharedVirtualRepositoryOfTheFormat(t *testing.T) {
	const (
		teamA, teamB, other, alone, inner, outer, files int64 = 1, 2, 3, 4, 10, 11, 12
	)
	rows := []q.Repository{}
	snap := &snapshot{keys: map[int64]qname.Repo{}, byName: map[qname.Repo]Repository{}}
	add := func(id int64, key string, class Class, format string) {
		rows = append(rows, q.Repository{ID: id, Class: string(class), Format: format})
		snap.keys[id], snap.byName[rn(key)] = rn(key), Repository{Name: rn(key), Class: class, Format: format}
	}
	add(teamA, "team-a", Local, "npm")
	add(teamB, "team-b", Local, "npm")
	add(other, "other", Local, "npm")
	add(alone, "alone", Local, "npm")
	add(inner, "inner", Virtual, "npm")
	add(outer, "outer", Virtual, "npm")
	add(files, "files", Virtual, "generic")
	rel := func(ids ...int64) *virtualRel {
		v := &virtualRel{}
		for _, id := range ids {
			v.members = append(v.members, relRef{id: id})
		}
		return v
	}
	snap.memberships = membershipsOf(map[int64]*virtualRel{inner: rel(teamA), outer: rel(teamB, inner), files: rel(teamA, other)}, rows)
	for _, c := range []struct {
		a, b int64
		want bool
	}{
		{teamA, teamB, true},
		{teamB, teamA, true}, // through the nested one
		{teamA, other, false},
		{other, teamA, false}, // only the files protocol's
		{teamA, alone, false},
		{alone, teamA, false},
		{teamA, 99, false}, // a repository the snapshot does not hold
	} {
		if got := snap.sharesVirtual("npm", c.a, c.b); got != c.want {
			t.Errorf("sharesVirtual(%d, %d) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

// R-VULN-010: a change of the members of a virtual repository evaluates the claims of every local member again, of those that stay as
// well: a repository that joins brings its claims to them and comes under theirs. One that is alone there shares nothing.
func TestR_VULN_010_AMemberChangeReachesTheClaimsOfAllLocalMembers(t *testing.T) {
	const v, above int64 = 10, 11
	type groups = map[int64][]int64
	for what, c := range map[string]struct {
		before, after groups
		want          []int64
	}{
		"nothing changed":                {groups{v: {1, 2}}, groups{v: {1, 2}}, nil},
		"a first member":                 {nil, groups{v: {1}}, nil},
		"the last of one leaves":         {groups{v: {1}}, nil, nil},
		"a second member":                {groups{v: {1}}, groups{v: {1, 2}}, []int64{1, 2}},
		"one of three leaves":            {groups{v: {1, 2, 3}}, groups{v: {1, 3}}, []int64{1, 2, 3}},
		"one replaces another":           {groups{v: {1, 2}}, groups{v: {1, 3}}, []int64{1, 2, 3}},
		"alone here, joined further up":  {groups{above: {5, 6}}, groups{v: {1}, above: {1, 5, 6}}, []int64{1, 5, 6}},
		"the virtual repository is gone": {groups{v: {1, 2}, above: {1, 2, 5}}, groups{above: {5}}, []int64{1, 2, 5}},
	} {
		if got := reachChanged([]int64{v, above}, c.before, c.after); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", what, got, c.want)
		}
	}
}
