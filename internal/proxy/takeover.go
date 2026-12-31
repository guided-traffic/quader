package proxy

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
)

// A client's request takes an artifact from a background fetch (R-REPO-078 rule 1, Q-REPO-510), except from one that is almost done
// (Q-REPO-731): the client then waits for it, at most [takeoverGrace], instead of throwing away what it received and fetching the file
// again from its first byte. The process that runs the fetch decides, since it alone knows how far the fetch is and how fast.
//
//	take-over ─▶ left + settling ≤ takeoverGrace? ──no──▶ cut: the client fetches for itself
//	                     │yes
//	                     ▼
//	             the client waits ──the exchange ends in time──▶ committed, served from the store
//	                     └──takeoverGrace − settling is over──▶ cut, as above
//
// A client that is held, whose own fetch would send it no byte before the commit either, gains nothing by taking over (Q-REPO-733). It
// waits as long as the fetch moves, and the fetch is cut when the upstream sent nothing for takeoverGrace. So does every client of a staged
// file whose background fetch a client took over within the bound of a wait ([takenOver]).

const (
	// takeoverGrace is the longest a client waits for a background fetch it could take over. The shortest read timeout of the clients is
	// huggingface_hub's 10 s; what follows a wait in vain is a fetch of the client's own, which must bring its first byte within it.
	takeoverGrace = 2 * time.Second
	// takeoverLockTTL is the expiry of the flight lock from the moment a client waits for its holder: a holder that dies frees the client
	// after it, not after cluster.flight_lock_ttl.
	takeoverLockTTL = time.Second
	// paceWindow is the span the pace of a transfer is measured over, and paceFloor the least span it is read from: the first bytes of an
	// answer arrive in a burst that says nothing of the rest.
	paceWindow = time.Second
	paceFloor  = 250 * time.Millisecond
	// settleFrom is the smallest file whose settling is learned from: below it the commit's transaction outweighs the bytes. settlePace is
	// the pace assumed before one was seen, in bytes a second: what the integration stack's object store took of a spooled file.
	settleFrom = 8 << 20
	settlePace = 40 << 20
)

// takeoverError is the cause of a background fetch that a client's request for its file cut: an [ErrPreempted] that says so.
type takeoverError string

func (e takeoverError) Error() string        { return string(e) }
func (e takeoverError) Is(target error) bool { return target == ErrPreempted }

const (
	errTakenOver takeoverError = "proxy: a client asked for the file and took the background fetch over"
	errOverdue   takeoverError = "proxy: a client that waited for the end of the background fetch took it over, since it did not end in time"
	errStalled   takeoverError = "proxy: a client that waited for the end of the background fetch took it over, since the upstream stopped sending"
)

// The outcomes of quader_remote_takeovers_total.
const (
	// takeoverCut: the fetch was cut at once and the client fetched for itself.
	takeoverCut = "cut"
	// takeoverFinished: a client waited for the fetch and was served what it stored.
	takeoverFinished = "finished"
	// takeoverOverdue: a client waited for the fetch, which did not end in time or stopped moving: it was cut then.
	takeoverOverdue = "overdue"
	// takeoverFailed: a client waited for the fetch, which ended without the file for another reason.
	takeoverFailed = "failed"
)

// takeover is the wait of the clients that asked for the file of a flight's background fetch; flight.mu guards it.
type takeover struct {
	stop func() bool // ends the timer that looks at the fetch or cuts it
	// held says that every client that waits is held: they wait as long as the fetch moves, not for takeoverGrace. c is what they would get
	// of a fetch of their own.
	held bool
	c    client
	// outcome is what the wait came to when the fetch was cut, "" before.
	outcome string
}

// client is what a request that asks for the file of a background fetch would get of a fetch of its own before the commit: bytes of a file
// that is spooled ([readsEarly]), and of one that is staged, from its stream ([fetcher.tees]) or from the window ([fetcher.offerWindow]).
// It gets neither, and is held, when it asks for the headers alone or for what only the stored file answers, when the format's hook reads
// the file first, and when a gate judges the stored item.
type client struct {
	spooled, staged bool
	// from is the first byte of the part of a staged file it reads, 0 for the whole file and where its headers do not say it
	// ([reqState].begins).
	from int64
}

