package proxy

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/limits"
)

// The part of the fetch slots one caller holds (repositories-and-proxy.md R-REPO-040, Q-REPO-38290 to Q-REPO-38330): the client fetches a
// caller leads hold at most proxy.max_caller_fetch_percent of the fetches a repository runs at its upstream on the replica, and of the
// replica's slots. A background fetch and the installation's own reads count on nobody.
//
//	a slot is free ── the caller's part is held ──▶ waits: pre-empts nothing, holds no background fetch back
//	                                                  ├─ a fetch of the caller ends ──▶ takes its slot
//	                                                  ├─ another caller waits for the same file ──▶ 503 at once, the other fetches it
//	                                                  └─ proxy.queue_timeout_seconds ──▶ 503

// callerRepo is a caller at a repository.
type callerRepo struct {
	caller string
	repo   int64
}

// What was short when a fetch got no slot, the label bound of quader_remote_fetch_slot_refusals_total.
const (
	boundReplica    = "replica"
	boundRepository = "repository" // its share, or its queries' part of it
	boundCaller     = "caller"     // the caller's part alone: a slot was free
)

// callerPart is the most of limit one caller's fetches hold, at least 1: 48 of 64 and 192 of 256 with the default.
func (s *slots) callerPart(limit int) int {
	if s.callerPercent < 1 || s.callerPercent > 99 {
		return limit
	}
	return max(1, limit*s.callerPercent/100)
}

// callerShort says which part of its caller's a finds held, nil for none. A part as large as the limit it is taken of bounds nothing the
// limit does not. The caller holds mu.
func (s *slots) callerShort(a slotAsk) *slotRefusal {
	if a.caller == "" {
		return nil
	}
	for _, p := range []struct {
		held, of int
		replica  bool
	}{
		{s.callerRepo[callerRepo{a.caller, a.repo}], s.repoLimit(a.budget), false},
		{s.callers[a.caller], s.max, true},
	} {
		if part := s.callerPart(p.of); part < p.of && p.held >= part {
			return &slotRefusal{bound: boundCaller, own: true, held: p.held, most: part, of: p.of, replica: p.replica}
		}
	}
	return nil
}

// roomFor reports whether the caller of a may take one more slot; whether one is free it does not say.
func (s *slots) roomFor(a slotAsk) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.callerShort(a) == nil
}

// errCallerSlots is what a refusal for the caller's part is ([errors.Is]).
var errCallerSlots = errors.New("proxy: the caller's fetches hold its part of the fetch slots")

// slotRefusal is what kept a fetch from a slot, and the cause of the queue's 503.
type slotRefusal struct {
	bound string
	// own says that the fetch waited for a share of its own, whatever else was short.
	own bool
	// held of the most the bound allows were held. For the caller's part, of is the limit it is a part of, the replica's or the
	// repository's.
	held, most, of int
	replica        bool
	// yielded: the fetch gave up at once, since another caller waited for its file.
	yielded bool
}

func (r *slotRefusal) Error() string {
	return "proxy: no fetch slot: " + strconv.Itoa(r.held) + " of " + strconv.Itoa(r.most) + " held (" + r.bound + ")"
}

// Is implements errors.Is.
func (r *slotRefusal) Is(target error) bool {
	return target == errCallerSlots && r.bound == boundCaller
}

// answer is the 503 of a fetch that got no slot.
func (r *slotRefusal) answer(a slotAsk, timeout time.Duration) error {
	detail, after := "All upstream fetch slots stayed busy; retry shortly.", 5*time.Second
	if r.bound == boundCaller {
		detail = "Your requests already hold your share of the fetches " + a.name + " runs at its upstream at a time on this replica"
		if r.replica {
			detail = "Your requests already hold your share of the fetches from upstreams this replica runs at a time"
		}
		detail += " (" + strconv.Itoa(r.held) + " of " + strconv.Itoa(r.of) + ")"
		switch {
		case r.yielded:
			after = time.Second
			detail += ", and another caller is waiting for the same file, which is fetched for them. Retry in a moment."
		case timeout >= time.Second:
			detail += ", and none came free within " + strconv.Itoa(int(timeout.Seconds())) + " s."
		default:
			detail += "."
		}
		if !r.yielded {
			detail += " Retry shortly; an administrator can raise proxy.max_caller_fetch_percent."
		}
	}
	return errs.E(errs.Unavailable, errs.CodeFetchQueueTimeout, detail, errs.WithRetryAfter(after), errs.WithCause(r))
}

