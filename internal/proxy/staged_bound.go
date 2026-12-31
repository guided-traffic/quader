package proxy

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/limits"
)

// The bound on the fills a replica stages in the object store (storage.md R-STOR-118, Q-STOR-716). A staged fill holds the spool one
// part at a time, so the spool's budget no longer bounds how many run at once: this does, by what the object store may come to hold of
// each, against proxy.staged_fills.max_bytes of the replica and against its caller's share of it (max_caller_percent). Per replica in
// memory, as the fetch slots are. A fill gives its room back when it ends, however it ends.
//
//	announced length ──▶ the whole length, before the first byte
//	unknown length ────▶ nothing for its first part, which lies in the spool on its caller's share
//	                     └─ the body goes on ──▶ the parts received and one ahead, asked before each part (Q-STOR-28720)
//
// The one part of it that lies in the spool counts on the caller's share there for as long as the fill runs (R-STOR-004, Q-STOR-104190):
// asked before the first byte where the length is announced, else from the second part on, which no share refuses.

// The reasons of quader_remote_staged_fill_refusals_total.
const (
	stagedFullReplica = "replica"
	stagedFullCaller  = "caller"
	stagedTooLarge    = "too_large"
)

// stagedMaxParts is the most parts a staged fill has, the most an S3 multipart upload has: the stager refuses a longer body.
const stagedMaxParts = 10_000

// stagedRetryAfter is the Retry-After of a fill that found no room, the spool's (R-STOR-004).
const stagedRetryAfter = 5 * time.Second

// stagedBound holds what the staged fills of the replica have reserved, in total and per caller. A nil bound reserves nothing.
type stagedBound struct {
	max, share int64
	m          *metrics

	mu       sync.Mutex
	held     int64
	byCaller map[string]int64
}

func newStagedBound(c config.ProxyStagedFills, m *metrics) *stagedBound {
	return &stagedBound{max: int64(c.MaxBytes), share: c.Share(), m: m, byCaller: map[string]int64{}}
}

// stagedHold is the room of one staged fill. A nil hold holds nothing and refuses nothing.
type stagedHold struct {
	b      *stagedBound
	caller string
	n      int64 // guarded by b.mu
}

// hold is the empty room of a fill that caller leads.
func (b *stagedBound) hold(caller string) *stagedHold {
	if b == nil {
		return nil
	}
	return &stagedHold{b: b, caller: caller}
}

// raise makes the hold n bytes, or names why it cannot and leaves it as it is: [stagedTooLarge] for a fill above the share, which no
// caller can ever stage, [stagedFullCaller] when the caller's fills hold its share, [stagedFullReplica] when the replica's hold the whole
// bound.
func (h *stagedHold) raise(n int64) string {
	if h == nil {
		return ""
	}
	b := h.b
	b.mu.Lock()
	defer b.mu.Unlock()
	more := n - h.n
	switch {
	case more <= 0:
		return ""
	case n > b.share:
		return stagedTooLarge
	case b.byCaller[h.caller]+more > b.share:
		return stagedFullCaller
	case b.held+more > b.max:
		return stagedFullReplica
	}
	h.n = n
	b.held += more
	b.byCaller[h.caller] += more
	b.m.stagedBytes.Set(float64(b.held))
	return ""
}

// release gives back what the hold reached; a second call does nothing.
func (h *stagedHold) release() {
	if h == nil {
		return
	}
	b := h.b
	b.mu.Lock()
	defer b.mu.Unlock()
	b.held -= h.n
	if b.byCaller[h.caller] -= h.n; b.byCaller[h.caller] <= 0 {
		delete(b.byCaller, h.caller)
	}
	h.n = 0
	b.m.stagedBytes.Set(float64(b.held))
}

// reserved returns the bytes held in total and by caller, for tests.
func (b *stagedBound) reserved(caller string) (total, byCaller int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.held, b.byCaller[caller]
}

// stagedCaller is the key of a fill's caller: the subject of the download limits the fill is charged to (R-LIM-001), the request
// that leads the flight, the person who started a background download, or the system for a mirror's pass. An anonymous caller is its
// client address's prefix, so anonymous clients do not share one share. A fetch without a charge is the system's.
func stagedCaller(c *limits.Charge) string {
	if c == nil {
		return limits.System().String()
	}
	return c.Subject.String()
}

// stagedLength is what a staged fill of n bytes reserves: at most what 10,000 parts hold, beyond which the stager refuses the body anyway.
func (f *fetcher) stagedLength(n int64) int64 {
	return min(n, f.e.o.Stager.PartSize()*stagedMaxParts)
}

// errStagedShare is the cause of a refusal because the caller's other fills hold its share of the staged fills ([ownShare]).
var errStagedShare = errors.New("proxy: the caller's fills hold its share of what the replica stages")

// stagedRefusal says why a staged fill got no room.
type stagedRefusal struct {
	reason string
	// size is the room the fill asked for, received what had arrived of it: nothing for one of an announced length.
	size, received int64
	announced      bool
}

func (r *stagedRefusal) Error() string {
	return "proxy: no room for a staged fill of " + strconv.FormatInt(r.size, 10) + " bytes (" + r.reason + ")"
}

