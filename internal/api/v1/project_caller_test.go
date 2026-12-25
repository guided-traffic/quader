package v1

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
)

// projectCaller is an Access of a caller that holds the listed capabilities and is a member of the listed
// projects with the role; owns lists the projects it may administer (an Owner through a session).
type projectCaller struct {
	caps    map[string]bool
	members map[string]authz.ProjectRole
	owns    map[string]bool
	// anonymous: the caller sent no credential, so the engine answers Unauthenticated where a signed-in caller gets Forbidden.
	anonymous bool
}

func (c projectCaller) Require(_ context.Context, permission string) error {
	if c.caps[permission] {
		return nil
	}
	if c.anonymous {
		return errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "Authentication is required.")
	}
	return errs.E(errs.Forbidden, errs.CodeForbidden, "The operation is not permitted.")
}

func (c projectCaller) Holds(_ context.Context, permission string) (bool, error) {
	return c.caps[permission], nil
}

func (c projectCaller) Memberships(context.Context) ([]authz.Membership, error) {
	var out []authz.Membership
	for k, r := range c.members {
		out = append(out, authz.Membership{Key: k, Role: r})
	}
	return out, nil
}

func (c projectCaller) Owns(_ context.Context, project string) (bool, error) {
	return c.owns[project], nil
}

func codeOf(t *testing.T, err error) (errs.Kind, string) {
	t.Helper()
	var e *errs.Error
	if !errors.As(err, &e) {
		t.Fatalf("not a problem error: %v", err)
	}
	return e.Kind, e.Code
}

