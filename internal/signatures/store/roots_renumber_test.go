package store

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
)

// TestR_SIG_041_AReleaseBuiltAfterTheHeldRefreshEndsTheHoldWhateverItsNumber: the refresh a restore holds the documents for ran before the
// release was built, so the release's documents are the newer ones also where the update repository numbers anew. A replay that meets the
// release in use sets no hold, and the upgrade to it ends one. A release built before that refresh ends nothing, nor does one built later
// while stored documents of a higher version stay in use (Q-SIG-55600). Unit, no I/O.
func TestR_SIG_041_AReleaseBuiltAfterTheHeldRefreshEndsTheHoldWhateverItsNumber(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	e := TrustRootEntry{
		TUFVersion: 110, RootVersion: 9,
		TrustedRoot: TrustRootFile{Narrowed: true, SHA256: "new"}, NPMKeys: TrustRootFile{Narrowed: true, SHA256: "new"},
	}
	restored := rootsInUse{root: "old", npm: "old", version: 100, rootVersion: 9, verified: true}
	release := func(built time.Time) rootsInUse {
		return rootsInUse{root: "rel", npm: "rel", version: 6, built: built, rootVersion: 10, verified: true}
	}
	later, earlier := release(at.Add(24*time.Hour)), release(at.Add(-24*time.Hour))

	if r := decideRoots(e, at, later, rootsHold{}); r.root != journal.AlreadyInEffect || r.hold.active() {
		t.Fatalf("the replay over a release built later: %+v, want no hold", r)
	}
	held := decideRoots(e, at, restored, rootsHold{}).hold
	if !held.active() {
		t.Fatal("the replay over the restored documents sets no hold")
	}
	for _, letGo := range []bool{false, true} {
		if left := held.afterRelease(later, letGo); left.active() {
			t.Errorf("letGo %v: a release built after the refresh leaves the hold %+v", letGo, left)
		}
		if left := held.afterRelease(earlier, letGo); !left.active() {
			t.Errorf("letGo %v: a release built before the refresh ends the hold", letGo)
		}
	}
	rel := shipped.Release()
	rel.BuiltAt = at.Add(24 * time.Hour)
	stored := map[string]StoredRoot{shipped.TargetTrustedRoot: {Document: []byte("old"), TUFVersion: rel.TUFVersion + 1}}
	held.root, held.npm = rel.TUFVersion+2, rel.TUFVersion+2
	if left := held.afterRelease(usedRoots(stored, rel), false); left != held {
		t.Errorf("a release built after the refresh whose documents are not in use leaves the hold %+v, was %+v", left, held)
	}
	if left := held.afterRelease(usedRoots(nil, rel), false); left.active() {
		t.Errorf("the same release with its documents in use leaves the hold %+v", left)
	}
	// The refresh after the upgrade is held to the release's number alone.
	if left := held.afterRelease(later, true); !left.reachedBy(7, false) {
		t.Errorf("the refresh at the next number is refused as a step back behind %d", left.version())
	}
}
