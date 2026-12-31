package store

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
)

// TestR_SIG_041_WhatTheReplayHoldsOfAJournaledRefresh: a document a journaled refresh narrowed is held where the restored one is older, and
// not where the state in use is the entry's or a later one: the same bytes, its version reached, or a release built after the refresh. After
// a refresh that let the kept snapshot go the numbers start again, so a lower one is the later state, for the entries after it too. They
// order where the snapshot in use verifies under a root at least as new as the entry's (Q-SIG-45720). A second pass over the same entries
// changes nothing (Q-SIG-8430). The hold's time is that of the latest entry that set or raised it. Unit, microseconds, literals.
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
	under := func(root int64, e TrustRootEntry) TrustRootEntry { e.RootVersion = root; return e }
	old := rootsInUse{root: "r1", npm: "k1", version: 10}
	// after is a database whose refreshes verified the given root, its snapshot verifying under it.
	after := func(root, version int64) rootsInUse {
		return rootsInUse{root: "r9", npm: "k9", version: version, rootVersion: root, verified: true}
	}
	unverified := after(16, 10)
	unverified.verified = false
	const inEffect, held = journal.AlreadyInEffect, journal.Suspended
	for _, c := range []struct {
		name  string
		use   rootsInUse
		steps []step
		want  rootsHold
	}{
		{"older: the root is held, npm's keys are not concerned", old, []step{{1, entry(11, "r2!", "k1", false), held, ""}}, rootsHold{root: 11, at: day(1)}},
		{"older: both are held", old, []step{{1, entry(11, "r2!", "k2!", false), held, held}}, rootsHold{root: 11, npm: 11, at: day(1)}},
		{"the same bytes under an older number", old, []step{{1, entry(11, "r1!", "k2", false), inEffect, ""}}, rootsHold{}},
		{"the version reached", old, []step{{1, entry(10, "r2!", "k2!", false), inEffect, inEffect}}, rootsHold{}},
		{"a later version in use", old, []step{{1, entry(9, "r2!", "k2!", false), inEffect, inEffect}}, rootsHold{}},
		{"two entries: raised to the later one", old, []step{
			{1, entry(11, "r2!", "k1", false), held, ""}, {2, entry(13, "r3!", "k2!", false), inEffect, held},
		}, rootsHold{root: 13, npm: 13, at: day(2)}},
		{"a version let go: a lower number is the later state", old, []step{{1, entry(5, "r2!", "k1", true), held, ""}}, rootsHold{root: 5, at: day(1), letGo: day(1)}},
		{"a version let go, the same bytes in use", old, []step{{1, entry(5, "r1!", "k1", true), inEffect, ""}}, rootsHold{letGo: day(1)}},
		{"an entry after one that let a version go and changed no document", old, []step{
			{1, entry(5, "r1", "k1", true), "", ""}, {2, entry(7, "r2!", "k1", false), held, ""},
		}, rootsHold{root: 7, at: day(2), letGo: day(1)}},
		{"a version let go, an older root in use", after(14, 10), []step{{1, under(15, entry(5, "r2!", "k1", true)), held, ""}}, rootsHold{root: 5, at: day(1), letGo: day(1)}},
		{"a version let go, the same root in use, the version reached", after(15, 5), []step{{1, under(15, entry(5, "r2!", "k1", true)), inEffect, ""}}, rootsHold{}},
		{"a version let go, the same root in use, below the version", after(15, 4), []step{{1, under(15, entry(5, "r2!", "k1", true)), held, ""}}, rootsHold{root: 5, at: day(1)}},
		{"a version let go, a newer root in use, the version reached", after(16, 6), []step{{1, under(15, entry(5, "r2!", "k2!", true)), inEffect, inEffect}}, rootsHold{}},
		{"a version let go, a newer root known, the snapshot in use does not verify under it", unverified, []step{
			{1, under(15, entry(5, "r2!", "k1", true)), held, ""},
		}, rootsHold{root: 5, at: day(1), letGo: day(1)}},
		{"a version let go, an entry without the root's version", after(16, 10), []step{{1, entry(5, "r2!", "k1", true), held, ""}}, rootsHold{root: 5, at: day(1), letGo: day(1)}},
		{"a hold follows the numbers that start again", old, []step{
			{1, entry(11, "r2!", "k1", false), held, ""}, {2, entry(5, "r3", "k1", true), "", ""}, {3, entry(6, "r4!", "k1", false), inEffect, ""},
		}, rootsHold{root: 6, at: day(3), letGo: day(2)}},
		{"an entry after a version was let go is not compared by its number", old, []step{
			{1, entry(5, "r2", "k1", true), "", ""}, {2, entry(7, "r3!", "k1", false), held, ""},
		}, rootsHold{root: 7, at: day(2), letGo: day(1)}},
		{"an entry before a version was let go is", old, []step{
			{1, entry(9, "r0!", "k0!", false), inEffect, inEffect}, {2, entry(5, "r2!", "k1", true), held, ""},
		}, rootsHold{root: 5, at: day(2), letGo: day(2)}},
		{"a release built after the refresh, whatever its number", rootsInUse{root: "r9", npm: "k9", version: 6, built: day(3)}, []step{
			{1, entry(11, "r2!", "k2!", false), inEffect, inEffect}, {2, entry(5, "r3!", "k3!", true), inEffect, inEffect},
		}, rootsHold{}},
		{"a release built before it", rootsInUse{root: "r9", npm: "k9", version: 10, built: day(0)}, []step{
			{1, entry(11, "r2!", "k2", false), held, ""},
		}, rootsHold{root: 11, at: day(1)}},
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

// TestR_SIG_041_AHoldTakesTheNumbersOfAfterAChangeOfKeys: an entry of before a change of keys holds a document of a database that has passed
// the change, since its number does not say which is later; the entry of the change gives the hold its own number, which the next refresh
// reaches. A second pass leaves the same hold and suspends nothing (Q-SIG-45720). Unit, microseconds, literals.
func TestR_SIG_041_AHoldTakesTheNumbersOfAfterAChangeOfKeys(t *testing.T) {
	use := rootsInUse{root: "r9", npm: "k9", version: 7, rootVersion: 15, verified: true}
	at := time.Date(2026, 12, 1, 4, 17, 0, 0, time.UTC)
	narrowed := TrustRootFile{Narrowed: true, SHA256: "r2"}
	var hold rootsHold
	for pass, want := range []journal.Outcome{journal.Suspended, journal.AlreadyInEffect} {
		before := decideRoots(TrustRootEntry{TUFVersion: 11, RootVersion: 14, TrustedRoot: narrowed}, at, use, hold)
		change := decideRoots(TrustRootEntry{TUFVersion: 5, RootVersion: 15, TrustedRoot: narrowed, LetGo: true}, at.Add(time.Hour), use, before.hold)
		if hold = change.hold; before.root != want || change.root != journal.AlreadyInEffect || hold != (rootsHold{root: 5, at: at.Add(time.Hour)}) {
			t.Errorf("pass %d: %q, then %q, the hold %+v", pass+1, before.root, change.root, hold)
		}
	}
	if !hold.reachedBy(use.version, false) {
		t.Error("a refresh of the state in use does not end the hold")
	}
}

// TestR_SIG_041_WhichRefreshEndsAHold: a refresh ends the hold of both documents once its snapshot reaches the higher of the two versions
// held for; after a replayed refresh that let the kept snapshot go it must have let the restored one go too, and then the number still counts
// (Q-SIG-45710). Unit, microseconds, literals.
func TestR_SIG_041_WhichRefreshEndsAHold(t *testing.T) {
	at := time.Date(2026, 12, 1, 4, 17, 0, 0, time.UTC)
	both, letGo := rootsHold{root: 11, npm: 13}, rootsHold{root: 5, letGo: at}
	for _, c := range []struct {
		name    string
		hold    rootsHold
		version int64
		letGo   bool
		want    bool
	}{
		{"no hold", rootsHold{}, 1, false, true},
		{"a let-go remembered without a held document", rootsHold{letGo: at}, 1, false, true},
		{"below", rootsHold{root: 11}, 10, false, false},
		{"below, and the refresh let the snapshot go", rootsHold{root: 11}, 10, true, false},
		{"at the version", rootsHold{root: 11}, 11, false, true},
		{"above", rootsHold{npm: 11}, 12, false, true},
		{"two versions, the lower one reached", both, 12, false, false},
		{"two versions, both reached", both, 13, false, true},
		{"after a let-go, a higher number of before it", letGo, 10, false, false},
		{"after a let-go, the restored snapshot let go", letGo, 5, true, true},
		{"after a let-go, the restored snapshot let go, below", letGo, 4, true, false},
	} {
		if got := c.hold.reachedBy(c.version, c.letGo); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// TestR_SIG_039_WhatARefreshJournals: a refresh is journaled where a document narrowed, where it let the kept snapshot go, whatever the
// snapshot's number, and where its event lists a version of any role let go. The entry's letGo is the snapshot's alone, its rootVersion the
// newest TUF root's the refresh verified or knew kept. Unit, microseconds, literals.
func TestR_SIG_039_WhatARefreshJournals(t *testing.T) {
	r := shipped.Refreshed{TrustedRoot: []byte("root"), NPMKeys: []byte("keys"), TUFVersion: 7, Root: shipped.Metadata{Version: 15}}
	listed := func(role string) []shipped.LetGo { return []shipped.LetGo{{Role: role, Version: 9}} }
	for _, c := range []struct {
		name             string
		root, npm, letGo bool
		listed           []shipped.LetGo
		want             bool
	}{
		{"nothing taken away", false, false, false, nil, false},
		{"the root narrowed", true, false, false, nil, true},
		{"npm's keys narrowed", false, true, false, nil, true},
		{"the snapshot let go, its number above the refresh's", false, false, true, listed(shipped.RoleSnapshot), true},
		{"the snapshot let go, its number below the refresh's", false, false, true, nil, true},
		{"npm's role let go alone", false, false, false, listed("registry.npmjs.org"), true},
		{"the targets let go alone", false, false, false, listed("targets"), true},
	} {
		got := entryOf(r, 14, c.root, c.npm, c.letGo, c.listed)
		if (got != nil) != c.want {
			t.Errorf("%s: journaled %v, want %v", c.name, got != nil, c.want)
			continue
		}
		if got != nil && (got.LetGo != c.letGo || got.TUFVersion != 7 || got.TrustedRoot.Narrowed != c.root || got.NPMKeys.Narrowed != c.npm) {
			t.Errorf("%s: the entry is %+v", c.name, *got)
		}
		if got != nil && got.RootVersion != 15 {
			t.Errorf("%s: the entry's root is %d, want the one the refresh verified", c.name, got.RootVersion)
		}
	}
	if got := entryOf(r, 16, true, false, false, nil); got.RootVersion != 16 {
		t.Errorf("the entry's root is %d, want the newer one another refresh kept", got.RootVersion)
	}
}

// TestR_SIG_017_WhatAReleaseEndsOfAHold: the migration to a release ends the hold of a document once the version in use reaches the one it
// is held for, each document by itself, or was built after the refresh it is held for, whatever its number. After a refresh that let the kept
// snapshot go only the second ends it; a release built before that lets the restored snapshot go itself leaves the versions, which order from
// there on (Q-SIG-8430, Q-SIG-45710, Q-SIG-55600). Unit, microseconds, literals.
func TestR_SIG_017_WhatAReleaseEndsOfAHold(t *testing.T) {
	at := time.Date(2026, 12, 1, 4, 17, 0, 0, time.UTC)
	before, between, after := at.Add(-time.Hour), at.Add(-time.Minute), at.Add(time.Hour)
	for _, c := range []struct {
		name  string
		hold  rootsHold
		use   rootsInUse
		letGo bool
		want  rootsHold
	}{
		{"older than both", rootsHold{root: 11, npm: 13, at: at}, rootsInUse{version: 10}, false, rootsHold{root: 11, npm: 13, at: at}},
		{"the root's reached", rootsHold{root: 11, npm: 13, at: at}, rootsInUse{version: 12}, false, rootsHold{npm: 13, at: at}},
		{"both reached", rootsHold{root: 11, npm: 13, at: at}, rootsInUse{version: 13}, false, rootsHold{}},
		{"a release built after, below both", rootsHold{root: 11, npm: 13, at: at}, rootsInUse{version: 6, built: after}, false, rootsHold{}},
		{"a release built at that time", rootsHold{root: 11, at: at}, rootsInUse{version: 6, built: at}, false, rootsHold{root: 11, at: at}},
		{"a hold without its time is ended by a number alone", rootsHold{root: 11}, rootsInUse{version: 6, built: after}, false, rootsHold{root: 11}},
		{"let go: a higher number of a release built before", rootsHold{root: 5, at: at, letGo: at}, rootsInUse{version: 10, built: before}, false, rootsHold{root: 5, at: at, letGo: at}},
		{"let go: a higher number of a stored refresh", rootsHold{root: 5, at: at, letGo: at}, rootsInUse{version: 10}, false, rootsHold{root: 5, at: at, letGo: at}},
		{"let go: a release built after", rootsHold{root: 5, at: at, letGo: at}, rootsInUse{version: 6, built: after}, true, rootsHold{}},
		{"let go: a release built after, below the version", rootsHold{root: 5, at: at, letGo: at}, rootsInUse{version: 4, built: after}, false, rootsHold{}},
		{"let go: a release built between it and the refresh held for", rootsHold{root: 7, at: at, letGo: before}, rootsInUse{version: 6, built: between}, false, rootsHold{root: 7, at: at, letGo: before}},
		{"let go: a release built before that let the snapshot go", rootsHold{root: 5, npm: 5, at: at, letGo: at}, rootsInUse{version: 10, built: before}, true, rootsHold{root: 5, npm: 5, at: at}},
		{"the next migration of that release counts its own number (H-5219)", rootsHold{root: 5, npm: 5, at: at}, rootsInUse{version: 10, built: before}, false, rootsHold{}},
		{"a let-go remembered without a held document, a release built before", rootsHold{letGo: at}, rootsInUse{version: 10, built: before}, true, rootsHold{}},
		{"a let-go remembered without a held document, a release built after", rootsHold{letGo: at}, rootsInUse{version: 4, built: after}, false, rootsHold{}},
	} {
		if got := c.hold.afterRelease(c.use, c.letGo); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}
