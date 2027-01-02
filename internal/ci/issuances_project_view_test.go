package ci

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/profile"
)

// leaves are the paths of the values v holds, a member below its object as "object > member".
func leaves(prefix string, v any) []string {
	m, ok := v.(map[string]any)
	if !ok {
		return []string{prefix}
	}
	var out []string
	for name, in := range m {
		if prefix != "" {
			name = prefix + " > " + name
		}
		out = append(out, leaves(name, in)...)
	}
	return out
}

// TestR_CI_019_AProjectSeesTheClaimsThatNameTheJob: of each CI system's token a project's view keeps the registered claims without the
// token's ID and the claims that name the job and its code; no runner, no node, no pod and no person's claim. A CI system without a line here
// fails: whoever adds one says what a project sees of it. Of CircleCI's sub the view keeps every part but the person's, however the sub
// separates them.
func TestR_CI_019_AProjectSeesTheClaimsThatNameTheJob(t *testing.T) {
	registered := []string{"iss", "aud", "exp", "iat", "nbf", "sub"}
	want := map[string][]string{
		"gitlab": {
			"ci_config_ref_uri", "deployment_tier", "environment", "environment_action", "environment_protected", "job_id", "job_namespace_id",
			"job_namespace_path", "job_project_id", "job_project_path", "namespace_id", "namespace_path", "pipeline_id", "pipeline_source",
			"project_id", "project_path", "project_visibility", "ref", "ref_path", "ref_protected", "ref_type", "sha",
		},
		"github": {
			"base_ref", "check_run_id", "enterprise", "enterprise_id", "environment", "event_name", "head_ref", "job_workflow_ref", "ref",
			"ref_protected", "ref_type", "repository", "repository_id", "repository_owner", "repository_owner_id", "repository_visibility",
			"run_attempt", "run_id", "run_number", "sha", "workflow", "workflow_ref",
		},
		"bitbucket": {"branchName", "pipelineRunUuid", "pipelineUuid", "repositoryUuid", "stepUuid", "workspaceUuid"},
		"forgejo": {
			"base_ref", "event_name", "ref", "ref_protected", "ref_type", "repository", "repository_id", "repository_owner",
			"repository_owner_id", "run_attempt", "run_id", "run_number", "sha", "workflow", "workflow_ref",
		},
		"jenkins": {"branch", "build_number", "job_name"},
		"circleci": {
			"oidc.circleci.com/checkout-ref", "oidc.circleci.com/checkout-source", "oidc.circleci.com/config-ref",
			"oidc.circleci.com/config-source", "oidc.circleci.com/context-ids", "oidc.circleci.com/job-id", "oidc.circleci.com/org-id",
			"oidc.circleci.com/pipeline-id", "oidc.circleci.com/project-id", "oidc.circleci.com/ssh-rerun", "oidc.circleci.com/workflow-id",
		},
		"buildkite": {
			"build_branch", "build_commit", "build_id", "build_number", "build_source", "build_tag", "job_id", "organization_id",
			"organization_slug", "pipeline_id", "pipeline_slug", "step_key",
		},
		"entra":      {"azp", "idtyp", "oid", "tid", "ver"},
		"kubernetes": {"kubernetes.io > namespace", "kubernetes.io > serviceaccount > uid"},
	}
	for _, p := range profile.All() {
		c := claims.Claims(p.Fixture.Claims)
		kept := slices.Clone(want[p.ID])
		for _, name := range registered {
			if _, there := c[name]; there {
				kept = append(kept, name)
			}
		}
		got := leaves("", onlyProject(Issuance{Claims: p.Roles.Snapshot(c)}, ProjectTier("web"), p.Roles).Claims)
		slices.Sort(got)
		slices.Sort(kept)
		if want[p.ID] == nil || fmt.Sprint(got) != fmt.Sprint(kept) {
			t.Errorf("%s: a project sees\n%q, want\n%q", p.ID, got, kept)
		}
		// Without a profile the registered claims alone are left.
		for name := range onlyProject(Issuance{Claims: p.Roles.Snapshot(c)}, ProjectTier("web"), claims.Roles{}).Claims {
			if !slices.Contains(registered, name) {
				t.Errorf("%s: a project sees %s without a profile", p.ID, name)
			}
		}
	}

	circle, _ := profile.ByID("circleci")
	recorded := claims.Claims(circle.Fixture.Claims)["sub"].(string)
	const person = "6d7e8f9a-0b1c-4d2e-8f3a-4b5c6d7e8f9a"
	for sub, want := range map[string]string{
		recorded:                             strings.Replace(recorded, ":user:"+person+":", ":user:*:", 1),
		"org/o-1/project/p-1/user/" + person: "org/o-1/project/p-1/user/*",
		"org:o-1:project:p-1:checkout-source:example.com/user/app":         "org:o-1:project:p-1:checkout-source:example.com/user/app",
		"org:o-1:user:" + person + ":checkout-source:example.com/user/app": "org:o-1:user:*:checkout-source:example.com/user/app",
	} {
		stored := map[string]any{"sub": sub}
		got := onlyProject(Issuance{Claims: stored}, ProjectTier("web"), circle.Roles).Claims["sub"]
		if got != want || stored["sub"] != sub {
			t.Errorf("circleci: a project sees sub %q, want %q; the record holds %q", got, want, stored["sub"])
		}
	}
}
