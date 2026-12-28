package ci

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/journal"
)

// The comparators of R-CI-020, the reading of journaled records and the fall-through of Q-CI-11. The handlers' writes
// run against PostgreSQL in test/integration/backup/journal_ci_replay_test.go.

func strp(s string) *string { return &s }

func i64p(v int64) *int64 { return &v }

// replayIssuerFixture is a GitLab issuer as the API stores it.
func replayIssuerFixture() Issuer {
	return Issuer{
		ID: "0192f0c4-0000-7000-8000-000000000001", Name: "gitlab-com", Kind: KindGitLab, Issuer: "https://gitlab.example.com", Enabled: true,
		AllowedAudiences: []string{"https://quader.example.com", "npm:quader.example.com"}, ExclusiveAudience: true,
		AllowedAlgorithms: []string{"RS256", "ES256"}, AllowedTyp: []string{"JWT"}, ClockSkewSeconds: 60,
		RequiredClaims: []string{"project_id", "job_project_id"}, PinClaims: []string{"project_id", "namespace_id"}, MaxTTLSeconds: i64p(3600),
		Source: SourceAPI, Version: 4,
	}
}

func journaledIssuer(is Issuer) issuerJournalState {
	return issuerJournalState{Valid: true, Record: *recordOf(is)}
}

// replayMappingFixture is acme-release-publish of R-CI-009's example: read and deploy of the namespace's scope.
func replayMappingFixture() Mapping {
	return Mapping{
		ID: "0192f0c4-0000-7000-8000-0000000000a1", IssuerID: "0192f0c4-0000-7000-8000-000000000001", Issuer: "gitlab-com",
		PrincipalID: "0192f0c4-0000-7000-8000-0000000000b1", Name: "acme-release-publish", Tier: TierSystem, Priority: 100,
		Enabled: true, Version: 3,
		Match: mustNode(`{"all": [{"claim": "namespace_id", "equals": "4711"}, {"claim": "ref_protected", "equals": true}]}`),
		Grants: claims.Spec{
			Policies: []string{"ci-read-internal"},
			Inline: []claims.InlineGrant{{
				Repositories: []string{"web/npm-internal"}, Packages: &claims.PatternSet{Include: []string{"@{{ namespace_path | slug }}/*"}},
				Actions: []claims.Action{claims.Read, claims.Deploy}, Ownership: claims.OwnershipBindProject,
			}},
		},
		MaxTTLSeconds: i64p(3600),
	}
}

func journaledMapping(m Mapping) mappingJournalState {
	return mappingJournalState{Valid: true, Record: *recordOfMapping(&m)}
}

