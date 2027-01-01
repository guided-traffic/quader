package limits

import (
	"slices"
	"testing"
)

// bastionIndex is the index of [bastionSnapshot].
func bastionIndex() *Index { return NewIndex(bastionSnapshot()) }

// bastionSnapshot is the instance's built-ins and the place of the registration b-partners under the preset Internet, with a rule of
// its own for the technical token tt-partner and an anonymous /24.
func bastionSnapshot() Snapshot {
	s := builtinSnapshot()
	partners := BastionPlace("b-partners", "partners")
	for _, e := range []struct{ who, profile string }{
		{EveryAnonymous, ProfileBastionAnonymous},
		{EveryUser, ProfileBastionSignedIn},
		{EveryTechnicalToken, ProfileBastionSignedIn},
		{EveryCI, ProfileBastionSignedIn},
		{EveryAdministrator, ProfileBastionSignedIn},
	} {
		s.Rules = append(s.Rules, Rule{ID: "kind-" + e.who, Place: partners, WhoKind: WhoEvery, WhoRef: e.who, Profile: e.profile, Builtin: true})
	}
	s.Rules = append(s.Rules,
		Rule{ID: "r-partner-token", Place: partners, WhoKind: WhoTechnicalToken, WhoRef: "tt-partner", Profile: ProfileTechnical},
		Rule{ID: "r-partner-24", Place: partners, WhoKind: WhoAddress, WhoRef: "198.51.100.0/24", Profile: ProfileRestricted},
	)
	return s
}

// TestR_LIM_043_ABastionsPlaceResolvesAlone: a rule for a technical token at the place of partners applies to that token through
// partners and not at the main installation; an administrator through partners under the preset Internet gets "Bastion: signed-in",
// not the instance's Unlimited; an anonymous /24 rule at the place wins over its kind rule for an address inside it; a request of the
// main installation never resolves at a Bastion's place, and the budget key names the place. Milliseconds, no data.
func TestR_LIM_043_ABastionsPlaceResolvesAlone(t *testing.T) {
	x := bastionIndex()
	token := Subject{Kind: KindTechnicalToken, Ref: "tt-partner"}
	if res := x.ResolveBastion(token, "b-partners"); res.Rule == nil || res.Rule.ID != "r-partner-token" || res.Place.Kind != PlaceBastion {
		t.Fatalf("the token through partners: %+v", res.Rule)
	}
	if res := x.Resolve(token, webNpmLocal, false); res.Rule == nil || res.Rule.ID != "builtin-"+EveryTechnicalToken {
		t.Fatalf("the token at the main installation: %+v", res.Rule)
	}
	admin := Subject{Kind: KindUser, Ref: "u-admin", Admin: true}
	if res := x.ResolveBastion(admin, "b-partners"); res.Rule == nil || res.Rule.Profile != ProfileBastionSignedIn ||
		res.Figures != BuiltinProfiles()[ProfileBastionSignedIn] {
		t.Fatalf("an administrator through partners: %+v", res.Rule)
	}
	if res := x.ResolveAt(admin, InstancePlace()); res.Rule == nil || res.Rule.Profile != ProfileUnlimited {
		t.Fatalf("an administrator at the instance: %+v", res.Rule)
	}
	in, out := Subject{Kind: KindAnonymous, Ref: "198.51.100.7"}, Subject{Kind: KindAnonymous, Ref: "203.0.113.7"}
	if res := x.ResolveBastion(in, "b-partners"); res.Rule == nil || res.Rule.ID != "r-partner-24" {
		t.Fatalf("an address inside the /24: %+v", res.Rule)
	}
	if res := x.ResolveBastion(out, "b-partners"); res.Rule == nil || res.Rule.ID != "kind-"+EveryAnonymous {
		t.Fatalf("an address outside the /24: %+v", res.Rule)
	}
	if res := x.ResolveBastion(token, "b-unknown"); res.Rule != nil {
		t.Fatalf("a place the index does not hold: %+v", res.Rule)
	}
	if k := BudgetKey(token, BastionPlace("b-partners", "partners")); k != "technical_token:tt-partner@bastion:b-partners" {
		t.Fatalf("the budget key %q", k)
	}
	if n := BastionPlace("b-partners", "partners").LogName(); n != "bastion:partners" {
		t.Fatalf("the log name %q", n)
	}
}

