//go:build integration

package tfprovider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// reversed writes a JSON value with every object's keys in reverse order and a line per member: the same condition as the
// server stores it, spelled as differently as JSON allows.
func reversed(v any, indent string) string {
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		slices.Reverse(keys)
		var parts []string
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%s  %q: %s", indent, k, reversed(t[k], indent+"  ")))
		}
		return "{\n" + strings.Join(parts, ",\n") + "\n" + indent + "}"
	case []any:
		var parts []string
		for _, x := range t {
			parts = append(parts, reversed(x, indent))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// TestR_TFP_009_AProjectCiMappingFromAPick: a project's CI mapping is created from what the picker offers (the condition of a
// pick at conditions:from-pick and its labels, written with its keys reversed and on several lines) and planned empty; the same
// condition through jsonencode is no change; an update replaces it in place; an import block imports it without a change; the
// destroy deletes it. The data source quader_ci_issuer reads the issuer the mapping names. On the role api.
func TestR_TFP_009_AProjectCiMappingFromAPick(t *testing.T) {
	e := newEnv(t)
	issuer := e.do("POST", "/api/v1/ci/issuers", map[string]any{
		"name": "gitlab-tfp", "kind": "gitlab", "issuer": "https://gitlab.example.com", "availableToProjects": true, "validate": false,
	})
	if issuer.Status != http.StatusCreated {
		t.Fatalf("the issuer answered %d %s", issuer.Status, issuer.Body)
	}
	if a := e.do("POST", "/api/v1/projects", map[string]any{"key": "tfp-ci", "displayName": "CI"}); a.Status != http.StatusCreated {
		t.Fatalf("the project answered %d %s", a.Status, a.Body)
	}
	pick := e.do("POST", "/api/v1/projects/tfp-ci/ci/issuers/gitlab-tfp/conditions:from-pick",
		map[string]any{"repository": map[string]any{"id": "4711", "path": "web/app"}, "branch": "main", "write": true})
	if pick.Status != http.StatusOK {
		t.Fatalf("the pick answered %d %s", pick.Status, pick.Body)
	}
	var picked struct {
		Match  map[string]any    `json:"match"`
		Labels map[string]string `json:"labels"`
	}
	if err := json.Unmarshal(pick.Body, &picked); err != nil {
		t.Fatal(err)
	}
	compact, _ := json.Marshal(picked.Match)
	mapping := func(match, rest string) string {
		return config(e.endpoint(), e.token, fmt.Sprintf(`data "quader_ci_issuer" "gl" {
  name = "gitlab-tfp"
}

resource "quader_project_ci_mapping" "publish" {
  project  = "tfp-ci"
  issuer   = data.quader_ci_issuer.gl.name
  name     = "publish"
  match    = %s
  labels   = { "4711" = %q }
%s
}`, match, picked.Labels["4711"], rest))
	}
	heredoc := "<<-EOT\n" + reversed(picked.Match, "    ") + "\n  EOT"
	first := mapping(heredoc, `  priority = 10
  grants = {
    inline = [{ repositories = ["@any-local"], packages = { include = ["@web/*"] }, actions = ["read", "deploy"] }]
  }`)
	encoded := mapping("jsonencode("+string(compact)+")", `  priority = 10
  grants = {
    inline = [{ repositories = ["@any-local"], packages = { include = ["@web/*"] }, actions = ["deploy", "read"] }]
  }`)
	changed := mapping("jsonencode("+string(compact)+")", `  priority    = 20
  description = "Publishes web/app from main"
  grants = {
    inline = [{ repositories = ["@any-local"], packages = { include = ["@web/*"] }, actions = ["read", "deploy", "annotate"] }]
  }`)
	const res = "quader_project_ci_mapping.publish"
	const path = "/api/v1/projects/tfp-ci/ci/mappings/gitlab-tfp/publish"
	stored := func(check func(m map[string]any) error) resource.TestCheckFunc {
		return func(*terraform.State) error {
			a := e.do("GET", path, nil)
			if a.Status != http.StatusOK {
				return fmt.Errorf("the mapping answered %d", a.Status)
			}
			return check(a.JSON(e.t))
		}
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providers(),
		CheckDestroy: func(*terraform.State) error {
			if a := e.do("GET", path, nil); a.Status != http.StatusNotFound {
				return fmt.Errorf("the destroyed mapping answers %d, want 404", a.Status)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				// The pick's condition, spelled otherwise, and its labels: stored as the server's, read as the configuration's.
				Config: first,
				Check: resource.ComposeAggregateTestCheckFunc(
					stored(func(m map[string]any) error {
						got, _ := json.Marshal(m["match"])
						if string(got) != string(compact) || fmt.Sprint(m["priority"]) != "10" {
							return fmt.Errorf("the API reads the match %s, priority %v; want the pick's %s, 10", got, m["priority"], compact)
						}
						inline := m["grants"].(map[string]any)["inline"].([]any)[0].(map[string]any)
						if inline["ownership"] != "bind_project" {
							return fmt.Errorf("the inline grant's ownership %v, want the server's default bind_project", inline["ownership"])
						}
						return nil
					}),
					resource.TestCheckResourceAttr(res, "id", "tfp-ci/gitlab-tfp/publish"),
					resource.TestCheckResourceAttrWith(res, "match", func(v string) error {
						if !strings.HasPrefix(v, "{\n") {
							return fmt.Errorf("the state holds the match %s, want the configuration's spelling", v)
						}
						return nil
					}),
					resource.TestCheckResourceAttr(res, "enabled", "true"),
					resource.TestCheckNoResourceAttr(res, "grants.inline.0.ownership"),
					resource.TestCheckResourceAttr("data.quader_ci_issuer.gl", "kind", "gitlab"),
					resource.TestCheckResourceAttr("data.quader_ci_issuer.gl", "available_to_projects", "true"),
					resource.TestCheckResourceAttr("data.quader_ci_issuer.gl", "public_issuer", "true"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
			{
				// The same condition and grant in jsonencode's spelling and another order of the actions: no change.
				Config:   encoded,
				PlanOnly: true,
			},
			{
				// The priority, the description and an action more: the mapping is replaced in place.
				Config: changed,
				Check: stored(func(m map[string]any) error {
					inline := m["grants"].(map[string]any)["inline"].([]any)[0].(map[string]any)
					if m["description"] != "Publishes web/app from main" || len(inline["actions"].([]any)) != 3 {
						return fmt.Errorf("the API reads the description %v and the actions %v", m["description"], inline["actions"])
					}
					return nil
				}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction(res, plancheck.ResourceActionUpdate)},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				// The import reads the server's form; the configuration plans no change against it.
				Config:          changed,
				ResourceName:    res,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				ImportStateId:   "tfp-ci/gitlab-tfp/publish",
			},
		},
	})
}