func ciOutcome[T any](t *testing.T, cmp journal.Narrower[T], current, before, after T) journal.Outcome {
	t.Helper()
	out, _, err := journal.ApplyUpdate(cmp, current, before, after, journal.UpdateActions{
		Apply:   func() error { return nil },
		Suspend: func() (json.RawMessage, error) { return nil, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestR_CI_020_TheIssuerComparator(t *testing.T) {
	cmp := issuerNarrower{}
	base := replayIssuerFixture()
	with := func(f func(*Issuer)) issuerJournalState {
		is := replayIssuerFixture()
		f(&is)
		return journaledIssuer(is)
	}
	t.Run("R-CI-020 each field may move in the direction of its row", func(t *testing.T) {
		for name, after := range map[string]issuerJournalState{
			"audiences a non-empty subset":  with(func(is *Issuer) { is.AllowedAudiences = []string{"https://quader.example.com"} }),
			"algorithms a non-empty subset": with(func(is *Issuer) { is.AllowedAlgorithms = []string{"RS256"} }),
			"required claims a superset":    with(func(is *Issuer) { is.RequiredClaims = []string{"project_id", "job_project_id", "ref_protected"} }),
			"single use on":                 with(func(is *Issuer) { is.SingleUseSubjectTokens = true }),
			"a smaller clock skew":          with(func(is *Issuer) { is.ClockSkewSeconds = 30 }),
			"a smaller max_ttl":             with(func(is *Issuer) { is.MaxTTLSeconds = i64p(600) }),
			"the description and version":   with(func(is *Issuer) { is.Description, is.Version = "changed", 9 }),
			"the same sets in another order": with(func(is *Issuer) {
				is.AllowedAudiences = []string{"npm:quader.example.com", "https://quader.example.com"}
			}),
		} {
			if !cmp.Narrows(journaledIssuer(base), after) {
				t.Errorf("%s must narrow", name)
			}
		}
	})
	t.Run("R-CI-020 any other difference does not narrow", func(t *testing.T) {
		lax := replayIssuerFixture()
		lax.ExclusiveAudience, lax.AllowMissingTyp, lax.MaxTTLSeconds = false, true, nil
		for name, c := range map[string][2]issuerJournalState{
			"an added audience":        {journaledIssuer(base), with(func(is *Issuer) { is.AllowedAudiences = append(is.AllowedAudiences, "x") })},
			"an emptied audience list": {journaledIssuer(base), with(func(is *Issuer) { is.AllowedAudiences = nil })},
			"a removed required claim": {journaledIssuer(base), with(func(is *Issuer) { is.RequiredClaims = nil })},
			"exclusive audience off":   {journaledIssuer(base), with(func(is *Issuer) { is.ExclusiveAudience = false })},
			"missing typ allowed":      {journaledIssuer(base), with(func(is *Issuer) { is.AllowMissingTyp = true })},
			"a tolerated audience":     {journaledIssuer(base), with(func(is *Issuer) { is.ToleratedAudiences = []string{"x/*"} })},
			"a larger clock skew":      {journaledIssuer(base), with(func(is *Issuer) { is.ClockSkewSeconds = 120 })},
			"an unbounded max_ttl":     {journaledIssuer(base), with(func(is *Issuer) { is.MaxTTLSeconds = nil })},
			"enabled":                  {with(func(is *Issuer) { is.Enabled = false }), journaledIssuer(base)},
			"a key source":             {journaledIssuer(base), with(func(is *Issuer) { is.JWKSURI = strp("https://gitlab.com/oauth/discovery/keys") })},
			"a CA bundle":              {journaledIssuer(base), with(func(is *Issuer) { is.CABundleRef = strp("secret:ca") })},
			"public issuer":            {journaledIssuer(base), with(func(is *Issuer) { is.PublicIssuer = true })},
			"a pin claim":              {journaledIssuer(base), with(func(is *Issuer) { is.PinClaims = []string{"project_id"} })},
			"the outbound proxy":       {journaledIssuer(base), with(func(is *Issuer) { is.UseOutboundProxy = true })},
			"another name":             {journaledIssuer(base), with(func(is *Issuer) { is.Name = "gitlab-other" })},
			"another issuer URL":       {journaledIssuer(base), with(func(is *Issuer) { is.Issuer = "https://gitlab.other.example.com" })},
			"another ID":               {journaledIssuer(base), with(func(is *Issuer) { is.ID = "0192f0c4-0000-7000-8000-000000000002" })},
			"an unreadable record":     {journaledIssuer(base), {}},
			"a lax issuer":             {journaledIssuer(base), journaledIssuer(lax)},
		} {
			if cmp.Narrows(c[0], c[1]) {
				t.Errorf("%s must not narrow", name)
			}
		}
	})
	t.Run("R-CI-035 withdrawing the availability to projects narrows, granting it does not", func(t *testing.T) {
		available := with(func(is *Issuer) { is.AvailableToProjects = true })
		if !cmp.Narrows(available, journaledIssuer(base)) {
			t.Error("available to not available must narrow, so a restore withdraws it again")
		}
		if cmp.Narrows(journaledIssuer(base), available) {
			t.Error("not available to available must not narrow")
		}
	})
	t.Run("R-CI-020 an added audience is skipped, and no forged before-state turns it into an acceptance", func(t *testing.T) {
		cur := journaledIssuer(base)
		after := with(func(is *Issuer) { is.AllowedAudiences = append(is.AllowedAudiences, "https://new.example.com") })
		if got := ciOutcome[issuerJournalState](t, cmp, cur, cur, after); got != journal.Skipped {
			t.Errorf("an added audience: %s, want skipped", got)
		}
		forged := with(func(is *Issuer) {
			is.AllowedAudiences = append(is.AllowedAudiences, "https://new.example.com", "https://forged.example.com")
		})
		// The issuer accepts nothing the after-state does not: there is nothing to take away, and nothing is written.
		if got := ciOutcome[issuerJournalState](t, cmp, cur, forged, after); got != journal.AlreadyInEffect {
			t.Errorf("a forged before-state: %s, want already in effect", got)
		}
		replaced := with(func(is *Issuer) { is.AllowedAudiences = []string{"https://new.example.com"} })
		if got := ciOutcome[issuerJournalState](t, cmp, cur, forged, replaced); got != journal.Suspended {
			t.Errorf("a forged before-state and a replaced audience: %s, want suspended", got)
		}
	})
}

func TestR_CI_020_TheMappingComparator(t *testing.T) {
	cmp := mappingNarrower{}
	base := replayMappingFixture()
	with := func(f func(*Mapping)) mappingJournalState {
		m := replayMappingFixture()
		f(&m)
		return journaledMapping(m)
	}
	t.Run("R-CI-020 a pure removal of grants and the restricting options narrow", func(t *testing.T) {
		for name, after := range map[string]mappingJournalState{
			"deploy removed":        with(func(m *Mapping) { m.Grants.Inline[0].Actions = []claims.Action{claims.Read} }),
			"a policy removed":      with(func(m *Mapping) { m.Grants.Policies = nil }),
			"an include narrowed":   with(func(m *Mapping) { m.Grants.Inline[0].Repositories = []string{"web/npm-internal"} }),
			"a shorter lifetime":    with(func(m *Mapping) { m.MaxTTLSeconds = i64p(600) }),
			"a description changed": with(func(m *Mapping) { m.Description, m.Version = "new", 8 }),
			"an inline grant twice": with(func(m *Mapping) { m.Grants.Inline = append(m.Grants.Inline, m.Grants.Inline[0]) }),
		} {
			if !cmp.Narrows(journaledMapping(base), after) {
				t.Errorf("%s must narrow", name)
			}
		}
		ro := replayMappingFixture()
		ro.Options = claims.Options{AllowUnprotectedRefs: true}
		if !cmp.Narrows(journaledMapping(ro), journaledMapping(base)) {
			t.Error("allow_unprotected_refs false narrows")
		}
		two := replayMappingFixture()
		two.Grants.Inline[0].Packages.Include = []string{"@acme/*", "@acme-labs/*"}
		one := replayMappingFixture()
		one.Grants.Inline[0].Packages.Include = []string{"@acme/*"}
		if !cmp.Narrows(journaledMapping(two), journaledMapping(one)) {
			t.Error("an include list that loses a pattern and stays non-empty narrows")
		}
	})
	t.Run("R-CI-020 anything that adds, or changes which mapping is a tier's first match, does not narrow", func(t *testing.T) {
		leafless := mustNode(`{"all": [{"claim": "namespace_id", "equals": "4711"}]}`)
		for name, after := range map[string]mappingJournalState{
			"a leaf removed from all": with(func(m *Mapping) { m.Match = leafless }),
			"enabled":                 with(func(m *Mapping) { m.Enabled = false }),
			"priority":                with(func(m *Mapping) { m.Priority = 50 }),
			"an added action":         with(func(m *Mapping) { m.Grants.Inline[0].Actions = append(m.Grants.Inline[0].Actions, claims.Overwrite) }),
			"an added policy":         with(func(m *Mapping) { m.Grants.Policies = append(m.Grants.Policies, "admin-all") }),
			"an added group":          with(func(m *Mapping) { m.Grants.Groups = []string{"release-managers"} }),
			"an added inline grant": with(func(m *Mapping) {
				m.Grants.Inline = append(m.Grants.Inline, claims.InlineGrant{
					Repositories: []string{"web/npm-public"}, Packages: &claims.PatternSet{Include: []string{"*"}},
					Actions: []claims.Action{claims.Read}, Ownership: claims.OwnershipNone,
				})
			}),
			"an emptied include": with(func(m *Mapping) { m.Grants.Inline[0].Packages.Include = nil }),
			"an exclude added":   with(func(m *Mapping) { m.Grants.Inline[0].Packages.Exclude = []string{"@acme/internal"} }),
			"a template changed": with(func(m *Mapping) { m.Grants.Inline[0].Packages.Include = []string{"@{{ project_path | slug }}/*"} }),
			"ownership":          with(func(m *Mapping) { m.Grants.Inline[0].Ownership = claims.OwnershipNone }),
			"packages to paths": with(func(m *Mapping) {
				m.Grants.Inline[0].Paths, m.Grants.Inline[0].Packages = m.Grants.Inline[0].Packages, nil
			}),
			"no grant left":            with(func(m *Mapping) { m.Grants = claims.Spec{} }),
			"an unbounded lifetime":    with(func(m *Mapping) { m.MaxTTLSeconds = nil }),
			"unprotected refs allowed": with(func(m *Mapping) { m.Options.AllowUnprotectedRefs = true }),
			"another tier":             with(func(m *Mapping) { m.Tier, m.Project = ProjectTier("web"), "web" }),
			"another name":             with(func(m *Mapping) { m.Name = "other" }),
			"an unreadable record":     {},
		} {
			if cmp.Narrows(journaledMapping(base), after) {
				t.Errorf("%s must not narrow", name)
			}
		}
	})
	t.Run("R-CI-020 deploy removed from an inline grant is applied; a leaf removed from all is suspended", func(t *testing.T) {
		cur := journaledMapping(base)
		noDeploy := with(func(m *Mapping) { m.Grants.Inline[0].Actions = []claims.Action{claims.Read} })
		if got := ciOutcome[mappingJournalState](t, cmp, cur, cur, noDeploy); got != journal.Applied {
			t.Errorf("deploy removed: %s, want applied", got)
		}
		leaf := noDeploy
		leaf.Record.Match = mustNode(`{"all": [{"claim": "namespace_id", "equals": "4711"}]}`)
		if got := ciOutcome[mappingJournalState](t, cmp, noDeploy, noDeploy, leaf); got != journal.Suspended {
			t.Errorf("a leaf removed: %s, want suspended", got)
		}
	})
}

func TestR_CI_020_JournaledRecordsAreReadStrictly(t *testing.T) {
	t.Run("R-CI-020 the producers' entries carry records the handlers read", func(t *testing.T) {
		is := replayIssuerFixture()
		narrowed := is
		narrowed.AllowedAudiences = []string{"https://quader.example.com"}
		ev := issuerEvent(audit.EventCIIssuerUpdated, audit.Actor{Kind: "user"}, &is, &narrowed, false, 0)
		var ie issuerJournalEntry
		if err := json.Unmarshal(ev.Journal, &ie); err != nil || ie.IssuerID != is.ID {
			t.Fatalf("issuer entry %s: %v", ev.Journal, err)
		}
		if !readIssuerState(ie.Before).Valid || !readIssuerState(ie.After).Valid {
			t.Fatalf("issuer records do not read: %s", ev.Journal)
		}
		if !(issuerNarrower{}).Narrows(journaledIssuer(is), readIssuerState(ie.After)) {
			t.Fatal("the journaled after-state must compare with the stored issuer")
		}

		m := replayMappingFixture()
		after := m
		after.Grants.Inline = []claims.InlineGrant{{
			Repositories: m.Grants.Inline[0].Repositories, Packages: m.Grants.Inline[0].Packages,
			Actions: []claims.Action{claims.Read}, Ownership: m.Grants.Inline[0].Ownership,
		}}
		mev := mappingEvent(audit.EventCIMappingUpdated, audit.Actor{Kind: "user"}, &m, &after, false)
		var me mappingJournalEntry
		if err := json.Unmarshal(mev.Journal, &me); err != nil || me.MappingID != m.ID || me.IssuerID != m.IssuerID || me.Tier != TierSystem || me.Priority != 100 {
			t.Fatalf("mapping entry %s: %v", mev.Journal, err)
		}
		if st := readMappingState(me.After); !st.Valid || !(mappingNarrower{}).Narrows(journaledMapping(m), st) {
			t.Fatalf("the journaled after-state must read and narrow: %s", me.After)
		}
		for _, name := range []string{audit.EventCIMappingDisabled, audit.EventCIMappingDeleted} {
			dev := mappingEvent(name, audit.Actor{Kind: "user"}, &m, nil, false)
			if err := json.Unmarshal(dev.Journal, &me); err != nil || me.MappingID != m.ID || !readMappingState(me.Before).Valid {
				t.Fatalf("%s entry %s: %v", name, dev.Journal, err)
			}
		}
	})
	t.Run("R-CI-020 a field the comparator does not know, a missing field or another type is not readable", func(t *testing.T) {
		raw := mustJSON(recordOfMapping(new(replayMappingFixture())))
		var good map[string]any
		_ = json.Unmarshal(raw, &good)
		if spaced, _ := json.MarshalIndent(good, "", "  "); !readMappingState(spaced).Valid {
			t.Fatal("reformatted JSON must read")
		}
		for name, f := range map[string]func(map[string]any){
			"unknown":               func(m map[string]any) { m["triggeringUser"] = true },
			"missing":               func(m map[string]any) { delete(m, "priority") },
			"type":                  func(m map[string]any) { m["enabled"] = "true" },
			"unknown grant member":  func(m map[string]any) { m["grants"].(map[string]any)["groupsFromClaim"] = "groups" },
			"unknown condition key": func(m map[string]any) { m["match"] = map[string]any{"claim": "x", "equals": "y", "or": 1} },
			// R-CI-012: no option admits a fork's pipeline, so a record that names the removed opt-in is no record of this code.
			"the removed fork opt-in": func(m map[string]any) { m["options"] = map[string]any{"crossProjectSource": "read_only"} },
		} {
			m := map[string]any{}
			b, _ := json.Marshal(good)
			_ = json.Unmarshal(b, &m)
			f(m)
			bad, _ := json.Marshal(m)
			if readMappingState(bad).Valid {
				t.Errorf("%s: %s read as valid", name, bad)
			}
		}
		for _, bad := range []string{"", "null", "[]", "{", `{"id": 1}`} {
			if readIssuerState(json.RawMessage(bad)).Valid || readMappingState(json.RawMessage(bad)).Valid {
				t.Errorf("%q read as valid", bad)
			}
		}
	})
}

func TestR_CI_020_ADisabledMappingSuspendsTheLaterMappingsOfItsTier(t *testing.T) {
	m := func(id, issuer, tier string, priority int, enabled bool) Mapping {
		return Mapping{ID: id, IssuerID: issuer, Tier: tier, Priority: priority, Enabled: enabled}
	}
	disabled := m("mr-readonly", "i1", TierSystem, 10, true)
	all := []Mapping{
		m("read", "i1", TierSystem, 900, true),
		disabled,
		m("release-publish", "i1", TierSystem, 100, true),
		m("off", "i1", TierSystem, 500, false),
		m("before", "i1", TierSystem, 5, true),
		m("project", "i1", ProjectTier("web"), 200, true),
		m("other-issuer", "i2", TierSystem, 300, true),
	}
	got := fallThrough(all, disabled)
	if len(got) != 2 || got[0].ID != "release-publish" || got[1].ID != "read" {
		t.Fatalf("fallThrough = %+v, want release-publish then read: the enabled later mappings of the tier, no other tier or issuer", got)
	}
	if len(fallThrough(all, m("read", "i1", TierSystem, 900, true))) != 0 {
		t.Fatal("the last mapping of a tier lets nothing fall through")
	}
}

func TestR_CI_020_TheHandlersAreRegistered(t *testing.T) {
	for _, ev := range []string{
		audit.EventCIIssuerUpdated, audit.EventCIIssuerDisabled, audit.EventCIIssuerDeleted,
		audit.EventCIMappingUpdated, audit.EventCIMappingDisabled, audit.EventCIMappingDeleted,
	} {
		if h, ok := journal.HandlerFor(ev); !ok || h.Domain != "ci" {
			t.Errorf("HandlerFor(%s) = %q, %v", ev, h.Domain, ok)
		}
	}
	for _, ev := range []string{audit.EventCIIssuerCreated, audit.EventCIIssuerEnabled, audit.EventCIMappingCreated, audit.EventCIMappingEnabled} {
		if _, ok := journal.HandlerFor(ev); ok {
			t.Errorf("%s grants and must never be replayed", ev)
		}
	}
}

// A bound reads as the writer stores it, and a merged record the API would refuse proves nothing (Q-CI-68).
func TestR_CI_020_TheBoundsReadAsTheWriterStoresThem(t *testing.T) {
	zero, neg, hour, minute := int64(0), int64(-5), int64(3600), int64(60)
	for name, c := range map[string]struct {
		current, after *int64
		want           bool
	}{
		"R-CI-020 0 is stored as NULL, unbounded: it does not narrow 3600": {&hour, &zero, false},
		"R-CI-020 a negative bound is unbounded as well":                   {&hour, &neg, false},
		"R-CI-020 NULL after a bound does not narrow":                      {&hour, nil, false},
		"R-CI-020 a bound below the current one narrows":                   {&hour, &minute, true},
		"R-CI-020 any bound narrows an unbounded current":                  {nil, &minute, true},
		"R-CI-020 a current 0 is unbounded":                                {&zero, &minute, true},
	} {
		t.Run(name, func(t *testing.T) {
			if got := ttlNotLarger(c.current, c.after); got != c.want {
				t.Fatalf("ttlNotLarger = %v, want %v", got, c.want)
			}
		})
	}
	cmp := issuerNarrower{}
	base := replayIssuerFixture()
	for name, f := range map[string]func(*Issuer){
		"R-CI-020 maxTtlSeconds 0 does not narrow an issuer": func(is *Issuer) { is.MaxTTLSeconds = &zero },
		"R-CI-020 a negative clock skew does not narrow":     func(is *Issuer) { is.ClockSkewSeconds = -30 },
	} {
		t.Run(name, func(t *testing.T) {
			after := replayIssuerFixture()
			f(&after)
			if cmp.Narrows(journaledIssuer(base), journaledIssuer(after)) {
				t.Fatal("the comparator proved a narrowing that removes a bound")
			}
		})
	}
	w := newCIReplayWriter(journal.Env{})
	if !w.validIssuer(base) {
		t.Fatal("the fixture is a valid issuer")
	}
	for name, f := range map[string]func(*Issuer){
		"R-CI-020 the API refuses a negative clock skew":    func(is *Issuer) { is.ClockSkewSeconds = -1 },
		"R-CI-020 the API refuses a clock skew above 300 s": func(is *Issuer) { is.ClockSkewSeconds = 301 },
		"R-CI-020 the API refuses a bound of 0 seconds":     func(is *Issuer) { is.MaxTTLSeconds = &zero },
		"R-CI-020 the API refuses an empty audience list":   func(is *Issuer) { is.AllowedAudiences = nil },
		"R-CI-020 the API refuses the algorithm none":       func(is *Issuer) { is.AllowedAlgorithms = []string{"none"} },
	} {
		t.Run(name, func(t *testing.T) {
			bad := replayIssuerFixture()
			f(&bad)
			if w.validIssuer(bad) {
				t.Fatal("the merged record passed the API's validation")
			}
		})
	}
}

// The comparator of the grant kinds of R-CI-024 (R-CI-020's pure removal, Q-CI-104): a service account removed and claim
// groups removed narrow; anything added does not narrow but widens, so an edit keeps the issued tokens' grants; a triggering
// user added, removed or changed neither narrows nor widens, so a replay suspends it and an edit ends the issued tokens'
// grants. Microseconds, no data.
func TestR_CI_024_TheComparatorOfTheDerivedGrantKinds(t *testing.T) {
	cmp := mappingNarrower{}
	derived := func(f func(*claims.Spec)) Mapping {
		m := replayMappingFixture()
		m.Grants.ServiceAccounts = []string{"deploy-bot", "web/publisher"}
		m.Grants.GroupsFromClaim = &claims.ClaimGroups{Claim: "groups_direct", Template: "gitlab-{{ value | slug }}", Allowed: []string{"gitlab-*", "ci-*"}}
		m.Grants.TriggeringUser = &claims.TriggeringUser{LoginProvider: "gitlab", IfUnknown: claims.IfUnknownDeny}
		if f != nil {
			f(&m.Grants)
		}
		return m
	}
	base := derived(nil)
	for _, tc := range []struct {
		name            string
		after           Mapping
		narrows, widens bool
	}{
		{"nothing changed", derived(nil), true, true},
		{"a service account removed", derived(func(g *claims.Spec) { g.ServiceAccounts = g.ServiceAccounts[:1] }), true, false},
		{"a service account added", derived(func(g *claims.Spec) { g.ServiceAccounts = append(g.ServiceAccounts, "admin-bot") }), false, true},
		{"the claim groups removed", derived(func(g *claims.Spec) { g.GroupsFromClaim = nil }), true, false},
		{"the allowed globs reordered", derived(func(g *claims.Spec) { g.GroupsFromClaim.Allowed = []string{"ci-*", "gitlab-*"} }), true, true},
		{"an allowed glob removed", derived(func(g *claims.Spec) { g.GroupsFromClaim.Allowed = []string{"gitlab-*"} }), false, false},
		{"the claim changed", derived(func(g *claims.Spec) { g.GroupsFromClaim.Claim = "groups" }), false, false},
		{"the template changed", derived(func(g *claims.Spec) { g.GroupsFromClaim.Template = "{{ value }}" }), false, false},
		{"the triggering user removed", derived(func(g *claims.Spec) { g.TriggeringUser = nil }), false, false},
		{"mapping_only instead of deny", derived(func(g *claims.Spec) { g.TriggeringUser.IfUnknown = claims.IfUnknownMappingOnly }), false, false},
		{"another login provider", derived(func(g *claims.Spec) { g.TriggeringUser.LoginProvider = "gitlab-2" }), false, false},
		{"deny written as the default", derived(func(g *claims.Spec) { g.TriggeringUser.IfUnknown = "" }), true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := cmp.Narrows(journaledMapping(base), journaledMapping(tc.after)); got != tc.narrows {
				t.Errorf("narrows = %v, want %v", got, tc.narrows)
			}
			if got := widens(base, tc.after); got != tc.widens {
				t.Errorf("widens = %v, want %v", got, tc.widens)
			}
		})
	}
	unbound := replayMappingFixture()
	if cmp.Narrows(journaledMapping(unbound), journaledMapping(base)) || widens(unbound, base) {
		t.Error("adding the kinds with a triggering user must neither narrow nor widen")
	}
	withoutUser := derived(func(g *claims.Spec) { g.TriggeringUser = nil })
	if cmp.Narrows(journaledMapping(unbound), journaledMapping(withoutUser)) || !widens(unbound, withoutUser) {
		t.Error("adding service accounts and claim groups widens and never narrows")
	}
	fewer := derived(func(g *claims.Spec) { g.ServiceAccounts = g.ServiceAccounts[:1] })
	var me mappingJournalEntry
	if err := json.Unmarshal(mappingEvent(audit.EventCIMappingUpdated, audit.Actor{Kind: "user"}, &base, &fewer, false).Journal, &me); err != nil {
		t.Fatal(err)
	}
	if st := readMappingState(me.After); !st.Valid || !cmp.Narrows(journaledMapping(base), st) {
		t.Fatalf("the journaled record with the derived kinds must read strictly and narrow: %s", me.After)
	}
}

// What a provisioning choice administers is compared as a set of texts (R-CI-020, Q-CI-150), and its ordinary grants may be
// empty (Q-CI-151). before is the restored choice and the journaled before-state alike; an equal pair is "already in effect".
func TestR_CI_020_TheComparatorOfWhatAProvisioningChoiceAdministers(t *testing.T) {
	cmp := mappingNarrower{}
	choice := func(p *claims.Provisioning, g claims.Spec) mappingJournalState {
		m := replayMappingFixture()
		m.Tier, m.Grants, m.Options.Provisioning = TierProvisioning, g, p
		return journaledMapping(m)
	}
	full := replayMappingFixture().Grants
	fewer := claims.Spec{Inline: full.Inline}
	everything := &claims.Provisioning{All: true}
	list := func(keys ...string) *claims.Provisioning { return &claims.Provisioning{Projects: keys} }
	const equal = journal.AlreadyInEffect
	for _, tc := range []struct {
		name          string
		before, after mappingJournalState
		want          journal.Outcome
	}{
		{"everything and everything", choice(everything, full), choice(everything, full), equal},
		{"the same list in another order", choice(list("web", "team-*"), full), choice(list("team-*", "web"), full), equal},
		{"everything to a list", choice(everything, full), choice(list("web"), full), journal.Applied},
		{"a list to a part of it", choice(list("web", "team-*"), full), choice(list("web"), full), journal.Applied},
		{"a list to a part of it beside a removed policy", choice(list("web", "team-*"), full), choice(list("web"), fewer), journal.Applied},
		{"a list to everything", choice(list("web"), full), choice(everything, full), journal.Skipped},
		{"a list that gains a key", choice(list("web"), full), choice(list("web", "docs"), full), journal.Skipped},
		{"a list to another", choice(list("web"), full), choice(list("docs"), full), journal.Suspended},
		{"a pattern to a key it covers", choice(list("team-*"), full), choice(list("team-a"), full), journal.Suspended},
		{"everything to an empty list", choice(everything, full), choice(list(), full), journal.Suspended},
		{"a list to an empty one", choice(list("web"), full), choice(list(), full), journal.Suspended},
		{"present to absent", choice(everything, full), choice(nil, full), journal.Suspended},
		{"absent to present", choice(nil, full), choice(list("web"), full), journal.Suspended},
		{"a list to everything beside a removed policy", choice(list("web"), full), choice(everything, fewer), journal.Suspended},
		{"everything to a list beside an added policy", choice(everything, fewer), choice(list("web"), full), journal.Suspended},
		{"no ordinary grant, the same", choice(list("web"), claims.Spec{}), choice(list("web"), claims.Spec{}), equal},
		{"no ordinary grant, everything to a list", choice(everything, claims.Spec{}), choice(list("web"), claims.Spec{}), journal.Applied},
		{"the last ordinary grant removed", choice(list("web"), full), choice(list("web"), claims.Spec{}), journal.Applied},
		{"no ordinary grant, a list to everything", choice(list("web"), claims.Spec{}), choice(everything, claims.Spec{}), journal.Skipped},
		{"no ordinary grant on a mapping that is no choice", choice(nil, full), choice(nil, claims.Spec{}), journal.Suspended},
	} {
		t.Run("R-CI-020 "+tc.name, func(t *testing.T) {
			got := equal
			if !cmp.Narrows(tc.before, tc.after) || !cmp.Narrows(tc.after, tc.before) {
				got = ciOutcome[mappingJournalState](t, cmp, tc.before, tc.before, tc.after)
			}
			if got != tc.want {
				t.Errorf("%s, want %s", got, tc.want)
			}
		})
	}
}

// No member of a journaled record is forgotten by its comparator: every member, nested ones included, is changed on its own, and
// the comparator must not call the two records equal, which the replay reports as already in effect. The members it ignores are
// listed here and named by R-CI-020; a new one fails until the comparator reads it or the list and the spec name it.
func TestR_CI_020_TheComparatorsReadEveryMemberOfTheJournaledRecords(t *testing.T) {
	t.Run("R-CI-020 an issuer", func(t *testing.T) {
		everyMemberIsRead(t, []string{"description", "version", "browseProvider"}, func(a, b record) bool {
			return issuerNarrower{}.Narrows(issuerJournalState{Valid: true, Record: a}, issuerJournalState{Valid: true, Record: b})
		})
	})
	t.Run("R-CI-020 a mapping", func(t *testing.T) {
		everyMemberIsRead(t, []string{"description", "version", "labels"}, func(a, b mappingRecord) bool {
			return mappingNarrower{}.Narrows(mappingJournalState{Valid: true, Record: a}, mappingJournalState{Valid: true, Record: b})
		})
	})
}

// everyMemberIsRead changes one member of a filled record at a time and fails where narrows answers true both ways, but for the
// ignored top-level members, for which it must.
func everyMemberIsRead[R any](t *testing.T, ignored []string, narrows func(a, b R) bool) {
	t.Helper()
	var base, changed R
	fillMembers(t, reflect.ValueOf(&base).Elem(), nil)
	fillMembers(t, reflect.ValueOf(&changed).Elem(), nil)
	if !narrows(base, changed) || !narrows(changed, base) {
		t.Fatalf("a record must equal itself: %+v", base)
	}
	seen := map[string]bool{}
	changeMembers(t, reflect.ValueOf(&changed).Elem(), "", func(path string) {
		top, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
		seen[top] = true
		equal := narrows(base, changed) && narrows(changed, base)
		if skip := slices.Contains(ignored, top); equal != skip {
			t.Errorf("a change of %s: called equal %v, want %v", path, equal, skip)
		}
	})
	if n := reflect.TypeFor[R]().NumField(); len(seen) != n {
		t.Errorf("%d of the record's %d members were changed", len(seen), n)
	}
}

// fillMembers sets every member below v: a text, a number, one element per list and map, every pointer; a flag stays false. A type
// that holds itself (a condition's node) is filled twice on a path and then left empty.
func fillMembers(t *testing.T, v reflect.Value, path []reflect.Type) {
	t.Helper()
	if raw, ok := v.Addr().Interface().(*json.RawMessage); ok {
		*raw = json.RawMessage(`"a"`)
		return
	}
	switch v.Kind() {
	case reflect.Bool:
	case reflect.String:
		v.SetString("a")
	case reflect.Int, reflect.Int64:
		v.SetInt(1)
	case reflect.Pointer:
		if !heldTwice(path, v.Type().Elem()) {
			v.Set(reflect.New(v.Type().Elem()))
			fillMembers(t, v.Elem(), path)
		}
	case reflect.Slice:
		if !heldTwice(path, v.Type().Elem()) {
			v.Set(reflect.MakeSlice(v.Type(), 1, 1))
			fillMembers(t, v.Index(0), path)
		}
	case reflect.Map:
		v.Set(reflect.ValueOf(map[string]string{"a": "a"}))
	case reflect.Struct:
		for i := range v.NumField() {
			fillMembers(t, v.Field(i), append(slices.Clone(path), v.Type()))
		}
	default:
		t.Fatalf("a member of the kind %s: teach this test to fill and to change it", v.Kind())
	}
}

func heldTwice(path []reflect.Type, typ reflect.Type) bool {
	n := 0
	for _, p := range path {
		if p == typ {
			n++
		}
	}
	return n >= 2
}

// changeMembers changes every member below v on its own, calls check with its path and puts it back: a value to another one, a
// pointer, a list or a map also to nil.
func changeMembers(t *testing.T, v reflect.Value, path string, check func(path string)) {
	t.Helper()
	try := func(to reflect.Value) {
		was := reflect.New(v.Type()).Elem()
		was.Set(v)
		v.Set(to)
		check(path)
		v.Set(was)
	}
	if _, ok := v.Addr().Interface().(*json.RawMessage); ok {
		try(reflect.ValueOf(json.RawMessage(`"b"`)))
		return
	}
	switch v.Kind() {
	case reflect.Bool:
		try(reflect.ValueOf(!v.Bool()).Convert(v.Type()))
	case reflect.String:
		try(reflect.ValueOf("b").Convert(v.Type()))
	case reflect.Int, reflect.Int64:
		try(reflect.ValueOf(v.Int() + 1).Convert(v.Type()))
	case reflect.Pointer:
		if !v.IsNil() {
			try(reflect.Zero(v.Type()))
			changeMembers(t, v.Elem(), path, check)
		}
	case reflect.Slice:
		if !v.IsNil() {
			try(reflect.Zero(v.Type()))
			changeMembers(t, v.Index(0), path+"/0", check)
		}
	case reflect.Map:
		try(reflect.Zero(v.Type()))
		try(reflect.ValueOf(map[string]string{"a": "b"}))
	case reflect.Struct:
		for i := range v.NumField() {
			f := v.Type().Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "" {
				name = f.Name
			}
			changeMembers(t, v.Field(i), path+"/"+name, check)
		}
	default:
		t.Fatalf("%s is of the kind %s: teach this test to change it", path, v.Kind())
	}
}
