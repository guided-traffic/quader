package bastionmain

import (
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/config"
)

// Which stored replica of a Bastion runs, is silent or is an earlier one (R-BAS-133). Unit tests, milliseconds, no data.

// aReplica is one stored replica of a test, its times given as how long ago.
type aReplica struct {
	name string
	// heard is its last contact; first its first contact and left its goodbye, zero for not known and for none.
	heard, first, left time.Duration
	// confirmed is when it confirmed a disable, zero for never.
	confirmed time.Duration
	// n is the number of replicas its status reports, 0 for no status; min the fewest, 0 for not known.
	n, min int
	url    string
	// alone says that it counts its limits alone.
	alone bool
	// addr is the address of its contact, revision that of the configuration it applies.
	addr     string
	revision int64
}

// registrationOf builds the registration of the replicas at now.
func registrationOf(now time.Time, replicas ...aReplica) Registration {
	r := Registration{}
	at := func(d time.Duration) *time.Time {
		if d == 0 {
			return nil
		}
		v := now.Add(-d)
		return &v
	}
	for _, x := range replicas {
		c := Contact{Replica: x.name, ContactAt: now.Add(-x.heard), BaseURL: x.url, FirstContactAt: at(x.first), LeftAt: at(x.left), DisableConfirmedAt: at(x.confirmed), ClientAddress: x.addr}
		r.Contacts = append(r.Contacts, c)
		if x.n > 0 {
			var least *int
			if x.min > 0 {
				least = &x.min
			}
			state := iface.SharingShared
			if x.alone {
				state = iface.SharingPerReplica
			}
			r.Status = append(r.Status, ReplicaState{
				Replica: x.name, ReportedAt: now.Add(-x.heard),
				Status: iface.ReplicaStatus{Replica: x.name, SharedState: iface.SharedState{State: state, Replicas: x.n, MinReplicas: least}, Configuration: iface.ConfigurationInForce{Revision: x.revision}},
			})
		}
	}
	return r
}