// TestR_LIM_046_TheBastionProfilesHoldOneCommandOfEveryClient: the figures of "Bastion: anonymous" (per address) and "Bastion:
// signed-in" (per subject) hold, with a third of room, each command measured through a cold Bastion on 2026-11-26
// (developer/bastion.md) and the hour's uses R-LIM-046's table promises each figure; a rate per second is the pace the table names, a
// first pull of 1 GB in so many seconds, without room. A figure lowered below one fails here. Milliseconds, no data.
func TestR_LIM_046_TheBastionProfilesHoldOneCommandOfEveryClient(t *testing.T) {
	type use struct {
		what string
		fig  Figure
		need int64
	}
	room := func(n int64) int64 { return n + n/3 } // a third of room
	paced := map[Figure]bool{CachedBytesPerSecond: true, UncachedBytesPerSecond: true}
	for profile, uses := range map[string][]use{
		ProfileBastionAnonymous: {
			// one command at once (measured): requests within the burst, transfers at once within the parallel figure
			{"a cold anonymous dotnet restore of 200 packages: 441 requests", RequestsBurst, 441},
			{"a cold anonymous dotnet restore of 200 packages: 200 at once", ParallelTransfers, 200},
			{"a cold npm ci of 475 packages: 475 requests", RequestsBurst, 475},
			{"a docker pull of 40 layers: 43 requests", RequestsBurst, 43},
			{"podman pull of 40 layers: 44 requests, 6 at once", ParallelTransfers, 6},
			{"a cold npm ci and a cold restore at once (475 + 441)", RequestsBurst, 916},
			// the hour of one address (derived from the measured counts and R-LIM-042's sizes)
			{"thirty npm ci of 475 packages", RequestsPerHour, 30 * 475},
			{"four cold npm ci, two cold restores, five first pulls of 1 GB, five apt-get of 106 packages, ten Galaxy installs", UpstreamRequestsPerHour, 3857},
			{"the same uses' bytes from the main installation (6.6 GB)", UncachedBytesPerHour, 6600 * mb},
			{"a first pull of 1 GB in 20 s", UncachedBytesPerSecond, 1 * gb / 20},
			{"twenty pulls of 1 GB from the Bastion's cache", CachedBytesPerHour, 20 * gb},
			{"one pull of 1 GB from the cache in 10 s", CachedBytesPerSecond, 1 * gb / 10},
			{"twenty cached pulls of 1 GB an hour for eight hours", BytesPerDay, 160 * gb},
			{"fifteen npm ci on an expired token, 15 refusals each", RefusedPerHour, 225},
		},
		ProfileBastionSignedIn: {
			{"a cold dotnet restore of 200 packages with a credential: 802 requests", RequestsBurst, 802},
			{"a docker pull of 40 layers with its login: 48 requests", RequestsBurst, 48},
			{"an install of 4,000 packages at once", RequestsBurst, 4000},
			{"a restore of 200, an npm ci, five podman pulls and a docker pull at once (200 + 15 + 30 + 3)", ParallelTransfers, 248},
			{"twenty installs of 3,000 packages, or fifty restores of 300 with their challenges", RequestsPerHour, 60100},
			{"two cold installs of 4,000, a cold restore of 300, the first pulls of twelve 1 GB images", UpstreamRequestsPerHour, 8781},
			{"1.5 GB of npm, 0.45 GB of NuGet, 12 GB of images from the main installation", UncachedBytesPerHour, 13900 * mb},
			{"a first pull of 1 GB in 8 s", UncachedBytesPerSecond, 1 * gb / 8},
			{"a compose file of twelve 1 GB images pulled ten times from the cache", CachedBytesPerHour, 120 * gb},
			{"one pull of 1 GB from the cache in 4 s", CachedBytesPerSecond, 1 * gb / 4},
			{"the compose file's 120 GB an hour for eight hours", BytesPerDay, 960 * gb},
			{"forty installs that fail on a token without read", RefusedPerHour, 40 * 15},
		},
	} {
		f := BuiltinProfiles()[profile]
		for _, u := range uses {
			if f[u.fig] == 0 {
				t.Errorf("%s: %s is unlimited; no figure of a Bastion profile is", profile, u.fig)
				continue
			}
			need := room(u.need)
			if paced[u.fig] {
				need = u.need
			}
			if need > f[u.fig] {
				t.Errorf("%s: %s needs %d, the figure is %d (%s)", profile, u.fig, need, f[u.fig], u.what)
			}
		}
		for i, v := range f {
			if v <= 0 {
				t.Errorf("%s: %s is unlimited", profile, Figure(i))
			}
		}
	}
}