func TestR_AUTHZ_026_TheDeclarationOfAProjectRole(t *testing.T) {
	t.Run("R-AUTHZ-026 parseRequirement reads permission with project and projectRole and refuses another role", func(t *testing.T) {
		q, err := parseRequirement(map[string]any{"permission": "identities:write", "project": "path.projectKey", "projectRole": "owner"})
		if err != nil || q.Permission != "identities:write" || q.ProjectRole != "owner" || q.Project != "path.projectKey" {
			t.Fatalf("%+v %v", q, err)
		}
		if q, err = parseRequirement(map[string]any{"permission": "projects:read", "projectRole": "reader"}); err != nil || q.ProjectRole != "reader" || q.Project != "" {
			t.Fatalf("%+v %v", q, err)
		}
		if _, err := parseRequirement(map[string]any{"permission": "policies:write", "projectRole": "everything"}); err == nil {
			t.Error("an unknown role was accepted")
		}
		if _, err := parseRequirement(map[string]any{"permission": "policies:write", "project": "projectKey", "projectRole": "owner"}); err == nil {
			t.Error("a project that is no value expression was accepted")
		}
		if _, err := parseRequirement(map[string]any{"role": "admin", "projectRole": "owner"}); err == nil {
			t.Error("projectRole next to a role was accepted")
		}
	})
	t.Run("R-AUTHZ-026 the action form needs a project source", func(t *testing.T) {
		q, err := parseRequirement(map[string]any{"action": "read", "repository": "path.repoKey", "project": "path.projectKey"})
		if err != nil || q.Project != "path.projectKey" || q.Repository != "path.repoKey" {
			t.Fatalf("%+v %v", q, err)
		}
		if _, err := parseRequirement(map[string]any{"action": "read", "repository": "path.repoKey"}); err == nil {
			t.Error("an action declaration without a project was accepted")
		}
	})

	call := func(c projectCaller, path string) int {
		s := newSetup(t, func(o *Options) { o.Access = c }, authed)
		return s.get(path).Code
	}
	t.Run("R-AUTHZ-026 the shared step admits the capability and a member of a project, and refuses the rest", func(t *testing.T) {
		// The project service is not wired in this setup: an admitted caller reaches the handler, which answers 503. The members
		// list keeps the declaration; the project list and the project itself are public and decide in the handler (R-AUTHZ-035 rule 8).
		const path = "/api/v1/projects/web/members"
		if got := call(projectCaller{caps: map[string]bool{"projects:read": true}}, path); got != 503 {
			t.Errorf("capability: %d", got)
		}
		if got := call(projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleReader}}, path); got != 503 {
			t.Errorf("member: %d", got)
		}
		if got := call(projectCaller{}, path); got != 404 {
			t.Errorf("neither: %d, want 404: a project the caller is no member of answers like a missing one", got)
		}
	})
	t.Run("R-AUTHZ-026 the owner role of the declaration asks for the administration of the addressed project", func(t *testing.T) {
		const path = "/api/v1/projects/web/principals?q=al"
		if got := call(projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleOwner}, owns: map[string]bool{"web": true}}, path); got != 503 {
			t.Errorf("owner: %d", got)
		}
		if got := call(projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleMaintainer}}, path); got != 403 {
			t.Errorf("maintainer: %d", got)
		}
		if got := call(projectCaller{members: map[string]authz.ProjectRole{"shop": authz.ProjectRoleOwner}, owns: map[string]bool{"shop": true}}, path); got != 404 {
			t.Errorf("owner of another project: %d, want 404: a project the caller is no member of answers like a missing one", got)
		}
	})
	t.Run("R-CI-019 the maintainer role of the declaration admits a Maintainer and an Owner of the project, not a Developer", func(t *testing.T) {
		// The CI service is not wired in this setup: an admitted caller reaches the handler, which answers 503.
		const path = "/api/v1/projects/web/ci/mappings"
		for name, tc := range map[string]struct {
			c    projectCaller
			want int
		}{
			"a Maintainer":                    {projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleMaintainer}}, 503},
			"an Owner":                        {projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleOwner}, owns: map[string]bool{"web": true}}, 503},
			"the holder of ci:read":           {projectCaller{caps: map[string]bool{"ci:read": true}}, 503},
			"a Developer":                     {projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleDeveloper}}, 403},
			"a Reader":                        {projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleReader}}, 403},
			"a Maintainer of another project": {projectCaller{members: map[string]authz.ProjectRole{"shop": authz.ProjectRoleMaintainer}}, 404},
		} {
			if got := call(tc.c, path); got != tc.want {
				t.Errorf("%s: %d, want %d", name, got, tc.want)
			}
		}
	})
	t.Run("R-AUTHZ-026 a Maintainer's PATCH of a repository's settings is refused, an Owner's reaches the handler", func(t *testing.T) {
		// The repository service is not wired in this setup: an admitted caller reaches the handler, which answers 503.
		patch := func(c projectCaller) int {
			s := newSetup(t, func(o *Options) { o.Access = c }, authed)
			return s.do(http.MethodPatch, "/api/v1/projects/web/repositories/npm-local", `{"visibility":{"artifacts":"public"}}`,
				map[string]string{"Content-Type": "application/merge-patch+json", "If-Match": `"1"`}).Code
		}
		if got := patch(projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleMaintainer}}); got != 403 {
			t.Errorf("maintainer: %d, want 403", got)
		}
		if got := patch(projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleOwner}, owns: map[string]bool{"web": true}}); got != 503 {
			t.Errorf("owner: %d, want the handler's 503", got)
		}
	})
	t.Run("R-API-082 the owner role without a project source admits an Owner of any project", func(t *testing.T) {
		// GET /api/v1/limits/profiles: limits:read or an Owner of any project. Without the limits area wired, an admitted caller
		// reaches the handler, which answers 503.
		const path = "/api/v1/limits/profiles"
		if got := call(projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleOwner}, owns: map[string]bool{"web": true}}, path); got != 503 {
			t.Errorf("owner of a project: %d", got)
		}
		if got := call(projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleOwner}}, path); got != 403 {
			t.Errorf("owner role through a narrow token: %d, want 403", got)
		}
		if got := call(projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleMaintainer}}, path); got != 403 {
			t.Errorf("maintainer: %d, want 403", got)
		}
	})
	t.Run("R-AUTHZ-026 a holder of projects:read, the auditor, keeps 403 where a non-member gets 404", func(t *testing.T) {
		const path = "/api/v1/projects/web/service-accounts"
		if got := call(projectCaller{caps: map[string]bool{"projects:read": true}}, path); got != 403 {
			t.Errorf("auditor: %d, want 403: it reads every project, so the project is not hidden from it", got)
		}
		if got := call(projectCaller{}, path); got != 404 {
			t.Errorf("non-member: %d, want 404", got)
		}
	})
	t.Run("R-AUTHZ-026 an anonymous caller gets 401", func(t *testing.T) {
		s := newSetup(t, func(o *Options) { o.Access = projectCaller{anonymous: true} }, nil)
		if got := s.get("/api/v1/projects/web/members").Code; got != 401 {
			t.Errorf("anonymous: %d", got)
		}
	})
}

