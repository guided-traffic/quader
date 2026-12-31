package proxy

import (
	"context"
	"slices"
	"sync"
	"time"
)

// slots are the fetch slots of R-REPO-040: per-replica counters, no coordination
// with another replica and none with Valkey. proxy.max_concurrent_fetches bounds the
// replica, and limits.maxConcurrentFetches is a budget for the whole installation
// that each replica takes ceil(budget / n) of, n being the live replicas that fill
// client misses: packages, web and all, their pools included, and not api or worker
// (Q-REPO-97, Q-ARCH-297). That share is capped at a quarter of the replica's limit
// (Q-REPO-496).
//
// The client fetches that find no free slot stand in one line, in the order they came ([slots.walk], Q-REPO-131340).
//
// Background fetches of a mirror (R-REPO-055) count in the same replica limit and repository share, and in a counter
// of their own per repository, which acquireBackground holds at the background share. A client fetch that finds no free slot
// pre-empts the youngest background fetch that qualifies and takes its slot at once; a yield of another process
// ([slots.yield]) pre-empts every background fetch of a repository that no client of this replica joined and keeps the
// background from starting for [yieldFor].
//
// A hold has two parts (R-REPO-040, Q-REPO-235): the repository's share, and for a background fetch its background count, end
// with the upstream exchange ([slotHold.exchanged]); the replica's slot ends with the fetch ([slotHold.release]).
//
// The client fetches of one caller hold at most a part of either, counted where the hold is and ending with it ([slots.callerPart],
// caller_slots.go).
type slots struct {
	max      int
	replicas func() int
	// now is the clock of the yield window; time.Now unless a test sets another.
	now func() time.Time
	// onWait is called, outside the lock, when a client fetch of a repository has to wait for a slot; the engine raises the
	// signal mirror_yield with it (R-REPO-055). Nil does nothing.
	onWait func(repoID int64)
	// share is this process's part of a repository's background share while other processes fetch from it too (R-REPO-055,
	// Q-HA-585); it is called outside the lock. Nil keeps the whole share.
	share func(ctx context.Context, repoID int64, share int) int
	// callerPercent is proxy.max_caller_fetch_percent: the part of a repository's share and of the replica's limit the client fetches of
	// one caller hold. Outside 1 to 99 it sets none.
	callerPercent int

	mu    sync.Mutex
	inUse int
	repo  map[int64]int
	bg    map[int64]int
	// query counts the pass-through queries of a repository in their exchange, which [slots.queryLimit] bounds (Q-REPO-498).
	query map[int64]int
	// callers counts the replica's slots of a caller, callerRepo its share of a repository.
	callers    map[string]int
	callerRepo map[callerRepo]int
	// line are the client fetches that wait, in the order they came; a fetch joins it, gets its slot and leaves it with mu held.
	line []*slotWaiter
	// wake tells the background fetches that wait to look again ([slots.wakeBackground]); the line has no part in it.
	wake chan struct{}
	// runs are the running background fetches of a repository in start order; a pre-empted one is removed at once.
	runs map[int64][]*bgRun
	seq  uint64
	// waiting counts the client fetches of a repository that wait for a slot.
	waiting map[int64]int
	// yielding holds, per repository, the end of the window in which no background fetch starts; yieldingAll is the same for a
	// signal that named no repository (a coarse batch).
	yielding    map[int64]time.Time
	yieldingAll time.Time
}

// yieldFor is how long after the last signal mirror_yield no background fetch of the repository starts (R-REPO-055).
const yieldFor = 30 * time.Second

// bgRun is a running background fetch as the pre-emption sees it.
type bgRun struct {
	repo int64
	seq  uint64
	// cancel ends the fetch's context with the cause ErrPreempted.
	cancel context.CancelCauseFunc
	// joined reports whether a follower of this replica joined the fetch's flight: such a fetch is not pre-empted.
	joined func() bool
	// ignoresYield: the signal mirror_yield neither pre-empts the fetch nor kept it from starting (R-REPO-055, Q-SIG-501).
	ignoresYield bool
	// gone is true once the fetch was pre-empted: its slot was given up then, and its release does nothing.
	gone bool
}

