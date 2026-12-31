//go:build integration

package ci

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// Every job of an issuer reads (R-CI-039, Q-CI-87): the owner's "jeder valide Gitlab-Job auf Instanz XY berechtigt ist
// unsere Upstream Repos zu lesen, ohne dann jedem Repo dieses Recht erneut einzuräumen". One mapping of its own tier,
// named once on the issuer, read only, never shadowing what the system tier gives.

func everyJobOf(issuer string) string { return issuersPath + "/" + issuer + "/every-job" }

// everyJobEnv is an exchange installation with the private repository mirrors/npm-proxy (a project of its own: the presets of the
// built-in project upstream are internal, which every CI token reads anyway, H-1052), which only an explicit grant lets a CI
// token read, and one web replica.
type everyJobEnv struct {
	*xenv
	a *testenv.Replica
}

// at is the everyJobEnv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *everyJobEnv) at(t *testing.T) *everyJobEnv {
	if e == nil {
		return nil
	}
	c := *e
	c.xenv = e.xenv.at(t)
	return &c
}

func newEveryJobEnv(t *testing.T) *everyJobEnv {
	t.Helper()
	x := newXEnv(t, options{})
	x.stack.Repository("mirrors/npm-proxy", "local", "npm", `{"local":{"packageOwnership":"off"}}`)
	e := &everyJobEnv{xenv: x, a: x.web("web-a")}
	x.issuer(e.a)
	return e
}

// mirrorReaders is the every-job mapping's body: read over every repository of the project mirrors.
func mirrorReaders(actions ...string) map[string]any {
	if len(actions) == 0 {
		actions = []string{"read"}
	}
	return mapping("every-job", 1, map[string]any{"everyJob": true}, grants(inline("mirrors/*", []string{"**"}, actions...)))
}

// reads reports whether the token sees the repository (whoami answers 404 without a grant).
func (e *everyJobEnv) reads(token, repo string) bool {
	e.t.Helper()
	return e.stack.Do(e.a, "GET", npmBase(repo)+"-/whoami", token, nil).Status == 200
}

func (e *everyJobEnv) publish(token, repo, name string) testenv.Answer {
	e.t.Helper()
	return e.stack.Do(e.a, "PUT", npmPath(repo, name), token, npmBody(e.t, name, "1.0.0"))
}

func TestR_CI_039_EveryJobOfAPrivateIssuerReadsWhatIsNamedOnce(t *testing.T) {
	e := newEveryJobEnv(t)
	a := e.a
	// A job of a namespace no mapping names: without the every-job mapping it gets no token.
	stranger := oidcstub.MintOptions{Claims: map[string]any{"namespace_id": "9001", "project_id": "9002", "job_project_id": "9002"}}
	wantOAuth(t, e.exchange(a, e.mint(stranger)), 400, "invalid_request", "no_matching_mapping")

	created := e.do(a, "PUT", everyJobOf(xIssuer), mirrorReaders())
	wantStatus(t, created, 201, "")
	if created.Header.Get("Location") == "" || created.JSON(t)["tier"] != "every-job" {
		t.Fatalf("the create answered %s with Location %q", created.Body, created.Header.Get("Location"))
	}
	e.settled()

	g := wantToken(t, e.exchange(a, e.mint(stranger)))
	if !slices.Equal(g.Mappings, []string{"every-job"}) {
		t.Errorf("the token's mappings are %v, want every-job alone", g.Mappings)
	}
	if !e.reads(g.Token, "mirrors/npm-proxy") {
		t.Error("the job does not read mirrors/npm-proxy")
	}
	mustStatus(t, "a publish to the mirror", e.publish(g.Token, "mirrors/npm-proxy", "@acme/x"), 403)

	t.Run("the save rules answer through the API", func(t *testing.T) {
		e := e.at(t)
		wantStatus(t, e.do(a, "PUT", everyJobOf(xIssuer), mirrorReaders()), 428, "precondition_required")
		wantStatus(t, e.do(a, "PUT", everyJobOf(xIssuer), mirrorReaders("read", "deploy"), "If-Match", etag(created)), 422, "every_job_read_only")
		wantStatus(t, e.do(a, "POST", mappingsOf(xIssuer), mapping("every-job", 5, releaseCondition(), grants(inline("it/npm-internal", []string{"*"}, "read")))), 422, "validation_failed")
		wantStatus(t, e.do(a, "POST", mappingsOf(xIssuer), mapping("all-jobs", 5, map[string]any{"everyJob": true}, grants(inline("it/npm-internal", []string{"*"}, "read")))), 422, "every_job_tier_only")
		wantStatus(t, e.do(a, "PUT", issuersPath+"/"+xIssuer, e.d.body(xIssuer, map[string]any{"publicIssuer": true}), "If-Match", "*"), 409, "mappings_unpinned")
	})

	t.Run("deleting it ends what the token read and the next job gets no token", func(t *testing.T) {
		e := e.at(t)
		wantStatus(t, e.do(a, "DELETE", everyJobOf(xIssuer), nil), 204, "")
		e.settled()
		wantStatus(t, e.do(a, "GET", everyJobOf(xIssuer), nil), 404, "not_found")
		if e.reads(g.Token, "mirrors/npm-proxy") {
			t.Error("the token still reads mirrors/npm-proxy after the delete")
		}
		wantOAuth(t, e.exchange(a, e.mint(stranger)), 400, "invalid_request", "no_matching_mapping")
	})
}

