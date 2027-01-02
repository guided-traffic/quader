//go:build integration

package ci

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// The provisioning pipeline (R-CI-040): the owner's "es soll auch wieder möglich sein, die Provisionierung Ci-Token based
// vorzunehmen. Hierfür kann im Admin Panel eine Pipeline gewählt werden." An administrator chooses a pipeline; its job's token
// carries the bundle of Q-AUTHZ-445 when the exchange asks for admin, on the operations declared for provisioning only, under the
// guard of Q-AUTHZ-446, and every write names the job (Q-AUTHZ-447). Integration tier (ci): a web replica for the exchange and an
// api replica for every management call, subject tokens of the issuer double, no package bytes.

func provisioningOf(issuer, name string) string {
	return issuersPath + "/" + issuer + "/provisioning/" + name
}

const provisioningList = "/api/v1/ci/provisioning"

// teamsJob is a job of another GitLab project of the namespace, pinned by the narrowed choice teams.
var teamsJob = oidcstub.MintOptions{Claims: map[string]any{"project_id": "1235", "job_project_id": "1235"}}

// choice is the body of a provisioning choice pinned on a GitLab project's protected refs and the environment production, which
// administers projects ("all" or a list of keys and patterns); priority is unique among the issuer's choices.
func choice(projectID string, priority int, projects any) map[string]any {
	return mapping("", priority, all(eq("project_id", projectID), eq("ref_protected", true), eq("environment", "production")), grants(),
		map[string]any{"provisioning": map[string]any{"projects": projects}})
}

// provisioningEnv is an exchange installation with the issuer of the double, a web replica a for the exchange and an api replica m
// for the management calls; the choice infra administers everything for the double's default job (project 1234), the choice teams
// the projects team-* for project 1235's job.
type provisioningEnv struct {
	*xenv
	a, m *testenv.Replica
}

// at is the provisioningEnv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *provisioningEnv) at(t *testing.T) *provisioningEnv {
	if e == nil {
		return nil
	}
	c := *e
	c.xenv = e.xenv.at(t)
	return &c
}

func newProvisioningEnv(t *testing.T) *provisioningEnv {
	t.Helper()
	x := newXEnv(t, options{})
	e := &provisioningEnv{xenv: x, a: x.web("web-a")}
	e.m = x.stack.Start(t, testenv.ReplicaOptions{Name: "api-m", Role: "api"})
	x.mu.Lock()
	x.reps = append(x.reps, e.m)
	x.mu.Unlock()
	x.issuer(e.m)
	created := x.do(e.m, "PUT", provisioningOf(xIssuer, "infra"), choice("1234", 1, "all"))
	wantStatus(t, created, 201, "")
	if !strings.HasSuffix(created.Header.Get("Location"), provisioningOf(xIssuer, "infra")) || created.JSON(t)["tier"] != "provisioning" {
		t.Fatalf("the create answered %s with Location %q", created.Body, created.Header.Get("Location"))
	}
	wantStatus(t, x.do(e.m, "PUT", provisioningOf(xIssuer, "teams"), choice("1235", 2, []string{"team-*"})), 201, "")
	x.settled()
	return e
}

// admin exchanges a job's subject token for a token whose scope asks for admin and the further items given.
func (e *provisioningEnv) admin(job oidcstub.MintOptions, items ...string) granted {
	e.t.Helper()
	g := wantToken(e.t, e.exchange(e.a, e.mint(job), "scope", strings.Join(append([]string{"admin"}, items...), " ")))
	if !strings.HasPrefix(g.Scope, "admin") {
		e.t.Fatalf("the granted scope %q does not hold admin", g.Scope)
	}
	return g
}

