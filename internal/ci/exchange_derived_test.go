package ci

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The grants derived from the job's subject at the exchange (R-CI-024, Q-CI-105 to Q-CI-108), over the fakes of
// exchange_service_test.go: the statements of the resolution answer from maps, so each rule shows in a run of milliseconds
// with claims of a few bytes. The integration test of test/integration/ci holds the SQL and the migration.

// derivedExchange is testExchange with the login providers "gitlab" (the CI issuer's issuer) and "corp" (another), the users
// of the login identities 42 (active), 43 (disabled) and 44 (the local administrator), the groups gitlab-a and gitlab-b, and the active service account sa-1
// in the group g-devs.
func derivedExchange(t *testing.T) *testExchange {
	t.Helper()
	x := newTestExchange(t)
	x.s.o.LoginIssuer = func(p string) (string, bool) {
		switch p {
		case "gitlab":
			return testIss, true
		case "corp":
			return "https://login.example.com", true
		}
		return "", false
	}
	x.queries.users = map[string]q.CiExchangeTriggeringUserRow{
		testIss + " 42": {UserID: "u-42", Status: "active"},
		testIss + " 43": {UserID: "u-43", Status: "disabled"},
		testIss + " 44": {UserID: "u-44", Status: "active", IsBreakGlass: true},
	}
	x.queries.groups = map[string]string{"gitlab-a": "g-a", "gitlab-b": "g-b"}
	x.queries.accounts = map[string][]string{"sa-1": {"g-devs"}}
	return x
}

// bind sets the system mapping's triggering user.
func (x *testExchange) bind(provider, ifUnknown string) {
	x.mappings.set.Mappings[0].Grants.TriggeringUser = &claims.TriggeringUser{LoginProvider: provider, IfUnknown: ifUnknown}
}

// issuedBundle is the first contribution of the one token issued.
func (x *testExchange) issuedBundle(t *testing.T) claims.FrozenMapping {
	t.Helper()
	if len(x.tokens.issued) != 1 {
		t.Fatalf("%d tokens issued", len(x.tokens.issued))
	}
	return x.tokens.issued[0].Frozen.Contributions[0]
}

// deniedDetail is the detail of the one ci.exchange.denied event.
func (x *testExchange) deniedDetail(t *testing.T) string {
	t.Helper()
	ev := x.rec.of(audit.EventCIExchangeDenied)
	if len(ev) != 1 {
		t.Fatalf("%d denied events", len(ev))
	}
	var d struct {
		Reason, Detail string
	}
	_ = json.Unmarshal(ev[0].Details, &d)
	return d.Reason + "/" + d.Detail
}

