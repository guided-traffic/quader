//go:build integration

package ci

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// explanation is the part of an answer of POST /api/v1/authz/explain the test reads.
type explanation struct {
	Decision    string `json:"decision"`
	Reason      string `json:"reason"`
	Status      int    `json:"status"`
	Conditional bool   `json:"conditional"`
	Subject     struct {
		Principal       string `json:"principal"`
		ProjectIdentity string `json:"projectIdentity"`
		Token           *struct {
			ID string `json:"id"`
		} `json:"token"`
	} `json:"subject"`
	Steps []struct {
		Check   string `json:"check"`
		Action  string `json:"action"`
		Result  string `json:"result"`
		Decides bool   `json:"decides"`
		Sources []struct {
			Kind      string   `json:"kind"`
			Name      string   `json:"name"`
			Via       string   `json:"via"`
			Ordinal   *int     `json:"ordinal"`
			Ownership string   `json:"ownership"`
			Template  []string `json:"template"`
		} `json:"sources"`
		Ownership *struct {
			State   string `json:"state"`
			Verdict string `json:"verdict"`
			Owners  []struct {
				Owner string `json:"owner"`
			} `json:"owners"`
		} `json:"ownership"`
	} `json:"steps"`
}

func (x explanation) step(check, action string) int {
	for i, s := range x.Steps {
		if s.Check == check && s.Action == action {
			return i
		}
	}
	return -1
}

// explainedMapping gives the mapping what the explanation of the mapping without a token reads, before the replicas start: a
// policy that reads npm-internal and a stored inline grant that renders from a job's claims. The tokens of the test carry bundles of
// their own, which neither changes.
func explainedMapping(e *ciEnv, m ciMapping) {
	e.policy("ci-read", []string{"read"}, []string{"npm-internal"}, nil, m.principalID)
	e.exec(`UPDATE ci_mappings SET grants = $2::text::jsonb WHERE id = $1::uuid`, m.id,
		`{"inline":[{"repositories":["it/npm-internal"],"packages":{"include":["@acme-billing/{{ project_path | segment -1 }}"]},"actions":["read","deploy"]}]}`)
}