// TestR_BAS_133_WhatAStoredReplicaIsNow: each rule that calls a replica running, silent or earlier, and that age is none of them.
func TestR_BAS_133_WhatAStoredReplicaIsNow(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	const day = 24 * time.Hour
	const month = 30 * day
	const run, silent, earlier = PresenceRunning, PresenceSilent, PresenceEarlier
	killed := func(ago time.Duration) []aReplica {
		return []aReplica{{name: "a", heard: time.Second, first: month, n: 2}, {name: "b", heard: ago, first: month}}
	}
	for _, c := range []struct {
		name     string
		replicas []aReplica
		want     map[string]Presence
	}{
		{"one killed, nobody new: at 4 minutes", killed(4 * time.Minute), map[string]Presence{"a": run, "b": run}},
		{"at 6 minutes", killed(6 * time.Minute), map[string]Presence{"a": run, "b": silent}},
		{"at 25 hours", killed(25 * time.Hour), map[string]Presence{"a": run, "b": silent}},
		{"at 6 days", killed(6 * day), map[string]Presence{"a": run, "b": silent}},
		{
			"one killed, another arrives", append(killed(10*time.Minute), aReplica{name: "c", heard: time.Second, first: 9 * time.Minute, n: 2}),
			map[string]Presence{"a": run, "b": earlier, "c": run},
		},
		{"one of three cut off, two run", []aReplica{
			{name: "a", heard: time.Second, first: month, n: 3}, {name: "b", heard: time.Second, first: month, n: 3}, {name: "c", heard: 25 * time.Hour, first: month},
		}, map[string]Presence{"a": run, "b": run, "c": silent}},
		{"a rollout with goodbyes, within the five minutes", []aReplica{
			{name: "a", heard: 2 * time.Minute, left: 2 * time.Minute, first: month},
			{name: "b", heard: time.Minute, left: time.Minute, first: month},
			{name: "c", heard: time.Second, first: 3 * time.Minute, n: 2},
			{name: "d", heard: time.Second, first: 2 * time.Minute, n: 2},
		}, map[string]Presence{"a": earlier, "b": earlier, "c": run, "d": run}},
		// Both successors arrived before the old pods were last heard: only the full number tells.
		{"a rollout without goodbyes: the full number", []aReplica{
			{name: "a", heard: 10 * time.Minute, first: month},
			{name: "b", heard: 9 * time.Minute, first: month},
			{name: "c", heard: time.Second, first: 12 * time.Minute, n: 2},
			{name: "d", heard: time.Second, first: 11 * time.Minute, n: 2},
		}, map[string]Presence{"a": earlier, "b": earlier, "c": run, "d": run}},
		{"one restarted while the other is cut off: one arrival, one goodbye", []aReplica{
			{name: "a", heard: 20 * time.Minute, first: month},
			{name: "b", heard: 10 * time.Minute, left: 10 * time.Minute, first: month},
			{name: "c", heard: time.Second, first: 9 * time.Minute, n: 2},
		}, map[string]Presence{"a": silent, "b": earlier, "c": run}},
		{"one back under its name is no arrival for its silent neighbour", []aReplica{
			{name: "a", heard: 20 * time.Minute, first: month}, {name: "b", heard: time.Second, first: month, n: 2},
		}, map[string]Presence{"a": silent, "b": run}},
		{"autoscaled: one arrival after two that fell silent takes the later one's place", []aReplica{
			{name: "a", heard: 30 * time.Minute, first: month},
			{name: "b", heard: 20 * time.Minute, first: month},
			{name: "c", heard: time.Second, first: 10 * time.Minute, n: 10},
			{name: "d", heard: time.Second, first: month, n: 10},
		}, map[string]Presence{"a": silent, "b": earlier, "c": run, "d": run}},
		{"autoscaled: scaled down with a goodbye, another one killed", []aReplica{
			{name: "a", heard: 10 * time.Minute, left: 10 * time.Minute, first: month},
			{name: "b", heard: 20 * time.Minute, first: month},
			{name: "c", heard: time.Second, first: month, n: 10},
		}, map[string]Presence{"a": earlier, "b": silent, "c": run}},
		{"a first contact that is not known is no arrival", []aReplica{
			{name: "a", heard: 20 * time.Minute, first: month}, {name: "b", heard: time.Second, n: 2},
		}, map[string]Presence{"a": silent, "b": run}},
		{"an arrival at the other deployment", []aReplica{
			{name: "a", heard: 20 * time.Minute, first: month, url: "https://one.example.com"},
			{name: "c", heard: time.Second, first: 10 * time.Minute, n: 1, url: "https://two.example.com"},
		}, map[string]Presence{"a": silent, "c": run}},
		{
			"nobody runs",
			[]aReplica{{name: "a", heard: 20 * time.Minute, n: 1}, {name: "b", heard: 19 * time.Minute, n: 1}},
			map[string]Presence{"a": silent, "b": silent},
		},
		{
			"the running ones report no number",
			[]aReplica{{name: "a", heard: 20 * time.Minute}, {name: "b", heard: time.Second}, {name: "c", heard: time.Second}},
			map[string]Presence{"a": silent, "b": run, "c": run},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Presences(registrationOf(now, c.replicas...), now); !maps.Equal(got, c.want) {
				t.Errorf("Presences = %v, want %v", got, c.want)
			}
		})
	}
}

