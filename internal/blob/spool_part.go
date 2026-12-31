package blob

import (
	"slices"
	"sync"
)

// PartHold is the part of a staged fill the spool holds at a time (storage.md R-STOR-118), on the share of the caller that fetches it
// (R-STOR-004): from the start of the fill to its end, so that no part is refused in the middle of a file. The budget is taken by each
// part's bytes while they lie there ([Spool.IngestSegment], which counts them on nobody). A nil hold holds nothing.
type PartHold struct {
	spool  *Spool
	n      int64
	caller string
	once   sync.Once
}

// HoldPart counts a part of n bytes on the share of caller, or fails with [ErrSpoolShare] where the caller's other bodies leave no room
// for it, having taken back the windows the caller reads as for a body ([Spool.reserve]). It is nil for nobody's fill and for a part that
// stays in memory.
func (s *Spool) HoldPart(n int64, caller string) (*PartHold, error) {
	if s == nil || caller == "" || n <= s.memThreshold {
		return nil, nil //nolint:nilnil // a nil hold holds nothing
	}
	for {
		no := s.chargeOrWhy(n, caller)
		if no == nil {
			return &PartHold{spool: s, n: n, caller: caller}, nil
		}
		if !s.yield(no, caller) {
			s.metrics.reject(no.reason)
			return nil, no.err
		}
	}
}

// PartFits says whether [Spool.HoldPart] would find room for the part, and changes nothing: the windows that would give way to it count as
// room. What another body of caller takes until then it does not know.
func (s *Spool) PartFits(n int64, caller string) bool {
	if s == nil || caller == "" || n <= s.memThreshold {
		return true
	}
	s.mu.Lock()
	short, windows := int64(0), slices.Clone(s.windows)
	if s.beyondShare(n, caller, 0) {
		held := s.byCaller[caller]
		short = min(held, held+n-s.share)
	}
	s.mu.Unlock()
	for _, w := range windows { // the lock is not held while a window is called ([Spool.yield])
		if short > 0 && w.yields(true, caller) {
			short -= w.room
		}
	}
	return short <= 0
}

// KeepPart is [Spool.HoldPart] of a fill that has begun and refuses nothing: the body of unknown length that turned out longer than its
// first part, whose bytes the caller left ([Spooled.LeaveShare]).
func (s *Spool) KeepPart(n int64, caller string) *PartHold {
	if s == nil || caller == "" || n <= s.memThreshold {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byCaller[caller] += n
	return &PartHold{spool: s, n: n, caller: caller}
}

// Bytes is what the hold counts on its caller.
func (h *PartHold) Bytes() int64 {
	if h == nil {
		return 0
	}
	return h.n
}

// Release gives the part back to its caller's share. It is safe to call more than once and on nil.
func (h *PartHold) Release() {
	if h != nil {
		h.once.Do(func() { h.spool.discharge(h.n, h.caller) })
	}
}

// LeaveShare gives the body back to its caller's share before it is closed: a [PartHold] counts it from now on.
func (s *Spooled) LeaveShare() {
	if s.spool != nil && !s.closed {
		s.spool.discharge(s.reserved, s.caller)
		s.caller = ""
	}
}