func (e *Engine) clientOf(rq Request, st *reqState) client {
	if rq.Kind != Artifact {
		return client{spooled: true, staged: true} // a document is waited for by nobody longer than its fetch
	}
	if inspectedHeld(rq) || rq.HoldFill {
		return client{}
	}
	c := client{spooled: readsEarly(rq, st), staged: st.stream != nil}
	if c.spooled && !c.staged && e.o.Config.StagedFills.ReadWindow > 0 {
		c.staged, c.from = true, st.begins
	}
	return c
}

// with is what c or d would get, the part that begins last standing for the parts.
func (c client) with(d client) client {
	return client{spooled: c.spooled || d.spooled, staged: c.staged || d.staged, from: max(c.from, d.from)}
}

// held says that a fetch of the client's own would send it no byte of the file of t before the commit; t is nil for a fetch without an
// answer yet.
func (c client) held(t *transfer) bool {
	switch {
	case t == nil:
		return !c.spooled && !c.staged
	case t.holdsClient(c.from):
		return true
	case t.stages:
		return !c.staged
	}
	return !c.spooled
}

// takenOver remembers the files whose background fetch a client took over on this replica, for proxy.fetch_wait_timeout_seconds: the
// client's own fetch may end before it holds a slot, and the background fetch that runs again then is not cut a second time.
type takenOver struct {
	mu sync.Mutex
	at map[string]time.Time // by flight key
}

// maxTakenOver bounds the files remembered. While that many are, every file counts as taken over: a client waits rather than cuts a fetch
// nobody would remember.
const maxTakenOver = 4096

// note remembers the file of key.
func (m *takenOver) note(key string, now time.Time, within time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.full(now, within) {
		return
	}
	if m.at == nil {
		m.at = map[string]time.Time{}
	}
	m.at[key] = now
}

// has says that the file of key was taken over within the time.
func (m *takenOver) has(key string, now time.Time, within time.Duration) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	at, ok := m.at[key]
	return ok && now.Sub(at) < within || m.full(now, within)
}

// full drops what is over and says whether there is no room for one more. The caller holds mu.
func (m *takenOver) full(now time.Time, within time.Duration) bool {
	if len(m.at) < maxTakenOver {
		return false
	}
	maps.DeleteFunc(m.at, func(_ string, at time.Time) bool { return now.Sub(at) >= within })
	return len(m.at) >= maxTakenOver
}

// takenBefore says that the background fetch of fl is not cut for a client that asks for the file: another client did so within the bound of
// a wait, and the file is staged, or the fetch that runs again has no answer yet that says so.
func (e *Engine) takenBefore(fl *flight) bool {
	t := fl.transfer.Load()
	return fl.bg.kind == Artifact && (t == nil || t.stages) && e.taken.has(fl.key, e.now(), e.o.Config.FetchWaitTimeout())
}

// takes notes that a client took the background fetch of fl over.
func (e *Engine) takes(fl *flight) {
	if fl.bg.kind == Artifact {
		e.taken.note(fl.key, e.now(), e.o.Config.FetchWaitTimeout())
	}
}

// waitedFor is [Engine.moving] for a background fetch; one that runs again after a take-over is also waited for until it has its answer,
// which the remote's own time limits bound.
func (e *Engine) waitedFor(fl *flight) (left time.Duration, ok bool) {
	if fl.transfer.Load() == nil && !e.draining.Load() && e.takenBefore(fl) {
		return takeoverGrace, true
	}
	return e.moving(fl)
}

// takeOver answers a client's request for the file of the background fetch that leads fl. A fetch past its exchange is left, as ever.
func (e *Engine) takeOver(fl *flight, c client) {
	held := c.held(fl.transfer.Load()) || e.takenBefore(fl)
	run := fl.bg.hold.run
	if !e.slots.exchanging(run) {
		e.shorten(fl) // the client waits for the commit (H-2927)
		return
	}
	limit, almost := e.almostDone(fl)
	left, moves := e.waitedFor(fl)
	fl.mu.Lock()
	defer fl.mu.Unlock()
	w := fl.takeover
	switch {
	case fl.ended, w != nil && (held || !w.held):
		if w != nil {
			w.c = w.c.with(c)
		}
		return // it waits with the clients before it, and no longer
	case held && moves:
		w = &takeover{held: true, c: c}
		e.watch(fl, w, left)
	case !held && almost:
		if w != nil {
			w.stop()
		}
		w = &takeover{}
		w.stop = e.after(limit, func() {
			fl.mu.Lock()
			defer fl.mu.Unlock()
			e.cut(fl, w, takeoverOverdue, errOverdue)
		})
	case e.slots.preemptRun(run, errTakenOver):
		if w == nil {
			w = &takeover{}
			fl.takeover = w
		}
		w.outcome = takeoverCut
		e.takes(fl)
		return
	default:
		return // it ended its exchange meanwhile
	}
	fl.takeover = w
	fl.watched.Store(true)
	e.shorten(fl)
}

