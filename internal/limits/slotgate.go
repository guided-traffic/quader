package limits

import (
	"sync"
	"sync/atomic"
)

// WaitingShare is the share of an endpoint's request slots that downloads waiting for a parallel slot may hold on a replica:
// one in WaitingShare (R-LIM-024, Q-LIM-60, F-163). A waiting download keeps the request slot of step 4 of the chain
// (server.max_in_flight, or the endpoint's own) for up to limits.parallel.wait; without a bound, a burst of callers at their
// parallelTransfers figure fills the slots with requests that only wait, and the replica sheds every new request, another
// caller's too. Three quarters of the slots stay for requests that are served.
const WaitingShare = 4

// SubjectShare is the share of an endpoint's request slots that the transfers of one subject may hold on a replica: one in
// SubjectShare (R-LIM-024, Q-LIM-17250). A subject's parallelTransfers counts the cluster's transfers and knows no endpoint, so a
// figure near an endpoint's slots would leave the endpoint's other callers none.
const SubjectShare = 2

// SlotGate holds the shares of the request slots of one endpoint of a replica: the downloads that wait for a parallel slot, and
// the transfers of each subject. The zero value admits nothing; a nil gate admits everything.
type SlotGate struct {
	waitMax int64
	waiting atomic.Int64

	subjectMax int64
	mu         sync.Mutex
	transfers  map[string]int64 // by Subject.String(); a subject without a transfer has no entry
}

// NewSlotGate returns the gate of an endpoint with slots request slots: at most slots ÷ WaitingShare waiting downloads and
// slots ÷ SubjectShare transfers of one subject, each at least one.
func NewSlotGate(slots int) *SlotGate {
	return &SlotGate{
		waitMax: max(1, int64(slots)/WaitingShare), subjectMax: max(1, int64(slots)/SubjectShare), transfers: map[string]int64{},
	}
}

// Waiting is the downloads that wait now.
func (g *SlotGate) Waiting() int64 { return g.waiting.Load() }

// enter takes a place to wait; false when the gate's share is held.
func (g *SlotGate) enter() bool {
	if g == nil {
		return true
	}
	if g.waiting.Add(1) > g.waitMax {
		g.waiting.Add(-1)
		return false
	}
	return true
}

// leave gives the place back.
func (g *SlotGate) leave() {
	if g != nil {
		g.waiting.Add(-1)
	}
}

// take counts a transfer of a subject and reports whether it is within the subject's share. One beyond the share is counted only
// with keep (audit, which refuses nothing).
func (g *SlotGate) take(subject string, keep bool) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	fits := g.transfers[subject] < g.subjectMax
	if fits || keep {
		g.transfers[subject]++
	}
	return fits
}

// give ends a transfer take counted.
func (g *SlotGate) give(subject string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.transfers[subject]--; g.transfers[subject] <= 0 {
		delete(g.transfers, subject)
	}
}
