//go:build integration

package ci

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// npm's trusted publishing (formats/npm.md R-NPM-022): the two exchange routes, at the host root and below a registry URL, run the
// CI exchange's validation and mappings with the issuer double's ID token and answer a token bound to one package. The role api
// answers the host root, the role packages the route below a registry URL, whose /api prefix the edge sends it to (ha-and-helm.md
// Q-HA-72 (b)); the token publishes through a web replica.

const tpOp = "-/npm/v1/oidc/token/exchange/package/"

// tpPost posts an ID token to an exchange route of a replica, as pnpm does (Bearer, an empty body). A refusal joins the secrets
// check of the answers; the 201, which holds the token, does not, and every replica's log is checked for a qdr_cit_ value anyway.
func (x *xenv) tpPost(r *testenv.Replica, path, idToken string) testenv.Answer {
	x.t.Helper()
	var hdr []string
	if idToken != "" {
		x.remember(idToken)
		hdr = []string{"Authorization", "Bearer " + idToken}
	}
	a := x.stack.Do(r, "POST", path, "", nil, hdr...)
	if a.Status != 201 {
		x.mu.Lock()
		x.answers = append(x.answers, a)
		x.mu.Unlock()
	}
	return a
}

// tpToken is the token of a 201 answer.
func tpToken(t *testing.T, a testenv.Answer) string {
	t.Helper()
	var b struct {
		Token string `json:"token"`
	}
	if a.Status != 201 || json.Unmarshal(a.Body, &b) != nil || !strings.HasPrefix(b.Token, "qdr_cit_") || a.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("answered %d %v\n%s", a.Status, a.Header, a.Body)
	}
	return b.Token
}

