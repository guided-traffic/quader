package view

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_UI_190_AMemberTheTopologyDoesNotHoldStandsForNothing: a view built on a part of the snapshot (the main area's, without the
// registries of the project upstream that are off, api-and-ui.md Q-UI-2396) shows none of a left-out member's rows through the
// virtual repository either: the virtual repository's members and the member's containers name only what the topology holds.
// Microseconds, no database.
func TestR_UI_190_AMemberTheTopologyDoesNotHoldStandsForNothing(t *testing.T) {
	a, remote := repoOf("npm-a", repository.Local), repoOf("npm-remote", repository.Remote)
	outer := repository.Assemble(repoOf("npm-outer", repository.Virtual), []repository.Repository{a, remote}, nil, 0)
	whole := NewTopology([]repository.Repository{a, remote, outer})
	if got := whole.Members(idOf(whole, "npm-outer")); len(got) != 2 {
		t.Fatalf("the whole topology's members %v, want both", got)
	}
	part := NewTopology([]repository.Repository{a, outer})
	if got, want := part.Members(idOf(part, "npm-outer")), idsOf(part, "npm-a"); !slices.Equal(got, want) {
		t.Errorf("members %v, want only npm-a", got)
	}
	if got, want := part.Expand(idsOf(part, "npm-outer")), idsOf(part, "npm-a"); !slices.Equal(got, want) {
		t.Errorf("the virtual repository stands for %v, want only npm-a", got)
	}
	if got := part.Containers(3); len(got) != 0 { // npm-remote's ID
		t.Errorf("the left-out member is contained in %v", got)
	}
}