// slotHold is a fetch's hold on the slots, in two parts that end at different moments (R-REPO-040, Q-REPO-235):
//
//   - exchanged returns the repository's share, and for a background fetch the background count; the fetch also leaves the
//     running background fetches that a client fetch or the signal pre-empts. It does not end the context the fetch runs under.
//   - release returns what exchanged has not returned yet, and the replica's slot. For a background fetch it ends the fetch's
//     context with no cause.
//
// Both are idempotent and safe for concurrent use. A background fetch that was pre-empted gave all three counters up at the
// pre-emption: for it both do nothing to the counters. A nil hold does nothing.
type slotHold struct {
	s    *slots
	repo int64
	// run is the background fetch of the hold, nil for a client's.
	run *bgRun
	// query: the hold is a pass-through query's, counted in the repository's query share until its exchange ends.
	query bool
	// caller is whose part the hold counts on, "" for nobody's.
	caller string
	// cancel ends the context of a background hold; nil for a client's.
	cancel context.CancelCauseFunc
	// wait is how long acquiring the hold took.
	wait time.Duration
	// exchangedDone and released are guarded by s.mu.
	exchangedDone, released bool
}

// exchanged returns the repository's share (and the background count) of the hold.
func (h *slotHold) exchanged() {
	if h == nil {
		return
	}
	h.s.mu.Lock()
	defer h.s.mu.Unlock()
	if !h.exchangedDone {
		h.returnShare()
		h.s.freed()
	}
}

// returnShare is exchanged with mu held; the caller walks the line once it has returned everything it has to.
func (h *slotHold) returnShare() {
	if h.exchangedDone {
		return
	}
	h.exchangedDone = true
	s := h.s
	if h.run != nil {
		if h.run.gone {
			return // the pre-emption returned every counter
		}
		s.forget(h.run)
		if s.bg[h.repo]--; s.bg[h.repo] <= 0 {
			delete(s.bg, h.repo)
		}
	}
	if h.query {
		if s.query[h.repo]--; s.query[h.repo] <= 0 {
			delete(s.query, h.repo)
		}
	}
	if h.caller != "" {
		less(s.callerRepo, callerRepo{h.caller, h.repo})
	}
	if s.repo[h.repo]--; s.repo[h.repo] <= 0 {
		delete(s.repo, h.repo)
	}
}

// release returns the hold's remaining parts and the replica's slot.
func (h *slotHold) release() {
	if h == nil {
		return
	}
	s := h.s
	s.mu.Lock()
	if !h.released {
		h.released = true
		h.returnShare()
		if h.run == nil || !h.run.gone {
			s.inUse--
		}
		if h.caller != "" {
			less(s.callers, h.caller)
		}
		s.freed() // after both parts: a waiter takes the slot given up here before it pre-empts a background fetch for one
	}
	s.mu.Unlock()
	if h.cancel != nil {
		h.cancel(nil)
	}
}

func newSlots(max int, replicas func() int) *slots {
	if replicas == nil {
		replicas = func() int { return 1 }
	}
	return &slots{
		max: max, replicas: replicas, now: time.Now, repo: map[int64]int{}, bg: map[int64]int{}, query: map[int64]int{}, wake: make(chan struct{}),
		runs: map[int64][]*bgRun{}, waiting: map[int64]int{}, yielding: map[int64]time.Time{},
		callers: map[string]int{}, callerRepo: map[callerRepo]int{},
	}
}

// repoLimit is this replica's share of a repository's budget, ceil(budget / n), capped at [repoCap] of the replica's limit
// whatever the budget says, so that no remote holds every slot of the replica (R-REPO-040, Q-REPO-496).
func (s *slots) repoLimit(budget int) int {
	n := max(1, s.replicas())
	return min(max(1, (budget+n-1)/n), repoCap(s.max))
}

// repoCap is the most slots one repository holds on a replica whose limit is replicaMax: a quarter of it, at least 1.
func repoCap(replicaMax int) int {
	return max(1, replicaMax/4)
}

// queryLimit is the most pass-through queries of one repository a replica runs at a time: a quarter of the repository's share, at
// least 1 (Q-REPO-498); 16 with the defaults on one replica (a share of 64 of 256 slots), 5 on each of three. A search host that
// stalls holds no more of the share than that, and the downloads keep the rest.
func (s *slots) queryLimit(budget int) int {
	return max(1, s.repoLimit(budget)/4)
}