// watch looks at the fetch the held clients of w wait for after d, and again as long as it moves. The caller holds fl.mu.
func (e *Engine) watch(fl *flight, w *takeover, d time.Duration) {
	w.stop = e.after(d, func() {
		fl.mu.Lock()
		defer fl.mu.Unlock()
		if fl.ended || fl.takeover != w || !e.slots.exchanging(fl.bg.hold.run) {
			return
		}
		if t := fl.transfer.Load(); t != nil && !t.stages && !w.c.held(t) {
			e.cut(fl, w, takeoverOverdue, errTakenOver) // they waited for its answer: the file is spooled, and their own fetch sends it to them
			return
		}
		if left, ok := e.waitedFor(fl); ok {
			e.watch(fl, w, left)
			return
		}
		e.cut(fl, w, takeoverOverdue, errStalled)
	})
}

// cut pre-empts the fetch for the clients of w, unless it ended its exchange or was cut before. The caller holds fl.mu.
func (e *Engine) cut(fl *flight, w *takeover, outcome string, why error) {
	if !fl.ended && fl.takeover == w && e.slots.preemptRun(fl.bg.hold.run, why) {
		w.outcome = outcome
		e.takes(fl)
	}
}

// moving says that the upstream sends the file of fl's fetch, and how long it may be silent from now on before a client that waits takes a
// background fetch over, and before one that follows a client's fetch does so no longer ([Engine.follow]). A fetch without an answer yet does not move, nor does one of a replica that shuts down.
func (e *Engine) moving(fl *flight) (left time.Duration, ok bool) {
	t := fl.transfer.Load()
	if t == nil || e.draining.Load() {
		return 0, false
	}
	left = takeoverGrace - t.silence()
	return left, left > 0
}

// almostDone says that the background fetch of fl has its file received and stored within [takeoverGrace] at the pace it has now, and
// how long its exchange may take for that. A fetch without an answer yet or without an announced length is not almost done, nor is one of
// a replica that shuts down.
func (e *Engine) almostDone(fl *flight) (limit time.Duration, ok bool) {
	t := fl.transfer.Load()
	if t == nil || e.draining.Load() {
		return 0, false
	}
	left, ok := t.left()
	limit = takeoverGrace - e.settling.estimate(t.class, t.size)
	return limit, ok && left <= limit
}

// shorten lets the lock of the flight expire soon after its holder's death, and marks it.
func (e *Engine) shorten(fl *flight) {
	switch h := fl.lock.Load(); {
	case h == nil:
	case e.shortenHold != nil:
		e.shortenHold(h, takeoverLockTTL)
	default:
		h.Shorten(takeoverLockTTL)
	}
}

// endTakeover ends the wait of a flight that has its result and counts what became of it.
func (e *Engine) endTakeover(fl *flight) {
	fl.mu.Lock()
	defer fl.mu.Unlock()
	fl.ended = true
	if fl.announce != nil {
		fl.announce()
	}
	t := fl.takeover
	if t == nil {
		return
	}
	if t.stop != nil {
		t.stop()
	}
	outcome := t.outcome
	switch {
	case fl.res.usableStored():
		outcome = takeoverFinished
	case outcome == "":
		outcome = takeoverFailed
	}
	e.m.takeovers.WithLabelValues(outcome).Inc()
}

