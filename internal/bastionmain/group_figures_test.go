package bastionmain

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/budget"
	"github.com/guided-traffic/quader/internal/bastion/guard"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/settings"
	"github.com/guided-traffic/quader/internal/bastion/shared"
	"github.com/guided-traffic/quader/internal/limits"
)

// TestR_BAS_096_ACallerInSeveralGroupsIsChargedTheFiguresTheMainInstallationComputes: a user in two groups whose rules at a
// Bastion's place differ is admitted by the Bastion exactly as far as the figures the main installation computes for it there (the
// most generous of the two, figure by figure, R-LIM-013, Q-BAS-555): the requests of the hour from one group's rule, the upstream
// requests from the other's, and so every figure. The rules travel the wire as the main installation writes them, through the
// handshake's table and the marking. Milliseconds, counters only, a clock that stands still.
func TestR_BAS_096_ACallerInSeveralGroupsIsChargedTheFiguresTheMainInstallationComputes(t *testing.T) {
	place := limits.BastionPlace("0192f1c4-0000-7000-8000-0000000000b1", "partners")
	var s limits.Snapshot
	for key, f := range limits.BuiltinProfiles() {
		s.Profiles = append(s.Profiles, limits.Profile{Key: key, Figures: f})
	}
	// Two profiles that each give some of the more generous figures, one an unlimited request rate; every other figure unlimited in
	// both, so nothing else refuses.
	var hours, upstream limits.Figures
	hours[limits.RequestsPerHour], hours[limits.UpstreamRequestsPerHour], hours[limits.BytesPerDay], hours[limits.ParallelTransfers] = 5, 1, 100, 3
	upstream[limits.RequestsPerHour], upstream[limits.UpstreamRequestsPerHour], upstream[limits.BytesPerDay], upstream[limits.ParallelTransfers] = 2, 10, 200, 4
	upstream[limits.RequestsPerSecond] = 10
	s.Profiles = append(s.Profiles, limits.Profile{Key: "hours", Figures: hours}, limits.Profile{Key: "upstream", Figures: upstream})
	for _, r := range presetRules(iface.PresetInternet) {
		s.Rules = append(s.Rules, limits.Rule{ID: "0193a0c4-0000-7000-8000-0000000000" + r.WhoRef[:2], Place: place, WhoKind: r.WhoKind, WhoRef: r.WhoRef, Profile: r.Profile})
	}
	// The group with the lower rule ID gives the fewer requests of the hour.
	s.Rules = append(s.Rules,
		limits.Rule{ID: "0193a0c4-0000-7000-8000-00000000000a", Place: place, WhoKind: limits.WhoGroup, WhoRef: "g-upstream", Profile: "upstream"},
		limits.Rule{ID: "0193a0c4-0000-7000-8000-00000000000b", Place: place, WhoKind: limits.WhoGroup, WhoRef: "g-hours", Profile: "hours"},
	)
	x := limits.NewIndex(s)
	caller := limits.Subject{Kind: limits.KindUser, Ref: "0191a0c4-1c2a-7c3e-8a51-6f7d2b9c4e41", Groups: []string{"g-hours", "g-upstream"}}

	main := x.ResolveBastion(caller, place.BastionID).Figures
	if main[limits.RequestsPerHour] != 5 || main[limits.UpstreamRequestsPerHour] != 10 {
		t.Fatalf("the main installation computes %v", main)
	}

	// The handshake's table of the place, as the main installation writes it.
	var rules []PlaceRule
	profiles := map[string]limits.Figures{}
	for _, p := range s.Profiles {
		profiles[p.Key] = p.Figures
	}
	for _, r := range s.Rules {
		rules = append(rules, PlaceRule{ID: r.ID, WhoKind: r.WhoKind, WhoRef: r.WhoRef, Profile: r.Profile, Figures: profiles[r.Profile]})
	}
	c, err := Configuration(1, iface.Switches{}, DefaultLimits(), rules)
	if err != nil {
		t.Fatal(err)
	}
	applied, err := settings.FromConfiguration(c, settings.SourceMain)
	if err != nil {
		t.Fatal(err)
	}

	// The caller's limits as the check answer names them, read back from the marking's header.
	named := SubjectLimits(x, caller, place.BastionID)
	if named == nil {
		t.Fatal("the main installation names no limits")
	}
	wire, err := iface.ParseSubjectLimits(named.Header())
	if err != nil {
		t.Fatal(err)
	}
	sub := iface.Subject{Kind: iface.SubjectToken, TokenID: "0193a0c4-0000-7000-8000-0000000000t1", PrincipalID: caller.Ref, Limits: &wire}

	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	st := shared.NewLocal(1, func() time.Time { return now })
	b := budget.New(budget.Options{Limiter: st.Limiter, Counters: st.Budget, MaxInFlight: 1024, Now: func() time.Time { return now }})
	addr := netip.MustParseAddr("198.51.100.7")
	charged := budget.SubjectOf(applied.Place, sub, false, addr, guard.AddressKey(addr))
	ctx := context.Background()
	if got, ok := iface.MostGenerous(applied.Place.Rules, charged.Rules); !ok || plain(got) != plain(wireFigures(main)) {
		t.Errorf("the Bastion charges %v by %v, the main installation computes %v", plain(got), charged.Rules, plain(wireFigures(main)))
	}

	admitted := func(n int64, step func(*budget.Charge) *budget.Refusal) int64 {
		var got int64
		for range n + 1 {
			ch := b.Charge(applied, charged, "web/npm-all")
			r := step(ch)
			ch.End(ctx)
			if r != nil {
				break
			}
			got++
		}
		return got
	}
	if got := admitted(main[limits.RequestsPerHour], func(ch *budget.Charge) *budget.Refusal { return ch.Request(ctx) }); got != main[limits.RequestsPerHour] {
		t.Errorf("the Bastion admits %d requests of the hour, the main installation %d", got, main[limits.RequestsPerHour])
	}
	if got := admitted(main[limits.UpstreamRequestsPerHour], func(ch *budget.Charge) *budget.Refusal { return ch.Upstream(ctx) }); got != main[limits.UpstreamRequestsPerHour] {
		t.Errorf("the Bastion admits %d upstream requests of the hour, the main installation %d", got, main[limits.UpstreamRequestsPerHour])
	}
}

// plain is a rule's figures on the wire as numbers, 0 for unlimited.
func plain(f iface.Figures) [11]int64 {
	v := func(p *int64) int64 {
		if p == nil {
			return 0
		}
		return *p
	}
	return [11]int64{
		v(f.RequestsPerSecond), v(f.RequestsBurst), v(f.RequestsPerHour), v(f.CachedBytesPerSecond), v(f.CachedBytesPerHour),
		v(f.UncachedBytesPerSecond), v(f.UncachedBytesPerHour), v(f.UpstreamRequestsPerHour), v(f.ParallelTransfers), v(f.BytesPerDay),
		v(f.RefusedPerHour),
	}
}