// fits reports whether a client fetch of the repository has a free slot. The caller holds mu.
func (s *slots) fits(repoID int64, budget int) bool {
	return s.inUse < s.max && s.repo[repoID] < s.repoLimit(budget)
}

// slotAsk is a client's request for a slot.
type slotAsk struct {
	repo   int64
	budget int
	// name is the repository's, for the sentence of a refusal.
	name string
	// caller is whose part the fetch counts on ([CallerFacts.SpoolKey]); "" counts on nobody's.
	caller string
	// query: the fetch is a pass-through query, at most [slots.queryLimit] of which a repository runs at a time (R-ARCH-013 step 6,
	// Q-REPO-498).
	query bool
	// contested closes when another caller waits for what the fetch brings; nil for a fetch nobody joins.
	contested <-chan struct{}
}

// acquire is acquireFor for a fetch of repository repoID that counts on no caller's part.
func (s *slots) acquire(ctx context.Context, repoID int64, budget int, timeout time.Duration) (hold *slotHold, wait time.Duration, err error) {
	return s.acquireFor(ctx, slotAsk{repo: repoID, budget: budget}, timeout)
}

// slotWaiter is a client's fetch in the line. Everything but ask and look is guarded by the slots' mu.
type slotWaiter struct {
	ask slotAsk
	// hold is the slot the walk gave it, which is when it leaves the line; short is what kept it from one at the last look.
	hold  *slotHold
	short *slotRefusal
	// queued: it counts in slots.waiting.
	queued bool
	// look tells it that hold is set, or that short changed in what the wait depends on.
	look chan struct{}
}

// lineTick is how often the line is walked without an event: the number of the replicas and what a follower joined change without one.
const lineTick = 250 * time.Millisecond

// acquireFor takes a slot for a client's fetch, waiting up to timeout for
// one to be free. The returned hold gives the slot back, its share when the upstream exchange ends and the rest when the
// fetch ends; wait is how long the fetch queued. A timeout is 503 with Retry-After 5 (R-REPO-040), whose cause is a [*slotRefusal].
//
// The fetch joins the end of the line and gets its slot from a walk of it ([slots.walk]): the one of its arrival when it can run at
// once. While it waits for a slot that a download could use it counts as waiting for the repository, which keeps background fetches of
// it from starting, and tells the engine through onWait. One that waits for a share of its own, its caller's part or the queries'
// share, does neither: what is short is not the downloads'. One that waits for its caller's part alone gives up at once when it is
// contested.
func (s *slots) acquireFor(ctx context.Context, a slotAsk, timeout time.Duration) (hold *slotHold, wait time.Duration, err error) {
	start := time.Now()
	w := &slotWaiter{ask: a, look: make(chan struct{}, 1)}
	s.mu.Lock()
	s.line = append(s.line, w)
	s.walk()
	hold, short, queued := w.hold, w.short, w.queued
	s.mu.Unlock()
	if hold != nil {
		return hold, hold.waited(start), nil
	}
	defer func() {
		if hold == nil {
			s.leave(w).release() // a slot that met the end of the wait goes to the next
		}
	}()
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	tick := time.NewTicker(lineTick)
	defer tick.Stop()
	for told := false; ; {
		if queued && !told && s.onWait != nil {
			told = true
			s.onWait(a.repo)
		}
		var contested <-chan struct{}
		if short.bound == boundCaller {
			contested = a.contested
		}
		select {
		case <-w.look:
		case <-tick.C:
			s.tick(w)
		case <-contested:
			if refusal := s.yieldPlace(w); refusal != nil {
				return nil, time.Since(start), refusal.answer(a, timeout)
			}
		case <-ctx.Done():
			return nil, time.Since(start), ctx.Err()
		case <-deadline.C:
			if hold = s.leave(w); hold != nil {
				return hold, hold.waited(start), nil
			}
			return nil, time.Since(start), w.short.answer(a, timeout) // out of the line, nobody writes short any more
		}
		s.mu.Lock()
		hold, short, queued = w.hold, w.short, w.queued
		s.mu.Unlock()
		if hold != nil {
			return hold, hold.waited(start), nil
		}
	}
}

