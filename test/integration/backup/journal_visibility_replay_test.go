//go:build integration

package backup

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/visibility"
)

// TestR_AUTHZ_036_ANarrowedVisibilitySettingStaysNarrowAfterARestore: a default level lowered and a level restricted after t are so
// again after the replay (Q-AUTHZ-9160); a raised default and a lifted restriction are not journaled and do not come back. What one
// entry makes of the settings is the table of internal/visibility.
func TestR_AUTHZ_036_ANarrowedVisibilitySettingStaysNarrowAfterARestore(t *testing.T) {
	tw := newTwin(t)
	src := tw.open(tw.src)
	ctx := context.Background()
	src.exec("UPDATE visibility_settings SET default_level = 'internal', restricted_levels = '{}'")
	src.close()
	tw.snapshot() // t

	src = tw.open(tw.src)
	svc := visibility.New(visibility.Options{DB: src.db, Recorder: src.rec})
	set := func(p visibility.Patch) {
		t.Helper()
		if _, err := svc.Update(ctx, visibility.Caller{Actor: producerAdmin.Actor}, errs.AnyRevision, p); err != nil {
			t.Fatal(err)
		}
	}
	level := func(s string) *string { return &s }
	set(visibility.Patch{RestrictedLevels: &[]string{visibility.Public}})
	set(visibility.Patch{DefaultLevel: level(visibility.Private)})
	set(visibility.Patch{DefaultLevel: level(visibility.Internal)}) // widens: no entry
	set(visibility.Patch{RestrictedLevels: &[]string{}})            // widens: no entry
	store := newMemStore()
	if n := src.ship(store); n != 2 {
		t.Fatalf("%d journal objects shipped, want the restriction and the lowering", n)
	}
	src.close()

	rst := tw.open(tw.restored)
	state := func() string {
		return rst.text("SELECT default_level || ' ' || restricted_levels::text FROM visibility_settings")
	}
	version := rst.number("SELECT version FROM visibility_settings")
	if got := state(); got != "internal {}" {
		t.Fatalf("the copy at t: %s", got)
	}
	sum, out := rst.replay(store, tw.copied, rst.changes)
	if got := state(); got != "private {public}" || sum.Counts[journal.Applied] != 2 {
		t.Errorf("after the replay: %s, counts %v; want private {public}, both applied\n%s", got, sum.Counts, out)
	}
	if got := rst.number("SELECT version FROM visibility_settings"); got != version+2 {
		t.Errorf("the version moved from %d to %d, want one step for each entry", version, got)
	}
	if again, _ := rst.replay(store, tw.copied, rst.changes); again.Counts[journal.Applied] != 0 || again.Counts[journal.AlreadyInEffect] != 2 {
		t.Errorf("second replay: %v, want both already in effect", again.Counts)
	}
}