// TestR_BAS_133_UnderADisableAnArrivalReleasesNoReplicaThatOwesItsConfirmation: while the registration is disabled, a replica that
// arrives stands for none that has not confirmed the disable in force; a confirmation, the full number and an enabled Bastion leave the
// rules as they are.
func TestR_BAS_133_UnderADisableAnArrivalReleasesNoReplicaThatOwesItsConfirmation(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	const run, silent, earlier = PresenceRunning, PresenceSilent, PresenceEarlier
	const month = 30 * 24 * time.Hour
	arrived := aReplica{name: "d", heard: time.Second, first: 30 * time.Minute, n: 10}
	for _, c := range []struct {
		name string
		// mode is the way of the disable, empty for none, and since how long ago it was set.
		mode     iface.DisableMode
		since    time.Duration
		replicas []aReplica
		want     map[string]Presence
	}{
		{
			"cut off before the disable", iface.DisableSoft, time.Hour,
			[]aReplica{{name: "a", heard: 2 * time.Hour, first: month}, arrived},
			map[string]Presence{"a": silent, "d": run},
		},
		{
			"the arrival goes to the one that confirmed", iface.DisableSoft, time.Hour,
			[]aReplica{
				{name: "x", heard: 50 * time.Minute, first: month, confirmed: 55 * time.Minute},
				{name: "a", heard: 40 * time.Minute, first: month},
				arrived,
			},
			map[string]Presence{"x": earlier, "a": silent, "d": run},
		},
		{
			"it confirmed the soft way, then the hard one was set", iface.DisableHard, 45 * time.Minute,
			[]aReplica{{name: "a", heard: 50 * time.Minute, first: month, confirmed: 55 * time.Minute}, arrived},
			map[string]Presence{"a": silent, "d": run},
		},
		{
			"it confirmed", iface.DisableSoft, time.Hour,
			[]aReplica{{name: "a", heard: 50 * time.Minute, first: month, confirmed: 55 * time.Minute}, arrived},
			map[string]Presence{"a": earlier, "d": run},
		},
		{
			"the full number runs without it", iface.DisableSoft, time.Hour,
			[]aReplica{
				{name: "a", heard: 2 * time.Hour, first: month},
				{name: "b", heard: time.Second, first: month, n: 2},
				{name: "d", heard: time.Second, first: 30 * time.Minute, n: 2},
			},
			map[string]Presence{"a": earlier, "b": run, "d": run},
		},
		{"not disabled", "", 0, []aReplica{{name: "a", heard: 2 * time.Hour, first: month}, arrived}, map[string]Presence{"a": earlier, "d": run}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := registrationOf(now, c.replicas...)
			if c.mode != "" {
				r.Disabled = &Disable{Mode: c.mode, At: now.Add(-c.since)}
			}
			if got := Presences(r, now); !maps.Equal(got, c.want) {
				t.Errorf("Presences = %v, want %v", got, c.want)
			}
		})
	}
}

// TestR_BAS_010_TheDocumentListsTheNewestEarlierReplicas: of 25 earlier replicas the 20 heard last are listed beside the running one and
// a silent one heard before all of them, and the sum counts all 25 with the first and the last time one was heard.
func TestR_BAS_010_TheDocumentListsTheNewestEarlierReplicas(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	replicas := []aReplica{{name: "run", heard: time.Second, n: 2}, {name: "silent", heard: 100 * time.Hour}}
	for i := range 25 {
		h := time.Duration(i+1) * time.Hour
		replicas = append(replicas, aReplica{name: fmt.Sprintf("old-%02d", i+1), heard: h, left: h})
	}
	r := registrationOf(now, replicas...)
	p := Presences(r, now)
	shown := map[string]bool{}
	for _, c := range ShownContacts(r, p) {
		shown[c.Replica] = true
	}
	if len(shown) != 22 || !shown["run"] || !shown["silent"] || !shown["old-01"] || !shown["old-20"] || shown["old-21"] {
		t.Errorf("listed: %v", shown)
	}
	e := EarlierOf(r, p)
	if e == nil || e.Count != 25 || !e.From.Equal(now.Add(-25*time.Hour)) || !e.To.Equal(now.Add(-time.Hour)) {
		t.Errorf("earlier: %+v", e)
	}
	if none := EarlierOf(registrationOf(now, replicas[0]), Presences(registrationOf(now, replicas[0]), now)); none != nil {
		t.Errorf("without an earlier replica: %+v", none)
	}
}

