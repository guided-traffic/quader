//go:build integration

package ci

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// A project's Maintainer writes the project's CI mappings within its own rights (R-CI-019, Q-CI-97, Q-CI-98): carol is a
// Maintainer of web through a token that inherits her rights and through one scoped to read and deploy on web/web-npm; dave is a
// Developer. One web replica, two repositories of a few bytes, one exchange.

// maintainerPublish is a mapping of the project web for the double's project 1234 on protected refs.
func maintainerPublish(name string, priority int, repo string, actions ...string) map[string]any {
	return mapping(name, priority, all(eq("project_id", "1234"), eq("ref_protected", true)),
		grants(inline(repo, []string{"@acme/*"}, actions...)), map[string]any{"issuer": xIssuer})
}

func TestR_CI_019_AMaintainerWritesTheProjectsMappingsWithinItsOwnRights(t *testing.T) {
	x := newXEnv(t, options{})
	a := x.web("web-a")
	x.issuer(a)
	wantStatus(t, x.do(a, "POST", "/api/v1/projects", map[string]any{"key": "web", "displayName": "Web"}), 201, "")
	x.stack.Repository("web/web-npm", "local", "npm", `{"local":{"packageOwnership":"off"}}`)
	x.stack.Repository("web/web-nuget", "local", "nuget", "{}")
	carol, dave := x.stack.User("carol"), x.stack.User("dave")
	wide := x.stack.Token(carol, scope.Scope{Inherit: true, Admin: true})
	narrow := x.stack.Token(carol, scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"web/web-npm"}, Actions: []string{"read", "deploy"}}}})
	davePAT := x.stack.Token(dave, scope.Scope{Inherit: true, Admin: true})
	x.addMember("web", carol.ID, "maintainer")
	epoch := x.addMember("web", dave.ID, "developer")
	as := func(tok, method, path string, body any, hdr ...string) testenv.Answer {
		return x.as(a, tok, method, path, body, append([]string{"Quader-Authz-Min-Epoch", epoch}, hdr...)...)
	}
	path := projectMappings("web")

	t.Run("R-CI-019 a Developer and a non-member do not reach the project's CI routes", func(t *testing.T) {
		for _, op := range []struct{ method, path string }{{"GET", path}, {"POST", path}, {"GET", "/api/v1/projects/web/ci/issuers"}, {"GET", "/api/v1/projects/web/ci/issuances"}} {
			wantStatus(t, as(davePAT, op.method, op.path, maintainerPublish("dave", 900, "web-npm", "read")), 403, "forbidden")
			wantStatus(t, as(x.alicePAT, op.method, op.path, maintainerPublish("alice", 901, "web-npm", "read")), 404, "not_found")
		}
	})

	t.Run("R-CI-019 the Maintainer reads the issuers and the mappings", func(t *testing.T) {
		wantStatus(t, as(wide, "GET", "/api/v1/projects/web/ci/issuers", nil), 200, "")
		wantStatus(t, as(narrow, "GET", path, nil), 200, "")
	})

	created := as(narrow, "POST", path, maintainerPublish("carol-publish", 10, "web-npm", "read", "deploy"))
	wantStatus(t, created, 201, "")
	if by := created.JSON(t)["createdBy"]; by != "user:carol" {
		t.Errorf("the mapping names its creator %v, want user:carol: an Owner sees who wrote it", by)
	}

	t.Run("R-CI-019 what the Maintainer does not hold itself answers 403 outside_own_rights at the member", func(t *testing.T) {
		for name, tc := range map[string]struct {
			body  map[string]any
			field string
		}{
			"a repository its token does not reach": {maintainerPublish("carol-nuget", 20, "web-nuget", "read"), "/grants/inline/0/actions/0 outside_own_rights"},
			"an action its token does not hold":     {maintainerPublish("carol-overwrite", 21, "web-npm", "read", "deploy", "overwrite"), "/grants/inline/0/actions/2 outside_own_rights"},
			"a class that may reach beyond":         {maintainerPublish("carol-any", 22, "@any", "read"), "/grants/inline/0/repositories/0 outside_own_rights"},
		} {
			t.Run(name, func(t *testing.T) {
				r := as(narrow, "POST", path, tc.body)
				wantStatus(t, r, 403, "outside_own_rights")
				if !slices.Contains(problemFields(t, r), tc.field) {
					t.Errorf("the refusal names %v, want %s", problemFields(t, r), tc.field)
				}
			})
		}
	})

	t.Run("R-CI-019 through a credential that holds its role on every repository the Maintainer grants with a class", func(t *testing.T) {
		wantStatus(t, as(wide, "POST", path, maintainerPublish("carol-all", 30, "@any", "read", "deploy", "overwrite")), 201, "")
		// The same Maintainer through its narrow token changes only a mapping it could have written with it (Q-CI-98).
		wantStatus(t, as(narrow, "DELETE", path+"/"+xIssuer+"/carol-all", nil), 403, "outside_own_rights")
		wantStatus(t, as(wide, "DELETE", path+"/"+xIssuer+"/carol-all", nil), 204, "")
	})

	// The Maintainer's mapping gives the job what it says: a publish to web/web-npm, nothing on web/web-nuget.
	x.settled()
	g := wantToken(t, x.exchange(a, x.mint(oidcstub.MintOptions{})))
	if !slices.Contains(g.Mappings, "web/carol-publish") {
		t.Fatalf("the token's mappings are %v, want web/carol-publish", g.Mappings)
	}
	mustStatus(t, "the publish the Maintainer's mapping grants", x.stack.Do(a, "PUT", npmPath("web/web-npm", "@acme/a"), g.Token, npmBody(t, "@acme/a", "1.0.0")), 201)
}