func TestR_CI_040_AChosenPipelineProvisionsAndMeetsTheGuard(t *testing.T) {
	e := newProvisioningEnv(t)
	a, m := e.a, e.m
	// A release mapping of the default job: the job gets a token without admin, which holds nothing of the choice.
	e.addMapping(m, releaseMapping("acme-release", 100))

	plain := wantToken(t, e.exchange(a, e.mint(oidcstub.MintOptions{})))
	if slices.ContainsFunc(plain.Mappings, func(s string) bool { return strings.Contains(s, "infra") }) {
		t.Errorf("a token without admin carries the choice: %v", plain.Mappings)
	}
	wantStatus(t, e.as(m, plain.Token, "POST", "/api/v1/projects", map[string]any{"key": "plain", "displayName": "plain"}), 403, "ci_token_restricted")
	wantOAuth(t, e.exchange(a, e.mint(oidcstub.MintOptions{Claims: map[string]any{"environment": "staging"}}), "scope", "admin"), 400, "invalid_scope", "scope_not_granted")

	// The job asks for admin and the read of the repository it takes its provider from, which the release mapping grants.
	tok := e.admin(oidcstub.MintOptions{}, "read:it/npm-internal").Token
	t.Run("the bundle administers the configuration on the api role", func(t *testing.T) {
		e := e.at(t)
		wantStatus(t, e.as(a, tok, "GET", npmBase("it/npm-internal")+"-/whoami", nil), 200, "")
		wantStatus(t, e.as(m, tok, "POST", "/api/v1/projects", map[string]any{"key": "infra-made", "displayName": "infra-made"}), 201, "")
		wantStatus(t, e.as(m, tok, "POST", "/api/v1/groups", map[string]any{"name": "deployers"}), 201, "")
		wantStatus(t, e.as(m, tok, "PATCH", "/api/v1/groups/deployers/members", map[string]any{"add": []string{"alice"}}), 200, "")
		// A pipeline retries a create whose answer it lost: the same Idempotency-Key answers the first create's answer (R-API-014).
		body := readOnlyMapping("made-by-ci", 50, eq("project_id", "4242"), "it/npm-internal")
		first := e.as(m, tok, "POST", mappingsOf(xIssuer), body, "Idempotency-Key", "provision-made-by-ci")
		wantStatus(t, first, 201, "")
		again := e.as(m, tok, "POST", mappingsOf(xIssuer), body, "Idempotency-Key", "provision-made-by-ci")
		wantStatus(t, again, 201, "")
		if again.Header.Get("Idempotency-Replayed") != "true" || string(again.Body) != string(first.Body) {
			t.Errorf("the retry answered %s (replayed %q), want the first answer %s", again.Body, again.Header.Get("Idempotency-Replayed"), first.Body)
		}
		list := e.as(m, tok, "GET", provisioningList, nil)
		wantStatus(t, list, 200, "")
		if items, _ := list.JSON(t)["items"].([]any); len(items) != 2 {
			t.Errorf("the list holds %d choices, want 2", len(items))
		}
	})
	t.Run("the guard holds whatever the bundle", func(t *testing.T) {
		e := e.at(t)
		e.stack.User("root", "admins")
		e.exec(`INSERT INTO authz_role_binding (role, principal_id) SELECT 'admin', id FROM principal WHERE kind = 'group' AND name = 'admins'`)
		e.stack.ServiceAccount("builder")
		e.bump("authz", nil)
		e.settled()
		for _, tc := range []struct {
			what, method, path string
			body               any
		}{
			{"its own choice", "PUT", provisioningOf(xIssuer, "infra"), choice("1234", 1, "all")},
			{"another choice", "DELETE", provisioningOf(xIssuer, "teams"), nil},
			{"the issuer", "DELETE", issuersPath + "/" + xIssuer, nil},
			{"a role binding", "PUT", "/api/v1/role-bindings/admin/group%3Adeployers", nil},
			{"a user", "POST", "/api/v1/users", map[string]any{"username": "eve"}},
			{"a personal token", "POST", "/api/v1/tokens", map[string]any{"name": "t"}},
			{"a technical token", "POST", "/api/v1/service-accounts/builder/technical-tokens", map[string]any{"name": "t"}},
			{"a group an administrator role is bound to", "PATCH", "/api/v1/groups/admins/members", map[string]any{"add": []string{"alice"}}},
			{"the audit", "GET", "/api/v1/audit/events", nil},
			{"a maintenance task", "POST", "/api/v1/system/tasks/gc/run", nil},
		} {
			if got := e.as(m, tok, tc.method, tc.path, tc.body); got.Status != 403 || got.JSON(t)["code"] != "ci_token_restricted" {
				t.Errorf("%s %s (%s) answered %d %s, want 403 ci_token_restricted", tc.method, tc.path, tc.what, got.Status, got.Body)
			}
		}
	})
	t.Run("a narrowed choice administers its projects only", func(t *testing.T) {
		e := e.at(t)
		teams := e.admin(teamsJob).Token
		wantStatus(t, e.as(m, teams, "POST", "/api/v1/projects", map[string]any{"key": "team-a", "displayName": "team-a"}), 201, "")
		wantStatus(t, e.as(m, teams, "GET", "/api/v1/projects/team-a/service-accounts", nil), 200, "")
		wantStatus(t, e.as(m, teams, "POST", "/api/v1/projects", map[string]any{"key": "shop", "displayName": "shop"}), 403, "ci_token_restricted")
		// The event is of the permission: the project outside the choice is not named (Q-AUTHZ-15550).
		if ev := e.stack.RefusedChange(xIssuer+"/provisioning:teams", "permission", "projects:write", "projects:write"); strings.Contains(ev, "shop") {
			t.Errorf("the event of the refused create names its project: %s", ev)
		}
		wantStatus(t, e.as(m, teams, "GET", "/api/v1/projects/infra-made/service-accounts", nil), 403, "ci_token_restricted")
		wantStatus(t, e.as(m, teams, "POST", mappingsOf(xIssuer), readOnlyMapping("by-teams", 60, eq("project_id", "4243"), "it/npm-internal")), 403, "ci_token_restricted")
	})
	t.Run("a pipeline names no restricted level for a project, and the refusal is in the audit with the project", func(t *testing.T) {
		e := e.at(t)
		e.exec("UPDATE visibility_settings SET restricted_levels = '{public}'")
		defer e.exec("UPDATE visibility_settings SET restricted_levels = '{}'")
		wantStatus(t, e.as(m, tok, "POST", "/api/v1/projects", map[string]any{"key": "open-made", "displayName": "open", "visibility": "public"}),
			403, "visibility_level_restricted")
		wantStatus(t, e.as(m, tok, "PUT", "/api/v1/projects/infra-made/visibility", map[string]any{"level": "public"}, "If-Match", "*"),
			403, "visibility_level_restricted")
		for _, key := range []string{"open-made", "infra-made"} {
			e.stack.RefusedChange(xIssuer+"/provisioning:infra", "project", key, "security-settings:write")
		}
	})
	t.Run("a claim of scope global is ended by a choice of every project alone", func(t *testing.T) {
		e := e.at(t)
		for _, k := range []string{"held", "free"} {
			e.stack.Repository("team-g/"+k, "local", "npm", `{"local":{"autoClaim":false}}`)
		}
		e.exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT r.id, '@corp/**', 'manual', 'global' FROM repositories r
		        JOIN project p ON p.id = r.project_id WHERE p.key = 'team-g' AND r.key = 'held'`)
		e.bump("authz", nil)
		e.settled()
		teams := e.admin(teamsJob).Token
		repos := "/api/v1/projects/team-g/repositories/"
		// The claims themselves are written with manage on the repository, which no CI token holds (R-CI-013).
		for _, t2 := range []string{teams, tok} {
			if a := e.as(m, t2, "PUT", repos+"held/claims", map[string]any{"claims": []any{}}, "If-Match", "*"); a.Status != 403 && a.Status != 404 {
				t.Errorf("a pipeline's write of the claims answers %d %s", a.Status, a.Body)
			}
		}
		wantStatus(t, e.as(m, teams, "DELETE", repos+"held", nil), 403, "forbidden")
		wantStatus(t, e.as(m, teams, "DELETE", repos+"free", nil), 202, "")
		wantStatus(t, e.as(m, tok, "DELETE", repos+"held", nil), 202, "")
	})
}

func TestR_CI_040_DeletingTheChoiceEndsItsTokens(t *testing.T) {
	e := newProvisioningEnv(t)
	a, m := e.a, e.m
	e.addMapping(m, releaseMapping("acme-release", 100))
	tok := e.admin(oidcstub.MintOptions{}).Token
	wantStatus(t, e.as(m, tok, "GET", provisioningList, nil), 200, "")

	wantStatus(t, e.do(m, "DELETE", provisioningOf(xIssuer, "infra"), nil), 204, "")
	// The choice owns the token (Q-CI-128): its end revokes the whole token, the release mapping's grants with it.
	within(t, "the provisioning token ends with its choice", 10*time.Second, func() bool {
		return e.as(a, tok, "GET", "/api/v1/tokens/current", nil).Status == 401
	})
	wantStatus(t, e.as(m, tok, "GET", provisioningList, nil), 401, "")
	wantOAuth(t, e.exchange(a, e.mint(oidcstub.MintOptions{}), "scope", "admin"), 400, "invalid_scope", "scope_not_granted")
	if g := wantToken(t, e.exchange(a, e.mint(oidcstub.MintOptions{}))); slices.ContainsFunc(g.Mappings, func(s string) bool { return strings.Contains(s, "infra") }) {
		t.Errorf("the next token carries the deleted choice: %v", g.Mappings)
	}
}

func TestR_CI_040_TheAuditNamesTheJob(t *testing.T) {
	e := newProvisioningEnv(t)
	m := e.m
	tok := e.admin(oidcstub.MintOptions{}).Token
	wantStatus(t, e.as(m, tok, "POST", "/api/v1/projects", map[string]any{"key": "by-job", "displayName": "by-job"}), 201, "")

	list := e.do(m, "GET", "/api/v1/audit/events?action=authz.project.created", nil)
	wantStatus(t, list, 200, "")
	var actor map[string]any
	for _, it := range list.JSON(t)["items"].([]any) {
		ev := it.(map[string]any)
		if res, _ := ev["resource"].(map[string]any); res["name"] == "by-job" {
			actor, _ = ev["actor"].(map[string]any)
		}
	}
	if actor == nil {
		t.Fatalf("no authz.project.created event of by-job in %s", list.Body)
	}
	if actor["type"] != "ci" || !strings.HasSuffix(actor["name"].(string), "infra") {
		t.Errorf("the actor is %v, want the choice infra of type ci", actor)
	}
	want := map[string]any{
		"issuer": xIssuer, "repositoryId": "1234", "repositoryPath": "acme/billing/invoice-api", "ref": "v1.4.0",
		"environment": "production", "pipelineId": "98765", "jobId": "123456", "triggeredBy": "jdoe",
	}
	job, _ := actor["ci"].(map[string]any)
	for k, v := range want {
		if job[k] != v {
			t.Errorf("actor.ci.%s = %v, want %v (actor.ci %v)", k, job[k], v, job)
		}
	}
}
