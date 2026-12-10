//go:build integration

package ci

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// R-AUTHZ-030 as the owner changed Q-AUTHZ-268 on 2026-12-10 ("Der Token einer öffentlichen CI liest nur, was public ist und was sein
// Mapping ausdrücklich gewährt. Der Token einer privaten CI bleibt intern."), through the exchange that freezes the issuer's
// public_issuer into the bundle (Q-CI-112). One job of the double reads other/npm-inner, an internal repository no grant names:
// through the private issuer it reads it; switching the issuer public on the api replica ends that token; a token of the now public
// issuer gets 404, and the explanation of its mapping says it is not internal; once the mapping grants the repository, the next token
// reads it. Integration tier (ci), a web replica for the exchange and the reads and an api replica for the management writes, three
// exchanges, no package bytes, about 0.5 s beside the replicas' start.
func TestR_AUTHZ_030_AJobOfAPublicCIReadsAnInternalRepositoryOnlyByItsMappingsGrant(t *testing.T) {
	x := newXEnv(t, options{})
	x.stack.RepositoryIn("other", "npm-inner", "local", "npm", `{"local":{"packageOwnership":"off"}}`)
	x.exec(`UPDATE project SET visibility = 'internal' WHERE key = 'other'`)
	x.exec(`UPDATE repositories SET visibility_artifacts = 'internal' WHERE key = 'npm-inner'`)
	a := x.web("web-a")
	m := x.stack.Start(t, testenv.ReplicaOptions{Name: "api-m", Role: "api"})
	x.mu.Lock()
	x.reps = append(x.reps, m)
	x.mu.Unlock()
	x.issuer(m)
	x.addMapping(m, releaseMapping("acme-release", 100))
	reads := func(token string) int {
		t.Helper()
		return x.stack.Do(a, "GET", npmBase("other/npm-inner")+"-/whoami", token, nil).Status
	}
	job := oidcstub.MintOptions{}

	private := wantToken(t, x.exchange(a, x.mint(job)))
	if s := reads(private.Token); s != 200 {
		t.Fatalf("a private issuer's token reads other/npm-inner by its level: %d", s)
	}

	wantStatus(t, x.replaceIssuer(m, xIssuer, map[string]any{"publicIssuer": true}), 200, "")
	within(t, "the private issuer's token ends once the issuer is public", 10*time.Second, func() bool {
		return x.stack.Do(a, "GET", "/api/v1/tokens/current", private.Token, nil).Status == 401
	})
	public := wantToken(t, x.exchange(a, x.mint(job)))
	if s := reads(public.Token); s != 404 {
		t.Errorf("a public issuer's token reads other/npm-inner, which its mapping does not grant: %d", s)
	}
	ex := x.do(m, "POST", "/api/v1/authz/explain", map[string]any{
		"principal": "ci:" + xIssuer + "/acme-release", "repository": "other/npm-inner", "actions": []string{"read"},
	})
	var answer struct {
		Decision string `json:"decision"`
		Subject  struct {
			Internal bool `json:"internal"`
		} `json:"subject"`
	}
	if ex.Status != 200 || json.Unmarshal(ex.Body, &answer) != nil || answer.Decision != "deny" || answer.Subject.Internal {
		t.Errorf("the explanation of the public issuer's mapping: %d %s", ex.Status, ex.Body)
	}

	g := x.do(m, "GET", mappingsOf(xIssuer)+"/acme-release", nil)
	body := g.JSON(t)
	grants := body["grants"].(map[string]any)
	grants["inline"] = append(grants["inline"].([]any), inline("other/npm-inner", []string{"*"}, "read"))
	wantStatus(t, x.do(m, "PUT", mappingsOf(xIssuer)+"/acme-release", body, "If-Match", etag(g)), 200, "")
	x.settled()
	granted := wantToken(t, x.exchange(a, x.mint(job)))
	if s := reads(granted.Token); s != 200 {
		t.Errorf("a public issuer's token whose mapping grants other/npm-inner: %d", s)
	}
}
