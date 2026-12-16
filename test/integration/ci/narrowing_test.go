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

// Issued CI tokens follow a narrowing, groups by ID, a widening refused where it is made (R-CI-013, R-CI-017, R-AUTHZ-002;
// the owner's choice of 2026-11-30). One case per mechanism, one web replica each, bodies of bytes.

// newNarrowEnv is an exchange installation with one web replica, the system mapping acme-release-publish and the project
// web with its repository web-npm, of which bob is Owner.
func newNarrowEnv(t *testing.T) *tierEnv {
	t.Helper()
	x := newXEnv(t, options{valkey: true})
	e := &tierEnv{xenv: x, a: x.web("web-a")}
	e.b = e.a
	x.issuer(e.a)
	x.addMapping(e.a, releaseMapping("acme-release-publish", 100))
	wantStatus(t, x.do(e.a, "POST", "/api/v1/projects", map[string]any{"key": "web", "displayName": "web"}), 201, "")
	x.stack.Repository("web/web-npm", "local", "npm", "{}")
	e.epoch = x.addOwner("web", x.bobID)
	return e
}

// R-CI-017: every edit of a mapping but a pure widening ends what the tokens already issued hold of it, the way a disable
// does: the mapping's share leaves every token that carries it, and a token whose owner it was passes to the remaining
// contribution (Q-CI-70); only a token left with no live contribution is revoked.
func TestR_CI_017_ANarrowingEndsWhatTheIssuedTokensHold(t *testing.T) {
	e := newNarrowEnv(t)
	a := e.a
	e.addProjectMapping("web", projectReader("web", "web-reader"))
	g := wantToken(t, e.exchange(a, e.mint(oidcstub.MintOptions{})))
	if !slices.Equal(g.Mappings, []string{"acme-release-publish", "web/web-reader"}) || !e.reads(a, g.Token, "web/web-npm") {
		t.Fatalf("mappings %v, or the project's share does not read", g.Mappings)
	}
	edit := func(path string, as func(method, path string, body any, hdr ...string) testenv.Answer, change func(map[string]any)) {
		t.Helper()
		m := as("GET", path, nil)
		wantStatus(t, m, 200, "")
		body := m.JSON(t)
		change(body)
		wantStatus(t, as("PUT", path, body, "If-Match", etag(m)), 200, "")
		e.settled()
	}
	project := projectMappings("web") + "/" + xIssuer + "/web-reader"

	t.Run("R-CI-017 a pure widening leaves the issued token's share", func(t *testing.T) {
		e := e.at(t)
		edit(project, e.bob, func(b map[string]any) { b["description"] = "reads the project's packages" })
		if !e.reads(a, g.Token, "web/web-npm") {
			t.Fatal("a description edit ended the share of the token issued before it")
		}
	})
	var g2 granted
	t.Run("R-CI-017 a narrowed project mapping's share ends, and nothing is revoked", func(t *testing.T) {
		e := e.at(t)
		edit(project, e.bob, func(b map[string]any) { b["match"] = all(eq("project_id", "1234"), eq("ref_protected", true)) })
		within(t, "the end of web-reader's share in the token issued before", 10*time.Second, func() bool { return !e.reads(a, g.Token, "web/web-npm") })
		if s := e.alive(a, g.Token); s != 200 || !e.reads(a, g.Token, "npm-internal") {
			t.Fatalf("answered %d: the system tier's token or grants went with the project's narrowing", s)
		}
		if n := e.number(`SELECT count(*) FROM api_token WHERE type = 'cit' AND revoked_at IS NOT NULL`); n != 0 {
			t.Fatalf("%d CI tokens revoked by a project mapping that owns none", n)
		}
		g2 = wantToken(t, e.exchange(a, e.mint(oidcstub.MintOptions{})))
		if !e.reads(a, g2.Token, "web/web-npm") {
			t.Fatal("a token issued after the narrowing lacks the mapping's share")
		}
	})
	t.Run("R-CI-017 a narrowed system mapping's share ends, and the token passes to the project's mapping", func(t *testing.T) {
		e := e.at(t)
		edit(mappingsOf(xIssuer)+"/acme-release-publish", func(method, path string, body any, hdr ...string) testenv.Answer {
			return e.do(a, method, path, body, hdr...)
		}, func(b map[string]any) { b["maxTtlSeconds"] = 600 })
		if s := e.alive(a, g2.Token); s != 200 || e.reads(a, g2.Token, "npm-internal") || !e.reads(a, g2.Token, "web/web-npm") {
			t.Fatalf("answered %d: the token was revoked, or kept the system tier's share, or lost the project's", s)
		}
		owner := e.text(`SELECT p.name FROM ci_token_issuances s JOIN api_token t ON t.id = s.token_id JOIN principal p ON p.id = t.principal_id ORDER BY s.issued_at DESC LIMIT 1`)
		if owner != xIssuer+"/web/web-reader" {
			t.Fatalf("the token belongs to %q", owner)
		}
	})
}

