package bastionmain

import (
	"fmt"
	"maps"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// Which stored replica of a Bastion runs, is silent or is an earlier one (R-BAS-133). Unit tests, milliseconds, no data.

// aReplica is one stored replica of a test, its times given as how long ago.
type aReplica struct {
	name string
	// heard is its last contact; first its first contact and left its goodbye, zero for not known and for none.
	heard, first, left time.Duration
	// confirmed is when it confirmed a disable, zero for never.
	confirmed time.Duration
	// n is the number of replicas its status reports, 0 for no status.
	n   int
	url string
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
		c := Contact{Replica: x.name, ContactAt: now.Add(-x.heard), BaseURL: x.url, FirstContactAt: at(x.first), LeftAt: at(x.left), DisableConfirmedAt: at(x.confirmed)}
		r.Contacts = append(r.Contacts, c)
		if x.n > 0 {
			r.Status = append(r.Status, ReplicaState{
				Replica: x.name, ReportedAt: now.Add(-x.heard),
				Status: iface.ReplicaStatus{Replica: x.name, SharedState: iface.SharedState{State: iface.SharingShared, Replicas: x.n}},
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
