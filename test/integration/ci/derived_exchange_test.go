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
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// TestR_CI_024_TheExchangeResolvesTheDerivedGrantsAgainstTheDatabase: what only the database and the wiring show of the
// exchange's derived grants (Q-CI-105 to Q-CI-108). The login provider gitlab-login of auth.oidc.providers has the CI issuer's
// issuer; the job's actor ID finds its user through user_identity, a disabled one is refused and an unknown one is refused
// under ifUnknown deny; the names of groups_from_claim are looked up in the transaction, and the ignored ones land in the
// issuance's claim_groups_ignored; the service account's group gives its policy through the scope, and a disabled account
// gives nothing at the next exchange; the dry run shows each name's outcome. At use the token does what the mapping gives and
// the triggering user may do (Q-AUTHZ-421), a mapping that fails a write rule gets read from its account (Q-CI-100), the
// issuance record names what was derived, an issuer with groups from a claim does not become public, and a user disabled
// while the token lives bounds it to nothing at the next request (Q-AUTH-666). The units of internal/ci and internal/authz hold
// the rules; this holds the queries and the wiring. One web replica, rows of bytes and four npm tarballs of a few hundred bytes;
// about 4 s, most of it the replica's start.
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
	x := &xenv{env: e, d: d, xlog: &xlog{}}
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
	// The users' own rights, which bound what the mapping gives their jobs: alice reads both repositories, carol also deploys.
	carol := st.User("carol")
	identity(carol.ID, "44")
	st.Policy("alice-read", []string{"read"}, []string{"npm-internal", "npm-bots"}, testenv.Person{ID: e.aliceID, Name: "alice", Kind: "user"})
	st.Policy("carol-deploy", []string{"read", "deploy"}, []string{"npm-internal", "npm-bots"}, carol)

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
		x := x.at(t)
		e := e.at(t)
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
	reads := func(tok, repo string) int { return st.Do(a, "GET", npmBase(repo)+"-/whoami", tok, nil).Status }
	publish := func(tok, repo, name string) int {
		return st.Do(a, "PUT", npmPath(repo, name), tok, npmBody(t, name, "1.0.0")).Status
	}
	var aliceTok string
	t.Run("R-CI-024 at use the token does what the mapping gives and the triggering user may do", func(t *testing.T) {
		x := x.at(t)
		aliceTok = wantToken(t, x.exchange(a, job("42"))).Token
		if got := reads(aliceTok, "npm-internal"); got != 200 {
			t.Errorf("alice's job reads npm-internal through its claim group: %d", got)
		}
		if got := reads(aliceTok, "npm-bots"); got != 200 {
			t.Errorf("alice's job reads npm-bots through the service account: %d", got)
		}
		if got := publish(aliceTok, "npm-bots", "bound-a"); got != 403 {
			t.Errorf("alice may not deploy, so her job may not either: %d", got)
		}
		if got := publish(wantToken(t, x.exchange(a, job("44"))).Token, "npm-bots", "bound-c"); got != 201 {
			t.Errorf("carol deploys, so her job deploys through the service account: %d", got)
		}
	})
	t.Run("R-CI-024 a service account gives read only to a mapping that fails a write rule, and the API shows it", func(t *testing.T) {
		x := x.at(t)
		r := x.do(a, "POST", mappingsOf(xIssuer), mapping("accounts", 20, eq("project_id", "5678"), map[string]any{"serviceAccounts": []string{"deploy-bot"}}))
		wantStatus(t, r, 201, "")
		if got := warningCodes(t, r); !slices.Contains(got, "derived_grants_read_only") {
			t.Errorf("warnings %v", got)
		}
		if got := strs(r.JSON(t)["grants"].(map[string]any)["serviceAccounts"]); !slices.Equal(got, []string{"deploy-bot"}) {
			t.Errorf("the read shows the accounts %v", got)
		}
		x.settled()
		tok := wantToken(t, x.exchange(a, x.mint(oidcstub.MintOptions{Claims: map[string]any{"project_id": "5678", "job_project_id": "5678"}}))).Token
		if got := reads(tok, "npm-bots"); got != 200 {
			t.Errorf("the account's read: %d", got)
		}
		if got := publish(tok, "npm-bots", "capped"); got != 403 {
			t.Errorf("the account's deploy is capped to read: %d", got)
		}
	})
	t.Run("R-CI-024 the issuance record names the user, the accounts and the claim groups", func(t *testing.T) {
		x := x.at(t)
		r := x.do(a, "GET", issuancesPath+"?issuer="+xIssuer+"&mapping=derived", nil)
		wantStatus(t, r, 200, "")
		var rec map[string]any
		for _, it := range items(t, r.JSON(t)) {
			if d := it["derived"].(map[string]any); d["triggeringUser"] != nil && d["triggeringUser"].(map[string]any)["name"] == "alice" {
				rec = it
				break
			}
		}
		if rec == nil {
			t.Fatalf("no record of alice's job in %s", r.Body)
		}
		d := rec["derived"].(map[string]any)
		accounts := d["serviceAccounts"].([]any)
		if d["triggeringUserBound"] != true || len(accounts) != 1 || accounts[0].(map[string]any)["name"] != "deploy-bot" {
			t.Errorf("derived %v", d)
		}
		if ig, _ := d["claimGroupsIgnored"].(map[string]any); ig == nil || ig["count"] != 3.0 {
			t.Errorf("the ignored names %v", d["claimGroupsIgnored"])
		}
		groups := rec["groups"].([]any)
		if len(groups) != 1 || groups[0].(map[string]any)["name"] != "gitlab-readers" || groups[0].(map[string]any)["fromClaim"] != true {
			t.Errorf("groups %v", groups)
		}
	})
	t.Run("R-CI-024 an issuer whose mapping takes groups from a claim does not become public", func(t *testing.T) {
		x := x.at(t)
		r := x.replaceIssuer(a, xIssuer, map[string]any{"publicIssuer": true})
		wantStatus(t, r, 422, "claim_groups_on_public_issuer")
		if got := strs(r.JSON(t)["mappings"]); !slices.Equal(got, []string{"derived"}) {
			t.Errorf("mappings %v", got)
		}
	})
	t.Run("R-CI-024 a disabled user and an unknown one under ifUnknown deny are refused, with the detail in the audit event", func(t *testing.T) {
		x := x.at(t)
		e := e.at(t)
		for actor, detail := range map[string]string{"43": ci.DetailTriggeringUserInactive, "99": ci.DetailTriggeringUserUnknown} {
			wantOAuth(t, x.exchangeFrom(a, "198.51.100."+actor, job(actor)), 400, "invalid_request", "no_matching_mapping")
			within(t, "the denied event of "+actor, 10*time.Second, func() bool {
				return e.number(`SELECT count(*) FROM audit_event WHERE action = $1 AND details->>'detail' = $2`, audit.EventCIExchangeDenied, detail) == 1
			})
		}
	})
	t.Run("R-CI-024 a disabled service account gives nothing at the next exchange", func(t *testing.T) {
		e := e.at(t)
		x := x.at(t)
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
		c["job_id"] = longClaim(3) // the exchange takes none as long (R-CI-004)
		if res, err = svc.Evaluate(t.Context(), xIssuer, ci.EvaluateRequest{Claims: c}); err != nil || res.Failure != reason.SubjectTokenMalformed {
			t.Errorf("dry run of a long job claim: %q, %v", res.Failure, err)
		}
	})
	t.Run("R-CI-024 a user disabled while the token lives bounds it to nothing at the next request", func(t *testing.T) {
		x := x.at(t)
		wantStatus(t, x.do(a, "POST", "/api/v1/users/alice/disable", nil), 204, "")
		within(t, "alice's job no longer reads", 10*time.Second, func() bool { return reads(aliceTok, "npm-internal") == 404 })
	})
}