// TestR_BAS_133_ADeploymentThatRunsTooFewReplicasIsNamed: fewer running and silent replicas than the minimum a running one reports are
// named once ten minutes passed since the deployment's last first contact or goodbye, for each deployment on its own; a rollout, a
// surge, a start and a deployment scaled to 0 are not.
func TestR_BAS_133_ADeploymentThatRunsTooFewReplicasIsNamed(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	const day = 24 * time.Hour
	const old = 30 * day
	run := func(name string, first time.Duration, min, n int) aReplica {
		return aReplica{name: name, heard: time.Second, first: first, min: min, n: n}
	}
	gone := func(name string, ago time.Duration) aReplica {
		return aReplica{name: name, heard: ago, first: old, left: ago}
	}
	silent := func(name string) aReplica { return aReplica{name: name, heard: 6 * day, first: old} }
	at := func(url string, x aReplica) aReplica { x.url = url; return x }
	const one, two = "https://one.example.com", "https://two.example.com"
	for _, c := range []struct {
		name     string
		replicas []aReplica
		want     []Shortfall
	}{
		{"all run", []aReplica{run("a", old, 2, 2), run("b", old, 2, 2)}, nil},
		{"one cut off, 6 days", []aReplica{run("a", old, 2, 2), silent("b")}, nil},
		{"the same after 7 days, the row gone", []aReplica{run("a", old, 2, 2)}, []Shortfall{{Running: 1, Minimum: 2, Fixed: true}}},
		{"three wanted, one silent, one gone", []aReplica{run("a", old, 3, 3), silent("b")}, []Shortfall{{Running: 1, Minimum: 3, Fixed: true}}},
		{"a rollout under way", []aReplica{run("a", old, 2, 2), gone("b", SettledAfter-time.Second)}, nil},
		{"a stalled rollout", []aReplica{run("a", old, 2, 2), gone("b", SettledAfter)}, []Shortfall{{Running: 1, Minimum: 2, Fixed: true}}},
		{"a surge, a minute ago", []aReplica{run("a", old, 2, 2), run("b", old, 2, 2), run("c", time.Minute, 2, 2)}, nil},
		{"a surge, 11 minutes ago", []aReplica{run("a", old, 2, 2), run("b", old, 2, 2), run("c", 11*time.Minute, 2, 2)}, nil},
		{"a first start: the first of two is here", []aReplica{run("a", 2*time.Minute, 2, 2)}, nil},
		{"autoscaled, at rest", []aReplica{run("a", old, 2, 8), run("b", old, 2, 8)}, nil},
		{"autoscaled, below its minimum", []aReplica{run("a", old, 2, 8)}, []Shortfall{{Running: 1, Minimum: 2}}},
		{"scaled to 0", []aReplica{gone("a", 11*time.Minute), gone("b", 11*time.Minute)}, nil},
		{"nobody runs, two silent", []aReplica{silent("a"), silent("b")}, nil},
		{"no minimum reported", []aReplica{run("a", old, 0, 2)}, nil},
		{"two running report 2 and 3", []aReplica{run("a", old, 2, 3), run("b", old, 3, 3)}, []Shortfall{{Running: 2, Minimum: 3, Fixed: true}}},
		{"a first contact that is not known", []aReplica{run("a", 0, 2, 2)}, []Shortfall{{Running: 1, Minimum: 2, Fixed: true}}},
		{"two deployments: one whole, with a goodbye a minute ago, the other short", []aReplica{
			at(one, run("a", old, 2, 2)), at(one, run("b", old, 2, 2)), at(one, gone("c", time.Minute)), at(two, run("d", old, 2, 2)),
		}, []Shortfall{{BaseURL: two, Running: 1, Minimum: 2, Fixed: true}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := BelowMinimum(registrationOf(now, c.replicas...), now); got == nil || !slices.Equal(got, c.want) {
				t.Errorf("BelowMinimum = %+v, want %+v", got, c.want)
			}
		})
	}
}

