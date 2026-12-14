package view

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_API_029_AWikiMatchIsKeptOnlyWhereTheCallerMayReadTheWiki: of the versions a format found by their wiki text, the search keeps
// those whose wiki the caller may read, each asked in the repository whose row it is (a virtual repository's member), and ranks them
// below every other match without changing a match the format made by name or description (R-API-029, R-AUTHZ-034, Q-API-568).
// Milliseconds, no database.
func TestR_API_029_AWikiMatchIsKeptOnlyWhereTheCallerMayReadTheWiki(t *testing.T) {
	a, b := repoOf("npm-a", repository.Local), repoOf("npm-b", repository.Local)
	outer := repository.Assemble(repoOf("npm-outer", repository.Virtual), []repository.Repository{a, b}, nil, 0)
	topo := NewTopology([]repository.Repository{a, b, outer})
	var asked []string
	sc := Scope{topo: topo, wiki: func(repo qname.Repo, pkg, version string) bool {
		asked = append(asked, repo.Key+" "+pkg+" "+version)
		return repo.Key == "npm-a" && pkg == "x"
	}}
	found := []q.PackageViewVersionsByIDRow{
		{ID: 1, RepoID: idOf(topo, "npm-a"), Name: "x", Version: "1.0.0"},
		{ID: 2, RepoID: idOf(topo, "npm-b"), Name: "x", Version: "1.0.0"},
		{ID: 3, RepoID: idOf(topo, "npm-a"), Name: "y", Version: "2.0.0"},
	}
	if got := sc.wikiReadable(found); !slices.Equal(got, []int64{1}) {
		t.Errorf("kept %v, want the one version whose wiki the caller may read", got)
	}
	if want := []string{"npm-a x 1.0.0", "npm-b x 1.0.0", "npm-a y 2.0.0"}; !slices.Equal(asked, want) {
		t.Errorf("asked %v, want each version in the member repository whose row it is: %v", asked, want)
	}
	if got := (Scope{topo: topo}).wikiReadable(found); len(got) != 0 {
		t.Errorf("a scope without the wiki question kept %v", got)
	}

	ids, ranks := withWiki([]int64{5, 6}, []int32{10, 0}, []int64{6, 7})
	if !slices.Equal(ids, []int64{5, 6, 7}) || !slices.Equal(ranks, []int32{10, 0, WikiRank}) {
		t.Errorf("withWiki = %v %v: a version found by name keeps its rank, one found by its wiki text alone ranks %d", ids, ranks, WikiRank)
	}
	if ids, ranks := withWiki(nil, nil, nil); ids != nil || ranks != nil {
		t.Errorf("withWiki of nothing = %v %v", ids, ranks)
	}
}
