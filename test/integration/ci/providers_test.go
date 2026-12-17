//go:build integration

package ci

// The CI systems beside GitLab (package P1 of the CI plan): GitHub Actions (R-CI-025), Bitbucket Pipelines (R-CI-033), a
// generic issuer made from a recipe (R-CI-034), the write rule where the CI system asserts no protection (R-CI-032) and the
// connection test of an unsaved issuer (R-CI-002). Each CI system is the issuer double with that system's claim set, the
// fixture of its profile (internal/ci/profile): what differs between systems is data, the exchange is the one path.

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/profile"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// fixtureOf is the claim set of a profile's token, the base the double mints from.
func fixtureOf(t *testing.T, id string) map[string]any {
	t.Helper()
	p, ok := profile.ByID(id)
	if !ok {
		t.Fatalf("no profile %s", id)
	}
	return p.Fixture.Claims
}

// providerIssuer starts a double for one CI system and creates its issuer through the replica.
func (x *xenv) providerIssuer(r *testenv.Replica, name string, cfg oidcstub.Config, body map[string]any) *double {
	x.t.Helper()
	cfg.Audience = quaderAudience
	d := startDouble(x.t, cfg)
	b := map[string]any{"name": name, "issuer": d.stub.Issuer(), "caBundleRef": d.bundle}
	for k, v := range body {
		b[k] = v
	}
	wantStatus(x.t, x.do(r, "POST", issuersPath, b), 201, "")
	return d
}

func (x *xenv) providerMint(d *double, o oidcstub.MintOptions) string {
	x.t.Helper()
	tok := mint(x.t, d, o)
	x.remember(tok)
	return tok
}

func readInline(repo string) map[string]any {
	return map[string]any{"inline": []any{inline(repo, []string{"*"}, "read")}}
}

func TestR_CI_025_GitHubActionsExchanges(t *testing.T) {
	x := newXEnv(t, options{})
	a := x.web("web-a")
	d := x.providerIssuer(a, "github-it", oidcstub.Config{}, map[string]any{"kind": "github"})
	base := fixtureOf(t, "github")

	t.Run("R-CI-025 a mapping pinned on the repository ID exchanges, and the record carries the normalised identity", func(t *testing.T) {
		x := x.at(t)
		wantStatus(t, x.do(a, "POST", mappingsOf("github-it"), mapping("gh-read", 10, all(eq("repository_id", "74")), readInline("it/npm-internal"))), 201, "")
		x.settled()
		g := wantToken(t, x.exchange(a, x.providerMint(d, oidcstub.MintOptions{Base: base})))
		if g.Issuer != "github-it" || g.Scope != "read:it/npm-internal" {
			t.Fatalf("%+v", g)
		}
		recs := items(t, x.do(a, "GET", "/api/v1/ci/issuances?issuer=github-it&repositoryId=74", nil).JSON(t))
		if len(recs) != 1 || recs[0]["repositoryPath"] != "octo-org/octo-repo" || recs[0]["ref"] != "refs/heads/main" || recs[0]["runId"] != "11" ||
			recs[0]["event"] != "push" || recs[0]["tenantId"] != "65" {
			t.Fatalf("records %v", recs)
		}
	})
	t.Run("R-CI-025 a second exchange of the same ID token is subject_token_replayed", func(t *testing.T) {
		x := x.at(t)
		tok := x.providerMint(d, oidcstub.MintOptions{Base: base})
		wantToken(t, x.exchange(a, tok))
		wantOAuth(t, x.exchange(a, tok), 400, "invalid_request", "subject_token_replayed")
	})
	t.Run("R-CI-025 a mapping without a repository or owner pin is pin_required", func(t *testing.T) {
		x := x.at(t)
		wantStatus(t, x.do(a, "POST", mappingsOf("github-it"), mapping("gh-loose", 20, all(eq("repository", "octo-org/octo-repo")), readInline("it/npm-internal"))), 422, "pin_required")
	})
}

