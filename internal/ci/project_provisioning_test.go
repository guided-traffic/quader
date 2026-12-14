package ci

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
)

// projectChoiceOf is a provisioning choice of the project key: a mapping of its tier that administers it alone (R-CI-041).
func projectChoiceOf(key string, priority int, name string, match claims.Node) Mapping {
	m := mappingOf(ProjectTier(key), priority, name, match, claims.Spec{})
	m.Options.Provisioning = &claims.Provisioning{Projects: []string{key}}
	return m
}

// R-CI-041: a project's provisioning choice is evaluated only for an exchange that asks for admin; among the project's
// mappings its choices decide first-match among themselves, so neither a choice nor a mapping hides the other; and where the
// installation's choice contributes, the project's choice does not.
func TestR_CI_041_AProjectsChoiceIsSelectedBesideItsMappings(t *testing.T) {
	c := claims.Claims{"project_id": "1"}
	mapping := mappingOf(ProjectTier("web"), 10, "deploy", onClaim("project_id", "1"), readGrant("web-npm"))
	first := projectChoiceOf("web", 20, "provision", onClaim("project_id", "1"))
	second := projectChoiceOf("web", 30, "provision-late", onClaim("project_id", "1"))
	set := MappingSet{Mappings: []Mapping{mapping, first, second}}

	if !first.Choice() || !first.ProjectChoice() || mapping.Choice() || mapping.ProjectChoice() {
		t.Fatalf("choice %v/%v, mapping %v/%v", first.Choice(), first.ProjectChoice(), mapping.Choice(), mapping.ProjectChoice())
	}
	if got := names(SelectFor(set, gitlabRoles(), c, false).Mappings()); !slices.Equal(got, []string{"deploy"}) {
		t.Errorf("without admin: selected %v, want the mapping alone", got)
	}
	if got := names(SelectFor(set, gitlabRoles(), c, true).Mappings()); !slices.Equal(got, []string{"deploy", "provision"}) {
		t.Errorf("with admin: selected %v, want the mapping and the first choice", got)
	}

	installation := mappingOf(TierProvisioning, 10, "platform", onClaim("project_id", "1"), claims.Spec{})
	installation.Options.Provisioning = &claims.Provisioning{Projects: []string{"shop"}}
	set.Mappings = append(set.Mappings, installation)
	if got := names(SelectFor(set, gitlabRoles(), c, true).Mappings()); !slices.Equal(got, []string{"deploy", "platform"}) {
		t.Errorf("beside the installation's choice: selected %v, want the project's choice dropped", got)
	}
}

// R-CI-041: the exchange keeps a project's choice only while the user who wrote it is an Owner of the project; with no
// other choice left it refuses scope_not_granted, beside another choice it drops the stale one alone.
func TestR_CI_041_AChoiceWhoseWriterIsNoOwnerContributesNothing(t *testing.T) {
	mapping := Contribution{Mapping: mappingOf(ProjectTier("web"), 10, "deploy", onClaim("project_id", "1"), readGrant("web-npm"))}
	stale := Contribution{Mapping: projectChoiceOf("web", 20, "provision", onClaim("project_id", "1"))}
	owned := Contribution{Mapping: projectChoiceOf("shop", 20, "provision", onClaim("project_id", "1")), WriterOwns: true}

	sel, err := withOwnedChoices(Selection{Contributions: []Contribution{mapping, owned}})
	if err != nil || len(sel.Contributions) != 2 {
		t.Errorf("an owned choice: %v, %d contributions", err, len(sel.Contributions))
	}
	sel, err = withOwnedChoices(Selection{Contributions: []Contribution{mapping, stale, owned}})
	if err != nil || len(sel.Contributions) != 2 || sel.Contributions[1].Mapping.Project != "shop" {
		t.Errorf("beside an owned choice: %v, %+v", err, sel.Contributions)
	}
	_, err = withOwnedChoices(Selection{Contributions: []Contribution{mapping, stale}})
	if err == nil || err.Reason != reason.ScopeNotGranted {
		t.Errorf("the stale choice alone: %v, want scope_not_granted", err)
	}
}
