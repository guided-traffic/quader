package blob

import (
	"context"
	"errors"
	"math"
	"time"
)

// Leader is the reader the writer of a led window waits for, its owner's ([Spool.LedWindow]): it reads as every other reader does, and
// says with [Leader.Took] how far it is.
//
//	                low        place                      arrived
//	taken by it ────┼───────────┼──────────────────────────┤ the writer waits while place is low and the ring is full
//	                └─ replaced as the body goes on
//
// The wait ends when the leader has taken more, when it lets go ([Leader.LetGo], its Release included), with the context of the fetch,
// which lets it go, and with the window. No other reader makes the writer wait. While it leads, the room of the window is taken for no
// other body ([Spool.yield]); it was given within the owner's part of the spool ([Spool.part]). Afterwards the window is as any other.
type Leader struct{ *Window }

// lead is the leader of a window as the writer sees it; the window's mu guards it. A nil lead is an ordinary window's.
type lead struct {
	ctx context.Context
	now func() time.Time

	on     bool          // the writer waits for the leader
	place  int64         // the first offset the leader has not taken
	turn   chan struct{} // closed when the writer that waits may look again; nil while it does not wait
	since  time.Time     // when the writer began to wait
	made   time.Time     // when the window was made
	waited time.Duration // how long the writer has waited, the wait under way not counted
}

// LedWindow is [Spool.Window] for a body from its first byte whose writer waits for one reader of owner's, the returned Leader, until ctx
// ends: the writer never replaces a byte that reader has still to take. It fails also where owner is nobody, and where the window and
// everything else owner holds pass its part of the budget ([Spool.part]): unlike an upload, a window that cannot be taken back is not
// owed to a caller that holds nothing.
func (s *Spool) LedWindow(ctx context.Context, now func() time.Time, length, capacity int64, owner string) (Leader, error) {
	if owner == "" {
		return Leader{}, errors.New("blob: a led window needs an owner")
	}
	w, err := s.window(length, 0, capacity, owner, 0, &lead{ctx: ctx, now: now, on: true, made: now()})
	return Leader{w}, err
}

// Took says that the leader has every byte below off: the writer may replace them.
func (l Leader) Took(off int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if off > l.lead.place {
		l.lead.place = off
		l.lead.wake()
	}
}

// LetGo makes the window an ordinary one: its writer waits for nobody, and its room may be taken. It is safe to call more than once.
func (l Leader) LetGo() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lead.end()
}

// Release lets the leader go and ends its Retain.
func (l Leader) Release(caller string) error {
	l.LetGo()
	return l.Window.Release(caller)
}

// Waiting says that the writer waits for the leader now; false on nil.
func (w *Window) Waiting() bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.lead != nil && w.lead.turn != nil
}

// Waited is how long the writer has waited for the leader, of the time since the window was made: nothing on nil and for a window that
// had none.
func (w *Window) Waited() (waited, of time.Duration) {
	if w == nil || w.lead == nil {
		return 0, 0
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.lead.now()
	if waited = w.lead.waited; w.lead.turn != nil {
		waited += now.Sub(w.lead.since)
	}
	return waited, now.Sub(w.lead.made)
}

// leads says that the writer waits for the leader where it would pass it.
func (l *lead) leads() bool { return l != nil && l.on }

// room is how many bytes the writer may take behind arrived so that a ring of size bytes still holds the leader's next one.
func (l *lead) room(arrived, size int64) int64 {
	if !l.leads() {
		return math.MaxInt64
	}
	return l.place + size - arrived
}

// wake lets the writer look again.
func (l *lead) wake() {
	if l != nil && l.turn != nil {
		l.waited += l.now().Sub(l.since)
		close(l.turn)
		l.turn = nil
	}
}

// end lets the leader go.
func (l *lead) end() {
	if l != nil {
		l.on = false
		l.wake()
	}
}

// awaitLeader waits until something changed for the writer. The caller holds mu, which is free during the wait.
func (w *Window) awaitLeader() {
	l := w.lead
	turn := make(chan struct{})
	l.turn, l.since = turn, l.now()
	w.mu.Unlock()
	select {
	case <-turn:
	case <-l.ctx.Done():
	}
	w.mu.Lock()
	if l.ctx.Err() != nil {
		l.end()
	}
}

// yields says that the room of the window may be taken for a body of caller: for its share the caller's own hold, for the budget and the
// volume the whole window. A led window is kept for its leader from everybody, and from its owner's own share.
func (w *Window) yields(share bool, caller string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if share {
		return w.counts(caller) && (caller != w.owner || !w.lead.leads())
	}
	return !w.lead.leads()
}