func TestR_CI_033_BitbucketPipelinesExchanges(t *testing.T) {
	x := newXEnv(t, options{})
	a := x.web("web-a")
	d := x.providerIssuer(a, "bitbucket-it", oidcstub.Config{Path: "/2.0/workspaces/acme/pipelines-config/identity/oidc"}, map[string]any{"kind": "bitbucket"})
	base := fixtureOf(t, "bitbucket")
	ari := "ari:cloud:bitbucket::workspace/{4b7d1c3e-5a2f-4e8b-9c1d-2f6a8b0e7d11}"
	repo := "{0e9c8b7a-6d5f-4e3d-a2c1-b0a9f8e7d6c5}"
	wantStatus(t, x.do(a, "POST", mappingsOf("bitbucket-it"), mapping("bb-read", 10, all(eq("repositoryUuid", repo)), readInline("it/npm-internal"))), 201, "")
	x.settled()

	t.Run("R-CI-033 R-CI-031 the workspace audience beside Quader's exchanges; alone it is audience_invalid", func(t *testing.T) {
		x := x.at(t)
		wantToken(t, x.exchange(a, x.providerMint(d, oidcstub.MintOptions{Base: base, Claims: map[string]any{"aud": []string{ari, quaderAudience}}})))
		wantOAuth(t, x.exchange(a, x.providerMint(d, oidcstub.MintOptions{Base: base, Claims: map[string]any{"aud": []string{ari}}})), 400, "invalid_request", "audience_invalid")
	})
	t.Run("R-CI-032 a write pinned on the workspace alone is unconfirmed_write_unpinned; on repository and branch it saves with the note", func(t *testing.T) {
		x := x.at(t)
		write := map[string]any{"inline": []any{inline("it/npm-internal", []string{"*"}, "read", "deploy")}}
		wantStatus(t, x.do(a, "POST", mappingsOf("bitbucket-it"), mapping("bb-ws", 20, all(eq("workspaceUuid", "{w}")), write)), 422, "unconfirmed_write_unpinned")
		saved := x.do(a, "POST", mappingsOf("bitbucket-it"), mapping("bb-publish", 30, all(eq("repositoryUuid", repo), eq("branchName", "main")), write))
		wantStatus(t, saved, 201, "")
		if got := saved.JSON(t)["unconfirmedProtection"]; got != "branch" {
			t.Fatalf("the saved mapping's note %v", got)
		}
		if got := x.do(a, "GET", mappingsOf("bitbucket-it")+"/bb-read", nil).JSON(t)["unconfirmedProtection"]; got != nil {
			t.Fatalf("a read mapping carries a note: %v", got)
		}
	})
}

func TestR_CI_034_AGenericIssuerFromARecipe(t *testing.T) {
	x := newXEnv(t, options{})
	a := x.web("web-a")

	t.Run("R-CI-034 a Buildkite token exchanges against an issuer made from the recipe and a mapping on its pin claim", func(t *testing.T) {
		x := x.at(t)
		d := x.providerIssuer(a, "buildkite-it", oidcstub.Config{}, map[string]any{"kind": "generic", "recipe": "buildkite"})
		issuer := x.do(a, "GET", issuersPath+"/buildkite-it", nil).JSON(t)
		if issuer["recipe"] != "buildkite" || issuer["unconfirmedProtection"] != "branch" || issuer["singleUseSubjectTokens"] != true {
			t.Fatalf("the issuer %v", issuer)
		}
		wantStatus(t, x.do(a, "POST", mappingsOf("buildkite-it"), mapping("bk-read", 10, all(eq("pipeline_id", "0184990a-4782-42b5-afc1-16715b10b1b0")), readInline("it/npm-internal"))), 201, "")
		x.settled()
		wantToken(t, x.exchange(a, x.providerMint(d, oidcstub.MintOptions{Base: fixtureOf(t, "buildkite")})))
	})
	t.Run("R-CI-032 a Kubernetes write saves only with the namespace and the service account pinned, and names its note", func(t *testing.T) {
		x := x.at(t)
		x.providerIssuer(a, "kubernetes-it", oidcstub.Config{}, map[string]any{"kind": "generic", "recipe": "kubernetes", "publicIssuer": false})
		write := map[string]any{"inline": []any{map[string]any{
			"repositories": []string{"it/npm-internal"}, "packages": map[string]any{"include": []string{"*"}}, "actions": []string{"read", "deploy"}, "ownership": "bind_project",
		}}}
		ns := map[string]any{"path": []string{"kubernetes.io", "namespace"}, "equals": "ci"}
		sa := map[string]any{"path": []string{"kubernetes.io", "serviceaccount", "uid"}, "equals": "14ee3fa4-a7e2-420f-9f9a-dbc4507c3798"}
		wantStatus(t, x.do(a, "POST", mappingsOf("kubernetes-it"), mapping("k8s-ns", 10, all(ns), write)), 422, "unconfirmed_write_unpinned")
		saved := x.do(a, "POST", mappingsOf("kubernetes-it"), mapping("k8s-publish", 20, all(ns, sa), write))
		wantStatus(t, saved, 201, "")
		if got := saved.JSON(t)["unconfirmedProtection"]; got != "identity" {
			t.Fatalf("the note %v", got)
		}
	})
}