// TestR_AUTHZ_026_WhoWritesAProjectsPolicyDecidesWhatTheAnswerTells: the holder of the capability is told everything, an Owner and a
// delegated manager only what lies in the project (Q-AUTHZ-197); each caller counts as the first it is.
func TestR_AUTHZ_026_WhoWritesAProjectsPolicyDecidesWhatTheAnswerTells(t *testing.T) {
	owns := map[string]bool{"web": true}
	for name, tc := range map[string]struct {
		c    projectCaller
		want policyStanding
	}{
		"the holder of the capability":         {projectCaller{caps: map[string]bool{capPoliciesWrite: true}}, asHolder},
		"a holder who is an Owner":             {projectCaller{caps: map[string]bool{capPoliciesWrite: true}, owns: owns}, asHolder},
		"an Owner":                             {projectCaller{owns: owns}, asOwner},
		"an Owner with the capability to read": {projectCaller{caps: map[string]bool{capPoliciesRead: true}, owns: owns}, asOwner},
		"an Owner of another project":          {projectCaller{owns: map[string]bool{"shop": true}}, asDelegate},
		"a delegated manager":                  {projectCaller{}, asDelegate},
	} {
		got, err := New(Options{Access: tc.c}).policyStanding(t.Context(), "web", capPoliciesWrite)
		if err != nil || got != tc.want {
			t.Errorf("%s: %v %v, want %v", name, got, err, tc.want)
		}
	}
}

// projectSeen records the project each Require saw in its context, the one the refusal's event names.
type projectSeen struct {
	projectCaller
	seen *[]string
}

func (c projectSeen) Require(ctx context.Context, permission string) error {
	*c.seen = append(*c.seen, authz.RequestProjectFrom(ctx))
	return c.projectCaller.Require(ctx, permission)
}

func TestR_AUTHZ_029_TheRefusalOfADelegateNamesTheProject(t *testing.T) {
	var seen []string
	c := projectSeen{projectCaller: projectCaller{members: map[string]authz.ProjectRole{"shop": authz.ProjectRoleOwner}, owns: map[string]bool{"shop": true}}, seen: &seen}
	s := newSetup(t, func(o *Options) { o.Access = c }, authed)
	if got := s.get("/api/v1/projects/web/principals?q=al").Code; got != 404 {
		t.Fatalf("owner of another project: %d, want 404", got)
	}
	if len(seen) != 1 || seen[0] != "web" {
		t.Fatalf("Require saw the projects %q, want [web]: the authz.denied event names the project the operation addresses", seen)
	}
}

func TestR_AUTHZ_029_TheHiddenTokenRecordsTheRefusal(t *testing.T) {
	var seen []string
	s := New(Options{Access: projectSeen{seen: &seen}})
	s.recordHidden(t.Context(), "tokens:read", token.Record{Owner: token.Owner{Kind: "user", ID: "u-1"}})
	if len(seen) != 1 || seen[0] != "" {
		t.Fatalf("Require saw %q: the 404 of a hidden token records the refusal of the capability once", seen)
	}
}

func TestR_AUTHZ_026_TheProjectOperationsAnswer503WithoutAService(t *testing.T) {
	s := newSetup(t, func(o *Options) { o.Access = allowAll{} }, authed)
	for _, path := range []string{"/api/v1/projects", "/api/v1/projects/web"} {
		if w := s.get(path); w.Code != 503 {
			t.Errorf("GET %s: %d %s", path, w.Code, w.Body.String())
		}
	}
}
