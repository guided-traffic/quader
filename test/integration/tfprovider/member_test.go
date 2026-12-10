//go:build integration

package tfprovider

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// wantRole compares the member's role the API lists with the role.
func (e *env) wantRole(project, principal, role string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		a := e.do("GET", "/api/v1/projects/"+project+"/members", nil)
		if a.Status != http.StatusOK {
			return fmt.Errorf("the members of %s answered %d", project, a.Status)
		}
		items, _ := a.JSON(e.t)["items"].([]any)
		for _, it := range items {
			if m := it.(map[string]any); m["principal"] == principal {
				if m["role"] != role {
					return fmt.Errorf("%s is %v in %s, want %s", principal, m["role"], project, role)
				}
				return nil
			}
		}
		return fmt.Errorf("%s is no member of %s", principal, project)
	}
}

func TestR_TFP_006_AMemberChangedOutsideShowsAsDrift(t *testing.T) {
	e := newEnv(t, "alice")
	cfg := config(e.endpoint(), e.token, `resource "quader_project" "team" {
  key          = "tfp-team"
  display_name = "Team"
}

resource "quader_project_member" "alice" {
  project   = quader_project.team.key
  principal = "user:alice"
  role      = "developer"
}`)
	const member = "quader_project_member.alice"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providers(),
		CheckDestroy:             e.projectGone("tfp-team"),
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					e.wantRole("tfp-team", "user:alice", "developer"),
					resource.TestCheckResourceAttr(member, "id", "tfp-team/user:alice"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
			{
				// The screen makes alice a maintainer: the plan shows the change back, and the apply makes it.
				PreConfig: func() {
					if a := e.do("PUT", "/api/v1/projects/tfp-team/members/user%3Aalice", map[string]string{"role": "maintainer"}); a.Status != http.StatusOK {
						t.Fatalf("the screen's change answered %d %s", a.Status, a.Body)
					}
				},
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(member, plancheck.ResourceActionUpdate)},
				},
				Check: e.wantRole("tfp-team", "user:alice", "developer"),
			},
			{
				// The screen removes alice: the refresh drops her from the state and the plan adds her again.
				PreConfig: func() {
					if a := e.do("DELETE", "/api/v1/projects/tfp-team/members/user%3Aalice", nil); a.Status != http.StatusNoContent {
						t.Fatalf("the screen's removal answered %d %s", a.Status, a.Body)
					}
				},
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(member, plancheck.ResourceActionCreate)},
				},
				Check: e.wantRole("tfp-team", "user:alice", "developer"),
			},
			{
				Config:            cfg,
				ResourceName:      member,
				ImportState:       true,
				ImportStateId:     "tfp-team/user:alice",
				ImportStateVerify: true,
			},
		},
	})
}