func TestR_CI_024_TheExchangeBindsTheJobToItsTriggeringUser(t *testing.T) {
	t.Run("R-CI-024 the user of the actor ID's login identity is frozen in the bundle", func(t *testing.T) {
		x := derivedExchange(t)
		x.bind("gitlab", claims.IfUnknownDeny)
		if _, err := x.s.Exchange(t.Context(), x.request(x.sign(t, map[string]any{"user_id": "42"}))); err != nil {
			t.Fatal(err)
		}
		if u := x.issuedBundle(t).TriggeringUser; u == nil || *u != "u-42" {
			t.Fatalf("triggering user %v", u)
		}
		if d := string(x.rec.of(audit.EventCIExchangeSucceeded)[0].Details); !strings.Contains(d, `"triggeringUserBound":true`) {
			t.Errorf("the success event %s", d)
		}
	})
	for _, c := range []struct {
		name, provider, ifUnknown string
		claims                    map[string]any
		want                      string
	}{
		{"no user under deny fails the system tier", "gitlab", claims.IfUnknownDeny, map[string]any{"user_id": "99"}, DetailTriggeringUserUnknown},
		{"no actor-ID claim under deny fails the system tier", "gitlab", claims.IfUnknownDeny, nil, DetailTriggeringUserUnknown},
		{"an inactive user fails the tier also under mapping_only", "gitlab", claims.IfUnknownMappingOnly, map[string]any{"user_id": "43"}, DetailTriggeringUserInactive},
		{"the local administrator fails the tier also under mapping_only", "gitlab", claims.IfUnknownMappingOnly, map[string]any{"user_id": "44"}, DetailTriggeringUserLocalAdministrator},
		{"a provider gone fails the tier also under mapping_only", "keycloak", claims.IfUnknownMappingOnly, map[string]any{"user_id": "42"}, DetailLoginProviderGone},
		{"a provider whose issuer changed fails the tier also under mapping_only", "corp", claims.IfUnknownMappingOnly, map[string]any{"user_id": "42"}, DetailLoginProviderGone},
	} {
		t.Run("R-CI-024 "+c.name, func(t *testing.T) {
			x := derivedExchange(t)
			x.bind(c.provider, c.ifUnknown)
			_, err := x.s.Exchange(t.Context(), x.request(x.sign(t, c.claims)))
			if r := reasonOf(t, err); r != reason.NoMatchingMapping || len(x.tokens.issued) != 0 {
				t.Fatalf("reason %q, %d tokens", r, len(x.tokens.issued))
			}
			if got := x.deniedDetail(t); got != "no_matching_mapping/"+c.want {
				t.Errorf("denied %s, want %s", got, c.want)
			}
		})
	}
	t.Run("R-CI-024 no user under mapping_only leaves the contribution unbound", func(t *testing.T) {
		x := derivedExchange(t)
		x.bind("gitlab", claims.IfUnknownMappingOnly)
		if _, err := x.s.Exchange(t.Context(), x.request(x.sign(t, map[string]any{"user_id": "99"}))); err != nil {
			t.Fatal(err)
		}
		if u := x.issuedBundle(t).TriggeringUser; u != nil {
			t.Fatalf("bound to %s", *u)
		}
	})
	t.Run("R-CI-024 a system tier the user fails fails the exchange whatever a project tier gives", func(t *testing.T) {
		x := derivedExchange(t)
		x.bind("gitlab", claims.IfUnknownDeny)
		x.mappings.set.Mappings = append(x.mappings.set.Mappings, projectMapping("m-web", 0))
		x.queries.versions["m-web"] = 1
		_, err := x.s.Exchange(t.Context(), x.request(x.sign(t, map[string]any{"user_id": "99"})))
		if r := reasonOf(t, err); r != reason.NoMatchingMapping || len(x.tokens.issued) != 0 {
			t.Fatalf("reason %q, %d tokens", r, len(x.tokens.issued))
		}
	})
	t.Run("R-CI-024 a project tier the user fails is dropped, and the system tier still gives", func(t *testing.T) {
		x := derivedExchange(t)
		web := projectMapping("m-web", 0)
		web.Grants.TriggeringUser = &claims.TriggeringUser{LoginProvider: "gitlab", IfUnknown: claims.IfUnknownDeny}
		x.mappings.set.Mappings = append(x.mappings.set.Mappings, web)
		x.queries.versions["m-web"] = 1
		if _, err := x.s.Exchange(t.Context(), x.request(x.sign(t, map[string]any{"user_id": "99"}))); err != nil {
			t.Fatal(err)
		}
		if cs := x.tokens.issued[0].Frozen.Contributions; len(cs) != 1 || cs[0].Tier != TierSystem {
			t.Fatalf("contributions %+v", cs)
		}
		x.mappings.set.Mappings = []Mapping{web}
		_, err := x.s.Exchange(t.Context(), x.request(x.sign(t, map[string]any{"user_id": "99", "jti": "second"})))
		if r := reasonOf(t, err); r != reason.NoMatchingMapping {
			t.Fatalf("the project tier alone: reason %q", r)
		}
	})
}

func TestR_CI_024_TheExchangeResolvesTheGroupsOfAClaim(t *testing.T) {
	withClaimGroups := func(x *testExchange) {
		x.mappings.set.Mappings[0].Grants.GroupsFromClaim = &claims.ClaimGroups{Claim: "groups_direct", Template: "{{ value }}", Allowed: []string{"gitlab-*"}}
	}
	t.Run("R-CI-024 an allowed, valid, existing name counts; every other is listed with its reason in the claim's order", func(t *testing.T) {
		x := derivedExchange(t)
		withClaimGroups(x)
		groups := []any{"gitlab-a", "admins", "gitlab-Bad", "gitlab-c", "gitlab-b", "gitlab-a"}
		if _, err := x.s.Exchange(t.Context(), x.request(x.sign(t, map[string]any{"groups_direct": groups}))); err != nil {
			t.Fatal(err)
		}
		if got := x.issuedBundle(t).ClaimGroups; !slices.Equal(got, []string{"g-a", "g-b"}) {
			t.Fatalf("claim groups %v", got)
		}
		want := `{"names":[{"name":"admins","reason":"not_allowed"},{"name":"gitlab-Bad","reason":"invalid_name"},` +
			`{"name":"gitlab-c","reason":"no_such_group"}],"count":3}`
		if got := x.queries.issuances[0].ClaimGroupsIgnored; got != want || x.queries.groupLookups != 1 {
			t.Fatalf("ignored %s after %d lookups", got, x.queries.groupLookups)
		}
		d := string(x.rec.of(audit.EventCIExchangeSucceeded)[0].Details)
		if !strings.Contains(d, `"claimGroups":["g-a","g-b"]`) || !strings.Contains(d, `"claimGroupsIgnored":3`) {
			t.Errorf("the success event %s", d)
		}
	})
	t.Run("R-CI-024 a contribution holds 64 claim groups, the rest is over_limit", func(t *testing.T) {
		x := derivedExchange(t)
		withClaimGroups(x)
		var names []any
		for i := range claims.MaxFrozenClaimGroups + 1 {
			n := "gitlab-" + strconv.Itoa(i)
			x.queries.groups[n], names = "g-"+strconv.Itoa(i), append(names, n)
		}
		if _, err := x.s.Exchange(t.Context(), x.request(x.sign(t, map[string]any{"groups_direct": names}))); err != nil {
			t.Fatal(err)
		}
		if n := len(x.issuedBundle(t).ClaimGroups); n != claims.MaxFrozenClaimGroups {
			t.Fatalf("%d claim groups", n)
		}
		if got := x.queries.issuances[0].ClaimGroupsIgnored; !strings.Contains(got, `{"name":"gitlab-64","reason":"over_limit"}`) {
			t.Fatalf("ignored %s", got)
		}
	})
	t.Run("R-CI-024 on an issuer that became public every name is ignored, unlooked-up", func(t *testing.T) {
		x := derivedExchange(t)
		withClaimGroups(x)
		x.issuers.row.PublicIssuer = true
		if _, err := x.s.Exchange(t.Context(), x.request(x.sign(t, map[string]any{"groups_direct": []any{"gitlab-a"}}))); err != nil {
			t.Fatal(err)
		}
		if got := x.issuedBundle(t).ClaimGroups; len(got) != 0 || x.queries.groupLookups != 0 ||
			x.queries.issuances[0].ClaimGroupsIgnored != `{"names":[{"name":"gitlab-a","reason":"public_issuer"}],"count":1}` {
			t.Fatalf("claim groups %v, ignored %s", got, x.queries.issuances[0].ClaimGroupsIgnored)
		}
	})
	t.Run("R-CI-014 a claim that does not render fails the system tier with grant_render_failed", func(t *testing.T) {
		x := derivedExchange(t)
		withClaimGroups(x)
		_, err := x.s.Exchange(t.Context(), x.request(x.sign(t, map[string]any{"groups_direct": 7})))
		if r := reasonOf(t, err); r != reason.GrantRenderFailed {
			t.Fatalf("reason %q", r)
		}
	})
}

