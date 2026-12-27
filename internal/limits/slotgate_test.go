package limits

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_LIM_024_OneSubjectsTransfersHoldAtMostHalfOfAnEndpointsRequestSlots: a subject whose figure, or whose lack of one, is above
// half of the endpoint's request slots gets half of them on the replica; the other callers, the subject on another endpoint and a
// transfer after one that ended go on, and audit records what it would have refused.
func TestR_LIM_024_OneSubjectsTransfersHoldAtMostHalfOfAnEndpointsRequestSlots(t *testing.T) {
	const slots, half = 8, 4
	const one, other = "198.51.100.9", "198.51.100.10"
	ctx := context.Background()
	admit := func(e *Engine, c *Charge) error { return e.Admit(ctx, c) }
	fetch := func(e *Engine, c *Charge) error { return e.MayFetch(ctx, c, 5, true) }
	for _, tc := range []struct {
		name   string
		figure int64 // parallelTransfers, 0 for none
		start  func(*Engine, *Charge) error
	}{
		{"a stored file, a figure above the endpoint's slots", 1000, admit},
		{"a stored file, no figure", 0, admit},
		{"a file from the upstream, a figure above the endpoint's slots", 1000, fetch},
		{"a file from the upstream, no figure", 0, fetch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, ModeEnforce, Figures{ParallelTransfers: tc.figure})
			gate := NewSlotGate(slots)
			begin := func(addr string, g *SlotGate) *Charge {
				c := r.e.Begin(anonCaller(addr), qname.Repo{})
				c.SetSlotGate(g)
				return c
			}
			var held []*Charge
			for i := range half {
				c := begin(one, gate)
				if err := tc.start(r.e, c); err != nil {
					t.Fatalf("transfer %d of %d: %v", i+1, half, err)
				}
				if err := r.e.Admit(ctx, c); err != nil { // the serving after step 9a is the same transfer
					t.Fatalf("the admission of transfer %d: %v", i+1, err)
				}
				held = append(held, c)
			}
			err := tc.start(r.e, begin(one, gate))
			if codeOf(err) != CodeTooManyParallelTransfers {
				t.Fatalf("a transfer beyond half of the slots: %v, want %s", err, CodeTooManyParallelTransfers)
			}
			if e, _ := errs.As(err); e.Extensions["limit"] != int64(half) {
				t.Fatalf("the refusal names the limit %v, want the %d the subject may hold", e.Extensions["limit"], half)
			}
			if err := tc.start(r.e, begin(other, gate)); err != nil {
				t.Fatalf("another subject: %v", err)
			}
			if err := tc.start(r.e, begin(one, NewSlotGate(slots))); err != nil {
				t.Fatalf("the subject on another endpoint: %v", err)
			}
			r.e.Finish(held[0])
			r.e.Finish(held[0]) // a second end gives nothing back
			if err := tc.start(r.e, begin(one, gate)); err != nil {
				t.Fatalf("after one ended: %v", err)
			}
			if err := tc.start(r.e, begin(one, gate)); codeOf(err) != CodeTooManyParallelTransfers {
				t.Fatalf("one ended transfer made room for two: %v", err)
			}
			late := held[0]
			if err := r.e.Admit(ctx, late); err != nil || late.slot != "" {
				t.Fatalf("a request that has ended holds a slot (%q, %v)", late.slot, err)
			}
		})
	}

	t.Run("a transfer beyond the share waits until one ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			r := newRig(t, ModeEnforce, Figures{ParallelTransfers: 1000})
			r.e.o.ParallelWait = 10 * time.Second
			gate := NewSlotGate(slots)
			var held []*Charge
			for range half {
				c := r.e.Begin(anonCaller(one), qname.Repo{})
				c.SetSlotGate(gate)
				if err := r.e.Admit(ctx, c); err != nil {
					t.Fatal(err)
				}
				held = append(held, c)
			}
			waited := make(chan error, 1)
			go func() {
				c := r.e.Begin(anonCaller(one), qname.Repo{})
				c.SetSlotGate(gate)
				waited <- r.e.Admit(ctx, c)
			}()
			synctest.Wait()
			if gate.Waiting() != 1 {
				t.Fatalf("%d wait, want 1", gate.Waiting())
			}
			r.e.Finish(held[0])
			if err := <-waited; err != nil {
				t.Fatalf("the transfer that waited: %v", err)
			}
			if gate.Waiting() != 0 {
				t.Fatalf("%d still wait", gate.Waiting())
			}
		})
	})

	t.Run("audit refuses nothing and records it", func(t *testing.T) {
		r := newRig(t, ModeAudit, Figures{})
		gate := NewSlotGate(slots)
		var cs []*Charge
		for i := range half + 1 {
			c := r.e.Begin(anonCaller(one), qname.Repo{})
			c.SetSlotGate(gate)
			if err := r.e.Admit(ctx, c); err != nil {
				t.Fatal(err)
			}
			want := "admitted"
			if i == half {
				want = "would_limit:parallelTransfers"
			}
			if got := c.Outcome(); got != want {
				t.Fatalf("transfer %d: %q, want %q", i+1, got, want)
			}
			cs = append(cs, c)
		}
		for _, c := range cs {
			r.e.Finish(c)
		}
		if len(gate.transfers) != 0 {
			t.Fatalf("the gate still counts %v", gate.transfers)
		}
	})
}