// TestR_LIM_043_ARuleCreatedAtABastionsPlaceNamesTheRulesItTakesCallersFrom: whatever rule is created at a Bastion's place, every
// signed-in caller whose rules (Resolution.Chosen) or figures it changes held one of the rules [Outranked] names, so the feed's rule
// entry stales that caller's answers (bastion.md Q-BAS-553); a kind rule's holders are named when a group or a single caller's rule
// takes them, a group rule's when a single caller's rule or any other group rule does, since a caller in several groups is charged
// their most generous figures (Q-BAS-555). Milliseconds, no data.
func TestR_LIM_043_ARuleCreatedAtABastionsPlaceNamesTheRulesItTakesCallersFrom(t *testing.T) {
	partners := BastionPlace("b-partners", "partners")
	base := bastionSnapshot()
	base.Rules = append(base.Rules, Rule{ID: "r-5-ops", Place: partners, WhoKind: WhoGroup, WhoRef: "g-ops", Profile: ProfileRestricted})
	callers := []Subject{
		{Kind: KindUser, Ref: "u-alice", Groups: []string{"g-devs"}},
		{Kind: KindUser, Ref: "u-bob", Groups: []string{"g-ops", "g-devs"}},
		{Kind: KindUser, Ref: "u-carol"},
		{Kind: KindUser, Ref: "u-dave", Groups: []string{"g-devs"}, Admin: true},
		{Kind: KindTechnicalToken, Ref: "tt-partner", Groups: []string{"g-devs"}},
		{Kind: KindTechnicalToken, Ref: "tt-other", Groups: []string{"g-ops"}},
		{Kind: KindCI, Ref: "gitlab:web"},
	}
	// The created group rules give more requests of the hour than g-ops's, so a caller in both groups takes that figure from them.
	var more Overrides
	more.Set[RequestsPerHour], more.Values[RequestsPerHour] = true, 1_000_000
	for _, created := range []Rule{
		{ID: "r-1-devs", Place: partners, WhoKind: WhoGroup, WhoRef: "g-devs", Profile: ProfileRestricted, Overrides: more},
		{ID: "r-9-devs", Place: partners, WhoKind: WhoGroup, WhoRef: "g-devs", Profile: ProfileRestricted, Overrides: more},
		{ID: "r-alice", Place: partners, WhoKind: WhoUser, WhoRef: "u-alice", Profile: ProfileRestricted},
		{ID: "r-bob", Place: partners, WhoKind: WhoUser, WhoRef: "u-bob", Profile: ProfileRestricted},
		{ID: "r-ci", Place: partners, WhoKind: WhoCIProject, WhoRef: "gitlab:web", Profile: ProfileRestricted},
		{ID: "r-other", Place: partners, WhoKind: WhoTechnicalToken, WhoRef: "tt-other", Profile: ProfileRestricted},
		{ID: "r-24", Place: partners, WhoKind: WhoAddress, WhoRef: "203.0.113.0/24", Profile: ProfileRestricted},
	} {
		before := NewIndex(base)
		after := base
		after.Rules = append(append([]Rule{}, base.Rules...), created)
		x := NewIndex(after)
		var place []RuleRef
		for _, r := range after.Rules {
			if r.Place == partners {
				place = append(place, RuleRef{ID: r.ID, Who: r.WhoKind})
			}
		}
		named := Outranked(RuleRef{ID: created.ID, Who: created.WhoKind}, place)
		for _, s := range callers {
			was, is := before.ResolveBastion(s, "b-partners"), x.ResolveBastion(s, "b-partners")
			wasIDs, isIDs := chosenIDs(was), chosenIDs(is)
			if len(wasIDs) == 0 || slices.Equal(wasIDs, isIDs) && was.Figures == is.Figures {
				continue
			}
			if !slices.ContainsFunc(wasIDs, func(id string) bool { return slices.Contains(named, id) }) {
				t.Errorf("%s: %s moved from %v to %v, but the rules named are %v", created.ID, s.Ref, wasIDs, isIDs, named)
			}
		}
		if slices.Contains(named, created.ID) {
			t.Errorf("%s names itself", created.ID)
		}
	}
	if got := Outranked(RuleRef{ID: "r-24", Who: WhoAddress}, []RuleRef{{ID: "kind-user", Who: WhoEvery}}); len(got) != 0 {
		t.Errorf("an address rule takes no signed-in caller, yet names %v", got)
	}
}

// chosenIDs are the IDs of the rules a resolution chose.
func chosenIDs(r Resolution) []string {
	var out []string
	for _, c := range r.Chosen {
		out = append(out, c.ID)
	}
	return out
}

