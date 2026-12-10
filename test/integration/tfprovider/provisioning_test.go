//go:build integration

package tfprovider

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// R-TFP-003, the CI token: an administrator chooses a pipeline (ci-federation.md R-CI-040), a job of that pipeline exchanges its
// ID token for a Quader token with admin, and the provider, configured with that token, creates a project; the next plan is
// empty and the destroy deletes it with the same token. The job's ID token is the issuer double's (test/oidcstub); no artifact.
func TestR_TFP_003_AProvisioningTokenCreatesAProject(t *testing.T) {
	s := testenv.NewStack(t, testenv.StackOptions{Name: "tfpci", Env: []string{testenv.PipelineEgress}})
	admin := s.User("tf-admin")
	s.Bind("admin", admin)
	adminToken := s.Token(admin, scope.Scope{Inherit: true, Admin: true})
	r := s.Start(t, testenv.ReplicaOptions{Name: "tfpci-api", Role: "api"})
	e := &env{t: t, stack: s, replica: r, token: adminToken}

	pipe := testenv.StartPipeline(t)
	pipe.Issuer(s, r, adminToken, "gitlab-main")
	pipe.Choose(s, r, adminToken, "gitlab-main", "platform")
	ciToken := pipe.Token(s, r)

	const key = "tfp-by-ci"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providers(),
		CheckDestroy:             e.projectGone(key),
		Steps: []resource.TestStep{{
			Config: config(e.endpoint(), ciToken, `resource "quader_project" "p" {
  key          = "tfp-by-ci"
  display_name = "Made by the pipeline"
}`),
			Check: resource.ComposeAggregateTestCheckFunc(
				e.wantProject(key, map[string]string{"displayName": "Made by the pipeline"}),
				func(*terraform.State) error {
					// The create is the choice's: its audit event names the choice as a CI actor (Q-AUTHZ-447).
					name := s.Text(`SELECT coalesce((SELECT actor_name FROM audit_event WHERE action = 'authz.project.created'
					                  AND resource_name = $1 LIMIT 1), '')`, key)
					if name != "gitlab-main/provisioning:platform" {
						return fmt.Errorf("the project's create was made by %q, want the choice gitlab-main/provisioning:platform", name)
					}
					return nil
				},
			),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction("quader_project.p", plancheck.ResourceActionCreate)},
				PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
		}},
	})
	if status, _ := e.project(key); status != http.StatusNotFound {
		t.Fatalf("the project %s answers %d after the destroy, want 404", key, status)
	}
}
