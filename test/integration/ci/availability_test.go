//go:build integration

package ci

import (
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// The issuers available to projects (R-CI-035, Q-CI-74, Q-CI-79): an administrator's switch per issuer decides which
// issuers a project's Owner is offered and may reference; withdrawn, the project mappings of the issuer stay and
// contribute nothing, and switched on again they contribute as before.

// setAvailable switches the issuer's availability to projects as the administrator through the issuer's PUT.
func (e *env) setAvailable(t *testing.T, r *testenv.Replica, issuer string, available bool) {
	t.Helper()
	got := e.do(r, "GET", issuersPath+"/"+issuer, nil)
	wantStatus(t, got, 200, "")
	body := got.JSON(t)
	body["availableToProjects"] = available
	wantStatus(t, e.do(r, "PUT", issuersPath+"/"+issuer, body, "If-Match", etag(got)), 200, "")
}

func TestR_CI_035_AnOwnerReferencesOnlyIssuersAvailableToProjects(t *testing.T) {
	p := newProjectEnv(t)
	a := p.a
	// gitlab-main (newProjectEnv) is available; gitlab-other is not; gitlab-off is available and disabled.
	wantStatus(t, p.do(a, "POST", issuersPath, map[string]any{
		"name": "gitlab-other", "kind": "gitlab", "issuer": "https://gitlab-other.example.com", "validate": false,
	}), 201, "")
	wantStatus(t, p.do(a, "POST", issuersPath, map[string]any{
		"name": "gitlab-off", "kind": "gitlab", "issuer": "https://gitlab-off.example.com", "validate": false,
		"availableToProjects": true, "enabled": false,
	}), 201, "")
	t.Run("R-CI-035 an Owner is offered the enabled issuers available to projects only", func(t *testing.T) {
		p := p.at(t)
		r := p.bob(a, "GET", "/api/v1/projects/web/ci/issuers", nil)
		wantStatus(t, r, 200, "")
		var got []string
		for _, it := range r.JSON(t)["items"].([]any) {
			got = append(got, it.(map[string]any)["name"].(string))
		}
		if !slices.Equal(got, []string{"gitlab-main"}) {
			t.Errorf("the Owner is offered %v, want gitlab-main", got)
		}
		if g := p.do(a, "GET", issuersPath+"/gitlab-other", nil).JSON(t); g["availableToProjects"] != false {
			t.Errorf("a new issuer's availableToProjects is %v, want the default false", g["availableToProjects"])
		}
	})
	t.Run("R-CI-035 a project's write on an issuer not available answers 422 issuer_not_available", func(t *testing.T) {
		p := p.at(t)
		body := mapping("other-reader", 10, all(eq("project_id", "4242")), grants(inline("web-npm", []string{"*"}, "read")),
			map[string]any{"issuer": "gitlab-other"})
		wantStatus(t, p.bob(a, "POST", projectMappings("web"), body), 422, "issuer_not_available")
		// The administrator is held to the same rule on the project's route.
		wantStatus(t, p.do(a, "POST", projectMappings("web"), body), 422, "issuer_not_available")
		wantStatus(t, p.bob(a, "POST", "/api/v1/projects/web/ci/issuers/gitlab-other/evaluate",
			map[string]any{"claims": map[string]any{"project_id": "4242"}}), 422, "issuer_not_available")
		// The system tier does not ask for the availability.
		wantStatus(t, p.do(a, "POST", mappingsOf("gitlab-other"), mapping("sys-reader", 10, all(eq("project_id", "4242")),
			grants(inline("web/web-npm", []string{"*"}, "read")))), 201, "")
	})
}

func TestR_CI_035_WithdrawingAnIssuerSuspendsItsProjectMappingsUntilItIsAvailableAgain(t *testing.T) {
	e := newTierEnv(t)
	a, b := e.a, e.b
	e.addProjectMapping("web", projectReader("web", "web-reader"))
	unprotected := oidcstub.MintOptions{Claims: map[string]any{"ref_protected": "false"}}
	// own: only the project's mapping matches an unprotected ref, so it owns the token; both: the system mapping too.
	own := wantToken(t, e.exchange(a, e.mint(unprotected)))
	both := wantToken(t, e.exchange(a, e.mint(oidcstub.MintOptions{})))
	if !slices.Equal(own.Mappings, []string{"web/web-reader"}) || !slices.Equal(both.Mappings, []string{"acme-release-publish", "web/web-reader"}) {
		t.Fatalf("mappings %v and %v", own.Mappings, both.Mappings)
	}
	path := projectMappings("web") + "/" + xIssuer + "/web-reader"

	start := time.Now()
	e.setAvailable(t, a, xIssuer, false)
	t.Run("R-CI-035 withdrawn, the project's contribution ends within the bound and the token it owned is revoked", func(t *testing.T) {
		e := e.at(t)
		// The bound is measured on one token; the other is read after it, so its wait would add the first one's polls.
		e.endedWithin(t, start, both.Token, "web/web-npm")
		for _, r := range []*testenv.Replica{a, b} {
			within(t, r.Name+" refusing the token the project's mapping owned", revocationBound+3*time.Second, func() bool { return e.alive(r, own.Token) == 401 })
		}
		for _, r := range []*testenv.Replica{a, b} {
			if !e.reads(r, both.Token, "npm-internal") {
				t.Errorf("%s: the system tier's grants went with the withdrawal", r.Name)
			}
		}
		if n := e.number(`SELECT count(*) FROM audit_event WHERE action = 'ci.token.revoked' AND details->>'cause' = 'availability' AND details->>'mapping' = 'web/web-reader'`); n != 1 {
			t.Errorf("%d revocation events with the cause availability", n)
		}
	})
	t.Run("R-CI-035 the mapping stays, marked suspended, matches no job and takes no edit; a delete stays open", func(t *testing.T) {
		e := e.at(t)
		m := e.bob("GET", path, nil)
		wantStatus(t, m, 200, "")
		if m.JSON(t)["suspended"] != true {
			t.Errorf("the kept mapping reads %v", m.JSON(t))
		}
		wantOAuth(t, e.exchange(b, e.mint(unprotected)), 400, "invalid_request", "no_matching_mapping")
		body := m.JSON(t)
		body["description"] = "edited while withdrawn"
		wantStatus(t, e.bob("PUT", path, body, "If-Match", etag(m)), 422, "issuer_not_available")
	})
	t.Run("R-CI-035 available again, the same mapping contributes", func(t *testing.T) {
		e := e.at(t)
		e.setAvailable(t, a, xIssuer, true)
		e.settled()
		if m := e.bob("GET", path, nil).JSON(t); m["suspended"] != nil {
			t.Errorf("the mapping still reads suspended: %v", m)
		}
		g := wantToken(t, e.exchange(b, e.mint(unprotected)))
		if !slices.Equal(g.Mappings, []string{"web/web-reader"}) || !e.reads(a, g.Token, "web/web-npm") {
			t.Errorf("mappings %v after the restore", g.Mappings)
		}
		wantStatus(t, e.bob("DELETE", path, nil), 204, "")
	})
}