// flightTakeover is a flight's part of the take-over of its background fetch.
type flightTakeover struct {
	// transfer is the body the flight's fetch receives ([fetcher.measure]), nil before its answer; lock is the flight's cross-replica lock.
	transfer atomic.Pointer[transfer]
	lock     atomic.Pointer[kv.FlightHold]
	// takeover is the wait of the clients that asked for the file, nil for none; ended says that the flight has its result. mu of the
	// flight guards both.
	takeover *takeover
	ended    bool
	// announce ends the timer that asks whether a client's fetch outlasts the wait of another replica ([Engine.announceLong]), nil for
	// none; mu of the flight guards it.
	announce func() bool
	// outlasts says that the lock of a client's fetch was marked for it; mu of the flight guards it.
	outlasts bool
	// watched says that a client of any replica waits for the fetch, which is then no fetch nobody asked for.
	watched atomic.Bool
}

// mark is how much of a transfer had arrived at a moment.
type mark struct {
	at   time.Time
	read int64
}

// transfer is the progress of an artifact's body.
type transfer struct {
	now func() time.Time
	// size is the whole file's, class the key of its settling; rest is what the exchange brings of it, below zero when the upstream
	// announced no length.
	size, rest int64
	class      string
	// stages says that the file goes to the object store part by part and lies in no spool.
	stages bool

	mu   sync.Mutex
	read int64
	// from and next are the ends of the window the pace is measured over: next replaces from half a window after it was set.
	from, next mark
	last       time.Time // when the last bytes arrived
	asked      time.Time // since when a read waits for the upstream, zero while none does
	// staged is how much of the file is staged: a fetch that takes over continues behind it, and has none of it for a client
	// (Q-STOR-856). ranges says that the upstream answers the request of the rest.
	staged int64
	ranges bool
	// paced says whether the request that leads the fetch paces it now ([fetcher.pacedNow]), nil before the body is read.
	paced func() bool
}

// newTransfer is the transfer of rest bytes that begins to count at begun.
func newTransfer(now func() time.Time, begun time.Time, size, rest int64, class string) *transfer {
	m := mark{at: begun}
	return &transfer{now: now, size: size, rest: rest, class: class, from: m, next: m}
}

// ask notes that a read waits for the upstream from now on.
func (t *transfer) ask() {
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	t.asked = now
}

// silence is how long the upstream has sent nothing although a read waits for it. A fetch that reads nothing because it stores a part
// is not silent.
func (t *transfer) silence() time.Duration {
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.asked.IsZero() {
		return 0
	}
	return now.Sub(t.asked)
}

// pace sets what says whether the fetch is paced.
func (t *transfer) pace(by func() bool) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.paced = by
}

// isPaced says that the request that leads the fetch paces it now, or that nobody can tell yet.
func (t *transfer) isPaced() bool {
	t.mu.Lock()
	by := t.paced
	t.mu.Unlock()
	return by == nil || by()
}

// keep notes that n more bytes of the file are staged for a later fetch to go on from.
func (t *transfer) keep(n int64) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.staged += n
}

// holdsClient says that no fetch of this file sends a client that reads it from a byte on anything before the commit: one without an
// announced length is not streamed (R-REPO-040), and one that continues a stage cannot read that back (Q-STOR-856).
func (t *transfer) holdsClient(from int64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.rest < 0 || t.ranges && from < t.staged
}

// add ends a read that brought n bytes.
func (t *transfer) add(n int) {
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	t.asked = time.Time{}
	if n <= 0 {
		return
	}
	t.read += int64(n)
	t.last = now
	if now.Sub(t.next.at) >= paceWindow/2 {
		t.from, t.next = t.next, mark{at: now, read: t.read}
	}
}

