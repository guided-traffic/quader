package authz

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// TestR_AUTHZ_018_AReservationDecidesTheFirstPublishUnderItsPattern is rule 1 under a reservation (the owner's #32-D1): a new
// name under a reserved pattern is published by an owner of the reservation (directly, through a group, as a CI mapping), by a
// holder of manage or of content:bypass, and refused to everyone else with 403 name_reserved; a name with owners keeps rule 1, a
// name with versions rule 3, and a reservation without owners admits only manage and content:bypass. Unit tier, no data, under
// 50 ms.
func TestR_AUTHZ_018_AReservationDecidesTheFirstPublishUnderItsPattern(t *testing.T) {
	o, idx := newOwnershipEngine(t)
	c := publish("npm-internal", "@web/new-lib")
	k, _, _ := o.keyOf(idx, c)
	first := OwnershipWrite{Publish: true, FirstVersion: true}
	next := OwnershipWrite{Publish: true}
	byWeb := &reservation{pattern: "@web/*", owners: []Owner{{Owner: "group:team-web", principalID: idWeb}}}
	byMobile := &reservation{pattern: "@web/*", owners: []Owner{{Owner: "group:team-mobile", principalID: "group-team-mobile"}}}
	byMapping := &reservation{pattern: "@acme/*", owners: []Owner{{Owner: "ci:gitlab-internal/acme", principalID: idMapAcm}}}
	closed := &reservation{pattern: "@web/*"}
	otherOwner := []Owner{{Owner: "group:team-mobile", principalID: "group-team-mobile"}}
	ciSub := ciSubject(frozenOf("101", systemTier("gitlab-internal/acme", nil)))
	cases := []struct {
		name     string
		sub      Subject
		c        Coordinate
		state    string
		owners   []Owner
		res      *reservation
		w        OwnershipWrite
		allowed  bool
		claim    bool
		reserved bool
	}{
		{"an owner of the reservation through a group publishes and claims", aliceSub, c, StateUnclaimed, nil, byWeb, first, true, true, false},
		{"a holder of deploy outside the reservation is refused", aliceSub, c, StateUnclaimed, nil, byMobile, first, false, false, true},
		{"a released name without versions is under the reservation too", aliceSub, c, StateReleased, nil, byMobile, first, false, false, true},
		{"a holder of manage publishes and claims", carolSub, c, StateUnclaimed, nil, byMobile, first, true, true, false},
		{"content:bypass publishes and claims", adminSub, c, StateUnclaimed, nil, byMobile, first, true, true, false},
		{"a CI mapping that owns the reservation publishes", ciSub, publish("npm-internal", "@acme/tools"), StateUnclaimed, nil, byMapping, first, true, true, false},
		{"a reservation whose owners are gone admits manage only", aliceSub, c, StateUnclaimed, nil, closed, first, false, false, true},
		{"manage starts a name under a reservation without owners", carolSub, c, StateUnclaimed, nil, closed, first, true, true, false},
		{"a name with owners keeps rule 1 under a reservation", aliceSub, c, StateClaimed, otherOwner, byWeb, next, false, false, false},
		{"a name with versions keeps rule 3 under a reservation", aliceSub, c, StateUnclaimed, nil, byWeb, next, false, false, false},
		{"without a reservation the free case stands", aliceSub, c, StateUnclaimed, nil, nil, first, true, true, false},
	}
	for _, tc := range cases {
		t.Run("R-AUTHZ-018 "+tc.name, func(t *testing.T) {
			tk, _, _ := o.keyOf(idx, tc.c)
			if tk.repo == nil {
				tk = k
			}
			chk := o.decide(OwnershipCheck{
				Applies: true, State: tc.state, Owners: tc.owners, reservation: tc.res, key: tk, write: tc.w,
				facts: o.factsOf(idx, tc.sub, tk, tc.c), sub: tc.sub, c: tc.c, epoch: idx.Epoch(),
			})
			if (chk.Decision.Outcome == Allow) != tc.allowed || chk.Claim != tc.claim {
				t.Fatalf("decision %+v claim %v; want allowed %v claim %v", chk.Decision, chk.Claim, tc.allowed, tc.claim)
			}
			e, _ := errs.As(chk.Decision.Err())
			switch {
			case tc.reserved && (e == nil || e.Code != errs.CodeNameReserved || e.Status() != 403):
				t.Fatalf("refusal %v, want 403 name_reserved", chk.Decision.Err())
			case !tc.reserved && !tc.allowed && (e == nil || e.Code != errs.CodePackageOwnedByOtherOwner):
				t.Fatalf("refusal %v, want 403 package_owned_by_other_owner", chk.Decision.Err())
			}
		})
	}
}

