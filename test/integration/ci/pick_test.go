//go:build integration

package ci

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/oidcstub"
)

// The pick of the pipeline picker as a condition (ci-federation.md R-CI-038): what a user picked at the provider becomes the pins
// of a writing mapping, which is saved with its labels and matches the job of the picked repository, branch and environment. The
// browse calls that produce the pick are the login area's (test/integration/login/ci_browse_test.go).

// TestR_CI_038_APickSavesAWriteMappingThatMatchesItsJob: on a GitHub issuer, repository, branch and environment picked for a write
// give the four pins (repository ID, ref with ref_type, protection, environment); the mapping saves with its labels, a read shows
// them, and the job of that repository, branch and environment gets a token that deploys. A project's pick on an issuer that is
// not available to projects is refused.
func TestR_CI_038_APickSavesAWriteMappingThatMatchesItsJob(t *testing.T) {
	x := newXEnv(t, options{})
	a := x.web("web-a")
	d := x.providerIssuer(a, "github-pick", oidcstub.Config{}, map[string]any{"kind": "github"})

	pick := map[string]any{"repository": map[string]any{"id": "74", "path": "octo-org/octo-repo"}, "branch": "main", "environment": "prod", "write": true}
	got := x.do(a, "POST", issuersPath+"/github-pick/conditions:from-pick", pick)
	wantStatus(t, got, 200, "")
	var out struct {
		Match  map[string]any    `json:"match"`
		Labels map[string]string `json:"labels"`
	}
	if err := json.Unmarshal(got.Body, &out); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out.Match)
	want := `{"all":[{"claim":"repository_id","equals":"74"},{"claim":"ref","equals":"refs/heads/main"},{"claim":"ref_type","equals":"branch"},{"claim":"ref_protected","equals":true},{"claim":"environment","equals":"prod"}]}`
	if string(raw) != want || out.Labels["74"] != "octo-org/octo-repo" {
		t.Fatalf("the pick's condition %s, labels %v", raw, out.Labels)
	}

	body := mapping("picked-publish", 10, out.Match, grants(inline("it/npm-internal", []string{"@octo/*"}, "read", "deploy")), map[string]any{"labels": out.Labels})
	wantStatus(t, x.do(a, "POST", mappingsOf("github-pick"), body), 201, "")
	read := x.do(a, "GET", mappingsOf("github-pick")+"/picked-publish", nil).JSON(t)
	if labels, _ := read["labels"].(map[string]any); labels["74"] != "octo-org/octo-repo" {
		t.Fatalf("the stored labels %v", read["labels"])
	}
	x.settled()
	g := wantToken(t, x.exchange(a, x.providerMint(d, oidcstub.MintOptions{Base: fixtureOf(t, "github")})))
	if !strings.Contains(g.Scope, "deploy:it/npm-internal") {
		t.Fatalf("the picked job's scope %q", g.Scope)
	}

	wantStatus(t, x.do(a, "PUT", mappingsOf("github-pick")+"/picked-publish", mapping("picked-publish", 10, out.Match,
		grants(inline("it/npm-internal", []string{"@octo/*"}, "read", "deploy")), map[string]any{"labels": map[string]any{"74": ""}}), "If-Match", "*"), 422, "")
	wantStatus(t, x.do(a, "POST", "/api/v1/projects/it/ci/issuers/github-pick/conditions:from-pick", pick), 422, "issuer_not_available")
}
