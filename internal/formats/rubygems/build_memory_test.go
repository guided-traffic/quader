package rubygems

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/workmem"
)

// freeMeter is a meter of work no guard counts.
func freeMeter() *workmem.Meter { return workmem.NewMeter(context.Background(), buildChargeStep) }

// manyGems is an upstream's versions of n gems with five versions each.
func manyGems(n int) string {
	var b strings.Builder
	b.WriteString(upHeader)
	for i := range n {
		fmt.Fprintf(&b, "gem-%04d 1.0.0,1.1.0,1.2.0,2.0.0.rc1,2.0.0 %s\n", i, upMD5)
	}
	return b.String()
}

// TestR_GEMS_020_ABuildChargesWhatItHolds: a run charges the lines and names it holds to the replica's memory and gives all of it back at its
// end. A run without room, from its first charge to its last, ends with the guard's refusal, is not recorded as a failed build, and
// leaves the last build served. 2,000 gems of five versions, some 130 KB of text; milliseconds a run.
func TestR_GEMS_020_ABuildChargesWhatItHolds(t *testing.T) {
	fx := newBuildFixture(t, nil)
	fx.publish("acme", "1.0.0")
	fx.upstream(manyGems(2))
	b := fx.run()
	fx.upstream(manyGems(2_000))

	run := func(l *formattest.WorkLedger, whole bool) error {
		return RunIndex(l.In(t.Context()), fx.t, fx, bvID, whole, fx.now)
	}
	l := &formattest.WorkLedger{}
	for grants := 0; ; grants++ {
		l = &formattest.WorkLedger{Refuse: true, Grants: grants}
		err := run(l, true)
		if l.Held != 0 {
			t.Errorf("after %d charges: %d of %d bytes were not given back", grants, l.Held, l.Charged)
		}
		if err == nil {
			break
		}
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy {
			t.Fatalf("after %d charges: %v", grants, err)
		}
		now, _, _ := fx.t.Build(t.Context(), bvID)
		if now.Files[rows.BuildVersions] != b.Files[rows.BuildVersions] || now.Failed != "" {
			t.Fatalf("after %d charges: the last build is gone, or recorded as failed: %+v", grants, now)
		}
	}
	// 10,000 entries of at least 64 bytes each are held at once.
	if l.Asked < 2 || l.Charged < 10_000*64 {
		t.Errorf("a whole run charged %d bytes in %d steps", l.Charged, l.Asked)
	}
	next := &formattest.WorkLedger{}
	fx.publish("acme", "1.1.0")
	if err := run(next, false); err != nil || next.Held != 0 || next.Charged < 10_000*64 {
		t.Errorf("a run that appends charged %d bytes and left %d: %v", next.Charged, next.Held, err)
	}
}

// TestR_GEMS_020_ABuildChargesAMembersFilesBeforeItReadsThem (Q-GEMS-38490): a run without room for a member's files does not read them, and
// a request that reads them to compare them charges them until it ends. One file; microseconds.
func TestR_GEMS_020_ABuildChargesAMembersFilesBeforeItReadsThem(t *testing.T) {
	fx := newBuildFixture(t, nil)
	fx.publish("acme", "1.0.0")
	fx.t.listings.Store(0)
	l := &formattest.WorkLedger{Refuse: true}
	err := RunIndex(l.In(t.Context()), fx.t, fx, bvID, false, fx.now)
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy || fx.t.listings.Load() != 0 {
		t.Errorf("without room: %v after %d reads of the files", err, fx.t.listings.Load())
	}
	l = &formattest.WorkLedger{}
	if _, err := readStates(l.In(t.Context()), fx.t, BuildRepoOf(&formats.Request{Repo: &fx.repo}).Members, nil); err != nil || l.Held < buildListedCost {
		t.Errorf("a request holds %d bytes, %v", l.Held, err)
	}
}