func TestR_CI_002_TheConnectionTestOfAnUnsavedIssuer(t *testing.T) {
	x := newXEnv(t, options{})
	a := x.web("web-a")

	t.Run("R-CI-002 R-UI-288 the test of an unsaved issuer streams its stages up to its keys, verified by its own CA bundle, and stores nothing", func(t *testing.T) {
		x := x.at(t)
		body := x.d.body("not-saved")
		r := x.do(a, "POST", issuersPath+":test", body)
		wantStatus(t, r, 200, "")
		stages, done := testEvents(t, r.Body)
		if got := stateList(stages); got != "address:passed dns:skipped tcp:passed tls:passed discovery:passed keys:passed" || done["passed"] != true {
			t.Fatalf("stages %q: %s", got, r.Body)
		}
		if v := factIn(stages[3], "verifiedBy"); v != x.d.bundle {
			t.Fatalf("TLS verified by %q, want the issuer's bundle %q", v, x.d.bundle)
		}
		if n := factIn(stages[5], "usableKeys"); n == "" || n == "0" {
			t.Fatalf("keys: %v", stages[5])
		}
		if n := x.number(`SELECT count(*) FROM ci_issuers WHERE name = 'not-saved'`); n != 0 {
			t.Fatal("the test stored the issuer")
		}
	})

	t.Run("R-CI-002 R-UI-288 an issuer URL its discovery document does not name fails Discovery with both values", func(t *testing.T) {
		x := x.at(t)
		body := x.d.body("not-saved", map[string]any{
			"issuer": strings.TrimSuffix(x.d.stub.Issuer(), "/") + "/elsewhere", "discoveryUrl": x.d.stub.DiscoveryURL(),
		})
		r := x.do(a, "POST", issuersPath+":test", body)
		wantStatus(t, r, 200, "")
		stages, done := testEvents(t, r.Body)
		if done["passed"] != false || stateList(stages) != "address:passed dns:skipped tcp:passed tls:passed discovery:failed" ||
			stages[4]["reason"] != "issuer_mismatch" || factIn(stages[4], "issuerEntered") != body["issuer"] ||
			factIn(stages[4], "issuerStated") != x.d.stub.Issuer() {
			t.Fatalf("%s", r.Body)
		}
	})

	t.Run("R-CI-002 R-UI-288 a rule of a create fails Address, and nothing is sent", func(t *testing.T) {
		x := x.at(t)
		body := x.d.body("not-saved")
		body["issuer"] = "http://gitlab.example.com"
		r := x.do(a, "POST", issuersPath+":test", body)
		wantStatus(t, r, 200, "")
		stages, done := testEvents(t, r.Body)
		if len(stages) != 1 || stages[0]["reason"] != "validation_failed" || factIn(stages[0], "fields") != "/issuer" || done["passed"] != false {
			t.Fatalf("%s", r.Body)
		}
	})
}

// testEvents reads a connection test's event stream (R-UI-288): the stage events in order and the result of done.
func testEvents(t *testing.T, body []byte) ([]map[string]any, map[string]any) {
	t.Helper()
	var stages []map[string]any
	var done map[string]any
	for _, block := range strings.Split(string(body), "\n\n") {
		var name, data string
		for _, line := range strings.Split(block, "\n") {
			if v, ok := strings.CutPrefix(line, "event: "); ok {
				name = v
			} else if v, ok := strings.CutPrefix(line, "data: "); ok {
				data = v
			}
		}
		var m map[string]any
		if name == "" || json.Unmarshal([]byte(data), &m) != nil {
			continue
		}
		switch name {
		case "stage":
			stages = append(stages, m)
		case "done":
			done = m
		}
	}
	if done == nil {
		t.Fatalf("no result: %s", body)
	}
	return stages, done
}

// stateList is the stages as "name:state" in order.
func stateList(stages []map[string]any) string {
	parts := make([]string, 0, len(stages))
	for _, s := range stages {
		parts = append(parts, fmt.Sprint(s["name"], ":", s["state"]))
	}
	return strings.Join(parts, " ")
}

// factIn is the value of a stage's fact.
func factIn(stage map[string]any, name string) string {
	facts, _ := stage["facts"].([]any)
	for _, f := range facts {
		if m, _ := f.(map[string]any); m["name"] == name {
			v, _ := m["value"].(string)
			return v
		}
	}
	return ""
}
