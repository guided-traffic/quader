package store

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/journal"
)

// TestR_SIG_041_WhatTheReplayHoldsOfAJournaledRefresh: a document a journaled refresh narrowed is held where the restored one is older, and
// not where the state in use is the entry's or a later one: the same bytes, its version reached, or a release built after the refresh. After
// a refresh that let a version go the numbers start again, so a lower one is the later state, for the entries after it too. A second pass
// over the same entries changes nothing (Q-SIG-8430). Unit, microseconds, literals.
func TestR_SIG_041_WhatTheReplayHoldsOfAJournaledRefresh(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 4, 17, 0, 123456789, time.UTC)
	day := func(n int) time.Time { return t0.AddDate(0, 0, n).Truncate(time.Microsecond) }
	type step struct {
		at   int
		e    TrustRootEntry
		root journal.Outcome
		npm  journal.Outcome
	}
	entry := func(version int64, root, npm string, letGo bool) TrustRootEntry {
		file := func(s string) TrustRootFile { // a name with ! is a document the refresh narrowed
			n := len(s) - 1
			if s[n] == '!' {
				return TrustRootFile{Narrowed: true, SHA256: s[:n]}
			}
			return TrustRootFile{SHA256: s}
		}
		return TrustRootEntry{TUFVersion: version, TrustedRoot: file(root), NPMKeys: file(npm), LetGo: letGo}
	}
	old := rootsInUse{root: "r1", npm: "k1", version: 10}
	const inEffect, held = journal.AlreadyInEffect, journal.Suspended
	for _, c := range []struct {
		name  string
		use   rootsInUse
		steps []step
		want  rootsHold
	}{
		{"older: the root is held, npm's keys are not concerned", old, []step{{1, entry(11, "r2!", "k1", false), held, ""}}, rootsHold{root: 11}},
		{"older: both are held", old, []step{{1, entry(11, "r2!", "k2!", false), held, held}}, rootsHold{root: 11, npm: 11}},
		{"the same bytes under an older number", old, []step{{1, entry(11, "r1!", "k2", false), inEffect, ""}}, rootsHold{}},
		{"the version reached", old, []step{{1, entry(10, "r2!", "k2!", false), inEffect, inEffect}}, rootsHold{}},
		{"a later version in use", old, []step{{1, entry(9, "r2!", "k2!", false), inEffect, inEffect}}, rootsHold{}},
		{"two entries: raised to the later one", old, []step{
			{1, entry(11, "r2!", "k1", false), held, ""}, {2, entry(13, "r3!", "k2!", false), inEffect, held},
		}, rootsHold{root: 13, npm: 13}},
		{"a version let go: a lower number is the later state", old, []step{{1, entry(5, "r2!", "k1", true), held, ""}}, rootsHold{root: 5, letGo: day(1)}},
		{"a version let go, the same bytes in use", old, []step{{1, entry(5, "r1!", "k1", true), inEffect, ""}}, rootsHold{}},
		{"a hold follows the numbers that start again", old, []step{
			{1, entry(11, "r2!", "k1", false), held, ""}, {2, entry(5, "r3", "k1", true), "", ""}, {3, entry(6, "r4!", "k1", false), inEffect, ""},
		}, rootsHold{root: 6, letGo: day(2)}},
		{"an entry after a version was let go is not compared by its number", old, []step{
			{1, entry(5, "r2", "k1", true), "", ""}, {2, entry(7, "r3!", "k1", false), held, ""},
		}, rootsHold{root: 7, letGo: day(1)}},
		{"an entry before a version was let go is", old, []step{
			{1, entry(9, "r0!", "k0!", false), inEffect, inEffect}, {2, entry(5, "r2!", "k1", true), held, ""},
		}, rootsHold{root: 5, letGo: day(2)}},
		{"a release built after the refresh, whatever its number", rootsInUse{root: "r9", npm: "k9", version: 6, built: day(3)}, []step{
			{1, entry(11, "r2!", "k2!", false), inEffect, inEffect}, {2, entry(5, "r3!", "k3!", true), inEffect, inEffect},
		}, rootsHold{}},
		{"a release built before it", rootsInUse{root: "r9", npm: "k9", version: 10, built: day(0)}, []step{
			{1, entry(11, "r2!", "k2", false), held, ""},
		}, rootsHold{root: 11}},
	} {
		var hold rootsHold
		for i, s := range c.steps {
			d := decideRoots(s.e, t0.AddDate(0, 0, s.at), c.use, hold)
			if d.root != s.root || d.npm != s.npm || d.changed != (d.hold != hold) {
				t.Errorf("%s: entry %d: root %q, npm %q, changed %v; want %q, %q", c.name, i+1, d.root, d.npm, d.changed, s.root, s.npm)
			}
			hold = d.hold
		}
		if hold != c.want {
			t.Errorf("%s: the hold is %+v, want %+v", c.name, hold, c.want)
		}
		for i, s := range c.steps {
			d := decideRoots(s.e, t0.AddDate(0, 0, s.at), c.use, hold)
			if d.changed || d.root == journal.Suspended || d.npm == journal.Suspended {
				t.Errorf("%s: entry %d again: root %q, npm %q, the hold %+v", c.name, i+1, d.root, d.npm, d.hold)
			}
		}
	}
}

// TestR_SIG_017_WhatAReleaseEndsOfAHold: the migration to a release ends the hold of a document once the version in use reaches the one it
// is held for, each document by itself; after a refresh that let a version go only a release built later ends it (Q-SIG-8430). Unit,
// microseconds, literals.
func TestR_SIG_017_WhatAReleaseEndsOfAHold(t *testing.T) {
	at := time.Date(2026, 12, 1, 4, 17, 0, 0, time.UTC)
	for _, c := range []struct {
		name string
		hold rootsHold
		use  rootsInUse
		want rootsHold
	}{
		{"older than both", rootsHold{root: 11, npm: 13}, rootsInUse{version: 10}, rootsHold{root: 11, npm: 13}},
		{"the root's reached", rootsHold{root: 11, npm: 13}, rootsInUse{version: 12}, rootsHold{npm: 13}},
		{"both reached", rootsHold{root: 11, npm: 13}, rootsInUse{version: 13}, rootsHold{}},
		{"let go: a higher number of a release built before", rootsHold{root: 5, letGo: at}, rootsInUse{version: 10, built: at.Add(-time.Hour)}, rootsHold{root: 5, letGo: at}},
		{"let go: a higher number of a stored refresh", rootsHold{root: 5, letGo: at}, rootsInUse{version: 10}, rootsHold{root: 5, letGo: at}},
		{"let go: a release built after", rootsHold{root: 5, letGo: at}, rootsInUse{version: 6, built: at.Add(time.Hour)}, rootsHold{}},
	} {
		if got := c.hold.after(c.use); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}
