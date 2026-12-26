package view

import (
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
)

// allReadable is the read scope of a caller who reads every repository whole, the wiki included.
type allReadable struct{}

func (allReadable) Shape(qname.Repo) authz.ReadShape            { return authz.ReadAll }
func (allReadable) MayRead(qname.Repo, string, string) bool     { return true }
func (allReadable) MayReadWiki(qname.Repo, string, string) bool { return true }

// TestR_API_061_ASuggestionStoredDuringTheReadIsWithheld: a version an examination stored after the withheld ids were read reaches the
// decision of a candidate, which refuses it by its name in a repository read whole and in one read in part; a package one of whose
// versions is delivered stays, found by a wiki text only through a delivered version. Unit, microseconds, two names.
func TestR_API_061_ASuggestionStoredDuringTheReadIsWithheld(t *testing.T) {
	topo := NewTopology([]repository.Repository{repoOf("npm-a", repository.Local), repoOf("npm-remote", repository.Remote)})
	local, remote := idOf(topo, "npm-a"), idOf(topo, "npm-remote")
	examined := map[int64]rc.Withheld{remote: rc.NewWithheld([]string{"asked", "part"}, map[string][]string{"part": {"1.0.0"}},
		func(name, version string) bool { return name == "part" && version == "1.0.0" })}
	for _, whole := range []map[int64]bool{{local: true, remote: true}, {}} {
		readable := suggestReadable(allReadable{}, topo, whole, examined, nil)
		for _, tc := range []struct {
			c    candidate
			want bool
		}{
			{candidate{repo: remote, name: "asked"}, false},
			{candidate{repo: remote, name: "asked", byWiki: true, version: "1.0.0"}, false},
			{candidate{repo: remote, name: "part"}, true},
			{candidate{repo: remote, name: "part", byWiki: true, version: "2.0.0"}, false},
			{candidate{repo: remote, name: "part", byWiki: true, version: "1.0.0"}, true},
			{candidate{repo: local, name: "asked"}, true},
		} {
			if got := readable(tc.c); got != tc.want {
				t.Errorf("whole %v: %+v readable %v, want %v", whole, tc.c, got, tc.want)
			}
		}
	}
}

// TestR_API_062_APackageSuggestionRanksByItsName: 0 for a name equal to the text, 1 for a name that starts with it, 2 for a match
// by words, whichever statement found the name: `@acme/ui` suggests `@acme/ui-kit` before `@acme/kit-ui`.
func TestR_API_062_APackageSuggestionRanksByItsName(t *testing.T) {
	for _, c := range []struct {
		text, name string
		want       int
	}{
		{"@acme/ui", "@acme/ui", 0},
		{"@acme/ui", "@acme/ui-kit", 1},
		{"@acme/ui", "@acme/kit-ui", 2},
		{"kit", "@acme/ui-kit", 2},
		{"microsoft.ext", "Microsoft.Extensions.Logging", 1},
	} {
		if got := suggestionRank(c.text, c.name); got != c.want {
			t.Errorf("R-API-062 %s for %s: rank %d, want %d", c.name, c.text, got, c.want)
		}
	}
}
