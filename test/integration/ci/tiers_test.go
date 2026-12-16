//go:build integration

package ci

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// The tiers of one token stay apart (R-CI-009, R-CI-016, R-CI-017, Q-CI-26, Q-CI-47): a project tier's mapping
// changes what its own tier gives a job and nothing of what the system tier or another project's tier gives.

// tierEnv is an exchange installation with the system mapping acme-release-publish and the projects web, data and
// shop, each with one npm repository of its own (web-npm, data-npm, shop-npm), of which bob is Owner.
type tierEnv struct {
	*xenv
	a, b  *testenv.Replica
	epoch string
}

// at is the tierEnv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *tierEnv) at(t *testing.T) *tierEnv {
	if e == nil {
		return nil
	}
	c := *e
	c.xenv = e.xenv.at(t)
	return &c
}

func newTierEnv(t *testing.T) *tierEnv {
	t.Helper()
	// ci.token.min_ttl of 1 s lets a project mapping save the maxTtlSeconds 1 of the audit's finding.
	x := newXEnv(t, options{valkey: true, env: []string{"QUADER_CI_TOKEN_MIN_TTL=1s"}})
	e := &tierEnv{xenv: x, a: x.web("web-a"), b: x.web("web-b")}
	x.issuer(e.a)
	x.addMapping(e.a, releaseMapping("acme-release-publish", 100))
	for _, key := range []string{"web", "data", "shop"} {
		wantStatus(t, x.do(e.a, "POST", "/api/v1/projects", map[string]any{"key": key, "displayName": key}), 201, "")
		x.stack.Repository(key+"/"+key+"-npm", "local", "npm", "{}")
		e.epoch = x.addOwner(key, x.bobID)
	}
	return e
}

// bob sends a request as the administrator of the three projects.
func (e *tierEnv) bob(method, path string, body any, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.as(e.a, e.bobPAT, method, path, body, append([]string{"Quader-Authz-Min-Epoch", e.epoch}, hdr...)...)
}

// projectReader is a project mapping that reads the project's repository for the double's project 1234.
func projectReader(project, name string, extra ...map[string]any) map[string]any {
	return mapping(name, 10, all(eq("project_id", "1234")), grants(inline(project+"-npm", []string{"*"}, "read")),
		append([]map[string]any{{"issuer": xIssuer}}, extra...)...)
}

// addProjectMapping saves a project mapping as bob and waits for every replica's index.
func (e *tierEnv) addProjectMapping(project string, body map[string]any) {
	e.t.Helper()
	wantStatus(e.t, e.bob("POST", projectMappings(project), body), 201, "")
	e.settled()
}

// reads reports whether the token reads the repository on the replica (whoami answers 404 without a grant).
func (e *tierEnv) reads(r *testenv.Replica, token, repo string) bool {
	e.t.Helper()
	return e.stack.Do(r, "GET", npmBase(repo)+"-/whoami", token, nil).Status == 200
}

// alive is the status of GET /api/v1/tokens/current with the token: 200 while it is valid, 401 once revoked.
func (e *tierEnv) alive(r *testenv.Replica, token string) int {
	e.t.Helper()
	return e.stack.Do(r, "GET", "/api/v1/tokens/current", token, nil).Status
}

// setEnabled replaces a project mapping with enabled set as bob and waits for every replica's index.
func (e *tierEnv) setEnabled(project, name string, enabled bool) {
	e.t.Helper()
	e.putEnabled(project, name, enabled)
	e.settled()
}

// putEnabled replaces a project mapping with enabled set as bob and returns when the PUT answered, without waiting for
// any index, so a caller can time what follows against the revocation bound.
func (e *tierEnv) putEnabled(project, name string, enabled bool) {
	e.t.Helper()
	path := projectMappings(project) + "/" + xIssuer + "/" + name
	m := e.bob("GET", path, nil)
	wantStatus(e.t, m, 200, "")
	body := m.JSON(e.t)
	body["enabled"] = enabled
	wantStatus(e.t, e.bob("PUT", path, body, "If-Match", etag(m)), 200, "")
}

// endedWithin waits until every replica no longer reads repo with the token while the token stays valid, and fails
// when that took longer than the revocation bound after start (R-CI-017, Q-CI-70).
func (e *tierEnv) endedWithin(t *testing.T, start time.Time, token, repo string) {
	t.Helper()
	for _, r := range []*testenv.Replica{e.a, e.b} {
		within(t, r.Name+" dropping the contribution to "+repo, revocationBound+3*time.Second, func() bool { return !e.reads(r, token, repo) })
		if s := e.alive(r, token); s != 200 {
			t.Errorf("%s answered %d: the token was revoked", r.Name, s)
		}
	}
	if took := time.Since(start); took > revocationBound {
		t.Errorf("the contribution ended on every replica after %s, bound %s", took, revocationBound)
	}
}

