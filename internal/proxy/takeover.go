package proxy

import (
	"context"
	"errors"
	"io"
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
)

// The outcomes of quader_remote_takeovers_total.
const (
	// takeoverCut: the fetch was cut at once and the client fetched for itself.
	takeoverCut = "cut"
	// takeoverFinished: the fetch was almost done, and the client was served what it stored.
	takeoverFinished = "finished"
	// takeoverOverdue: the fetch was almost done and did not end in time: it was cut then.
	takeoverOverdue = "overdue"
	// takeoverFailed: the fetch was almost done and ended without the file for another reason.
	takeoverFailed = "failed"
)

// takeover is what a flight knows of the client that waits for the end of its background fetch; flight.mu guards it.
type takeover struct {
	stop    func() bool // ends the timer that cuts the fetch
	overdue bool
}

// takeOver answers a client's request for the file of the background fetch that leads fl. A fetch past its exchange is left, as ever.
func (e *Engine) takeOver(fl *flight) {
	run := fl.bg.hold.run
	if !e.slots.exchanging(run) {
		shorten(fl) // the client waits for the commit (H-2927)
		return
	}
	limit, ok := e.almostDone(fl)
	if !ok {
		fl.mu.Lock()
		waiting := fl.takeover != nil
		fl.mu.Unlock()
		if !waiting && e.slots.preemptRun(run, errTakenOver) {
			e.m.takeovers.WithLabelValues(takeoverCut).Inc()
		}
		return
	}
	fl.mu.Lock()
	defer fl.mu.Unlock()
	if fl.takeover != nil || fl.ended {
		return // a second client waits with the first, and no longer
	}
	t := &takeover{}
	t.stop = e.after(limit, func() {
		fl.mu.Lock()
		defer fl.mu.Unlock()
		t.overdue = !fl.ended && e.slots.preemptRun(run, errOverdue)
	})
	fl.takeover = t
	shorten(fl)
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

// shorten lets the lock of the flight expire soon after its holder's death.
func shorten(fl *flight) {
	if h := fl.lock.Load(); h != nil {
		h.Shorten(takeoverLockTTL)
	}
}

// endTakeover ends the wait of a flight that has its result and counts what became of it.
func (e *Engine) endTakeover(fl *flight) {
	fl.mu.Lock()
	defer fl.mu.Unlock()
	fl.ended = true
	t := fl.takeover
	if t == nil {
		return
	}
	t.stop()
	outcome := takeoverFailed
	switch {
	case fl.res.usableStored():
		outcome = takeoverFinished
	case t.overdue:
		outcome = takeoverOverdue
	}
	e.m.takeovers.WithLabelValues(outcome).Inc()
}

// flightTakeover is a flight's part of the take-over of its background fetch.
type flightTakeover struct {
	// transfer is the body the flight's background fetch receives, nil before its answer; lock is the flight's cross-replica lock.
	transfer atomic.Pointer[transfer]
	lock     atomic.Pointer[kv.FlightHold]
	// takeover is the wait of the clients that asked for the file, nil for none; ended says that the flight has its result. mu of the
	// flight guards both.
	takeover *takeover
	ended    bool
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

	mu   sync.Mutex
	read int64
	// from and next are the ends of the window the pace is measured over: next replaces from half a window after it was set.
	from, next mark
	last       time.Time // when the last bytes arrived
}

// newTransfer is the transfer of rest bytes whose request was sent at sent.
func newTransfer(now func() time.Time, sent time.Time, size, rest int64, class string) *transfer {
	m := mark{at: sent}
	return &transfer{now: now, size: size, rest: rest, class: class, from: m, next: m}
}

// add counts n bytes that arrived.
func (t *transfer) add(n int) {
	if n <= 0 {
		return
	}
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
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

// left is how long the rest takes at the pace of the last window; ok is false when the length is unknown or nothing arrives.
func (t *transfer) left() (d time.Duration, ok bool) {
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
	secs := span.Seconds() * float64(rest) / float64(got)
	if secs > takeoverGrace.Seconds() { // also what a duration cannot hold
		return 0, false
	}
	return time.Duration(secs * float64(time.Second)), true
}

// measuredBody counts what is read of a body.
type measuredBody struct {
	io.ReadCloser
	t *transfer
}

func (b measuredBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.t.add(n)
	return n, err
}

// settling is how long a file takes from its last byte to its commit on this replica, by format and by whether it was staged: the
// digests, the format's reading of the file and the upload of a spooled one. The zero value is ready.
type settling struct {
	mu      sync.Mutex
	perByte map[string]float64 // seconds a byte
}

func (s *settling) estimate(class string, size int64) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	per, ok := s.perByte[class]
	if !ok {
		per = 1.0 / settlePace
	}
	return time.Duration(min(per*float64(size), takeoverGrace.Seconds()*2) * float64(time.Second))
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

// measure counts the artifact's body of a background fetch, where a client that asks for the file finds the progress; any other body is
// left as it is.
func (f *fetcher) measure(body io.ReadCloser, length int64) io.ReadCloser {
	if slotLeader(f.rq) == nil {
		return body
	}
	class := f.rq.Remote.Repo.Format
	if f.stages(length) {
		class += "/staged"
	}
	rest := length
	if length >= 0 {
		rest -= f.res.from
	}
	f.transfer = newTransfer(f.e.now, f.sentAt, length, rest, class)
	f.fl.transfer.Store(f.transfer)
	return measuredBody{ReadCloser: body, t: f.transfer}
}

// settled records how long the stored file of a background fetch took from its last byte to now.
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