func TestR_NPM_022_TrustedPublishingThroughBothExchangeRoutes(t *testing.T) {
	x := newXEnv(t, options{})
	web := x.web("web-a")
	api := x.stack.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	pkgs := x.stack.Start(t, testenv.ReplicaOptions{Name: "packages-a", Role: "packages"})
	x.mu.Lock()
	x.reps = append(x.reps, api, pkgs)
	x.mu.Unlock()
	x.issuer(web)
	// read and deploy of @acme-billing/* in npm-internal for the double's default claims (namespace acme/billing).
	x.addMapping(web, releaseMapping("release", 10))
	routes := map[string]string{"host root": "/", "registry URL": npmBase("npm-all")}
	// The replica of the role that answers each route.
	serving := map[string]*testenv.Replica{"host root": api, "registry URL": pkgs}
	idToken := func(aud string) string { return x.mint(oidcstub.MintOptions{Claims: map[string]any{"aud": aud}}) }
	issued := func() int64 { return x.number("SELECT count(*) FROM ci_token_issuances") }

	for route, base := range routes {
		t.Run(route+": the token publishes its package and nothing else", func(t *testing.T) {
			x := x.at(t)
			before := x.events(audit.EventNPMTrustedExchange)
			tok := tpToken(t, x.tpPost(serving[route], base+tpOp+"@acme-billing%2fui", idToken("npm:quader.test")))
			// The host root's token publishes to the local repository, the registry URL's through the virtual one, as the clients do.
			repo := map[string]string{"host root": "npm-internal", "registry URL": "npm-all"}[route]
			mustStatus(t, "publish @acme-billing/ui to "+repo, x.stack.Do(web, "PUT", npmPath(repo, "@acme-billing/ui"), tok,
				npmBody(t, "@acme-billing/ui", "1.0."+map[string]string{"host root": "0", "registry URL": "1"}[route])), 201)
			if a := x.stack.Do(web, "PUT", npmPath("npm-internal", "@acme-billing/other"), tok, npmBody(t, "@acme-billing/other", "1.0.0")); a.Status != 403 && a.Status != 404 {
				t.Fatalf("publish @acme-billing/other answered %d\n%s", a.Status, a.Body)
			}
			if n := x.events(audit.EventNPMTrustedExchange); n != before+1 {
				t.Fatalf("%d npm.trusted_publishing.exchange events, want %d", n, before+1)
			}
		})
		t.Run(route+": the base URL is an audience as well", func(t *testing.T) {
			x := x.at(t)
			tpToken(t, x.tpPost(serving[route], base+tpOp+"@acme-billing/ui", idToken(quaderAudience)))
		})
		t.Run(route+": a package the mappings do not grant deploy of answers 403 and issues no token", func(t *testing.T) {
			x := x.at(t)
			before := issued()
			for _, n := range []string{"left-pad", "@acme-shipping%2fui"} {
				if a := x.tpPost(serving[route], base+tpOp+n, idToken("npm:quader.test")); a.Status != 403 {
					t.Fatalf("%s answered %d\n%s", n, a.Status, a.Body)
				}
			}
			if n := issued(); n != before {
				t.Fatalf("%d tokens issued", n-before)
			}
		})
		t.Run(route+": @acme%2F* answers 400 and issues no token", func(t *testing.T) {
			x := x.at(t)
			before := issued()
			if a := x.tpPost(serving[route], base+tpOp+"@acme-billing%2F*", idToken("npm:quader.test")); a.Status != 400 {
				t.Fatalf("answered %d\n%s", a.Status, a.Body)
			}
			if n := issued(); n != before {
				t.Fatalf("%d tokens issued", n-before)
			}
		})
		t.Run(route+": an ID token for another audience answers 401, and so does none", func(t *testing.T) {
			x := x.at(t)
			if a := x.tpPost(serving[route], base+tpOp+"@acme-billing%2fui", idToken("https://other.example.com")); a.Status != 401 {
				t.Fatalf("answered %d\n%s", a.Status, a.Body)
			}
			if a := x.tpPost(serving[route], base+tpOp+"@acme-billing%2fui", ""); a.Status != 401 {
				t.Fatalf("answered %d\n%s", a.Status, a.Body)
			}
		})
	}
	t.Run("the other role has no exchange: the ID token is an unknown credential or the path has no route, and nothing is issued", func(t *testing.T) {
		x := x.at(t)
		other := map[string]*testenv.Replica{"host root": pkgs, "registry URL": api}
		before := issued()
		for route, base := range routes {
			if a := x.tpPost(other[route], base+tpOp+"@acme-billing%2fui", idToken("npm:quader.test")); a.Status != 401 && a.Status != 404 {
				t.Fatalf("%s on %s answered %d\n%s", route, other[route].Name, a.Status, a.Body)
			}
		}
		if n := issued(); n != before {
			t.Fatalf("%d tokens issued", n-before)
		}
	})
	t.Run("a web replica serves both routes too", func(t *testing.T) {
		x := x.at(t)
		for route, base := range routes {
			if a := x.tpPost(web, base+tpOp+"@acme-billing%2fui", idToken("npm:quader.test")); a.Status != 201 {
				t.Fatalf("%s answered %d\n%s", route, a.Status, a.Body)
			}
		}
	})
}

// TestR_NPM_022_APublishThroughAVirtualRepositoryPassesItsGate: the package-bound token is a ceiling under the mapping's grants, so a
// publish through a virtual repository needs read on it in the mapping, as for every credential (authorization.md R-AUTHZ-009 rules
// 1 and 5); deploy on the deployment target alone publishes there and is refused through the virtual repository.
func TestR_NPM_022_APublishThroughAVirtualRepositoryPassesItsGate(t *testing.T) {
	x := newXEnv(t, options{})
	web := x.web("web-a")
	x.issuer(web)
	x.addMapping(web, mapping("deploy-only", 10, releaseCondition(), grants(inline("it/npm-internal", []string{"@acme-billing/*"}, "read", "deploy"))))
	tok := tpToken(t, x.tpPost(web, "/"+tpOp+"@acme-billing%2fui", x.mint(oidcstub.MintOptions{Claims: map[string]any{"aud": "npm:quader.test"}})))
	a := x.stack.Do(web, "PUT", npmPath("npm-all", "@acme-billing/ui"), tok, npmBody(t, "@acme-billing/ui", "1.0.0"))
	if a.Status != 403 || !strings.Contains(string(a.Body), "read") {
		t.Fatalf("publish through npm-all without read on it answered %d\n%s", a.Status, a.Body)
	}
	mustStatus(t, "publish to npm-internal", x.stack.Do(web, "PUT", npmPath("npm-internal", "@acme-billing/ui"), tok, npmBody(t, "@acme-billing/ui", "1.0.0")), 201)
}
