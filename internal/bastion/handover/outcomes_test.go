package handover

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// TestR_BAS_075_TheAccountOfTheConnections: the account keeps a connection's last read beside its last failure, takes the store's
// status from an answer other than 200 and none from another cause, leaves out the prefixes of this package and of the interface,
// cuts a long reason at the bound on a character, holds at most MaxStatusHandovers connections by replacing the one heard of longest
// ago, records nothing without a connection, and does nothing as nil. No data.
func TestR_BAS_075_TheAccountOfTheConnections(t *testing.T) {
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	o := NewOutcomes(func() time.Time { return now })
	o.Read("default")
	now = now.Add(time.Minute)
	o.Failed("default", iface.HandoverFallback, failure(CauseStore, "the store answered 503", nil).withStatus(503))
	got := o.States()
	if len(got) != 1 || !got[0].LastRead.Equal(now.Add(-time.Minute)) || got[0].Failure == nil || *got[0].Failure.Status != 503 ||
		got[0].Failure.Reason != "the store answered 503" || !got[0].Failure.At.Equal(now) {
		t.Fatalf("a read and a 503: %+v %+v", got, got[0].Failure)
	}
	o.Failed("default", iface.HandoverFallback, fmt.Errorf("%w: the link expired at 2026-12-03T08:59:00Z", iface.ErrHandover))
	if f := o.States()[0].Failure; f.Status != nil || f.Reason != "the link expired at 2026-12-03T08:59:00Z" {
		t.Fatalf("a refused value: %+v", f)
	}
	o.Failed("default", iface.HandoverRefused, nil)
	if f := o.States()[0].Failure; f.Reason != "unknown" || f.Outcome != iface.HandoverRefused {
		t.Fatalf("no cause: %+v", f)
	}
	long := errors.New(strings.Repeat("ü", iface.MaxHandoverReasonBytes))
	o.Failed("default", iface.HandoverContinued, long)
	if r := o.States()[0].Failure.Reason; len(r) > iface.MaxHandoverReasonBytes || !strings.HasSuffix(r, "ü…") {
		t.Fatalf("a long reason: %d bytes, ends %q", len(r), r[len(r)-8:])
	}
	o.Read("")
	o.Failed("", iface.HandoverFallback, errors.New("no connection"))
	if len(o.States()) != 1 {
		t.Fatalf("a handover without a connection was recorded: %+v", o.States())
	}
	for i := range iface.MaxStatusHandovers {
		now = now.Add(time.Second)
		o.Read(fmt.Sprintf("c%02d", i))
	}
	states := o.States()
	if len(states) != iface.MaxStatusHandovers || states[0].Connection != "c00" || states[len(states)-1].Connection != "c15" {
		t.Fatalf("beyond the bound: %d states, %s to %s", len(states), states[0].Connection, states[len(states)-1].Connection)
	}
	if err := (iface.ReplicaStatus{Handovers: states}).Validate(); err != nil {
		t.Fatal(err)
	}
	var none *Outcomes
	none.Read("default")
	none.Failed("default", iface.HandoverFallback, nil)
	if s := none.States(); s == nil || len(s) != 0 {
		t.Fatalf("a nil account: %+v", s)
	}
	if (*Client)(nil).Outcomes() != nil {
		t.Fatal("no client has an account")
	}
}

func (e *Error) withStatus(s int) *Error { e.Status = s; return e }