// inStagedRoom runs fill under the room of a staged fill (Q-STOR-716) and its part of the caller's share of the spool, which it gives back
// when fill returns or panics; one that is not staged runs as it is. A fill of an announced length reserves both first, and runs not at all
// when it finds no room; one whose stage holds every byte has no part to hold. One of unknown length reserves nothing yet: the stager asks for its room as the body arrives ([fetcher.stagedRoom]).
func (f *fetcher) inStagedRoom(ctx context.Context, contentLength int64, fill func() flightResult) flightResult {
	if !f.stages(contentLength) {
		return fill()
	}
	h := f.e.staged.hold(stagedCaller(f.charge))
	defer h.release()
	defer func() { f.part.Release() }()
	if contentLength < 0 {
		f.room = h
		return fill()
	}
	n := f.stagedLength(contentLength)
	if reason := h.raise(n); reason != "" {
		return f.stagedRefused(ctx, &stagedRefusal{reason: reason, size: n, announced: true})
	}
	if contentLength == f.res.from {
		return fill()
	}
	var err error
	if f.part, err = f.e.o.Spool.HoldPart(min(contentLength, f.e.o.Stager.PartSize()), f.rq.spoolKey()); err != nil {
		return f.shareHeld(err)
	}
	return fill()
}

// stagedRoom raises the room of a fill of unknown length to n bytes, the parts received and the next one, which the remote's limit may
// end before its last byte; the error is a [*stagedRefusal]. From the first call on the fill holds one part on its caller's share of the spool.
func (f *fetcher) stagedRoom(n int64) error {
	received := n - f.e.o.Stager.PartSize()
	n = f.stagedLength(n)
	if lim := f.limit(); lim > 0 {
		n = min(n, lim)
	}
	if reason := f.room.raise(n); reason != "" {
		return &stagedRefusal{reason: reason, size: n, received: received}
	}
	if f.part == nil {
		f.part = f.e.o.Spool.KeepPart(f.e.o.Stager.PartSize(), f.rq.spoolKey())
	}
	return nil
}

// crossed marks the refusal of a fill of size bytes above a caller's share (remote-curation.md R-CUR-034): an operator raises the share's
// percentage, or the bound itself where a caller may hold all of it.
func (b *stagedBound) crossed(size int64) errs.Option {
	var opts []errs.BoundOption
	if b.share < b.max {
		opts = append(opts, errs.RaisedBy(errs.RaisedByOperator, "proxy.staged_fills.max_caller_percent"))
	}
	return errs.WithBound(errs.BoundStagedFillBytes, b.share, size, opts...)
}

// stagedRefused is the answer, the count and the log line of a fill that found no room: one larger than the share is refused for good with
// 502 upstream_item_too_large, any other answers 503 with Retry-After, and a background request waits as one the spool refused (spool_busy,
// R-REPO-052). The answer is always whole: no client gets a byte of a file of unknown length before it is stored ([fetcher.tees]). A refusal
// for the caller's share is the leader's own ([fetcher.shareHeld]).
func (f *fetcher) stagedRefused(ctx context.Context, r *stagedRefusal) flightResult {
	b, caller := f.e.staged, stagedCaller(f.charge)
	f.e.m.stagedRefuse.WithLabelValues(r.reason).Inc()
	if f.e.throttle("staged_fills\x00"+r.reason, time.Minute) {
		total, own := b.reserved(caller)
		f.e.log.Warn("a remote fill found no room among the fills this replica stages in the object store",
			"repo", f.rq.Remote.Repo.Name, "reason", r.reason, "caller", caller, "size", r.size, "announced", r.announced, "received", r.received,
			"caller_bytes", own, "share_bytes", b.share, "reserved_bytes", total, "max_bytes", b.max)
	}
	switch {
	case r.reason == stagedTooLarge && r.announced:
		err := errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
			"The upstream item of "+strconv.FormatInt(r.size, 10)+" bytes is larger than one caller's share of the fills this replica stages ("+
				strconv.FormatInt(b.share, 10)+" bytes) and is never stored; an operator raises proxy.staged_fills.max_bytes or max_caller_percent.",
			b.crossed(r.size))
		f.clientFailure(ctx, err) // it cost a request and no body: nothing to remember, as a length above the limit (admitBody)
		return flightResult{err: err}
	case r.reason == stagedTooLarge:
		return f.refuse(ctx, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
			"The upstream item, whose length the upstream did not announce, is larger than one caller's share of the fills this replica stages ("+
				strconv.FormatInt(b.share, 10)+" bytes) and is not stored; an operator raises proxy.staged_fills.max_bytes or max_caller_percent.",
			b.crossed(r.size)), [32]byte{}, 0)
	case f.rq.background():
		return flightResult{own: &BackgroundWait{Reason: WaitSpoolBusy, After: spoolBusyWait}}
	case r.reason == stagedFullCaller:
		return f.shareHeld(errs.E(errs.Unavailable, errs.CodeUnavailable,
			"The fills you started hold your share of what this replica stages from upstreams (proxy.staged_fills.max_caller_percent); retry once one of them has ended.",
			errs.WithRetryAfter(stagedRetryAfter), errs.WithCause(errStagedShare)))
	default:
		return flightResult{err: errs.E(errs.Unavailable, errs.CodeUnavailable,
			"The fills in progress hold what this replica stages from upstreams (proxy.staged_fills.max_bytes); retry shortly.",
			errs.WithRetryAfter(stagedRetryAfter))}
	}
}