// TestR_BAS_137_MoreReplicasThanTheLimitsAreDividedByAreNamed: a deployment whose running replicas all count alone and are more than the
// number they divide by is named, once every one of them made its first contact 10 minutes ago; of several the one that exceeds most.
// Milliseconds, no data.
func TestR_BAS_137_MoreReplicasThanTheLimitsAreDividedByAreNamed(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	const one, two = "https://eu.example.com", "https://us.example.com"
	run := func(url string, count, divisor int, change ...func(i int, r *aReplica)) []aReplica {
		var out []aReplica
		for i := range count {
			r := aReplica{name: fmt.Sprintf("%s-%d", url, i), url: url, heard: time.Second, first: time.Hour, n: divisor, alone: true}
			for _, c := range change {
				c(i, &r)
			}
			out = append(out, r)
		}
		return out
	}
	last := func(f func(r *aReplica)) func(int, *aReplica) {
		return func(i int, r *aReplica) {
			if i == 3 {
				f(r)
			}
		}
	}
	four := &Excess{BaseURL: one, Running: 4, DividedBy: 3}
	for _, c := range []struct {
		name     string
		replicas []aReplica
		want     *Excess
	}{
		{"no replica", nil, nil},
		{"three of three", run(one, 3, 3), nil},
		{"four of three", run(one, 4, 3), four},
		{"one first heard 9 minutes ago", run(one, 4, 3, last(func(r *aReplica) { r.first = 9 * time.Minute })), nil},
		{"one first heard 10 minutes ago", run(one, 4, 3, last(func(r *aReplica) { r.first = 10 * time.Minute })), four},
		{"first contacts not known", run(one, 4, 3, func(_ int, r *aReplica) { r.first = 0 }), four},
		{"all share", run(one, 4, 3, func(_ int, r *aReplica) { r.alone = false }), nil},
		{"one shares", run(one, 4, 3, last(func(r *aReplica) { r.alone = false })), nil},
		{"one without a report", run(one, 4, 3, last(func(r *aReplica) { r.n = 0 })), nil},
		{"no report", run(one, 4, 0), nil},
		{"the largest number decides", run(one, 4, 3, last(func(r *aReplica) { r.n = 4 })), nil},
		{"three run and one is silent", run(one, 4, 3, last(func(r *aReplica) { r.heard = time.Hour })), nil},
		{"four run and one said goodbye", append(run(one, 4, 3), aReplica{name: "gone", url: one, heard: time.Minute, first: time.Hour, left: time.Minute, n: 3, alone: true}), four},
		{"two deployments of two, divided by three", append(run(one, 2, 3), run(two, 2, 3)...), nil},
		{"the one that exceeds most", append(run(one, 4, 3), run(two, 3, 2)...), &Excess{BaseURL: two, Running: 3, DividedBy: 2}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := OverNumber(registrationOf(now, c.replicas...), now); (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
				t.Errorf("OverNumber = %+v, want %+v", got, c.want)
			}
		})
	}
}

// TestR_BAS_133_AReplicaWithAnOlderConfigurationIsNamed: a running replica whose status names a lower revision than the registration's is
// behind from the moment such a status came the whole grace after the revision was raised, one replica alone and all of them alike; a
// change that is not dated is long ago, the built-in configuration is the oldest, and a silent or an earlier replica is never behind.
func TestR_BAS_133_AReplicaWithAnOlderConfigurationIsNamed(t *testing.T) {
	if want := SnapshotReload + config.BastionMaxHandshakeInterval + time.Minute; ConfigurationGrace != want {
		t.Errorf("the grace %s, want the snapshot's reload, the longest handshake interval and a minute: %s", ConfigurationGrace, want)
	}
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	reported := now.Add(-time.Second) // when every running replica's status came
	at := func(before time.Duration) *time.Time { v := reported.Add(-before); return &v }
	running := func(revisions ...int64) Registration {
		var rs []aReplica
		for i := range revisions {
			rs = append(rs, aReplica{name: string(rune('a' + i)), heard: time.Second, n: 2})
		}
		r := registrationOf(now, rs...)
		for i, rev := range revisions {
			r.Status[i].Status.Configuration.Revision = rev
		}
		return r
	}
	ended := registrationOf(now, aReplica{name: "a", heard: time.Hour, n: 2}, aReplica{name: "b", heard: time.Minute, left: time.Minute, n: 2})
	for _, c := range []struct {
		name    string
		r       Registration
		changed *time.Time
		want    []string
	}{
		{"a second before the grace ends", running(6), at(ConfigurationGrace - time.Second), nil},
		{"at its end", running(6), at(ConfigurationGrace), []string{"a"}},
		{"both of two", running(6, 5), at(time.Hour), []string{"a", "b"}},
		{"one of two", running(7, 6), at(time.Hour), []string{"b"}},
		{"the registration's revision", running(7), at(time.Hour), nil},
		{"a change without a date", running(6), nil, []string{"a"}},
		{"the built-in configuration", running(0), at(time.Hour), []string{"a"}},
		{"a silent and an earlier one", ended, at(24 * time.Hour), nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.r.Revision, c.r.RevisionAt = 7, c.changed
			if got := slices.Sorted(maps.Keys(Behind(c.r, Presences(c.r, now)))); !slices.Equal(got, c.want) {
				t.Errorf("behind: %v, want %v", got, c.want)
			}
		})
	}
}