// waited notes how long the fetch waited for the hold, and returns it.
func (h *slotHold) waited(start time.Time) time.Duration {
	h.wait = time.Since(start)
	return h.wait
}

// walk goes through the line from the front and gives each fetch that can run its slot, so a slot that comes free goes to the fetch that
// came first among those that can run. One that is short of something keeps its place and holds nobody behind it back: its repository's
// share or its caller's part is no reason for another repository's fetch to wait. The caller holds mu, and no lock a [bgRun.joined]
// takes: the look at a fetch may pre-empt a background fetch for it ([slots.shortOf]).
func (s *slots) walk() {
	kept := s.line[:0]
	for _, w := range s.line {
		short := s.shortOf(w.ask)
		if short == nil {
			s.give(w)
			continue
		}
		kept = append(kept, w)
		was := w.short
		w.short = short
		s.queue(w, !short.own)
		if was != nil && (was.own != short.own || was.bound != short.bound) {
			w.tell()
		}
	}
	clear(s.line[len(kept):])
	s.line = kept
}

// give counts a slot for w, which leaves the line with it. The caller holds mu.
func (s *slots) give(w *slotWaiter) {
	a := w.ask
	s.inUse++
	s.repo[a.repo]++
	if a.query {
		s.query[a.repo]++
	}
	if a.caller != "" {
		s.callers[a.caller]++
		s.callerRepo[callerRepo{a.caller, a.repo}]++
	}
	w.hold = &slotHold{s: s, repo: a.repo, query: a.query, caller: a.caller}
	s.queue(w, false)
	w.tell()
}

// tell makes the waiter look at what a walk left it.
func (w *slotWaiter) tell() {
	select {
	case w.look <- struct{}{}:
	default: // it has not looked yet, and will see this too
	}
}

// tick walks the line for w when it stands first: one walk an interval, however many wait.
func (s *slots) tick(w *slotWaiter) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.line) > 0 && s.line[0] == w {
		s.walk()
	}
}

// leave takes w out of the line and returns the slot it was given before that, nil for none.
func (s *slots) leave(w *slotWaiter) *slotHold {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropWaiter(w)
	return w.hold
}

// yieldPlace takes w, which is contested, out of the line and returns its refusal; nil when it has a slot by now or waits for more than
// its caller's part, for which another caller would wait as well.
func (s *slots) yieldPlace(w *slotWaiter) *slotRefusal {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w.hold != nil || w.short.bound != boundCaller {
		return nil
	}
	s.dropWaiter(w)
	refusal := *w.short
	refusal.yielded = true
	return &refusal
}

// dropWaiter takes w out of the line, where it still stands there. The caller holds mu.
func (s *slots) dropWaiter(w *slotWaiter) {
	if i := slices.Index(s.line, w); i >= 0 {
		s.line = slices.Delete(s.line, i, i+1)
		s.queue(w, false)
	}
}

// shortOf says what keeps a from a slot, nil when it may take one; where a background fetch stands in its way it pre-empts one first.
// The caller holds mu.
func (s *slots) shortOf(a slotAsk) *slotRefusal {
	part := s.callerShort(a)
	queries := a.query && s.query[a.repo] >= s.queryLimit(a.budget)
	own := part != nil || queries
	if !own && !s.fits(a.repo, a.budget) {
		s.preempt(a.repo, a.budget)
	}
	switch {
	case s.inUse >= s.max:
		return &slotRefusal{bound: boundReplica, own: own, held: s.inUse, most: s.max}
	case s.repo[a.repo] >= s.repoLimit(a.budget):
		return &slotRefusal{bound: boundRepository, own: own, held: s.repo[a.repo], most: s.repoLimit(a.budget)}
	case queries:
		return &slotRefusal{bound: boundRepository, own: true, held: s.query[a.repo], most: s.queryLimit(a.budget)}
	}
	return part
}

// queue counts w among the fetches of its repository that wait for a slot, or no longer. The caller holds mu.
func (s *slots) queue(w *slotWaiter, waits bool) {
	switch {
	case w.queued == waits:
		return
	case waits:
		s.waiting[w.ask.repo]++
	default:
		less(s.waiting, w.ask.repo)
		s.wakeBackground() // a background fetch of the repository may start now
	}
	w.queued = waits
}