// explainACIToken is the explanation of R-AUTHZ-024 for CI tokens, run inside TestR_CI_015_APackageIsBoundToTheProjectThatFirstPublishesIt on its
// installation once project A claimed @acme-billing/client, so that it starts no installation of its own: the explanation of
// R-AUTHZ-024 over the management API with the stack's PostgreSQL, the principal cache and the token rows (auth.ExplainResolver, the
// CI mapping's row, the ownership rows). An administrator asks about project B's token by its ID: its inline grant is named by its
// ordinal with ownership bind_project, and the name's owners refuse it (deny.ownership, 403, the owner ci:gitlab-main:repo:101); for
// a name nobody owns, the ownership step says the publish claims it. The job's token itself is refused, as on the management API. The
// mapping without a token reads through its policy and its templated grant is conditional. A user without policies:read is refused
// before the mapping is looked up; a revoked token answers 401. The effective read names project A as the one through which the mapping
// owns the name (Q-AUTHZ-17000). Integration tier (ci), eleven requests, no package bytes of its own,
// about 0.2 s.
func explainACIToken(t *testing.T, e *ciEnv, a *testenv.Replica, m ciMapping, projectA, projectB, gone ciToken) {
	ask := func(t *testing.T, token string, body map[string]any) (explanation, testenv.Answer) {
		t.Helper()
		r := e.as(a, token, "POST", "/api/v1/authz/explain", body)
		var x explanation
		if r.Status == 200 {
			if err := json.Unmarshal(r.Body, &x); err != nil {
				t.Fatal(err)
			}
		}
		return x, r
	}
	question := func(extra map[string]any) map[string]any {
		q := map[string]any{"repository": "it/npm-internal", "package": "@acme-billing/client", "actions": []string{"deploy"}}
		for k, v := range extra {
			q[k] = v
		}
		return q
	}

	t.Run("R-AUTHZ-024 another project's token by its ID: its inline grant, and the owners that refuse it", func(t *testing.T) {
		x, r := ask(t, e.opsPAT, question(map[string]any{"token": projectB.id}))
		i := x.step("ownership", "deploy")
		if r.Status != 200 || x.Decision != "deny" || x.Reason != "deny.ownership" || x.Status != 403 || i < 0 || !x.Steps[i].Decides ||
			x.Subject.ProjectIdentity != "ci:"+ciIssuerName+":repo:202" || x.Subject.Token == nil || x.Subject.Token.ID != projectB.id {
			t.Fatalf("%d %s", r.Status, r.Body)
		}
		if o := x.Steps[i].Ownership; o.Verdict != "not-owner" || len(o.Owners) != 1 || o.Owners[0].Owner != "ci:"+ciIssuerName+":repo:101" {
			t.Fatalf("ownership %+v", o)
		}
		g := x.Steps[x.step("grant", "deploy")]
		if len(g.Sources) != 1 || g.Sources[0].Kind != "ci-inline" || *g.Sources[0].Ordinal != 0 || g.Sources[0].Ownership != "bind_project" ||
			g.Sources[0].Via != m.ref() {
			t.Fatalf("grant %+v", g)
		}
		x, r = ask(t, e.opsPAT, question(map[string]any{"token": projectA.id, "package": "@acme-billing/fresh"}))
		if r.Status != 200 || x.Decision != "allow" || x.step("ownership", "deploy") < 0 {
			t.Fatalf("a free name: %d %s", r.Status, r.Body)
		}
		if o := x.Steps[x.step("ownership", "deploy")].Ownership; o == nil || o.State != "unclaimed" || o.Verdict != "free" {
			t.Fatalf("a free name: %s", r.Body)
		}
		// A CI token is closed to the management API but for the action form (Q-CI-18), so the job asks no explanation itself.
		if _, r := ask(t, projectA.secret, question(nil)); r.Status != 403 || !strings.Contains(string(r.Body), "ci_token_restricted") {
			t.Fatalf("the job itself: %d %s", r.Status, r.Body)
		}
	})

	t.Run("R-AUTHZ-024 the mapping without a token: its policy reads, its template is conditional", func(t *testing.T) {
		x, r := ask(t, e.opsPAT, map[string]any{"principal": m.ref(), "repository": "it/npm-internal", "package": "@acme-billing/new", "actions": []string{"read", "deploy"}})
		if r.Status != 200 || x.Decision != "deny" || !x.Conditional || x.Subject.Principal != m.ref() {
			t.Fatalf("%d %s", r.Status, r.Body)
		}
		read, deploy := x.Steps[x.step("grant", "read")], x.Steps[x.step("grant", "deploy")]
		if read.Result != "allow" || read.Sources[0].Kind != "policy" || read.Sources[0].Name != "ci-read" || read.Sources[0].Via != m.ref() {
			t.Fatalf("read %+v", read)
		}
		if deploy.Result != "conditional" || len(deploy.Sources) != 1 || len(deploy.Sources[0].Template) == 0 {
			t.Fatalf("deploy %+v", deploy)
		}
	})

	t.Run("R-AUTHZ-024 the effective read names the CI project through which the mapping owns the name", func(t *testing.T) {
		e := e.at(t)
		verdict := func(what, want string, identities ...string) {
			t.Helper()
			var got struct {
				Principals []struct {
					Principal       string   `json:"principal"`
					Publish         string   `json:"publish"`
					OwnerIdentities []string `json:"ownerIdentities"`
				} `json:"principals"`
			}
			r := e.as(a, e.opsPAT, "GET", "/api/v1/authz/effective?repository=it/npm-internal&package=%40acme-billing%2Fclient", nil)
			if err := json.Unmarshal(r.Body, &got); err != nil || r.Status != 200 {
				t.Fatalf("%s: %d %s", what, r.Status, r.Body)
			}
			for _, p := range got.Principals {
				if p.Principal != m.ref() {
					if len(p.OwnerIdentities) != 0 {
						t.Errorf("%s: %s owns through %v", what, p.Principal, p.OwnerIdentities)
					}
					continue
				}
				if p.Publish != want || p.OwnerIdentities == nil || !slices.Equal(p.OwnerIdentities, append([]string{}, identities...)) {
					t.Errorf("%s: %s through %v, want %s through %v", what, p.Publish, p.OwnerIdentities, want, identities)
				}
				return
			}
			t.Fatalf("%s: the mapping is not listed: %s", what, r.Body)
		}
		verdict("every project of the issuer", "owner", "ci:"+ciIssuerName+":repo:101")
		const setMatch = `UPDATE ci_mappings SET match = $2::text::jsonb WHERE id = $1::uuid`
		e.exec(setMatch, m.id, `{"claim":"project_id","equals":"202"}`)
		verdict("pinned to another project", "not-owner")
		e.exec(setMatch, m.id, `{"claim":"project_id","present":true}`)
	})

	t.Run("R-AUTHZ-024 the gate and a revoked token", func(t *testing.T) {
		e := e.at(t)
		if _, r := ask(t, e.alicePAT, question(map[string]any{"principal": m.ref()})); r.Status != 403 {
			t.Fatalf("a user without policies:read: %d %s", r.Status, r.Body)
		}
		if _, r := ask(t, e.alicePAT, question(map[string]any{"token": projectA.id})); r.Status != 403 {
			t.Fatalf("another's token: %d %s", r.Status, r.Body)
		}
		e.exec(`UPDATE api_token SET revoked_at = now() WHERE id = $1::uuid`, gone.id)
		x, r := ask(t, e.opsPAT, question(map[string]any{"token": gone.id}))
		if r.Status != 200 || x.Status != 401 || len(x.Steps) != 1 || x.Steps[0].Check != "credential" || !x.Steps[0].Decides {
			t.Fatalf("a revoked token: %d %s", r.Status, r.Body)
		}
	})
}
