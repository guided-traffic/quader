//go:build integration

package ci

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The CI view (R-CI-036): every mapping by pipeline and by repository with the grants it gives, resolved from the grant
// index, and an edit through the row's own route and ETag. One web replica; three mappings, two policies, four repositories.

const (
	viewPipelines    = "/api/v1/ci/view/pipelines"
	viewRepositories = "/api/v1/ci/view/repositories"
)

// viewEnv seeds gitlab-main (private) with three mappings: web-main-read (system tier) and web/web-main-publish (the project
// web's) pin the project 4242 and the branch main, so they are one pipeline; acme-group-read pins the group 77. The policy
// ci-read-global covers data/other-npm, the project policy web/ci-read covers web/web-npm; data/shared-npm is internal and
// web/web-docs is reached by nothing.
func viewEnv(t *testing.T) (*env, *testenv.Replica) {
	t.Helper()
	e := newEnv(t, options{})
	a := e.web("web-a")
	e.issuer(t, a, "gitlab-main", false)
	for _, key := range []string{"web", "data"} {
		wantStatus(t, e.do(a, "POST", "/api/v1/projects", map[string]any{"key": key, "displayName": key}), 201, "")
	}
	for _, repo := range []string{"web/web-npm", "web/web-docs", "data/other-npm", "data/shared-npm"} {
		e.stack.Repository(repo, "local", "npm", "{}")
	}
	e.exec(`UPDATE project SET visibility = 'internal' WHERE key = 'data'`)
	e.exec(`UPDATE repositories SET visibility_artifacts = 'internal' WHERE key = 'shared-npm'`)
	e.stack.Policy("ci-read-global", nil, []string{"data/other-npm"})
	wantStatus(t, e.do(a, "POST", "/api/v1/projects/web/policies", map[string]any{
		"name": "ci-read", "resources": map[string]any{"repositories": []string{"web-npm"}}, "entries": []any{},
	}), 201, "")
	main := all(eq("project_id", "4242"), eq("ref", "main"))
	wantStatus(t, e.do(a, "POST", mappingsOf("gitlab-main"), mapping("web-main-read", 10, main,
		map[string]any{"policies": []string{"ci-read-global"}})), 201, "")
	wantStatus(t, e.do(a, "POST", projectMappings("web"), mapping("web-main-publish", 10,
		all(eq("ref", "main"), eq("project_id", "4242"), eq("ref_protected", true)),
		map[string]any{"policies": []string{"ci-read"}, "inline": []any{inline("web-npm", []string{"@acme/*"}, "read", "deploy")}},
		map[string]any{"issuer": "gitlab-main"})), 201, "")
	wantStatus(t, e.do(a, "POST", mappingsOf("gitlab-main"), mapping("acme-group-read", 20, all(eq("namespace_id", "77")),
		grants(map[string]any{"repositories": []string{"data/*"}, "actions": []string{"read"}, "packages": map[string]any{"include": []string{"*"}}}))), 201, "")
	e.exec(`INSERT INTO ci_token_issuances (token_id, issuer_id, mapping_ids, mapping_names, repository_id, repository_path, job_id, claims,
	                                        grants, granted_scope, issued_at, expires_at)
	        SELECT gen_random_uuid(), i.id, '{}', '{}', '4242', 'acme/web', '9', '{}'::jsonb, '{}'::jsonb, 'read', now(), now() + interval '1 hour'
	          FROM ci_issuers i WHERE i.name = 'gitlab-main'`)
	e.bump("authz", nil)
	e.grantsSettled(a)
	return e, a
}

// grantLines are a pipeline's grants as "<mapping> <kind> <policy> <actions> <repositories>", one per grant.
func grantLines(t *testing.T, p map[string]any) []string {
	t.Helper()
	var out []string
	for _, m := range p["mappings"].([]any) {
		vm := m.(map[string]any)
		name := vm["mapping"].(map[string]any)["name"].(string)
		for _, g := range vm["grants"].([]any) {
			gm := g.(map[string]any)
			var repos []string
			for _, r := range gm["repositories"].([]any) {
				repos = append(repos, r.(map[string]any)["repository"].(string))
			}
			policy, _ := gm["policy"].(string)
			out = append(out, strings.Join([]string{name, gm["kind"].(string), policy, strings.Join(strs(gm["actions"]), ","), strings.Join(repos, ",")}, " "))
		}
	}
	slices.Sort(out)
	return out
}

