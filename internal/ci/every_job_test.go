package ci

import (
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/ci/claims"
)

// The every-job mapping in the evaluation (R-CI-039, R-CI-009, Q-CI-87): its own tier, so it adds to what the system
// tier gives and never shadows it; its contribution freezes into the token's bundle like any tier's.

func everyJobMapping() Mapping {
	m := mappingOf(TierEveryJob, 1, EveryJobName, claims.Node{EveryJob: true}, claims.Spec{Inline: []claims.InlineGrant{{
		Repositories: []string{"upstream/*"}, Packages: &claims.PatternSet{Include: []string{"**"}}, Actions: []claims.Action{claims.Read},
	}}})
	return m
}

func TestR_CI_039_EveryJobNeverShadowsTheSystemTier(t *testing.T) {
	deploy := mappingOf(TierSystem, 10, "acme-release-publish", onClaim("project_id", "1"), readGrant("web/npm-internal"))
	project := mappingOf(ProjectTier("web"), 10, "web-reader", onClaim("project_id", "1"), readGrant("web-npm"))
	set := newMappingSet("iid", 1, 1, []Mapping{project, everyJobMapping(), deploy})

	sel := SelectTraced(set, gitlabRoles(), claims.Claims{"project_id": "1"})
	if got := names(sel.Mappings()); !slices.Equal(got, []string{"acme-release-publish", EveryJobName, "web-reader"}) {
		t.Fatalf("a job the deploy mapping matches: selected %v, want the system tier, every-job and the project's", got)
	}
	for _, e := range sel.Trace {
		if e.Mapping == EveryJobName && (e.Tier != TierEveryJob || !e.Contributes) {
			t.Errorf("the dry run shows every-job as %+v, want its own contributing tier", e)
		}
	}
	other := Select(set, gitlabRoles(), claims.Claims{"project_id": "2"})
	if got := names(other.Mappings()); !slices.Equal(got, []string{EveryJobName}) || other.Failure != "" {
		t.Fatalf("a job no other mapping matches: selected %v (%s), want every-job alone", got, other.Failure)
	}

	var bundle claims.Frozen
	bundle.Version, bundle.Issuer, bundle.IssuerID = claims.FrozenVersion, "gitlab-main", "iid"
	for _, c := range sel.Contributions {
		bundle.Add(c.Frozen())
	}
	if err := bundle.Check(); err != nil {
		t.Fatalf("the bundle with an every-job contribution is refused: %v", err)
	}
	if f := sel.Contributions[1].Frozen(); f.Tier != TierEveryJob || f.Project != nil || f.Ref != "ci:gitlab-main/every-job" {
		t.Errorf("the every-job contribution freezes as %+v", f)
	}

	t.Run("a cross-project token is denied unless the mapping opts in (R-CI-012)", func(t *testing.T) {
		fork := claims.Claims{"project_id": "2", "job_project_id": "3", "source_project_id": "3"}
		if !gitlabRoles().CrossProject(fork) {
			t.Fatal("the GitLab profile does not classify the claims as cross-project")
		}
		if sel := Select(set, gitlabRoles(), fork); len(sel.Contributions) != 0 {
			t.Errorf("a fork pipeline got %v", names(sel.Mappings()))
		}
	})
}

// R-CI-016, Q-CI-47: the every-job mapping is the administrators' too; it owns a token where the system tier gives
// nothing, before any project's mapping.
func TestR_CI_039_TheEveryJobMappingOwnsATokenBeforeAProject(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	base := TTLInput{Default: 15 * time.Minute, Max: time.Hour, Min: 30 * time.Second, Now: now, SubjectExpiresAt: now.Add(time.Hour)}
	sys := Contribution{Mapping: mappingOf(TierSystem, 10, "sys", onClaim("project_id", "1"), readGrant("npm-internal"))}
	every := Contribution{Mapping: everyJobMapping()}
	web := Contribution{Mapping: mappingOf(ProjectTier("web"), 10, "web-open", onClaim("project_id", "1"), readGrant("web-npm"))}
	for _, c := range []struct {
		name  string
		cs    []Contribution
		owner int
	}{
		{"the system tier owns before every-job", []Contribution{sys, every, web}, 0},
		{"every-job owns before a project", []Contribution{every, web}, 0},
		{"every-job owns in any order", []Contribution{web, every}, 1},
	} {
		lt, r, _ := ComputeLifetime(base, c.cs)
		if r != "" || lt.Owner != c.owner {
			t.Errorf("%s: owner %d (%s), want %d", c.name, lt.Owner, r, c.owner)
		}
	}
}