func TestR_CI_009_AProjectTierDoesNotChangeWhatAnotherTierGives(t *testing.T) {
	e := newTierEnv(t)
	a, b := e.a, e.b
	// data-short ends its own contribution after 1 s, shop-broken's template names a claim the token lacks, and
	// web-reader reads web-npm for as long as the token lives.
	e.addProjectMapping("data", projectReader("data", "data-short", map[string]any{"maxTtlSeconds": 1}))
	e.addProjectMapping("shop", mapping("shop-broken", 10, all(eq("project_id", "1234")),
		grants(inline("shop-npm", []string{"@{{ environment | slug }}/*"}, "read")), map[string]any{"issuer": xIssuer}))
	e.addProjectMapping("web", projectReader("web", "web-reader"))
	noEnvironment := oidcstub.MintOptions{Remove: []string{"environment", "environment_protected", "deployment_tier", "environment_action"}}

	g := wantToken(t, e.exchange(a, e.mint(noEnvironment)))
	t.Run("R-CI-016 a project mapping's maxTtlSeconds of 1 s bounds its own contribution, not the token", func(t *testing.T) {
		e := e.at(t)
		if g.ExpiresIn < 890 || g.ExpiresIn > 900 {
			t.Fatalf("expires_in %d: the system tier's lifetime (ci.token.default_ttl) is the token's", g.ExpiresIn)
		}
		var bundle struct {
			Contributions []struct {
				Ref       string  `json:"ref"`
				ExpiresAt *string `json:"expiresAt"`
			} `json:"contributions"`
		}
		raw := e.text("SELECT grants::text FROM ci_token_issuances WHERE mapping_names @> '{data/data-short}'")
		if err := json.Unmarshal([]byte(raw), &bundle); err != nil {
			t.Fatal(err)
		}
		for _, c := range bundle.Contributions {
			if (c.Ref == "ci:"+xIssuer+"/data/data-short") != (c.ExpiresAt != nil) {
				t.Errorf("contribution %s expires at %v", c.Ref, c.ExpiresAt)
			}
		}
		within(t, "the end of data-short's contribution", 5*time.Second, func() bool { return !e.reads(b, g.Token, "data/data-npm") })
		for _, repo := range []string{"npm-internal", "web/web-npm"} {
			if !e.reads(b, g.Token, repo) {
				t.Errorf("after data-short's contribution ended the token no longer reads %s", repo)
			}
		}
	})
	t.Run("R-CI-009 a project tier whose grants do not render drops only its own contribution", func(t *testing.T) {
		e := e.at(t)
		if want := []string{"acme-release-publish", "data/data-short", "web/web-reader"}; !slices.Equal(g.Mappings, want) {
			t.Fatalf("mappings %v, want %v", g.Mappings, want)
		}
		if e.reads(a, g.Token, "shop/shop-npm") {
			t.Error("the dropped tier's repository is readable")
		}
	})
	t.Run("R-CI-017 disabling a project mapping leaves the system tier's token alive and ends the contribution within 2 s", func(t *testing.T) {
		e := e.at(t)
		start := time.Now()
		e.putEnabled("web", "web-reader", false)
		e.endedWithin(t, start, g.Token, "web/web-npm")
		t.Logf("dropped on both replicas after %s", time.Since(start))
		for _, r := range []*testenv.Replica{a, b} {
			if !e.reads(r, g.Token, "npm-internal") {
				t.Errorf("%s: the system tier's grants went with the project's mapping", r.Name)
			}
		}
		e.settled()
		if n := e.number(`SELECT count(*) FROM api_token WHERE type = 'cit' AND revoked_at IS NOT NULL`); n != 0 {
			t.Errorf("%d CI tokens revoked by a project mapping that owns none", n)
		}
	})
	t.Run("R-CI-017 deleting a project mapping leaves the system tier's token alive and ends the contribution", func(t *testing.T) {
		e := e.at(t)
		e.setEnabled("web", "web-reader", true)
		g2 := wantToken(t, e.exchange(a, e.mint(noEnvironment)))
		if !e.reads(b, g2.Token, "web/web-npm") {
			t.Fatal("the new token does not read web-npm")
		}
		start := time.Now()
		wantStatus(t, e.bob("DELETE", projectMappings("web")+"/"+xIssuer+"/web-reader", nil), 204, "")
		e.endedWithin(t, start, g2.Token, "web/web-npm")
		for _, r := range []*testenv.Replica{a, b} {
			if !e.reads(r, g2.Token, "npm-internal") {
				t.Errorf("%s: the system tier's grants went with the project's mapping", r.Name)
			}
		}
	})
}

