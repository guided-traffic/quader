//go:build integration

package vsxlocal

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

const (
	// quaderAudience is the base URL of the test installation, the first default audience of a CI issuer.
	quaderAudience = "http://quader.test"
	virtual        = "vsx-all"
)

// TestR_VSX_027_OvsxPublishesByTrustedPublishing: ovsx 1.5.0's trusted publishing as its source sends it (formats/vsx.md R-VSX-027,
// Q-VSX-105, Q-VSX-111): api/version names no audience and the job names server.base_url, the job's ID token of the CI federation tests' issuer double posted to
// api/-/trusted-publishing/token below the repository becomes a token that publishes the one extension its mapping grants there, and
// nothing else; another extension, another repository and a repository that does not exist are refused alike, an ID token for another
// audience is a 401. One installation, one replica of the role all, .vsix files of under a kilobyte.
func TestR_VSX_027_OvsxPublishesByTrustedPublishing(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "vsxlocal", Env: []string{
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off", "QUADER_MALWARE_ENABLED=false",
		// The issuer double listens on the loopback address, which the egress policy denies by default.
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.0/8","::1/128"]`,
	}})
	ops := st.User("ops")
	st.Bind("admin", ops)
	admin := st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	st.Repository(repo, "local", "vsx", "")
	st.Repository(other, "local", "vsx", "")
	// vsx-all, virtual over vsx-own and deploying to it.
	st.Repository(virtual, "virtual", "vsx", "")
	st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id) SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, virtual, repo)
	st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id) SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, virtual, repo)
	r := st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})

	stub, err := oidcstub.New(oidcstub.Config{Audience: quaderAudience})
	if err != nil {
		t.Fatal(err)
	}
	run, ca, err := stub.StartSelfSigned()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	bundle := filepath.Join(t.TempDir(), "gitlab-ca.crt")
	if err := os.WriteFile(bundle, ca.CAPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if a := st.Do(r, http.MethodPost, "/api/v1/ci/issuers", admin, map[string]any{
		"name": "gitlab-main", "kind": "gitlab", "issuer": stub.Issuer(), "publicIssuer": false, "caBundleRef": "file:" + bundle,
		"availableToProjects": true,
	}); a.Status != http.StatusCreated {
		t.Fatalf("the issuer: %d %s", a.Status, a.Body)
	}
	// The double's default claims: a protected tag of namespace 4711 pushed. The mapping publishes acme.hello in vsx-own alone, and
	// reads it through vsx-all, the gate of a publish through the virtual repository (R-AUTHZ-009 rule 5).
	if a := st.Do(r, http.MethodPost, "/api/v1/ci/issuers/gitlab-main/mappings", admin, map[string]any{
		"name": "release", "priority": 10,
		"match": map[string]any{"all": []any{
			map[string]any{"claim": "namespace_id", "equals": "4711"},
			map[string]any{"claim": "ref_type", "equals": "tag"},
			map[string]any{"claim": "ref_protected", "equals": true},
			map[string]any{"claim": "pipeline_source", "in": []string{"push", "web"}},
		}},
		"grants": map[string]any{"inline": []any{map[string]any{
			"repositories": []string{project + "/" + repo}, "packages": map[string]any{"include": []string{"acme.hello"}}, "actions": []string{"read", "deploy"},
		}, map[string]any{
			"repositories": []string{project + "/" + virtual}, "packages": map[string]any{"include": []string{"acme.hello"}}, "actions": []string{"read"},
		}}},
	}); a.Status != http.StatusCreated {
		t.Fatalf("the mapping: %d %s", a.Status, a.Body)
	}
	// The exchange answers the grants from the replica's index, built in the background after the mapping's save (R-AUTHZ-028).
	want := st.Number("SELECT epoch FROM cluster_epoch WHERE area = $1", cluster.AreaAuthz)
	ix, _ := r.App.Authorizer().(*authz.Engine)
	if ix == nil {
		t.Fatal("no grant index")
	}
	testenv.WaitFor(t, "the grant index at the mapping's epoch", 10*time.Second, func() bool { return ix.Epoch() >= want })

	idToken := func(t testing.TB, aud string) string {
		tok, err := stub.Mint(oidcstub.MintOptions{Claims: map[string]any{"aud": aud}})
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	exchange := func(t testing.TB, key, ns, ext, aud string) testenv.Answer {
		return st.For(t).Do(r, http.MethodPost, at(key, "api/-/trusted-publishing/token"), "", map[string]any{
			"namespace": ns, "extension": ext, "token": idToken(t, aud),
		})
	}
	e := &env{t: t, st: st, r: r}
	succeeded := func(st *testenv.Stack) int64 {
		return st.Number(`SELECT count(*) FROM audit_event WHERE action = 'ci.exchange.succeeded' AND details->'package'->>'format' = 'vsx'
		                  AND details->'package'->>'name' = 'acme.hello' AND details->'package'->>'repository' = $1`, project+"/"+repo)
	}

	t.Run("api/version names no audience, so the job names it, and the publish takes the token in the header alone", func(t *testing.T) {
		e := e.at(t)
		if a := e.get(repo, "api/version", ""); a.Status != http.StatusOK || strings.Contains(string(a.Body), "trustedPublishingAudience") {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		if q := e.ovsxTokenQuery(repo); q != "" {
			t.Fatalf("ovsx would add %q to the publish", q)
		}
	})

	t.Run("the token publishes the mapped extension in the repository and nothing else", func(t *testing.T) {
		st, e := st.For(t), e.at(t)
		a := exchange(t, repo, "acme", "hello", quaderAudience)
		var got struct {
			Value            string `json:"value"`
			ExpiresTimestamp string `json:"expiresTimestamp"`
		}
		if a.Status != http.StatusCreated || json.Unmarshal(a.Body, &got) != nil || !strings.HasPrefix(got.Value, "qdr_cit_") || a.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("the exchange: %d %v", a.Status, a.Header)
		}
		// The exchange's default lifetime, ci.token.default_ttl: 15 minutes.
		if exp, err := time.Parse(time.RFC3339, got.ExpiresTimestamp); err != nil || time.Until(exp) > 15*time.Minute+time.Minute || time.Until(exp) < 14*time.Minute {
			t.Fatalf("expiresTimestamp %q", got.ExpiresTimestamp)
		}
		if n := succeeded(st); n != 1 {
			t.Fatalf("%d events ci.exchange.succeeded of the extension in the repository", n)
		}
		if a := e.chunked(at(repo, "api/-/publish"), got.Value, vsxForTrust("hello")); a.Status != http.StatusCreated {
			t.Fatalf("the publish of acme.hello: %d %s", a.Status, a.Body)
		}
		if a := e.chunked(at(repo, "api/-/publish"), got.Value, vsxForTrust("other")); a.Status != http.StatusForbidden {
			t.Fatalf("the publish of acme.other: %d %s", a.Status, a.Body)
		}
		if a := e.chunked(at(other, "api/-/publish"), got.Value, vsxForTrust("hello")); a.Status != http.StatusForbidden && a.Status != http.StatusNotFound {
			t.Fatalf("the publish of acme.hello to %s: %d %s", other, a.Status, a.Body)
		}
	})

	t.Run("below the virtual repository the token publishes through it to its deploy target", func(t *testing.T) {
		e := e.at(t)
		var got struct {
			Value string `json:"value"`
		}
		if a := exchange(t, virtual, "acme", "hello", quaderAudience); a.Status != http.StatusCreated || json.Unmarshal(a.Body, &got) != nil {
			t.Fatalf("the exchange: %d %s", a.Status, a.Body)
		}
		s := hello("1.0.1", "")
		if a := e.chunked(at(virtual, "api/-/publish"), got.Value, vsxtest.VSIX(s)); a.Status != http.StatusCreated {
			t.Fatalf("the publish through %s: %d %s", virtual, a.Status, a.Body)
		}
	})

	t.Run("another extension, another repository and none are refused alike", func(t *testing.T) {
		st := st.For(t)
		issued := st.Number("SELECT count(*) FROM ci_token_issuances")
		var first string
		for _, c := range [][3]string{{repo, "acme", "other"}, {other, "acme", "hello"}, {"vsx-nowhere", "acme", "hello"}} {
			a := exchange(t, c[0], c[1], c[2], quaderAudience)
			if a.Status != http.StatusForbidden {
				t.Fatalf("%s %s.%s: %d %s", c[0], c[1], c[2], a.Status, a.Body)
			}
			if first == "" {
				first = string(a.Body)
			} else if string(a.Body) != first {
				t.Fatalf("%s %s.%s answers %s, the first %s", c[0], c[1], c[2], a.Body, first)
			}
		}
		if n := st.Number("SELECT count(*) FROM ci_token_issuances"); n != issued {
			t.Fatalf("%d tokens issued", n-issued)
		}
	})

	t.Run("an ID token for another audience is a 401", func(t *testing.T) {
		if a := exchange(t, repo, "acme", "hello", "https://open-vsx.org"); a.Status != http.StatusUnauthorized {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})
}

// vsxForTrust is a .vsix of acme.<name> 1.0.0.
func vsxForTrust(name string) []byte {
	s := hello("1.0.0", "")
	s.Name = name
	return vsxtest.VSIX(s)
}
