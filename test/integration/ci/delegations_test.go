//go:build integration

package ci

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// Delegated mapping management (R-CI-023): an administrator delegates the mappings of GitLab project 4242 to bob, who
// may grant read and deploy on it/npm-team-a. One web replica, three repositories of a few bytes, one exchange per step.

func delegationsOf(issuer string) string { return issuersPath + "/" + issuer + "/delegations" }

// teamAJob is a protected tag pipeline of GitLab project 4242 (namespace 4711), the job of the acceptance criteria.
func teamAJob() oidcstub.MintOptions {
	return oidcstub.MintOptions{Claims: map[string]any{"project_id": "4242", "job_project_id": "4242"}}
}

// teamAPublish is the delegate's mapping of the acceptance criterion: project 4242 deploys on it/npm-team-a.
func teamAPublish(name, projectID, repo string) map[string]any {
	return mapping(name, 10, all(eq("project_id", projectID), eq("ref_protected", true), map[string]any{"claim": "pipeline_source", "in": []string{"push", "web"}}),
		grants(inline(repo, []string{"@acme/*"}, "read", "deploy")))
}

func TestR_CI_023_ADelegateManagesTheMappingsOfItsDelegation(t *testing.T) {
	x := newXEnv(t, options{})
	x.stack.Repository("npm-team-a", "local", "npm", `{"local":{"packageOwnership":"off"}}`)
	a := x.web("web-a")
	x.issuer(a)

	created := x.do(a, "POST", delegationsOf(xIssuer), map[string]any{
		"delegate": "user:bob", "allowedRepositoryIds": []string{"4242"}, "allowedRepositories": []string{"it/npm-team-a"},
		"allowedActions": []string{"read", "deploy"}, "maxTtlSeconds": 900,
	})
	wantStatus(t, created, 201, "")
	d := created.JSON(t)
	id, _ := d["id"].(string)
	tier := "delegation:" + id
	if d["tier"] != tier || d["delegate"] != "user:bob" || etag(created) == "" {
		t.Fatalf("the delegation answered %s", created.Body)
	}
	bob := func(method, path string, body any, hdr ...string) testenv.Answer {
		return x.as(a, x.bobPAT, method, path, body, hdr...)
	}
	inTier := mappingsOf(xIssuer) + "?tier=" + tier

	t.Run("the delegate is admitted on its own delegation's tier only", func(t *testing.T) {
		x := x.at(t)
		wantStatus(t, bob("GET", mappingsOf(xIssuer), nil), 403, "forbidden")
		wantStatus(t, bob("GET", delegationsOf(xIssuer), nil), 403, "forbidden")
		own := bob("GET", delegationsOf(xIssuer)+"/"+id, nil)
		wantStatus(t, own, 200, "")
		// The delegate reads no issuer: its delegation says what a mapping of the issuer needs (R-UI-035).
		if p, _ := own.JSON(t)["issuerProfile"].(map[string]any); p["name"] != xIssuer || p["kind"] == "" {
			t.Errorf("the delegate's delegation names the issuer profile %v", own.JSON(t)["issuerProfile"])
		}
		wantStatus(t, x.as(a, x.alicePAT, "GET", inTier, nil), 403, "forbidden")
		me := bob("GET", "/api/v1/authz/me", nil)
		wantStatus(t, me, 200, "")
		if refs, _ := me.JSON(t)["ciDelegations"].([]any); len(refs) != 1 || refs[0].(map[string]any)["id"] != id {
			t.Errorf("bob's /authz/me names the delegations %v", me.JSON(t)["ciDelegations"])
		}
	})

	r := bob("POST", inTier, teamAPublish("team-a-publish", "4242", "it/npm-team-a"))
	wantStatus(t, r, 201, "")
	if m := r.JSON(t); m["tier"] != tier || m["delegation"] != id || m["maxTtlSeconds"] != float64(900) {
		t.Errorf("the delegated mapping is %s", r.Body)
	}
	if loc := r.Header.Get("Location"); !strings.HasSuffix(loc, "/mappings/team-a-publish?tier="+tier) {
		t.Errorf("Location = %q", loc)
	}
	if x.number("SELECT count(*) FROM principal WHERE kind = 'ci_mapping' AND name = $1", xIssuer+"/"+tier+"/team-a-publish") != 1 {
		t.Error("no principal <issuer>/delegation:<id>/<name> (Q-CI-94)")
	}

	t.Run("R-CI-023 a mapping outside the delegation answers 403 outside_delegation", func(t *testing.T) {
		for name, tc := range map[string]struct {
			body  map[string]any
			field string
		}{
			"pinned to project 5000":      {teamAPublish("team-b", "5000", "it/npm-team-a"), "/match outside_delegation"},
			"granting on it/npm-internal": {teamAPublish("internal", "4242", "it/npm-internal"), "/grants/inline/0/repositories/0 outside_delegation"},
			"naming a policy": {
				mapping("reader", 20, all(eq("project_id", "4242")), map[string]any{"policies": []string{"ci-read-internal"}}),
				"/grants/policies outside_delegation",
			},
		} {
			t.Run(name, func(t *testing.T) {
				r := bob("POST", inTier, tc.body)
				wantStatus(t, r, 403, "outside_delegation")
				if !slices.Contains(problemFields(t, r), tc.field) {
					t.Errorf("the refusal names %v, want %s", problemFields(t, r), tc.field)
				}
			})
		}
		// The save rules of R-CI-010 and R-CI-011 apply as to every mapping: a write needs the protection claim.
		unprotected := mapping("unprotected", 30, all(eq("project_id", "4242")), grants(inline("it/npm-team-a", []string{"*"}, "deploy")))
		wantStatus(t, bob("POST", inTier, unprotected), 422, "unprotected_write")
	})

	t.Run("R-CI-023 a policy entry never names a delegated mapping", func(t *testing.T) {
		x := x.at(t)
		pol := x.do(a, "GET", "/api/v1/permission-policies/ci-read-internal", nil)
		wantStatus(t, pol, 200, "")
		body := pol.JSON(t)
		body["entries"] = append(body["entries"].([]any), map[string]any{"principal": "ci:" + xIssuer + "/" + tier + "/team-a-publish", "actions": []string{"read"}})
		wantStatus(t, x.do(a, "PUT", "/api/v1/permission-policies/ci-read-internal", body, "If-Match", etag(pol)), 422, "principal_not_allowed")
	})

	// The second criterion: a system mapping grants project 4242 read on it/npm-all, the delegated one deploy on
	// it/npm-team-a; the job of project 4242 carries both, and nothing else.
	x.addMapping(a, mapping("all-read", 100, all(eq("project_id", "4242")), grants(inline("it/npm-all", []string{"*"}, "read"))))
	g := wantToken(t, x.exchange(a, x.mint(teamAJob())))
	if !slices.Equal(g.Mappings, []string{"all-read", tier + "/team-a-publish"}) {
		t.Fatalf("the token's mappings are %v, want the system mapping and the delegated one", g.Mappings)
	}
	if g.ExpiresIn > 900 {
		t.Errorf("the token lives %d s, beyond the delegation's 900", g.ExpiresIn)
	}
	mustStatus(t, "a read of it/npm-all", x.stack.Do(a, "GET", npmBase("it/npm-all")+"-/whoami", g.Token, nil), 200)
	mustStatus(t, "the delegated publish", x.stack.Do(a, "PUT", npmPath("it/npm-team-a", "@acme/a"), g.Token, npmBody(t, "@acme/a", "1.0.0")), 201)
	mustStatus(t, "a publish outside both", x.stack.Do(a, "PUT", npmPath("it/npm-internal", "@acme/b"), g.Token, npmBody(t, "@acme/b", "1.0.0")), 403)

	t.Run("R-CI-023 a narrowing that would leave a mapping outside is refused", func(t *testing.T) {
		x := x.at(t)
		cur := x.do(a, "GET", delegationsOf(xIssuer)+"/"+id, nil)
		body := cur.JSON(t)
		body["allowedRepositories"] = []string{"it/npm-team-b"}
		r := x.do(a, "PUT", delegationsOf(xIssuer)+"/"+id, body, "If-Match", etag(cur))
		wantStatus(t, r, 409, "mappings_outside_delegation")
		if list := strs(r.JSON(t)["mappings"]); !slices.Equal(list, []string{xIssuer + "/" + tier + "/team-a-publish"}) {
			t.Errorf("the refusal names %v", list)
		}
		body["allowedRepositories"] = []string{"it/npm-team-a", "it/npm-team-b"}
		wantStatus(t, x.do(a, "PUT", delegationsOf(xIssuer)+"/"+id, body), 428, "precondition_required")
		wantStatus(t, x.do(a, "PUT", delegationsOf(xIssuer)+"/"+id, body, "If-Match", etag(cur)), 200, "")
	})

	t.Run("R-CI-023 deleting the delegation deletes its mappings and ends what they gave", func(t *testing.T) {
		x := x.at(t)
		wantStatus(t, x.do(a, "DELETE", delegationsOf(xIssuer)+"/"+id, nil), 204, "")
		x.settled()
		if n := x.number("SELECT count(*) FROM ci_mappings WHERE tier = $1", tier); n != 0 {
			t.Errorf("%d mappings of the delegation remain", n)
		}
		if dd := x.eventDetails("ci.mapping.deleted"); dd["delegation"] != id || dd["cascade"] != true {
			t.Errorf("ci.mapping.deleted carries %v", dd)
		}
		if dd := x.eventDetails("ci.delegation.deleted"); dd["mappings"] != float64(1) {
			t.Errorf("ci.delegation.deleted carries %v", dd)
		}
		mustStatus(t, "the delegated publish after the delete", x.stack.Do(a, "PUT", npmPath("it/npm-team-a", "@acme/c"), g.Token, npmBody(t, "@acme/c", "1.0.0")), 403)
		mustStatus(t, "the system read after the delete", x.stack.Do(a, "GET", npmBase("it/npm-all")+"-/whoami", g.Token, nil), 200)
		wantStatus(t, bob("GET", inTier, nil), 403, "forbidden")
	})

	t.Run("R-CI-023 a deleted delegate leaves its delegation without one", func(t *testing.T) {
		x := x.at(t)
		x.stack.User("member-of-team-ci", "team-ci")
		r := x.do(a, "POST", delegationsOf(xIssuer), map[string]any{
			"delegate": "group:team-ci", "allowedTenantIds": []string{"4711"}, "allowedRepositories": []string{"it/npm-team-*"}, "allowedActions": []string{"read"},
		})
		wantStatus(t, r, 201, "")
		gid, _ := r.JSON(t)["id"].(string)
		wantStatus(t, x.do(a, "DELETE", "/api/v1/groups/team-ci", nil), 204, "")
		got := x.do(a, "GET", delegationsOf(xIssuer)+"/"+gid, nil)
		wantStatus(t, got, 200, "")
		if v, present := got.JSON(t)["delegate"]; !present || v != nil {
			t.Errorf("the delegation names the delegate %v after the group's delete", v)
		}
	})
}
