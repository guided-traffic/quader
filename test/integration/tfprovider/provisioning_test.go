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

// TestR_TFP_013_AnImportedObjectGetsTheMarker: objects an administrator made and the pipeline imports as they are plan their marker and
// nothing else, the apply writes it, and the next plan is empty; with an administrator's token the same objects plan nothing.
func TestR_TFP_013_AnImportedObjectGetsTheMarker(t *testing.T) {
	s := testenv.NewStack(t, testenv.StackOptions{Name: "tfpmark", Env: []string{testenv.PipelineEgress}})
	admin := s.User("tf-admin")
	s.Bind("admin", admin)
	s.User("tf-lead")
	adminToken := s.Token(admin, scope.Scope{Inherit: true, Admin: true})
	r := s.Start(t, testenv.ReplicaOptions{Name: "tfpmark-api", Role: "api"})
	e := &env{t: t, stack: s, replica: r, token: adminToken}

	pipe := testenv.StartPipeline(t)
	pipe.Issuer(s, r, adminToken, "gitlab-main")
	s.Exec(`UPDATE ci_issuers SET available_to_projects = true WHERE name = 'gitlab-main'`)
	pipe.Choose(s, r, adminToken, "gitlab-main", "platform")

	const p = "/api/v1/projects/tfp-mark"
	for _, w := range []struct {
		method, path string
		body         map[string]any
	}{
		{"POST", "/api/v1/projects", map[string]any{"key": "tfp-mark", "displayName": "Marked"}},
		{"PUT", p + "/members/user:tf-lead", map[string]any{"role": "maintainer"}},
		{"POST", p + "/repositories", map[string]any{"key": "npm", "class": "virtual", "format": "npm"}},
		{"POST", p + "/policies", map[string]any{"name": "readers", "resources": map[string]any{"repositories": []string{"npm"}}, "entries": []any{}}},
		{"POST", p + "/ci/mappings", map[string]any{
			"name": "build", "priority": 100, "issuer": "gitlab-main", "match": map[string]any{"claim": "project_id", "equals": "1234"},
			"grants": map[string]any{"inline": []any{map[string]any{
				"repositories": []string{"npm"}, "packages": map[string]any{"include": []string{"**"}}, "actions": []string{"read"},
			}}},
		}},
		{"PUT", "/api/v1/system/theme", map[string]any{"theme": "cold"}},
	} {
		if a := e.do(w.method, w.path, w.body); a.Status != http.StatusOK && a.Status != http.StatusCreated {
			t.Fatalf("%s %s: %d %s", w.method, w.path, a.Status, a.Body)
		}
	}
	const objects = `
import {
  to = quader_project.p
  id = "tfp-mark"
}
resource "quader_project" "p" {
  key          = "tfp-mark"
  display_name = "Marked"
}

import {
  to = quader_project_member.lead
  id = "tfp-mark/user:tf-lead"
}
resource "quader_project_member" "lead" {
  project   = quader_project.p.key
  principal = "user:tf-lead"
  role      = "maintainer"
}

import {
  to = quader_repository.npm
  id = "tfp-mark/npm"
}
resource "quader_repository" "npm" {
  project = quader_project.p.key
  key     = "npm"
  format  = "npm"
  class   = "virtual"
}

import {
  to = quader_project_policy.readers
  id = "tfp-mark/readers"
}
resource "quader_project_policy" "readers" {
  project      = quader_project.p.key
  name         = "readers"
  repositories = ["npm"]
}

import {
  to = quader_project_ci_mapping.build
  id = "tfp-mark/gitlab-main/build"
}
resource "quader_project_ci_mapping" "build" {
  project  = quader_project.p.key
  issuer   = "gitlab-main"
  name     = "build"
  priority = 100
  match    = jsonencode({ claim = "project_id", equals = "1234" })
  grants   = { inline = [{ repositories = ["npm"], packages = { include = ["**"] }, actions = ["read"] }] }
}

import {
  to = quader_default_theme.this
  id = "default_theme"
}
resource "quader_default_theme" "this" {
  theme = "cold"
}
`
	names := []string{
		"quader_project.p", "quader_project_member.lead", "quader_repository.npm", "quader_project_policy.readers",
		"quader_project_ci_mapping.build", "quader_default_theme.this",
	}
	actions := func(want plancheck.ResourceActionType) []plancheck.PlanCheck {
		var out []plancheck.PlanCheck
		for _, n := range names {
			out = append(out, plancheck.ExpectResourceAction(n, want))
		}
		return out
	}
	markers := func(want int64) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if n := s.Number(`SELECT count(*) FROM managed_marker`); n != want {
				return fmt.Errorf("%d markers, want %d", n, want)
			}
			return nil
		}
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providers(),
		CheckDestroy:             e.projectGone("tfp-mark"),
		Steps: []resource.TestStep{
			{
				Config: config(e.endpoint(), adminToken, objects),
				Check:  markers(0),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             actions(plancheck.ResourceActionNoop),
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				Config: config(e.endpoint(), pipe.Token(s, r), objects),
				Check:  markers(int64(len(names))),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             actions(plancheck.ResourceActionUpdate),
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}