// less takes one from the count at k and drops a count of none.
func less[K comparable](m map[K]int, k K) {
	if m[k]--; m[k] <= 0 {
		delete(m, k)
	}
}

// preempt frees a slot for a client fetch of repoID by pre-empting a background fetch (R-REPO-055): the youngest of the
// repository, or, when the repository's own share has room and only the replica's limit is exhausted, the youngest of any
// repository. A fetch that a follower joined is left. It reports whether it pre-empted one. The caller holds mu.
func (s *slots) preempt(repoID int64, budget int) bool {
	if v := youngest(s.runs[repoID]); v != nil {
		s.take(v, ErrPreempted)
		return true
	}
	if s.repo[repoID] < s.repoLimit(budget) && s.inUse >= s.max {
		var victim *bgRun
		for _, rs := range s.runs {
			if v := youngest(rs); v != nil && (victim == nil || v.seq > victim.seq) {
				victim = v
			}
		}
		if victim != nil {
			s.take(victim, ErrPreempted)
			return true
		}
	}
	return false
}

// youngest returns the background fetch started last that no follower joined, nil for none.
func youngest(rs []*bgRun) *bgRun {
	for i := len(rs) - 1; i >= 0; i-- {
		if rs[i].joined == nil || !rs[i].joined() {
			return rs[i]
		}
	}
	return nil
}

// take pre-empts a background fetch: its context ends with the cause why, an ErrPreempted, and its slot is given up at once, so that
// the client fetch that asked takes it without waiting for the cancelled request to unwind. The caller holds mu.
func (s *slots) take(r *bgRun, why error) {
	r.gone = true
	r.cancel(why)
	s.forget(r)
	s.inUse--
	if s.repo[r.repo]--; s.repo[r.repo] <= 0 {
		delete(s.repo, r.repo)
	}
	if s.bg[r.repo]--; s.bg[r.repo] <= 0 {
		delete(s.bg, r.repo)
	}
}

// exchanging says that the background fetch r holds its share of the upstream: it was neither pre-empted nor has it ended its exchange.
func (s *slots) exchanging(r *bgRun) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !r.gone && slices.Contains(s.runs[r.repo], r)
}

// preemptRun pre-empts the background fetch r with the cause why for a client's request of the item it fetches (R-REPO-078 rule 1):
// whoever else joined its flight. It reports false, and does nothing, when r has ended its upstream exchange (it left the running
// fetches then) or was pre-empted already.
func (s *slots) preemptRun(r *bgRun, why error) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.gone || !slices.Contains(s.runs[r.repo], r) {
		return false
	}
	s.take(r, why)
	s.freed()
	return true
}

// forget removes a background fetch from the running ones. The caller holds mu.
func (s *slots) forget(r *bgRun) {
	rs := s.runs[r.repo]
	for i, x := range rs {
		if x == r {
			rs = append(rs[:i:i], rs[i+1:]...)
			break
		}
	}
	if len(rs) == 0 {
		delete(s.runs, r.repo)
		return
	}
	s.runs[r.repo] = rs
}

// yield is the signal mirror_yield for a repository (R-REPO-055): the running background fetches of it that no client of this
// replica joined are pre-empted, and none starts for [yieldFor] after the last signal; a fetch that ignores the signal is neither.
// It returns how many it pre-empted.
func (s *slots) yield(repoID int64) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.purgeYield(now)
	// A message names any id: the map keeps the windows of the last 30 s and at most maxYielding of them, so a forged flood
	// costs a bounded amount of memory (Q-REPO-182). A window beyond the bound is not opened; the running fetches are still
	// pre-empted.
	if _, known := s.yielding[repoID]; known || len(s.yielding) < maxYielding {
		s.yielding[repoID] = now.Add(yieldFor)
	}
	n := s.yieldRuns(repoID)
	if n > 0 {
		s.freed()
	}
	return n
}

// maxYielding bounds the yield windows kept at a time.
const maxYielding = 4096

// purgeYield drops the windows that have passed. The caller holds mu.
func (s *slots) purgeYield(now time.Time) {
	for id, until := range s.yielding {
		if !now.Before(until) {
			delete(s.yielding, id)
		}
	}
}

