//go:build integration

package ci

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// TestR_CI_024_TheExchangeResolvesTheDerivedGrantsAgainstTheDatabase: what only the database and the wiring show of the
// exchange's derived grants (Q-CI-105 to Q-CI-108). The login provider gitlab-login of auth.oidc.providers has the CI issuer's
// issuer; the job's actor ID finds its user through user_identity, a disabled one is refused and an unknown one is refused
// under ifUnknown deny; the names of groups_from_claim are looked up in the transaction, and the ignored ones land in the
// issuance's claim_groups_ignored; the service account's group gives its policy through the scope, and a disabled account
// gives nothing at the next exchange; the dry run shows each name's outcome. The units of internal/ci and internal/authz hold
// the rules; this holds the queries. One web replica, rows of bytes; about 3 s, most of it the replica's start.
func TestR_CI_024_TheExchangeResolvesTheDerivedGrantsAgainstTheDatabase(t *testing.T) {
	d := startDouble(t, oidcstub.Config{Audience: testenv.BrowserOrigin})
	secret := testenv.WriteFile(t, t.TempDir(), "gitlab-login-secret", "gitlab-login-secret")
	// Each denial comes from an address of its own (X-Forwarded-For through the trusted loopback proxy): the first denial of an
	// address and reason in a minute is written, the rest are counted (R-CI-008).
	e := newEnv(t, options{env: []string{
		`QUADER_SERVER_TRUSTED_PROXIES=["127.0.0.0/8"]`, "QUADER_SERVER_BASE_URL=" + testenv.BrowserOrigin,
		`QUADER_AUTH_OIDC_PROVIDERS={"gitlab-login":{"display_name":"GitLab","issuer":` + strconv.Quote(d.stub.Issuer()) +
			`,"client_id":"quader","client_secret_file":` + strconv.Quote(secret) + `}}`,
	}})
	x := &xenv{env: e, d: d}
	t.Cleanup(func() { x.checkNoSecrets(t) })
	st := e.stack
	st.Repository("npm-internal", "local", "npm", "")
	st.Repository("npm-bots", "local", "npm", "")
	st.User("seed", "gitlab-readers", "bots")
	group := func(name string) testenv.Person {
		return testenv.Person{ID: e.text(`SELECT id::text FROM principal WHERE kind = 'group' AND name = $1`, name), Name: name, Kind: "group"}
	}
	readers, bots := group("gitlab-readers"), group("bots")
	st.Policy("readers-read", []string{"read"}, []string{"npm-internal"}, readers)
	st.Policy("bots-deploy", []string{"read", "deploy"}, []string{"npm-bots"}, bots)
	bot := st.ServiceAccount("deploy-bot")
	e.exec(`INSERT INTO group_membership (group_id, member_id, source) VALUES ($1::uuid, $2::uuid, 'manual')`, bots.ID, bot.ID)
	identity := func(userID, subject string) {
		e.exec(`INSERT INTO user_identity (user_id, provider_id, issuer, subject, linked_at) VALUES ($1::uuid, 'gitlab-login', $2, $3, now())`,
			userID, d.stub.Issuer(), subject)
	}
	identity(e.aliceID, "42")
	identity(e.bobID, "43")
	e.exec(`UPDATE principal SET status = 'disabled' WHERE id = $1::uuid`, e.bobID)

	a := x.web("web-a")
	x.issuer(a)
	pinned, err := claims.ParseCondition([]byte(`{"all": [{"claim": "project_id", "equals": "1234"}, {"claim": "ref_protected", "equals": true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	svc := a.App.CIMappings()
	if _, err := svc.Create(t.Context(), authz.Subject{Kind: principal.KindUser, Name: "ops"}, xIssuer, ci.MappingInput{
		Name: "derived", Priority: 10, Match: pinned, Grants: claims.Spec{
			ServiceAccounts: []string{"deploy-bot"},
			GroupsFromClaim: &claims.ClaimGroups{Claim: "groups_direct", Template: "{{ value }}", Allowed: []string{"gitlab-*"}},
			TriggeringUser:  &claims.TriggeringUser{LoginProvider: "gitlab-login"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	x.settled()
	groupsClaim := []string{"gitlab-readers", "gitlab-absent", "ops", "gitlab-Bad"}
	job := func(actor string) string {
		return x.mint(oidcstub.MintOptions{Claims: map[string]any{"user_id": actor, "groups_direct": groupsClaim}})
	}

	t.Run("R-CI-024 the job's user, its claim groups and the service account's group are resolved and frozen", func(t *testing.T) {
		g := wantToken(t, x.exchange(a, job("42")))
		items := strings.Fields(g.Scope)
		for _, want := range []string{"read:it/npm-internal", "read:it/npm-bots", "deploy:it/npm-bots"} {
			if !slices.Contains(items, want) {
				t.Errorf("scope %q lacks %s", g.Scope, want)
			}
		}
		var bundle claims.Frozen
		if err := json.Unmarshal([]byte(e.text(`SELECT grants::text FROM ci_token_issuances ORDER BY issued_at DESC LIMIT 1`)), &bundle); err != nil {
			t.Fatal(err)
		}
		m := bundle.Contributions[0]
		if m.TriggeringUser == nil || *m.TriggeringUser != e.aliceID || !slices.Equal(m.ServiceAccounts, []string{bot.ID}) ||
			!slices.Equal(m.ClaimGroups, []string{readers.ID}) || m.DerivedReadOnly {
			t.Errorf("frozen: user %v, accounts %v, claim groups %v, read-only %v", m.TriggeringUser, m.ServiceAccounts, m.ClaimGroups, m.DerivedReadOnly)
		}
		var ignored ci.ClaimGroupsIgnored
		if err := json.Unmarshal([]byte(e.text(`SELECT claim_groups_ignored::text FROM ci_token_issuances ORDER BY issued_at DESC LIMIT 1`)), &ignored); err != nil {
			t.Fatal(err)
		}
		want := []ci.IgnoredClaimGroup{{Name: "gitlab-absent", Reason: ci.IgnoredNoSuchGroup}, {Name: "ops", Reason: ci.IgnoredNotAllowed}, {Name: "gitlab-Bad", Reason: ci.IgnoredInvalidName}}
		if ignored.Count != 3 || !slices.Equal(ignored.Names, want) {
			t.Errorf("claim_groups_ignored %+v, want %v", ignored, want)
		}
	})
	t.Run("R-CI-024 a disabled user and an unknown one under ifUnknown deny are refused, with the detail in the audit event", func(t *testing.T) {
		for actor, detail := range map[string]string{"43": ci.DetailTriggeringUserInactive, "99": ci.DetailTriggeringUserUnknown} {
			wantOAuth(t, x.exchangeFrom(a, "198.51.100."+actor, job(actor)), 400, "invalid_request", "no_matching_mapping")
			within(t, "the denied event of "+actor, 10*time.Second, func() bool {
				return e.number(`SELECT count(*) FROM audit_event WHERE action = $1 AND details->>'detail' = $2`, audit.EventCIExchangeDenied, detail) == 1
			})
		}
	})
	t.Run("R-CI-024 a disabled service account gives nothing at the next exchange", func(t *testing.T) {
		e.exec(`UPDATE principal SET status = 'disabled' WHERE id = $1::uuid`, bot.ID)
		g := wantToken(t, x.exchange(a, job("42")))
		if strings.Contains(g.Scope, "npm-bots") || !strings.Contains(g.Scope, "read:it/npm-internal") {
			t.Errorf("scope %q: the claim group's read stays, the account's grants go", g.Scope)
		}
	})
	t.Run("R-CI-024 the dry run shows what the exchange makes of each claim group", func(t *testing.T) {
		var c claims.Claims
		if err := json.Unmarshal([]byte(`{"project_id": "1234", "ref_protected": "true", "user_id": "42", "groups_direct": ["gitlab-readers", "gitlab-absent", "ops"]}`), &c); err != nil {
			t.Fatal(err)
		}
		res, err := svc.Evaluate(t.Context(), xIssuer, ci.EvaluateRequest{Claims: c})
		if err != nil {
			t.Fatal(err)
		}
		want := []ci.ClaimGroupOutcome{{Name: "gitlab-readers", GroupID: readers.ID}, {Name: "gitlab-absent", Reason: ci.IgnoredNoSuchGroup}, {Name: "ops", Reason: ci.IgnoredNotAllowed}}
		if !slices.Equal(res.ClaimGroups, want) {
			t.Errorf("dry run %+v, want %+v", res.ClaimGroups, want)
		}
	})
}