func viewItems(t *testing.T, a testenv.Answer) []map[string]any {
	t.Helper()
	wantStatus(t, a, 200, "")
	var out []map[string]any
	for _, it := range a.JSON(t)["items"].([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}

func TestR_CI_036_TheViewListsEveryGrantOnceByPipelineAndByRepository(t *testing.T) {
	e, a := viewEnv(t)
	t.Run("R-CI-036 by pipeline: the two mappings of one pin are one row, each grant once with its repositories", func(t *testing.T) {
		e := e.at(t)
		ps := viewItems(t, e.do(a, "GET", viewPipelines, nil))
		if len(ps) != 2 {
			t.Fatalf("%d pipelines: %v", len(ps), ps)
		}
		web, group := ps[0], ps[1]
		if web["name"] != "acme/web" || web["pin"].(map[string]any)["kind"] != "repository" || !slices.Equal(strs(web["ref"]), []string{"main"}) ||
			web["lastExchangeAt"] == nil || web["writes"] != true {
			t.Errorf("the web pipeline is %v", web)
		}
		want := []string{
			"web-main-publish inline  deploy,read web/web-npm",
			"web-main-publish policy web/ci-read read web/web-npm",
			"web-main-read policy ci-read-global read data/other-npm",
		}
		if got := grantLines(t, web); !slices.Equal(got, want) {
			t.Errorf("the web pipeline's grants are\n%q\nwant\n%q", got, want)
		}
		if group["pin"].(map[string]any)["kind"] != "tenant" || group["writes"] != false || group["name"] != nil {
			t.Errorf("the group pipeline is %v", group)
		}
		if got := grantLines(t, group); !slices.Equal(got, []string{"acme-group-read inline  read data/other-npm,data/shared-npm"}) {
			t.Errorf("the group pipeline's grants are %q", got)
		}
		routes := map[string]string{}
		for _, m := range web["mappings"].([]any) {
			vm := m.(map[string]any)
			routes[vm["mapping"].(map[string]any)["name"].(string)] = vm["route"].(string)
		}
		if routes["web-main-publish"] != "/api/v1/projects/web/ci/mappings/gitlab-main/web-main-publish" ||
			routes["web-main-read"] != "/api/v1/ci/issuers/gitlab-main/mappings/web-main-read" {
			t.Errorf("routes %v", routes)
		}
		writes := viewItems(t, e.do(a, "GET", viewPipelines+"?writes=true", nil))
		byRepo := viewItems(t, e.do(a, "GET", viewPipelines+"?repository="+url.QueryEscape("data/shared-npm"), nil))
		if len(writes) != 1 || writes[0]["key"] != web["key"] || len(byRepo) != 1 || byRepo[0]["key"] != group["key"] {
			t.Errorf("writes only %d, by data/shared-npm %d", len(writes), len(byRepo))
		}
		first := e.do(a, "GET", viewPipelines+"?limit=1", nil)
		next, _ := first.JSON(t)["nextCursor"].(string)
		if rows := viewItems(t, first); len(rows) != 1 || next == "" {
			t.Fatalf("the first page of one: %v", first.JSON(t))
		}
		if rows := viewItems(t, e.do(a, "GET", viewPipelines+"?limit=1&cursor="+url.QueryEscape(next), nil)); len(rows) != 1 || rows[0]["key"] != group["key"] {
			t.Errorf("the second page is %v", rows)
		}
	})
	t.Run("R-CI-036 by repository: each reached repository once with its pipelines, and the internal one every token of the private issuer reads", func(t *testing.T) {
		e := e.at(t)
		rs := viewItems(t, e.do(a, "GET", viewRepositories, nil))
		var got []string
		for _, r := range rs {
			var ps []string
			for _, p := range r["pipelines"].([]any) {
				pm := p.(map[string]any)
				ps = append(ps, pm["name"].(string)+":"+strings.Join(strs(pm["actions"]), ","))
			}
			got = append(got, r["repository"].(string)+" "+strings.Join(ps, " ")+" every="+map[bool]string{true: "yes", false: "no"}[r["everyPrivateCiToken"] == true])
		}
		want := []string{"data/other-npm 77:read acme/web:read every=no", "data/shared-npm 77:read every=yes", "web/web-npm acme/web:deploy,read every=no"}
		if !slices.Equal(got, want) {
			t.Errorf("repositories\n%q\nwant\n%q", got, want)
		}
	})
	t.Run("R-CI-036 an edit is the row's PUT with its ETag; a stale one answers 412", func(t *testing.T) {
		e := e.at(t)
		web := viewItems(t, e.do(a, "GET", viewPipelines+"?q=web-main-read", nil))[0]
		var route, tag string
		var body map[string]any
		for _, m := range web["mappings"].([]any) {
			vm := m.(map[string]any)
			if vm["mapping"].(map[string]any)["name"] == "web-main-read" {
				route, tag, body = vm["route"].(string), vm["etag"].(string), vm["mapping"].(map[string]any)
			}
		}
		body["enabled"] = false
		wantStatus(t, e.do(a, "PUT", route, body, "If-Match", tag), 200, "")
		body["enabled"] = true
		wantStatus(t, e.do(a, "PUT", route, body, "If-Match", tag), 412, "")
		after := viewItems(t, e.do(a, "GET", viewPipelines+"?q=web-main-read", nil))[0]
		for _, m := range after["mappings"].([]any) {
			vm := m.(map[string]any)
			if vm["mapping"].(map[string]any)["name"] == "web-main-read" && (vm["mapping"].(map[string]any)["enabled"] != false || vm["etag"] == tag) {
				t.Errorf("the view reads the mapping as %v with the ETag %v", vm["mapping"], vm["etag"])
			}
		}
	})
}