// yieldAll is the signal of a batch that named no repository: it counts for every repository.
func (s *slots) yieldAll() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.yieldingAll = s.now().Add(yieldFor)
	n := 0
	for id := range s.runs {
		n += s.yieldRuns(id)
	}
	if n > 0 {
		s.freed()
	}
	return n
}

// yieldRuns pre-empts the unjoined background fetches of a repository that do not ignore the signal; the caller holds mu, and walks the
// line for the slots it freed.
func (s *slots) yieldRuns(repoID int64) int {
	n := 0
	for _, r := range append([]*bgRun(nil), s.runs[repoID]...) {
		if !r.ignoresYield && (r.joined == nil || !r.joined()) {
			s.take(r, ErrPreempted)
			n++
		}
	}
	return n
}

// yieldOpen reports whether the yield window of a repository is open at now, and drops one that has passed. The caller holds mu.
func (s *slots) yieldOpen(repoID int64, now time.Time) bool {
	if now.Before(s.yieldingAll) {
		return true
	}
	if until, ok := s.yielding[repoID]; ok {
		if now.Before(until) {
			return true
		}
		delete(s.yielding, repoID)
	}
	return false
}

// freed hands out what was given back: to the line first, then to the background fetches. The caller holds mu.
func (s *slots) freed() {
	s.walk()
	s.wakeBackground()
}

// wakeBackground makes every background fetch that waits look again. The caller holds mu.
func (s *slots) wakeBackground() {
	close(s.wake)
	s.wake = make(chan struct{})
}

// acquireBackground takes a background slot for a fetch of a mirror's pass (R-REPO-055): at most ceiling background
// fetches of repository repoID at a time on this replica, fewer while other workers fetch from it too (slots.share), within the replica limit and the repository's per-replica
// share. It never joins the clients' queue and has no queue timeout: it waits outside the slots until one is free or ctx
// ends, and it does not start while a client fetch of the repository waits for a slot or the yield window of a signal is
// open. The returned context is ctx, cancelled with the cause ErrPreempted when a client fetch pre-empts this one; the fetch
// runs under it, and the hold gives the slot back.
func (s *slots) acquireBackground(ctx context.Context, repoID int64, budget, ceiling int) (context.Context, *slotHold, error) {
	return s.acquireBackgroundJoined(ctx, repoID, budget, ceiling, nil, false)
}

// acquireBackgroundJoined is acquireBackground for a fetch that leads a flight: joined reports whether a follower of this
// replica has joined the flight, which exempts the fetch from pre-emption. With ignoresYield the fetch starts while the yield
// window of a signal is open, and the signal does not pre-empt it: a client's download waits for it (the background fetch of a
// remote's signatures, R-REPO-055, Q-SIG-501); a client fetch that waits for a slot holds it back and one that finds no slot
// pre-empts it, as any. The hold's wait is how long the fetch waited for its slot, the yield windows included.
func (s *slots) acquireBackgroundJoined(ctx context.Context, repoID int64, budget, ceiling int, joined func() bool, ignoresYield bool,
) (context.Context, *slotHold, error) {
	ceiling = max(1, ceiling)
	start := time.Now()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		most := ceiling
		if s.share != nil {
			most = max(1, min(ceiling, s.share(ctx, repoID, ceiling))) // other workers come and go while a fetch waits
		}
		s.mu.Lock()
		if s.waiting[repoID] == 0 && (ignoresYield || !s.yieldOpen(repoID, s.now())) && s.fits(repoID, budget) && s.bg[repoID] < most {
			s.inUse++
			s.repo[repoID]++
			s.bg[repoID]++
			bctx, cancel := context.WithCancelCause(ctx)
			s.seq++
			r := &bgRun{repo: repoID, seq: s.seq, cancel: cancel, joined: joined, ignoresYield: ignoresYield}
			s.runs[repoID] = append(s.runs[repoID], r)
			s.mu.Unlock()
			return bctx, &slotHold{s: s, repo: repoID, run: r, cancel: cancel, wait: time.Since(start)}, nil
		}
		ch := s.wake
		s.mu.Unlock()
		select {
		case <-ch:
		case <-tick.C:
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
}

// background returns the background slots in use for a repository, for tests and the status of a pass.
func (s *slots) background(repoID int64) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bg[repoID]
}

// held returns the slots in use, for tests and the drain.
func (s *slots) held() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inUse
}
