package backup

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/panics"
)

// panickingBeat is a run store whose heartbeat panics.
type panickingBeat struct{ RunStore }

func (panickingBeat) Heartbeat(context.Context, string, State, Progress, *time.Time, bool, time.Duration) error {
	panic("a defect of the heartbeat")
}

func (panickingBeat) SetState(context.Context, string, State, State, string) error { return nil }

// R-ARCH-028, R-BAK-013: a panic in a run's heartbeat ends the run, with the panic as its cause: no heartbeat renews its lease any more.
// The handle can still be moved and stopped. Unit tier, 0.01 s, no data.
func TestR_ARCH_028_APanicInTheHeartbeatEndsTheRun(t *testing.T) {
	h, ctx := StartHandle(t.Context(), panickingBeat{}, Run{ID: "r", State: StateCopying},
		Timing{Lease: time.Second, Heartbeat: time.Millisecond, Stall: time.Minute, Finalize: time.Millisecond}, nil)
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the run goes on without a heartbeat")
	}
	var p *panics.Error
	if !errors.As(context.Cause(ctx), &p) {
		t.Fatalf("cause = %v, want the contained panic", context.Cause(ctx))
	}
	ended := make(chan error, 1)
	go func() {
		err := h.Transition(context.Background(), StateFinalizing, "")
		h.Stop()
		ended <- err
	}()
	select {
	case err := <-ended:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the handle is still held by the heartbeat that ended")
	}
}
