package repository

import (
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// The repositories of R-REPO-018's acceptance: npm-all (1) lists npm-team (2), a virtual repository over npm-team-local (3), and
// npm-remote (4).
func acceptanceGraph() memberGraph {
	return memberGraph{
		1: {{id: 2, key: "npm-team", virtual: true}, {id: 4, key: "npm-remote"}},
		2: {{id: 3, key: "npm-team-local"}},
	}
}

func TestR_REPO_018_TheEffectiveMembersAreTheDepthFirstExpansionWithTheirChain(t *testing.T) {
	t.Run("R-REPO-018 npm-team-local through npm-team, then npm-remote", func(t *testing.T) {
		got := acceptanceGraph().expand(1)
		want := []EffectiveMember{{Key: "npm-team-local", Chain: []string{"npm-team"}}, {Key: "npm-remote", Chain: []string{}}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("expand = %+v, want %+v", got, want)
		}
	})
	t.Run("R-REPO-018 a repository reached twice is kept at its first occurrence", func(t *testing.T) {
		g := memberGraph{
			1: {{id: 4, key: "npm-remote"}, {id: 2, key: "npm-team", virtual: true}, {id: 5, key: "npm-deep", virtual: true}},
			2: {{id: 3, key: "npm-team-local"}, {id: 4, key: "npm-remote"}},
			5: {{id: 2, key: "npm-team", virtual: true}, {id: 6, key: "npm-last"}},
		}
		got := g.expand(1)
		want := []EffectiveMember{
			{Key: "npm-remote", Chain: []string{}},
			{Key: "npm-team-local", Chain: []string{"npm-team"}},
			{Key: "npm-last", Chain: []string{"npm-deep"}},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("expand = %+v, want %+v", got, want)
		}
	})
	t.Run("R-REPO-018 a stored cycle ends the walk instead of looping", func(t *testing.T) {
		g := memberGraph{1: {{id: 2, key: "b", virtual: true}}, 2: {{id: 1, key: "a", virtual: true}, {id: 3, key: "leaf"}}}
		if got := g.expand(1); len(got) != 1 || got[0].Key != "leaf" {
			t.Fatalf("expand = %+v", got)
		}
	})
	t.Run("R-REPO-018 a virtual repository without members has an empty list, not null", func(t *testing.T) {
		if got := (memberGraph{}).expand(9); got == nil || len(got) != 0 {
			t.Fatalf("expand = %#v", got)
		}
	})
}

func TestR_REPO_018_AMemberListThatClosesACycleOrNestsTooDeepIsRefused(t *testing.T) {
	codes := func(fs []nestingFault) map[int]string {
		out := map[int]string{}
		for _, f := range fs {
			out[f.index] = f.code
		}
		return out
	}
	t.Run("R-REPO-018 npm-team listing npm-all closes a cycle", func(t *testing.T) {
		// The save of npm-team (2) with npm-all (1) among its members: npm-all reaches npm-team.
		n := nesting{self: 2, below: acceptanceGraph(), max: 5}
		got := codes(n.check([]memberEdge{{id: 3, key: "npm-team-local"}, {id: 1, key: "npm-all", virtual: true}}))
		if !reflect.DeepEqual(got, map[int]string{1: errs.CodeVirtualCycle}) {
			t.Fatalf("faults %v", got)
		}
	})
	t.Run("R-REPO-018 a cycle through a third virtual repository is found", func(t *testing.T) {
		below := memberGraph{7: {{id: 8, key: "c", virtual: true}}, 8: {{id: 2, key: "self", virtual: true}}}
		n := nesting{self: 2, below: below, max: 5}
		if got := codes(n.check([]memberEdge{{id: 7, key: "b", virtual: true}})); got[0] != errs.CodeVirtualCycle {
			t.Fatalf("faults %v", got)
		}
	})
	t.Run("R-REPO-018 a create closes no cycle and counts itself", func(t *testing.T) {
		n := nesting{below: acceptanceGraph(), max: 3}
		if got := n.check([]memberEdge{{id: 1, key: "npm-all", virtual: true}}); len(got) != 0 {
			t.Fatalf("a new virtual repository over npm-all nests three deep: %v", got)
		}
		n.max = 2
		if got := codes(n.check([]memberEdge{{id: 1, key: "npm-all", virtual: true}})); got[0] != errs.CodeVirtualTooDeep {
			t.Fatalf("faults %v at a depth of 2", got)
		}
	})
	t.Run("R-REPO-018 the chains above the saved repository count", func(t *testing.T) {
		// top (10) lists mid (11), mid lists self (12); self takes npm-team (2), which holds one more level: 3 above + 1 below.
		parents := map[int64][]int64{12: {11}, 11: {10}}
		n := nesting{self: 12, below: acceptanceGraph(), parents: parents, max: 4}
		if got := n.check([]memberEdge{{id: 2, key: "npm-team", virtual: true}}); len(got) != 0 {
			t.Fatalf("four virtual repositories inside each other at a depth of 4: %v", got)
		}
		n.max = 3
		if got := codes(n.check([]memberEdge{{id: 4, key: "npm-remote"}, {id: 2, key: "npm-team", virtual: true}})); !reflect.DeepEqual(got, map[int]string{1: errs.CodeVirtualTooDeep}) {
			t.Fatalf("faults %v", got)
		}
	})
	t.Run("R-REPO-018 a depth of 1 lets no virtual repository be a member, and a list without one is never refused", func(t *testing.T) {
		n := nesting{self: 12, below: acceptanceGraph(), parents: map[int64][]int64{12: {11}, 11: {10}}, max: 1}
		if got := codes(n.check([]memberEdge{{id: 2, key: "npm-team", virtual: true}})); got[0] != errs.CodeVirtualTooDeep {
			t.Fatalf("faults %v", got)
		}
		if got := n.check([]memberEdge{{id: 3, key: "npm-team-local"}, {id: 4, key: "npm-remote"}}); len(got) != 0 {
			t.Fatalf("local and remote members: %v", got)
		}
	})
}

func TestR_REPO_018_AWriteIgnoresTheEffectiveMembersItIsSent(t *testing.T) {
	d, err := DecodeDocument([]byte(`{"key":"all","class":"virtual","format":"npm","virtual":{"members":["a"],"effectiveMembers":[{"key":"x","chain":["y"]}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if d.Virtual.EffectiveMembers == nil || len(d.Virtual.EffectiveMembers) != 0 {
		t.Fatalf("effectiveMembers of a write = %#v, want empty", d.Virtual.EffectiveMembers)
	}
}
