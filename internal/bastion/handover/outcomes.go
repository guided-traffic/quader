package handover

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// Outcomes is a replica's account of the handovers per connection since its start (R-BAS-075): the last read whose bytes were
// committed and the last handover that did not end so, which the replica's status carries to the main installation, so that the
// Bastions screen shows what a Bastion reads and not what the main installation can sign. It holds at most
// [iface.MaxStatusHandovers] connections; a new one beyond replaces the one heard of longest ago. The methods of a nil Outcomes do
// nothing.
type Outcomes struct {
	now func() time.Time

	mu sync.Mutex
	by map[string]*connectionOutcome
}

type connectionOutcome struct {
	state iface.HandoverState
	// touched is the time of the last outcome, which decides the connection replaced beyond the bound.
	touched time.Time
}

// NewOutcomes is an empty account on the clock now.
func NewOutcomes(now func() time.Time) *Outcomes {
	return &Outcomes{now: now, by: map[string]*connectionOutcome{}}
}

// Read records a handover of connection whose bytes were read from the store and committed.
func (o *Outcomes) Read(connection string) {
	if o == nil || connection == "" {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	c := o.entry(connection)
	at := c.touched
	c.state.LastRead = &at
}

// Failed records a handover of connection that did not end in a read, with its outcome and its cause: the store's status where the
// cause is an [*Error] of an answer other than 200, and the cause's text, which names neither the link nor a key (the texts of this
// package and of iface), without its package's prefix and cut at [iface.MaxHandoverReasonBytes].
func (o *Outcomes) Failed(connection string, outcome iface.HandoverOutcome, cause error) {
	if o == nil || connection == "" {
		return
	}
	f := &iface.HandoverFailure{Outcome: outcome, Reason: reasonOf(cause)}
	var he *Error
	if errors.As(cause, &he) && he.Status != 0 {
		status := he.Status
		f.Status = &status
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	c := o.entry(connection)
	f.At = c.touched
	c.state.Failure = f
}

// entry is the connection's entry, touched now; a new one beyond the bound replaces the one touched longest ago. The caller holds mu.
func (o *Outcomes) entry(connection string) *connectionOutcome {
	now := o.now().UTC()
	c, ok := o.by[connection]
	if !ok {
		if len(o.by) >= iface.MaxStatusHandovers {
			oldest := ""
			for name, e := range o.by {
				if oldest == "" || e.touched.Before(o.by[oldest].touched) {
					oldest = name
				}
			}
			delete(o.by, oldest)
		}
		c = &connectionOutcome{state: iface.HandoverState{Connection: connection}}
		o.by[connection] = c
	}
	c.touched = now
	return c
}

// States are the connections' states ordered by connection, empty for none.
func (o *Outcomes) States() []iface.HandoverState {
	if o == nil {
		return []iface.HandoverState{}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	out := make([]iface.HandoverState, 0, len(o.by))
	for _, c := range o.by {
		s := c.state
		if s.LastRead != nil {
			at := *s.LastRead
			s.LastRead = &at
		}
		if s.Failure != nil {
			f := *s.Failure
			s.Failure = &f
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Connection < out[j].Connection })
	return out
}

// reasonOf is the text of a failure's reason, without the prefixes of the interface's refusal of a handover value and of this
// package's errors.
func reasonOf(cause error) string {
	if cause == nil {
		return "unknown"
	}
	text := cause.Error()
	text = strings.TrimPrefix(text, iface.ErrHandover.Error()+": ")
	text = strings.TrimPrefix(text, "handover: ")
	if len(text) <= iface.MaxHandoverReasonBytes {
		return text
	}
	cut := iface.MaxHandoverReasonBytes - len("…")
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "…"
}
