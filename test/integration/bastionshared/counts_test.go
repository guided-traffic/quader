//go:build integration

package bastionshared

import (
	"net/netip"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/budget"
	"github.com/guided-traffic/quader/internal/bastion/guard"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/settings"
)

// TestR_BAS_037_TheReplicasCountTheBlocksAndTheLimitedTogether: with Valkey a replica that never met an address counts the block
// another one set, as a replica does that came after a rollout; an address blocked for two reasons counts once until the later end, a
// caller refused at both replicas once, and an ended block and a refusal older than five minutes leave the count. With the restricted
// user of the stack; three addresses.
func TestR_BAS_037_TheReplicasCountTheBlocksAndTheLimitedTogether(t *testing.T) {
	s := newSetup(t)
	a, b := s.pair(t)
	expect := func(when string, blocked, limited int64) {
		t.Helper()
		b.st.Counts.Refresh(ctx)
		gotB, gotL := b.st.Counts.Now()
		if gotB == nil || gotL == nil {
			t.Fatalf("%s: not counted (%v, %v)", when, gotB, gotL)
		}
		if *gotB != blocked || *gotL != limited {
			t.Fatalf("%s: %d blocked and %d limited, want %d and %d", when, *gotB, *gotL, blocked, limited)
		}
	}
	expect("at the start", 0, 0)
	both, short := address(), address()
	for _, err := range []error{
		a.st.Blocks.Set(ctx, both, 10*time.Minute, 1), a.st.Timeouts.Set(ctx, both, 40*time.Minute, 0), a.st.Blocks.Set(ctx, both, 10*time.Minute, 1),
		a.st.Blocks.Set(ctx, short, 10*time.Minute, 1),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	expect("two addresses, one for two reasons", 2, 0)
	s.clk.advance(11 * time.Minute)
	expect("after the blocks of ten minutes", 1, 0)

	// The budget's block of a third address, refused at both replicas.
	one := int64(1)
	c := settings.Builtin()
	c.Revision = 2
	for id := range c.Limits.Place.Rules {
		c.Limits.Place.Rules[id] = iface.Figures{RefusedPerHour: &one}
	}
	applied, err := settings.FromConfiguration(c, settings.SourceMain)
	if err != nil {
		t.Fatal(err)
	}
	addr := netip.MustParseAddr(address())
	subject := budget.SubjectOf(applied.Place, iface.Subject{}, true, addr, guard.AddressKey(addr))
	for _, r := range []*replica{a, a, b} {
		budget.New(budget.Options{Limiter: r.st.Limiter, Counters: r.st.Budget, Counts: r.st.Counts, Metrics: r.m, MaxInFlight: 1024, Now: s.clk.now}).
			Charge(applied, subject, "web/npm-all").Refused(ctx)
	}
	expect("a caller refused at both replicas", 2, 1)
	s.clk.advance(6 * time.Minute)
	expect("six minutes later", 2, 0)
	s.clk.advance(30 * time.Minute)
	expect("after every block", 0, 0)
}