// A job that a system deploy mapping matches gets both contributions: the every-job tier only adds (R-CI-009 union). The
// every-job mapping reads through a group too, and a policy write that would give that group more than read is refused
// like any widening (R-CI-013).
func TestR_CI_039_AJobTheSystemTierMatchesGetsBothContributions(t *testing.T) {
	e := newEveryJobEnv(t)
	a := e.a
	e.addMapping(a, releaseMapping("acme-release-publish", 100))
	e.seedGroup("ci-readers", "group-reads", "nuget-internal", "read")
	body := mirrorReaders()
	body["grants"].(map[string]any)["groups"] = []string{"ci-readers"}
	wantStatus(t, e.do(a, "PUT", everyJobOf(xIssuer), body), 201, "")
	e.settled()

	pol := e.do(a, "GET", "/api/v1/permission-policies/group-reads", nil)
	wantStatus(t, pol, 200, "")
	widened := pol.JSON(t)
	for _, en := range widened["entries"].([]any) {
		en.(map[string]any)["actions"] = []string{"read", "annotate"}
	}
	r := e.do(a, "PUT", "/api/v1/permission-policies/group-reads", widened, "If-Match", etag(pol))
	wantStatus(t, r, 409, "mappings_widened")
	if list, _ := r.JSON(t)["mappings"].([]any); len(list) != 1 || list[0] != xIssuer+"/every-job" {
		t.Errorf("the refusal names %v, want the every-job mapping", list)
	}

	g := wantToken(t, e.exchange(a, e.mint(oidcstub.MintOptions{})))
	if !slices.Equal(g.Mappings, []string{"acme-release-publish", "every-job"}) {
		t.Fatalf("the token's mappings are %v, want the system mapping and every-job", g.Mappings)
	}
	if !e.reads(g.Token, "mirrors/npm-proxy") {
		t.Error("the release job does not read mirrors/npm-proxy")
	}
	mustStatus(t, "the release mapping's own publish", e.publish(g.Token, "npm-internal", "@acme-billing/invoice-client"), 201)

	t.Run("R-CI-035 withdrawing the issuer from projects leaves every job reading", func(t *testing.T) {
		e := e.at(t)
		e.setAvailable(t, a, xIssuer, true)
		e.setAvailable(t, a, xIssuer, false)
		e.settled()
		if !e.reads(g.Token, "mirrors/npm-proxy") {
			t.Error("the withdrawal ended what the every-job mapping gave the token")
		}
		if next := wantToken(t, e.exchange(a, e.mint(oidcstub.MintOptions{}))); !slices.Contains(next.Mappings, "every-job") {
			t.Errorf("after the withdrawal the token's mappings are %v, want every-job among them", next.Mappings)
		}
	})
}