// TestR_AUTHZ_018_AClaimUnderAReservationRecordsItsOwners: a publish under a reservation with owners claims the name for the
// reservation's owners, whoever published it, so Dave of the same team publishes the next version (rule 2's grants would have made
// Alice alone the owner); a reservation without owners leaves the claim to rule 2. The refusal names the name, the pattern and the
// repository, never an owner. Unit tier, no data, under 20 ms.
func TestR_AUTHZ_018_AClaimUnderAReservationRecordsItsOwners(t *testing.T) {
	o, idx := newOwnershipEngine(t)
	c := publish("npm-internal", "@web/new-lib")
	k, _, _ := o.keyOf(idx, c)
	first := OwnershipWrite{Publish: true, FirstVersion: true}
	byWeb := &reservation{pattern: "@web/*", owners: []Owner{{Owner: "group:team-web", principalID: idWeb}}}
	chk := o.decide(OwnershipCheck{
		Applies: true, State: StateUnclaimed, reservation: byWeb, key: k, write: first,
		facts: o.factsOf(idx, carolSub, k, c), sub: carolSub, c: c,
	})
	if !chk.Claim || !claimsForReservation(chk) {
		t.Fatalf("the manage holder's claim under the reservation: %+v", chk)
	}
	t.Run("R-AUTHZ-018 a publish of a name nobody's grant would own is admitted under a reservation with owners", func(t *testing.T) {
		pay := publish("npm-internal", "@pay/core")
		pk, _, _ := o.keyOf(idx, pay)
		byPay := &reservation{pattern: "@pay/*", owners: []Owner{{Owner: "group:team-web", principalID: idWeb}}}
		chk := o.decide(OwnershipCheck{
			Applies: true, State: StateUnclaimed, reservation: byPay, key: pk, write: first,
			facts: o.factsOf(idx, aliceSub, pk, pay), sub: aliceSub, c: pay,
		})
		if chk.Decision.Outcome != Allow || !claimsForReservation(chk) {
			t.Fatalf("check %+v", chk)
		}
	})
	t.Run("R-AUTHZ-018 a reservation without owners leaves the claim to rule 2", func(t *testing.T) {
		chk := o.decide(OwnershipCheck{
			Applies: true, State: StateUnclaimed, reservation: &reservation{pattern: "@web/*"}, key: k, write: first,
			facts: o.factsOf(idx, carolSub, k, c), sub: carolSub, c: c,
		})
		if !chk.Claim || claimsForReservation(chk) || len(chk.facts.claimers) == 0 {
			t.Fatalf("check %+v", chk)
		}
	})
	t.Run("R-AUTHZ-016 the refusal names the name, the pattern and the repository and no owner", func(t *testing.T) {
		d := Decision{
			Outcome: DenyVisible, Reason: ReasonOwnership, Missing: Deploy, Target: "it/npm-internal/@web/new-lib",
			reserved: &reservedBy{name: "@web/new-lib", pattern: "@web/*", repository: "it/npm-internal"},
		}
		ee, ok := errs.As(d.Err())
		want := "@web/new-lib lies under the reservation @web/* of it/npm-internal; an owner of the reservation or a holder of manage can publish it or add you."
		if !ok || ee.Status() != 403 || ee.Code != errs.CodeNameReserved || ee.Detail != want {
			t.Fatalf("err = %#v", d.Err())
		}
	})
	t.Run("R-AUTHZ-018 the most specific reserved pattern decides", func(t *testing.T) {
		got := coveringPattern(7, []string{"@web/*", "@web/billing-*", "@acme/*"}, "@web/billing-api", nil)
		if got != "@web/billing-*" {
			t.Fatalf("pattern %q", got)
		}
		if p := coveringPattern(7, []string{"@acme/*"}, "@web/x", nil); p != "" {
			t.Fatalf("a reservation of another prefix decides: %q", p)
		}
		if p := coveringPattern(7, []string{"@web/*"}, "@web/sub/x", nil); p != "" {
			t.Fatalf("a trailing * crossed a slash: %q", p)
		}
	})
	t.Run("R-AUTHZ-018 a repository that holds one spelling of a name covers each of them", func(t *testing.T) {
		patterns := []string{"Kit*", "KitCore", "kitcore", "Other"}
		for name, want := range map[string]string{
			"KitCore": "KitCore", "kitcore": "kitcore", "KITCORE": "KitCore", "kitty": "Kit*", "OTHER": "Other", "ki": "",
		} {
			if got := coveringPattern(7, patterns, name, &catalog.NameFold{Key: strings.ToLower}); got != want {
				t.Errorf("%s: pattern %q, want %q", name, got, want)
			}
		}
		if got := coveringPattern(7, patterns, "kitty", nil); got != "" {
			t.Errorf("without a key a name is covered as written: %q", got)
		}
	})
	t.Run("R-AUTHZ-018 R-NPM-002 an exact fold covers the look-alikes of an exact pattern, and a wildcard as it is written", func(t *testing.T) {
		fold := &catalog.NameFold{Key: func(s string) string { return strings.ToLower(strings.ReplaceAll(s, "-", "")) }, Exact: true}
		patterns := []string{"ui-*", "acme-kit", "ac-mekit", "acmekit-*", "uikit"}
		for name, want := range map[string]string{
			"acme-kit": "acme-kit", "acmekit": "ac-mekit", "AcmeKit": "ac-mekit", "ui-kit": "uikit", "ui-core": "ui-*", "uicore": "", "acmekit-x": "acmekit-*",
		} {
			if got := coveringPattern(7, patterns, name, fold); got != want {
				t.Errorf("%s: pattern %q, want %q", name, got, want)
			}
		}
	})
	t.Run("R-AUTHZ-018 another spelling that is owned decides a new name by its owners", func(t *testing.T) {
		held := &reservation{spelling: "kitpre", owners: []Owner{{Owner: "user:bob", Reason: OwnerPreAssigned, principalID: "bob"}}}
		check := func(who string, first bool) OwnershipCheck {
			return o.decide(OwnershipCheck{
				Applies: true, State: StateUnclaimed, reservation: held, key: k, write: OwnershipWrite{Publish: true, FirstVersion: first},
				facts: ownFacts{manage: Decision{Outcome: DenyVisible}, identities: map[string]bool{who: true}, claimers: []claimOwner{{principalID: who}}},
				c:     c,
			})
		}
		if chk := check("bob", true); chk.Decision.Outcome != Allow || !chk.Claim {
			t.Errorf("the owner of the other spelling: %+v", chk.Decision)
		}
		d := check("alice", true).Decision
		ee, ok := errs.As(d.Err())
		want := targetOf(c) + " is another spelling of a name that is owned by another owner; an owner or a holder of manage can add you."
		if !ok || ee.Status() != 403 || ee.Code != errs.CodePackageOwnedByOtherOwner || ee.Detail != want || d.spelling != "kitpre" {
			t.Errorf("another subject: %#v, spelling %q", d.Err(), d.spelling)
		}
		state, owners, res := shownOwnership(StateUnclaimed, nil, held)
		if state != StateClaimed || len(owners) != 1 || res != nil {
			t.Errorf("shown as %s with %d owners and the reservation %v", state, len(owners), res)
		}
	})
}