// Q-CI-70: a token of two projects' mappings belongs to the longer-lived one; its disable does not revoke the token,
// which passes to the other project's mapping with the expiry capped at that contribution's window, and the disabled
// mapping's contribution ends on every replica within the revocation bound.
func TestR_CI_017_TheOwnersEndPassesATwoProjectTokenToTheOtherProject(t *testing.T) {
	e := newTierEnv(t)
	e.addProjectMapping("web", projectReader("web", "web-reader"))
	e.addProjectMapping("data", projectReader("data", "data-reader", map[string]any{"maxTtlSeconds": 600}))
	// An unprotected ref: the system mapping does not match, both projects' do.
	g := wantToken(t, e.exchange(e.a, e.mint(oidcstub.MintOptions{Claims: map[string]any{"ref_protected": "false"}})))
	if len(g.Mappings) != 2 || g.ExpiresIn < 890 {
		t.Fatalf("mappings %v, expires_in %d", g.Mappings, g.ExpiresIn)
	}
	ownerOf := func() string {
		return e.text(`SELECT p.name FROM api_token t JOIN principal p ON p.id = t.principal_id WHERE t.type = 'cit' AND t.revoked_at IS NULL`)
	}
	if o := ownerOf(); o != xIssuer+"/web/web-reader" {
		t.Fatalf("the token belongs to %s, not to the longer-lived contribution", o)
	}
	start := time.Now()
	e.putEnabled("web", "web-reader", false)
	e.endedWithin(t, start, g.Token, "web/web-npm")
	for _, r := range []*testenv.Replica{e.a, e.b} {
		if !e.reads(r, g.Token, "data/data-npm") {
			t.Errorf("%s: the other project's grants went with the owner's mapping", r.Name)
		}
	}
	if o := ownerOf(); o != xIssuer+"/data/data-reader" {
		t.Errorf("the token belongs to %s after its owner's disable", o)
	}
	if n := e.number(`SELECT count(*) FROM api_token t JOIN ci_token_issuances s ON s.token_id = t.id
	                   WHERE t.type = 'cit' AND t.expires_at <= t.created_at + interval '601 seconds' AND s.expires_at = t.expires_at`); n != 1 {
		t.Error("the expiry is not capped at the new owner's window, or the issuance record disagrees with the token")
	}
	if n := e.number(`SELECT count(*) FROM audit_event WHERE action = 'ci.token.revoked' AND details->>'cause' = 'contribution' AND details->>'mapping' = 'web/web-reader'`); n != 1 {
		t.Errorf("%d contribution events", n)
	}
}

// Q-CI-47, Q-CI-70: a token whose only contribution is its project mapping's belongs to that mapping, whose disable revokes it.
func TestR_CI_009_AProjectMappingThatOwnsATokenRevokesIt(t *testing.T) {
	e := newTierEnv(t)
	e.addProjectMapping("web", projectReader("web", "web-reader"))
	ce := ciEnvOf(e.env, xIssuer)
	// An unprotected ref: the system mapping does not match, the project's does.
	g := wantToken(t, e.exchange(e.a, e.mint(oidcstub.MintOptions{Claims: map[string]any{"ref_protected": "false"}})))
	if !slices.Equal(g.Mappings, []string{"web/web-reader"}) {
		t.Fatalf("mappings %v", g.Mappings)
	}
	owner := e.text(`SELECT p.name FROM api_token t JOIN principal p ON p.id = t.principal_id JOIN ci_token_issuances s ON s.token_id = t.id WHERE s.mapping_names = '{web/web-reader}'`)
	if owner != xIssuer+"/web/web-reader" {
		t.Fatalf("the token belongs to %s", owner)
	}
	path := projectMappings("web") + "/" + xIssuer + "/web-reader"
	m := e.bob("GET", path, nil)
	body := m.JSON(t)
	body["enabled"] = false
	start := time.Now()
	wantStatus(t, e.bob("PUT", path, body, "If-Match", etag(m)), 200, "")
	ce.refusedEverywhere(t, start, g.Token, e.a, e.b)
}
