//go:build integration

package tfprovider

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// wantEntries compares the entries of a project policy the API reads, principal to its expanded actions, with the map.
func (e *env) wantEntries(project, name string, want map[string][]string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		a := e.do("GET", "/api/v1/projects/"+project+"/policies/"+name, nil)
		if a.Status != http.StatusOK {
			return fmt.Errorf("the policy %s/%s answered %d", project, name, a.Status)
		}
		entries, _ := a.JSON(e.t)["entries"].([]any)
		got := map[string][]string{}
		for _, it := range entries {
			m := it.(map[string]any)
			acts, _ := m["actions"].([]any)
			for _, x := range acts {
				got[m["principal"].(string)] = append(got[m["principal"].(string)], x.(string))
			}
		}
		if len(got) != len(want) {
			return fmt.Errorf("the API reads the entries %v, want %v", got, want)
		}
		for p, acts := range want {
			if !slices.Equal(got[p], acts) {
				return fmt.Errorf("the API reads %s with %v, want %v", p, got[p], acts)
			}
		}
		return nil
	}
}

// TestR_TFP_009_AProjectPolicysLifeCycle: a project policy with a preset and a package pattern is created and planned empty (the
// server's expanded actions are the preset), its entries and patterns are changed in place, an import block imports it without a
// change, and the destroy deletes it. On the role api, with the administrator's token.
func TestR_TFP_009_AProjectPolicysLifeCycle(t *testing.T) {
	e := newEnv(t, "alice", "bob")
	project := func(policy string) string {
		return config(e.endpoint(), e.token, `resource "quader_project" "p" {
  key          = "tfp-pol"
  display_name = "Policies"
}

`+policy)
	}
	first := project(`resource "quader_project_policy" "publish" {
  project      = quader_project.p.key
  name         = "web-publish"
  description  = "Team web publishes its scope"
  repositories = ["@any-local:npm"]
  packages     = { include = ["@web/*"] }
  entries = [
    { principal = "user:alice", actions = ["write"] },
  ]
}`)
	second := project(`resource "quader_project_policy" "publish" {
  project      = quader_project.p.key
  name         = "web-publish"
  repositories = ["@any-local:npm", "@any-remote"]
  packages     = { include = ["@web/*", "@web-tools/*"], exclude = ["@web/internal-*"] }
  entries = [
    { principal = "user:alice", actions = ["maintain"] },
    { principal = "user:bob", actions = ["read"] },
  ]
}`)
	const policy = "quader_project_policy.publish"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providers(),
		CheckDestroy: func(*terraform.State) error {
			if a := e.do("GET", "/api/v1/projects/tfp-pol/policies/web-publish", nil); a.Status != http.StatusNotFound {
				return fmt.Errorf("the destroyed policy answers %d, want 404", a.Status)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: first,
				Check: resource.ComposeAggregateTestCheckFunc(
					e.wantEntries("tfp-pol", "web-publish", map[string][]string{"user:alice": {"annotate", "deploy", "read"}}),
					resource.TestCheckResourceAttr(policy, "id", "tfp-pol/web-publish"),
					resource.TestCheckResourceAttr(policy, "entries.0.actions.0", "write"),
					resource.TestCheckNoResourceAttr(policy, "packages.exclude"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
			{
				// The patterns and the entries in place; the description the configuration no longer names stays the server's.
				Config: second,
				Check: resource.ComposeAggregateTestCheckFunc(
					e.wantEntries("tfp-pol", "web-publish", map[string][]string{
						"user:bob": {"read"}, "user:alice": {"annotate", "delete", "deploy", "overwrite", "read"},
					}),
					resource.TestCheckResourceAttr(policy, "description", "Team web publishes its scope"),
					resource.TestCheckResourceAttr(policy, "repositories.#", "2"),
					resource.TestCheckResourceAttr(policy, "packages.exclude.#", "1"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction(policy, plancheck.ResourceActionUpdate)},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				// The import reads the expanded actions; the configuration's presets plan no change against them.
				Config:          second,
				ResourceName:    policy,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				ImportStateId:   "tfp-pol/web-publish",
			},
		},
	})
}
