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
)

// wantProject compares the project the API reads with the values.
func (e *env) wantProject(key string, want map[string]string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		status, p := e.project(key)
		if status != http.StatusOK {
			return fmt.Errorf("the API answers %d for the project %s", status, key)
		}
		for k, v := range want {
			if p[k] != v {
				return fmt.Errorf("the API reads %s = %v, want %q", k, p[k], v)
			}
		}
		return nil
	}
}

// projectGone is the check of a destroy: the API answers 404.
func (e *env) projectGone(key string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if status, _ := e.project(key); status != http.StatusNotFound {
			return fmt.Errorf("the API answers %d for the destroyed project %s, want 404", status, key)
		}
		return nil
	}
}

func TestR_TFP_005_R_TFP_010_AProjectsLifeCycle(t *testing.T) {
	e := newEnv(t)
	const key = "tfp-life"
	first := config(e.endpoint(), e.token, `resource "quader_project" "p" {
  key          = "tfp-life"
  display_name = "Life"
}`)
	second := config(e.endpoint(), e.token, `resource "quader_project" "p" {
  key          = "tfp-life"
  display_name = "Life platform"
  visibility   = "internal"
}

data "quader_project" "p" {
  key = quader_project.p.key
}`)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providers(),
		CheckDestroy:             e.projectGone(key),
		Steps: []resource.TestStep{
			{
				// Create; the unset description and level take the server's values and plan empty afterwards.
				Config: first,
				Check: resource.ComposeAggregateTestCheckFunc(
					e.wantProject(key, map[string]string{"displayName": "Life", "description": "", "visibility": "private"}),
					resource.TestCheckResourceAttr("quader_project.p", "id", key),
					resource.TestCheckResourceAttr("quader_project.p", "description", ""),
					resource.TestCheckResourceAttr("quader_project.p", "visibility", "private"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction("quader_project.p", plancheck.ResourceActionCreate)},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				// The display name through the project's replace and the level through its own route, both in place.
				Config: second,
				Check: resource.ComposeAggregateTestCheckFunc(
					e.wantProject(key, map[string]string{"displayName": "Life platform", "visibility": "internal"}),
					resource.TestCheckResourceAttr("data.quader_project.p", "display_name", "Life platform"),
					resource.TestCheckResourceAttr("data.quader_project.p", "visibility", "internal"),
					resource.TestCheckResourceAttr("data.quader_project.p", "owners.#", "0"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction("quader_project.p", plancheck.ResourceActionUpdate)},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				// Import by key fills every attribute the state holds.
				Config:            second,
				ResourceName:      "quader_project.p",
				ImportState:       true,
				ImportStateId:     key,
				ImportStateVerify: true,
			},
		},
	})
}

func TestR_TFP_004_ALostAnswerIsNoSecondWrite(t *testing.T) {
	e := newEnv(t)
	p := newProxy(t, e.endpoint())
	// The first answer to the create is lost after the server stored the project, and so is the first answer to its replace.
	p.drop = func(r *http.Request, n int) bool {
		return n == 1 && (r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects" ||
			r.Method == http.MethodPut && r.URL.Path == "/api/v1/projects/tfp-lost")
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providers(),
		CheckDestroy:             e.projectGone("tfp-lost"),
		Steps: []resource.TestStep{{
			Config: config(p.srv.URL, e.token, `resource "quader_project" "p" {
  key          = "tfp-lost"
  display_name = "Lost"
}`),
			Check: func(*terraform.State) error {
				creates := p.exchanges(http.MethodPost, "/api/v1/projects")
				if len(creates) != 2 || !creates[0].dropped || creates[0].status != http.StatusCreated {
					return fmt.Errorf("%d creates %+v, want the stored one whose answer was lost and its retry", len(creates), creates)
				}
				key := creates[0].request.Get("Idempotency-Key")
				if key == "" || creates[1].request.Get("Idempotency-Key") != key {
					return fmt.Errorf("Idempotency-Key %q then %q, want one key", key, creates[1].request.Get("Idempotency-Key"))
				}
				if creates[1].status != http.StatusCreated || creates[1].answer.Get("Idempotency-Replayed") != "true" {
					return fmt.Errorf("the retry answered %d with Idempotency-Replayed %q, want the replayed 201", creates[1].status,
						creates[1].answer.Get("Idempotency-Replayed"))
				}
				if n := e.stack.Number("SELECT count(*) FROM project WHERE key = 'tfp-lost'"); n != 1 {
					return fmt.Errorf("%d projects tfp-lost, want 1", n)
				}
				return nil
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
		}, {
			// The replace took effect, its repeat is refused for the old ETag, and the project read again is as planned.
			Config: config(p.srv.URL, e.token, `resource "quader_project" "p" {
  key          = "tfp-lost"
  display_name = "Found"
}`),
			Check: resource.ComposeAggregateTestCheckFunc(
				e.wantProject("tfp-lost", map[string]string{"displayName": "Found"}),
				func(*terraform.State) error {
					puts := p.exchanges(http.MethodPut, "/api/v1/projects/tfp-lost")
					if len(puts) != 2 || !puts[0].dropped || puts[0].status != http.StatusOK || puts[1].status != http.StatusPreconditionFailed {
						return fmt.Errorf("replaces %+v, want the one whose answer was lost and its repeat refused with 412", puts)
					}
					return nil
				},
			),
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
		}},
	})
}

func TestR_TFP_004_AChangeAfterTheRefreshFailsTheApply(t *testing.T) {
	e := newEnv(t)
	p := newProxy(t, e.endpoint())
	const key = "tfp-race"
	project := func(name string) string {
		return config(p.srv.URL, e.token, fmt.Sprintf(`resource "quader_project" "p" {
  key          = %q
  display_name = %q
}`, key, name))
	}
	// Between the plan's refresh and the apply's replace, the screen changes the description.
	p.before = func(r *http.Request) {
		if r.Method == http.MethodPut && r.URL.Path == "/api/v1/projects/"+key && len(p.exchanges(http.MethodPut, r.URL.Path)) == 0 {
			if a := e.do("PUT", "/api/v1/projects/"+key, map[string]string{"displayName": "Race", "description": "Changed in the screen"},
				"If-Match", "*"); a.Status != http.StatusOK {
				t.Errorf("the screen's change answered %d %s", a.Status, a.Body)
			}
		}
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providers(),
		CheckDestroy:             e.projectGone(key),
		Steps: []resource.TestStep{
			{Config: project("Race")},
			{
				Config:      project("Race renamed"),
				ExpectError: regexp.MustCompile(`Changed outside Terraform since the last refresh; run plan again`),
			},
			{
				// The provider's If-Match was refused once and not repeated; the screen's change stands.
				PreConfig: func() {
					puts := p.exchanges(http.MethodPut, "/api/v1/projects/"+key)
					if len(puts) != 1 || puts[0].status != http.StatusPreconditionFailed {
						t.Errorf("replaces %+v, want one refused with 412", puts)
					}
					if _, got := e.project(key); got["displayName"] != "Race" || got["description"] != "Changed in the screen" {
						t.Errorf("the project reads %v after the refused apply, want the screen's change", got)
					}
				},
				Config:   project("Race"),
				PlanOnly: true,
				// The refresh takes the screen's description, which the configuration leaves to the server: no change.
			},
		},
	})
}