// TestR_BAS_133_AContactFromOutsideTheNetworksIsNoReplica: while the registration lists networks, a contact from another address has a
// word of its own and counts as no replica in the state, a disable, the minimum, the limits' number and the older configurations, whatever
// it reports; it is listed in the document. Without a list, and for an address in a listed network, nothing changes.
func TestR_BAS_133_AContactFromOutsideTheNetworksIsNoReplica(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	const day, url = 24 * time.Hour, "https://packages.example.com"
	networks := []netip.Prefix{netip.MustParsePrefix("198.51.100.16/28")}
	at := func(r Registration, egress []netip.Prefix) Registration {
		r.Egress, r.Revision = egress, 7
		return r
	}
	two := aReplica{name: "web-0", first: day, n: 2, min: 2, url: url, alone: true, addr: "198.51.100.20", revision: 7}
	other := two
	other.name, other.addr, other.revision = "other-0", "203.0.113.9", 3
	third := other
	third.name = "other-1"
	alone := registrationOf(now, other)
	if got, _ := StateOf(at(alone, networks), now); got != StateContactLost {
		t.Errorf("one contact, from outside: %s", got)
	}
	if got, _ := StateOf(at(alone, nil), now); got != StateConnected {
		t.Errorf("the same without a list: %s", got)
	}

	silent := two
	silent.heard = 20 * time.Minute
	r := at(registrationOf(now, silent, other, third), networks)
	if got, _ := StateOf(r, now); got != StateContactLost {
		t.Errorf("the replica inside silent, two outside heard: %s", got)
	}
	if got := Presences(r, now); !maps.Equal(got, map[string]Presence{"web-0": PresenceSilent, "other-0": PresenceUnlisted, "other-1": PresenceUnlisted}) {
		t.Errorf("Presences = %v", got)
	}

	r = at(registrationOf(now, two, other, third), networks)
	presences := Presences(r, now)
	if got := BelowMinimum(r, now); !slices.Equal(got, []Shortfall{{BaseURL: url, Running: 1, Minimum: 2, Fixed: true}}) {
		t.Errorf("one of two runs inside: BelowMinimum = %+v", got)
	}
	if got := OverNumber(r, now); got != nil {
		t.Errorf("OverNumber = %+v", got)
	}
	if got := Behind(r, presences); len(got) != 0 {
		t.Errorf("Behind = %v", got)
	}
	if got := ShownContacts(r, presences); len(got) != 3 {
		t.Errorf("the document lists %d contacts", len(got))
	}
	if unlisted := at(r, nil); len(BelowMinimum(unlisted, now)) != 0 || OverNumber(unlisted, now) == nil || len(Behind(unlisted, Presences(unlisted, now))) != 2 {
		t.Error("without a list every contact counts")
	}

	// Under a disable the one inside that confirmed decides.
	confirmed := two
	confirmed.confirmed, confirmed.n = time.Hour, 0
	r = at(registrationOf(now, confirmed, other), networks)
	r.Disabled = &Disable{Mode: iface.DisableHard, At: now.Add(-2 * time.Hour)}
	if got, _ := StateOf(r, now); got != StateDisabled {
		t.Errorf("disabled and confirmed inside: %s", got)
	}
}