// R-CI-013, R-AUTHZ-002: a mapping stores its groups by principal ID; a deleted group drops out of its list, and a group
// created again under the listed name joins nothing.
func TestR_AUTHZ_002_AMappingListsItsGroupsByID(t *testing.T) {
	e := newEnv(t, options{valkey: true})
	a := e.web("web-a")
	e.issuer(t, a, "gitlab-main", false)
	e.stack.Repository("npm-internal", "local", "npm", "{}")
	e.seedGroup("ci-readers", "group-reads", "npm-internal", "read")
	path := mappingsOf("gitlab-main") + "/reader"
	wantStatus(t, e.do(a, "POST", mappingsOf("gitlab-main"), mapping("reader", 1, all(eq("project_id", "1")),
		map[string]any{"groups": []string{"ci-readers"}})), 201, "")
	groups := func() []any {
		t.Helper()
		m := e.do(a, "GET", path, nil)
		wantStatus(t, m, 200, "")
		list, _ := m.JSON(t)["grants"].(map[string]any)["groups"].([]any)
		return list
	}
	gid := e.text("SELECT id::text FROM principal WHERE kind = 'group' AND name = 'ci-readers'")
	if stored := e.text("SELECT grants->'groups'->>0 FROM ci_mappings WHERE name = 'reader'"); stored != gid {
		t.Fatalf("the mapping stores %q for the group %s", stored, gid)
	}
	if got := groups(); len(got) != 1 || got[0] != "ci-readers" {
		t.Fatalf("groups %v: the API shows the group by name", got)
	}
	wantStatus(t, e.do(a, "DELETE", "/api/v1/groups/ci-readers", nil), 204, "")
	if got := groups(); len(got) != 0 {
		t.Fatalf("groups %v after the group was deleted", got)
	}
	wantStatus(t, e.do(a, "POST", "/api/v1/groups", map[string]any{"name": "ci-readers"}), 201, "")
	if got := groups(); len(got) != 0 {
		t.Fatalf("groups %v: the group created again under the listed name joined the mapping", got)
	}
}

// R-CI-013: a policy write that would give a mapping it reaches, directly or through a listed group, writes the mapping's save
// rules refuse is refused with 409 mappings_widened; a project's Owner is not told a system mapping's name.
func TestR_CI_013_APolicyWriteThatWouldWidenAMappingIsRefused(t *testing.T) {
	e := newEnv(t, options{valkey: true})
	a := e.web("web-a")
	e.issuer(t, a, "gitlab-main", false)
	e.stack.Repository("npm-internal", "local", "npm", "{}")
	e.stack.Policy("ci-read", nil, []string{"npm-internal"})
	e.seedGroup("ci-readers", "group-reads", "npm-internal", "read")
	// Pinned, without ref_protected: a read mapping, which a write through its policy or its group would make unprotected_write.
	wantStatus(t, e.do(a, "POST", mappingsOf("gitlab-main"), mapping("reader", 1, all(eq("project_id", "1")),
		map[string]any{"policies": []string{"ci-read"}, "groups": []string{"ci-readers"}})), 201, "")
	widen := func(as func(method, path string, body any, hdr ...string) testenv.Answer, path string, actions ...string) testenv.Answer {
		t.Helper()
		pol := as("GET", path, nil)
		wantStatus(t, pol, 200, "")
		body := pol.JSON(t)
		for _, en := range body["entries"].([]any) {
			en.(map[string]any)["actions"] = actions
		}
		return as("PUT", path, body, "If-Match", etag(pol))
	}
	ops := func(method, path string, body any, hdr ...string) testenv.Answer {
		return e.do(a, method, path, body, hdr...)
	}
	named := func(t *testing.T, r testenv.Answer) ([]any, string) {
		t.Helper()
		wantStatus(t, r, 409, "mappings_widened")
		p := r.JSON(t)
		list, _ := p["mappings"].([]any)
		detail, _ := p["detail"].(string)
		return list, detail
	}

	t.Run("R-CI-013 the mapping's own entry in a policy", func(t *testing.T) {
		list, detail := named(t, widen(ops, "/api/v1/permission-policies/ci-read", "read", "deploy"))
		if len(list) != 1 || list[0] != "gitlab-main/reader" || !strings.Contains(detail, "unprotected_write") {
			t.Fatalf("%v %q", list, detail)
		}
	})
	t.Run("R-CI-013 the entry of a group the mapping lists", func(t *testing.T) {
		list, _ := named(t, widen(ops, "/api/v1/permission-policies/group-reads", "read", "overwrite"))
		if len(list) != 1 || list[0] != "gitlab-main/reader" {
			t.Fatalf("%v", list)
		}
	})
	t.Run("R-CI-013 a write that gives no mapping a write passes", func(t *testing.T) {
		wantStatus(t, widen(ops, "/api/v1/permission-policies/group-reads", "read", "annotate"), 200, "")
	})
	t.Run("R-CI-013 a project's Owner learns only that a CI mapping of the installation depends on the policy", func(t *testing.T) {
		e := e.at(t)
		wantStatus(t, e.do(a, "POST", "/api/v1/projects", map[string]any{"key": "web", "displayName": "web"}), 201, "")
		e.stack.Repository("web/web-npm", "local", "npm", "{}")
		wantStatus(t, e.do(a, "POST", "/api/v1/projects/web/policies", map[string]any{
			"name": "ci", "resources": map[string]any{"repositories": []string{"web-npm"}},
			"entries": []any{map[string]any{"principal": "group:ci-readers", "actions": []string{"read"}}},
		}), 201, "")
		epoch := e.addOwner("web", e.bobID)
		bob := func(method, path string, body any, hdr ...string) testenv.Answer {
			return e.as(a, e.bobPAT, method, path, body, append([]string{"Quader-Authz-Min-Epoch", epoch}, hdr...)...)
		}
		r := widen(bob, "/api/v1/projects/web/policies/ci", "read", "delete")
		list, detail := named(t, r)
		if len(list) != 0 || strings.Contains(string(r.Body), "reader") || !strings.Contains(detail, "A CI mapping of the installation depends on this policy") {
			t.Fatalf("the Owner was told more than that a mapping depends on the policy: %s", r.Body)
		}
		list, _ = named(t, widen(ops, "/api/v1/projects/web/policies/ci", "read", "delete"))
		if len(list) != 1 || list[0] != "gitlab-main/reader" {
			t.Fatalf("an administrator is not told the mapping: %v", list)
		}
	})
}