// Q-CI-107: the issuance record lists at most 100 ignored names, each cut to 256 bytes, and counts all of them; none is NULL.
func TestR_CI_024_TheIgnoredClaimGroupsOfTheRecordAreBounded(t *testing.T) {
	if rec, n, err := ignoredRecord([]Contribution{{}}); rec != "" || n != 0 || err != nil {
		t.Fatalf("none ignored: %q %d %v", rec, n, err)
	}
	var c Contribution
	for i := range MaxIgnoredClaimGroups + 1 {
		c.Derived.Ignored = append(c.Derived.Ignored, IgnoredClaimGroup{Name: strings.Repeat("x", 300) + strconv.Itoa(i), Reason: IgnoredNotAllowed})
	}
	raw, n, err := ignoredRecord([]Contribution{c})
	var rec ClaimGroupsIgnored
	if err != nil || json.Unmarshal([]byte(raw), &rec) != nil {
		t.Fatal(raw, err)
	}
	if n != 101 || rec.Count != 101 || len(rec.Names) != MaxIgnoredClaimGroups || len(rec.Names[0].Name) != maxIgnoredName {
		t.Fatalf("count %d/%d, %d names, the first of %d bytes", n, rec.Count, len(rec.Names), len(rec.Names[0].Name))
	}
	t.Run("R-OPS-014 ci.exchange.succeeded lists at most 1000 service accounts", func(t *testing.T) {
		m := claims.FrozenMapping{ServiceAccounts: make([]string, maxEventAccounts+1)}
		d := map[string]any{}
		derivedDetails(claims.Frozen{Contributions: []claims.FrozenMapping{m}}, 0, d)
		if got := d["serviceAccounts"].([]string); len(got) != maxEventAccounts {
			t.Fatalf("%d accounts listed", len(got))
		}
	})
}

func TestR_CI_024_TheExchangeFreezesServiceAccountsAndTheirReadCap(t *testing.T) {
	protected := mustNode(`{"all": [{"claim": "project_id", "equals": "7"}, {"claim": "ref_protected", "equals": true}]}`)
	for _, c := range []struct {
		name     string
		match    claims.Node
		readOnly bool
	}{
		{"R-CI-024 a mapping without the protected ref caps them to read", mustNode(`{"claim": "project_id", "equals": "7"}`), true},
		{"R-CI-024 a pinned mapping on a protected ref lets them write", protected, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			x := derivedExchange(t)
			var seen map[string][]string
			x.s.o.Grants = GrantIndexFunc(func(_ *claims.Frozen, accounts map[string][]string) GrantIndex {
				seen = accounts
				return noIndex{}
			})
			m := &x.mappings.set.Mappings[0]
			m.Match, m.Grants.ServiceAccounts, m.ServiceAccountIDs = c.match, []string{"deploy-bot", "old-bot"}, []string{"sa-1", "sa-gone"}
			if _, err := x.s.Exchange(t.Context(), x.request(x.sign(t, map[string]any{"ref_protected": "true"}))); err != nil {
				t.Fatal(err)
			}
			got := x.issuedBundle(t)
			if !slices.Equal(got.ServiceAccounts, []string{"sa-1", "sa-gone"}) || got.DerivedReadOnly != c.readOnly {
				t.Fatalf("accounts %v, read only %v", got.ServiceAccounts, got.DerivedReadOnly)
			}
			// The scope sees the active accounts with their groups, never the one that is gone (Q-CI-108).
			if len(seen) != 1 || !slices.Equal(seen["sa-1"], []string{"g-devs"}) {
				t.Errorf("the scope's accounts %v", seen)
			}
		})
	}
}