// received are the bytes that arrived, and when the last of them did.
func (t *transfer) received() (int64, time.Time) {
	if t == nil {
		return 0, time.Time{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.read, t.last
}

// left is [transfer.eta] of a rest that takes no longer than [takeoverGrace]; ok is false for any other.
func (t *transfer) left() (d time.Duration, ok bool) {
	if d, ok = t.eta(); d > takeoverGrace {
		return 0, false
	}
	return d, ok
}

// longest bounds an estimate to what a duration can hold.
const longest = 24 * time.Hour

// eta is how long the rest takes at the pace of the last window; ok is false when the length is unknown or nothing arrived.
func (t *transfer) eta() (d time.Duration, ok bool) {
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	rest, got := t.rest-t.read, t.read-t.from.read
	switch {
	case t.rest < 0:
		return 0, false
	case rest <= 0:
		return 0, true
	case got <= 0:
		return 0, false
	}
	span := max(now.Sub(t.from.at), paceFloor)
	secs := min(span.Seconds()*float64(rest)/float64(got), longest.Seconds())
	return time.Duration(secs * float64(time.Second)), true
}

// measuredBody counts what is read of a body.
type measuredBody struct {
	io.ReadCloser
	t *transfer
}

func (b measuredBody) Read(p []byte) (int, error) {
	b.t.ask()
	n, err := b.ReadCloser.Read(p)
	b.t.add(n)
	return n, err
}

// settling is how long a file takes from its last byte to its commit on this replica, by format and by whether it was staged: the
// digests, the format's reading of the file and the upload of a spooled one. A fetch that wrote to its client's stream, that
// waited for its client's place, or that its caller's rate paced teaches nothing. The zero value is ready.
type settling struct {
	mu      sync.Mutex
	perByte map[string]float64 // seconds a byte
}

// estimate is [settling.whole] for a wait of [takeoverGrace]: no more than what is above it for certain.
func (s *settling) estimate(class string, size int64) time.Duration {
	return min(s.whole(class, size), 2*takeoverGrace)
}

// whole is how long a file of the class and size takes to settle.
func (s *settling) whole(class string, size int64) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	per, ok := s.perByte[class]
	if !ok {
		per = 1.0 / settlePace
	}
	return time.Duration(min(per*float64(size), longest.Seconds()) * float64(time.Second))
}

func (s *settling) learn(class string, size int64, d time.Duration) {
	if size < settleFrom || d < 0 {
		return
	}
	per := d.Seconds() / float64(size)
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.perByte[class]; ok {
		per = (old + per) / 2
	}
	if s.perByte == nil {
		s.perByte = map[string]float64{}
	}
	s.perByte[class] = per
}

// measure counts the artifact's body of a background fetch, where a client that asks for the file finds the progress, and of a client's
// fetch that holds the cross-replica lock, which says there whether it goes on ([Engine.announceLong]); any other body is left as it is.
func (f *fetcher) measure(resp *http.Response) io.ReadCloser {
	body, length := resp.Body, resp.ContentLength
	begun, background := f.sentAt, slotLeader(f.rq) != nil
	if !background {
		if f.fl.lock.Load() == nil {
			return body
		}
		begun = f.e.now() // the upstream's time to answer is no part of the pace: the mark it would set is never taken back
	}
	class, stages := f.rq.Remote.Repo.Format, f.stages(length)
	if stages {
		class += "/staged"
	}
	rest := length
	if length >= 0 {
		rest -= f.res.from
	}
	f.transfer = newTransfer(f.e.now, begun, length, rest, class)
	f.transfer.stages = stages
	f.transfer.staged = f.res.from
	f.transfer.ranges = f.res.continuing() || strings.EqualFold(resp.Header.Get("Accept-Ranges"), "bytes")
	f.fl.transfer.Store(f.transfer)
	if !background && rest >= 0 {
		f.e.announceLong(f.fl, f.transfer)
	}
	return measuredBody{ReadCloser: body, t: f.transfer}
}

// settled records how long the stored file of a measured fetch took from its last byte to now. Only for a fetch nothing of its leader's
// paced ([settling]).
func (f *fetcher) settled() {
	if _, last := f.transfer.received(); !last.IsZero() {
		f.e.settling.learn(f.transfer.class, f.transfer.size, f.e.now().Sub(last))
	}
}

// cutShort logs a background fetch that was pre-empted, with who took its place and what of the received bytes is lost: all but what a
// stage keeps for the next fetch of the file (storage.md R-STOR-118).
func (f *fetcher) cutShort(ctx context.Context) {
	cause := context.Cause(ctx)
	received, _ := f.transfer.received()
	kept := max(f.kept-f.res.from, 0)
	lost := max(received-kept, 0)
	size := int64(-1)
	if f.transfer != nil {
		size = f.transfer.size
	}
	var t takeoverError
	if errors.As(cause, &t) {
		f.e.m.takeoverLost.Add(float64(lost))
	}
	f.e.log.Info("a background fetch was cut", "repo", f.rq.Remote.Repo.Name, "path", f.rq.Path, "reason", cause, "received", received,
		"discarded", lost, "size", size)
}