// ownShare reports whether err refuses a fetch because its caller's other requests hold a share of the caller's own: of the spool
// (storage.md R-STOR-004), of the staged fills (R-STOR-118) or of the fetch slots. Such a refusal is no answer for another caller.
func ownShare(err error) bool {
	return errors.Is(err, blob.ErrSpoolShare) || errors.Is(err, errStagedShare) || errors.Is(err, errCallerSlots)
}

// isBudget reports a refusal of step 9a (R-LIM-022): the caller's download limit, or the remote's ceiling of the caller's class, has no
// room. It is no answer for another caller either.
func isBudget(err error) bool {
	var be *limits.BudgetError
	return errors.As(err, &be)
}

// contest tells the request that fetches for others that one of them is another caller's. A nil contest tells nothing.
type contest struct {
	caller string // whose request fetches
	once   sync.Once
	other  chan struct{}
}

func newContest(caller string) *contest { return &contest{caller: caller, other: make(chan struct{})} }

// join notes that a client's request of caller waits for the fetch.
func (c *contest) join(caller string) {
	if c != nil && caller != c.caller {
		c.once.Do(func() { close(c.other) })
	}
}

// others closes when another caller's request waits; nil never does.
func (c *contest) others() <-chan struct{} {
	if c == nil {
		return nil
	}
	return c.other
}

// answers says that err, the leader's refusal for its caller's part, answers a request of caller that waited for the fetch too: the
// leader's caller has waited for the same part for as long. Any other request, and every one after a leader gave way, asks for itself.
func (c *contest) answers(err error, caller string) bool {
	var r *slotRefusal
	return c != nil && errors.As(err, &r) && r.bound == boundCaller && !r.yielded && caller == c.caller
}

// clientSlot takes the slot of a client's fetch from rem and observes its wait. A refusal of the queue is counted by what was short, and
// logged once a minute for each.
func (e *Engine) clientSlot(ctx context.Context, rem Remote, a slotAsk) (*slotHold, error) {
	a = a.at(rem)
	hold, wait, err := e.slots.acquireFor(ctx, a, e.o.Config.QueueTimeout())
	e.m.queueWait.WithLabelValues(a.name).Observe(wait.Seconds())
	var r *slotRefusal
	if errors.As(err, &r) {
		e.m.slotRefusals.WithLabelValues(a.name, r.bound).Inc()
		if e.throttle("fetch_slots\x00"+r.bound, time.Minute) {
			e.log.Warn("a fetch from an upstream found no free fetch slot", "repo", a.name, "bound", r.bound, "caller", a.caller,
				"held", r.held, "most", r.most)
		}
	}
	return hold, err
}

// at names the remote a slot is asked for.
func (a slotAsk) at(rem Remote) slotAsk {
	a.repo, a.budget, a.name = rem.id, rem.Settings.Limits.MaxConcurrentFetches, rem.Repo.Name.String()
	return a
}

// mayTakeOver says that a client's request could fetch what a background fetch brings: one whose caller's part is held waits for that fetch
// instead of cancelling it for a fetch of its own that finds no slot, or no room for a part on its caller's share of the spool (R-REPO-078
// rule 1). How large the file is only the background fetch's replica knows.
func (e *Engine) mayTakeOver(rq Request) bool {
	return !rq.background() && e.slots.roomFor(slotAsk{caller: rq.Caller.SpoolKey}.at(rq.Remote)) &&
		(rq.Kind != Artifact || e.o.Stager == nil || e.o.Spool.PartFits(e.o.Stager.PartSize(), rq.Caller.SpoolKey))
}