// TestR_LIM_043_ACallerInSeveralGroupsIsNamedTheRulesThatGiveItsFigures: at a Bastion's place a caller in several groups is named
// each group rule that gives one of its most generous figures, by ID, the lowest where several give the same, and not one that gives
// none; the most generous of the chosen rules' figures are its figures (bastion.md Q-BAS-555). Milliseconds, no data.
func TestR_LIM_043_ACallerInSeveralGroupsIsNamedTheRulesThatGiveItsFigures(t *testing.T) {
	partners := BastionPlace("b-partners", "partners")
	s := bastionSnapshot()
	var hours, upstream, both, small Overrides
	small.Set[RequestsPerHour], small.Values[RequestsPerHour] = true, 1
	hours.Set[RequestsPerHour], hours.Values[RequestsPerHour] = true, 1_000_000
	upstream.Set[UpstreamRequestsPerHour], upstream.Values[UpstreamRequestsPerHour] = true, 1_000_000
	both = hours
	s.Rules = append(s.Rules,
		Rule{ID: "r-9-small", Place: partners, WhoKind: WhoGroup, WhoRef: "g-small", Profile: ProfileRestricted, Overrides: small},
		Rule{ID: "r-2-hours", Place: partners, WhoKind: WhoGroup, WhoRef: "g-hours", Profile: ProfileRestricted, Overrides: hours},
		Rule{ID: "r-3-upstream", Place: partners, WhoKind: WhoGroup, WhoRef: "g-upstream", Profile: ProfileRestricted, Overrides: upstream},
		Rule{ID: "r-4-hours-too", Place: partners, WhoKind: WhoGroup, WhoRef: "g-hours-too", Profile: ProfileRestricted, Overrides: both},
	)
	x := NewIndex(s)
	caller := Subject{Kind: KindUser, Ref: "u-1", Groups: []string{"g-hours-too", "g-upstream", "g-small", "g-hours"}}
	res := x.ResolveBastion(caller, "b-partners")
	if got := chosenIDs(res); !slices.Equal(got, []string{"r-2-hours", "r-3-upstream"}) {
		t.Fatalf("chosen %v, want r-2-hours and r-3-upstream", got)
	}
	var combined Figures
	for i, c := range res.Chosen {
		if i == 0 {
			combined = x.figuresOf(c)
			continue
		}
		combined = MostGenerous(combined, x.figuresOf(c))
	}
	if combined != res.Figures || res.Figures[RequestsPerHour] != 1_000_000 || res.Figures[UpstreamRequestsPerHour] != 1_000_000 {
		t.Fatalf("the chosen rules give %v, the caller's figures are %v", combined, res.Figures)
	}
	one := x.ResolveBastion(Subject{Kind: KindUser, Ref: "u-2", Groups: []string{"g-small"}}, "b-partners")
	if got := chosenIDs(one); !slices.Equal(got, []string{"r-9-small"}) {
		t.Fatalf("a caller in one group: %v", got)
	}
}

// TestR_LIM_043_AChangedGroupRuleNamesEveryGroupRuleOfThePlace: a change of the figures of a group rule of a Bastion's place (an
// update of the rule or of a profile it names) names every group rule of the place, since a caller in several groups is named only
// the rules that gave its figures before; a change of a single caller's, a kind or an address rule names none (Q-BAS-555).
// Milliseconds, no data.
func TestR_LIM_043_AChangedGroupRuleNamesEveryGroupRuleOfThePlace(t *testing.T) {
	place := []RuleRef{
		{ID: "kind-user", Who: WhoEvery},
		{ID: "r-ops", Who: WhoGroup},
		{ID: "r-devs", Who: WhoGroup},
		{ID: "r-alice", Who: WhoUser},
		{ID: "r-24", Who: WhoAddress},
	}
	if got := Refigured([]string{"r-devs"}, place); !slices.Equal(got, []string{"r-ops", "r-devs"}) {
		t.Errorf("a group rule changed: %v", got)
	}
	if got := Refigured([]string{"kind-user", "r-ops"}, place); !slices.Equal(got, []string{"r-ops", "r-devs"}) {
		t.Errorf("a profile of a kind and a group rule changed: %v", got)
	}
	for _, changed := range [][]string{{"kind-user"}, {"r-alice"}, {"r-24"}, nil} {
		if got := Refigured(changed, place); len(got) != 0 {
			t.Errorf("%v changed: %v", changed, got)
		}
	}
}

// TestR_LIM_046_TheHourOfABastionProfileHoldsWhatItsRateAdmits: no request figure of a Bastion's profiles acts before the rate does: the
// hour holds the rate for its 3,600 seconds, and the anonymous burst holds one anonymous dotnet restore of 1,000 packages, 2,001 requests
// at once. That it is at least the flood protection's is held where both are known (internal/app). Unit tier, no data.
func TestR_LIM_046_TheHourOfABastionProfileHoldsWhatItsRateAdmits(t *testing.T) {
	for _, profile := range []string{ProfileBastionAnonymous, ProfileBastionSignedIn} {
		if f := BuiltinProfiles()[profile]; f[RequestsPerHour] < 3600*f[RequestsPerSecond] {
			t.Errorf("%s: %d requests an hour, the rate of %d a second admits %d", profile, f[RequestsPerHour], f[RequestsPerSecond], 3600*f[RequestsPerSecond])
		}
	}
	if f := BuiltinProfiles()[ProfileBastionAnonymous]; f[RequestsBurst] < 2001 {
		t.Errorf("the anonymous burst is %d, want 2,001 at least", f[RequestsBurst])
	}
}
