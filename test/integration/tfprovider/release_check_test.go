//go:build integration

package tfprovider

import (
	"fmt"
	"net/http"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// wantReleaseCheck compares the switch of the check for newer versions the API answers with on.
func (e *env) wantReleaseCheck(on bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		a := e.do("GET", "/api/v1/system/release-check", nil)
		if a.Status != http.StatusOK {
			return fmt.Errorf("the check for newer versions answered %d", a.Status)
		}
		if got := a.JSON(e.t)["enabled"]; got != on {
			return fmt.Errorf("the check for newer versions is %v, want %v", got, on)
		}
		return nil
	}
}

// TestR_OPS_1080_TerraformTurnsTheReleaseCheck: quader_release_check turns the check on and off without a change left to plan, is imported
// by its one ID, and a destroy leaves the switch as the last apply set it. On a replica whose configuration declares the switch the apply
// fails at the argument. No replica of this installation runs a job, so nothing looks for a version.
func TestR_OPS_1080_TerraformTurnsTheReleaseCheck(t *testing.T) {
	e := newEnv(t)
	set := func(endpoint string, on bool) string {
		return config(endpoint, e.token, fmt.Sprintf("resource \"quader_release_check\" \"this\" {\n  enabled = %t\n}", on))
	}
	apply := func(on bool) resource.TestStep {
		return resource.TestStep{
			Config:           set(e.endpoint(), on),
			Check:            e.wantReleaseCheck(on),
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
		}
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providers(),
		// The switch is off when the resource is destroyed, and on is what an installation has that nobody set.
		CheckDestroy: e.wantReleaseCheck(false),
		Steps: []resource.TestStep{
			apply(true),
			apply(false),
			{ResourceName: "quader_release_check.this", ImportState: true, ImportStateId: "release_check", ImportStateVerify: true},
		},
	})

	declared := e.stack.Start(t, testenv.ReplicaOptions{Name: "tfp-declared", Role: "api", Env: []string{"QUADER_SYSTEM_RELEASE_CHECK=never"}})
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providers(),
		Steps: []resource.TestStep{{
			Config:      set(e.stack.Origin(declared.Addr("default")), true),
			ExpectError: regexp.MustCompile(`(?s)Declared in the installation's Helm values.*enabled = true.*managed_by_config`),
		}},
	})
}
