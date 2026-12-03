package iface_test

import (
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// TestR_BAS_075_TheStatusCarriesEachConnectionsLastHandover: a status without a handover writes "handovers": []; a connection's
// read and each outcome of a failure travel and read back, the store's status as a number or null; a status with more connections
// than the bound, a connection twice or without a name, a state with neither a read nor a failure, an unknown outcome, a status
// outside 100 to 599 and a reason above the bound are refused. A few hundred bytes.
func TestR_BAS_075_TheStatusCarriesEachConnectionsLastHandover(t *testing.T) {
	b, err := iface.Marshal(iface.ReplicaStatus{})
	if err != nil || !strings.Contains(string(b), `"handovers":[]`) {
		t.Fatalf("a status without a handover: %s (%v)", b, err)
	}
	at := time.Date(2026, 12, 3, 9, 30, 0, 0, time.UTC)
	forbidden := 403
	for _, outcome := range iface.HandoverOutcomes() {
		st := iface.ReplicaStatus{Handovers: []iface.HandoverState{
			{Connection: "archive", Failure: &iface.HandoverFailure{Outcome: outcome, At: at, Status: &forbidden, Reason: "the store answered 403"}},
			{Connection: "default", LastRead: &at, Failure: &iface.HandoverFailure{Outcome: outcome, At: at, Reason: "the store could not be reached"}},
		}}
		b, err := iface.Marshal(st)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			`{"connection":"archive","lastRead":null,"failure":{"outcome":"` + string(outcome) + `","at":"2026-12-03T09:30:00Z","status":403,"reason":"the store answered 403"}}`,
			`{"connection":"default","lastRead":"2026-12-03T09:30:00Z","failure":{"outcome":"` + string(outcome) + `","at":"2026-12-03T09:30:00Z","status":null,`,
		} {
			if !strings.Contains(string(b), want) {
				t.Errorf("%s: the status %s lacks %s", outcome, b, want)
			}
		}
		var back iface.ReplicaStatus
		if err := iface.DecodeStrict(strings.NewReader(string(b)), &back); err != nil || back.Validate() != nil || len(back.Handovers) != 2 ||
			*back.Handovers[0].Failure.Status != 403 || back.Handovers[1].Failure.Status != nil || !back.Handovers[1].LastRead.Equal(at) {
			t.Errorf("%s: read back %+v (%v, %v)", outcome, back.Handovers, err, back.Validate())
		}
	}
	read := iface.HandoverState{Connection: "default", LastRead: &at}
	many := make([]iface.HandoverState, iface.MaxStatusHandovers+1)
	for i := range many {
		many[i] = iface.HandoverState{Connection: strings.Repeat("c", i+1), LastRead: &at}
	}
	failing := func(f iface.HandoverFailure) []iface.HandoverState {
		return []iface.HandoverState{{Connection: "default", Failure: &f}}
	}
	status := func(n int) *int { return &n }
	for name, hs := range map[string][]iface.HandoverState{
		"more connections than the bound": many,
		"a connection twice":              {read, read},
		"no connection":                   {{LastRead: &at}},
		"a connection above the bound":    {{Connection: strings.Repeat("c", iface.MaxHandoverConnectionBytes+1), LastRead: &at}},
		"neither a read nor a failure":    {{Connection: "default"}},
		"an unknown outcome":              failing(iface.HandoverFailure{Outcome: "read", At: at}),
		"a status below 100":              failing(iface.HandoverFailure{Outcome: iface.HandoverFallback, At: at, Status: status(0)}),
		"a status above 599":              failing(iface.HandoverFailure{Outcome: iface.HandoverFallback, At: at, Status: status(600)}),
		"a reason above the bound":        failing(iface.HandoverFailure{Outcome: iface.HandoverFallback, At: at, Reason: strings.Repeat("r", iface.MaxHandoverReasonBytes+1)}),
	} {
		if (iface.ReplicaStatus{Handovers: hs}).Validate() == nil {
			t.Errorf("a status with %s is accepted", name)
		}
	}
	if err := (iface.ReplicaStatus{Handovers: many[:iface.MaxStatusHandovers]}).Validate(); err != nil {
		t.Errorf("a status of %d connections is refused: %v", iface.MaxStatusHandovers, err)
	}
}
