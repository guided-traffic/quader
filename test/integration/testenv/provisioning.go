package testenv

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// PipelineEgress is the setting a stack needs whose replicas fetch the keys of a Pipeline's issuer double: the double listens
// on the loopback address, which the egress policy denies by default. Pass it in StackOptions.Env.
const PipelineEgress = `QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.0/8","::1/128"]`

// Pipeline is a provisioning pipeline (ci-federation.md R-CI-040) for the areas that need its token without the CI area's
// fixtures: the issuer double of test/oidcstub, a GitLab instance whose default job (project 1234, a protected tag, the
// environment production) the choices of Choose pin. Its tokens carry no package bytes.
type Pipeline struct {
	tb     testing.TB
	stub   *oidcstub.Server
	bundle string // the ca_bundle_ref of an issuer of the double
}

// StartPipeline starts the issuer double for the audience of the stack's default host; it stops with the test.
func StartPipeline(tb testing.TB) *Pipeline {
	tb.Helper()
	stub, err := oidcstub.New(oidcstub.Config{Audience: "http://" + DefaultHost})
	if err != nil {
		tb.Fatal(err)
	}
	run, ca, err := stub.StartSelfSigned()
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = run.Close() })
	path := filepath.Join(tb.TempDir(), "gitlab-ca.crt")
	if err := os.WriteFile(path, ca.CAPEM, 0o600); err != nil {
		tb.Fatal(err)
	}
	return &Pipeline{tb: tb, stub: stub, bundle: "file:" + path}
}

// Issuer creates the CI issuer name of the double through the replica as admin, whose token must hold ci:write.
func (p *Pipeline) Issuer(s *Stack, r *Replica, admin, name string) {
	p.tb.Helper()
	if a := s.Do(r, "POST", "/api/v1/ci/issuers", admin, map[string]any{
		"name": name, "kind": "gitlab", "issuer": p.stub.Issuer(), "publicIssuer": false, "caBundleRef": p.bundle,
	}); a.Status != 201 {
		p.tb.Fatalf("the CI issuer %s: %d %s", name, a.Status, a.Body)
	}
}

// Choose makes the double's default job the provisioning choice name of the issuer, administering every project, through the
// replica as admin, whose token must hold ci:write and roles:write; it waits until the replica's grant index holds the choice,
// so the exchange that follows finds it (R-AUTHZ-028).
func (p *Pipeline) Choose(s *Stack, r *Replica, admin, issuer, name string) {
	p.tb.Helper()
	leaf := func(claim string, v any) map[string]any { return map[string]any{"claim": claim, "equals": v} }
	if a := s.Do(r, "PUT", "/api/v1/ci/issuers/"+issuer+"/provisioning/"+name, admin, map[string]any{
		"name": name, "priority": 1, "grants": map[string]any{"inline": []any{}},
		"match":        map[string]any{"all": []any{leaf("project_id", "1234"), leaf("ref_protected", true), leaf("environment", "production")}},
		"provisioning": map[string]any{"projects": "all"},
	}); a.Status != 201 {
		p.tb.Fatalf("the provisioning choice %s: %d %s", name, a.Status, a.Body)
	}
	want := s.Number(`SELECT epoch FROM cluster_epoch WHERE area = $1`, cluster.AreaAuthz)
	idx, _ := r.App.Authorizer().(*authz.Engine)
	if idx == nil {
		p.tb.Fatalf("%s has no grant index", r.Name)
	}
	WaitFor(p.tb, r.Name+"'s grant index at the choice's epoch", 10*time.Second, func() bool { return idx.Epoch() >= want })
}

// Token exchanges an ID token of the double's default job at the replica for a Quader token whose scope asks for admin
// (R-CI-007, Q-CI-121): the token of the provisioning choice that matched.
func (p *Pipeline) Token(s *Stack, r *Replica) string {
	p.tb.Helper()
	subject, err := p.stub.Mint(oidcstub.MintOptions{})
	if err != nil {
		p.tb.Fatal(err)
	}
	form := url.Values{
		"grant_type": {ci.GrantTypeTokenExchange}, "subject_token_type": {ci.TokenTypeIDToken}, "subject_token": {subject},
		"scope": {"admin"},
	}
	a := s.Do(r, "POST", "/api/v1/auth/oidc/token", "", []byte(form.Encode()), "Content-Type", "application/x-www-form-urlencoded")
	token, _ := a.JSON(p.tb)["access_token"].(string)
	if a.Status != 200 || token == "" {
		p.tb.Fatalf("the exchange: %d %s", a.Status, a.Body)
	}
	return token
}
