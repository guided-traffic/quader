package proxy

import (
	"strconv"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/limits"
)

// The bound on the fills a replica stages in the object store (storage.md R-STOR-118, Q-STOR-716). A staged fill holds the spool one
// part at a time, so the spool's budget no longer bounds how many run at once: this does, by the bytes they announced. A fill reserves
// its length before its first byte, against proxy.staged_fills.max_bytes of the replica and against its caller's share of it
// (max_caller_percent), and gives it back when it ends, however it ends. Per replica in memory, as the fetch slots are.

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

// stagedHold is the room of one staged fill; release gives it back once, and a nil hold does nothing.
type stagedHold struct {
	b      *stagedBound
	caller string
	n      int64
	once   sync.Once
}

// reserve takes n bytes for a fill that caller leads, or names why it cannot: [stagedTooLarge] for a fill above the share, which no
// caller can ever stage, [stagedFullCaller] when the caller's fills hold its share, [stagedFullReplica] when the replica's hold the whole
// bound.
func (b *stagedBound) reserve(caller string, n int64) (*stagedHold, string) {
	if b == nil {
		return nil, ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case n > b.share:
		return nil, stagedTooLarge
	case b.byCaller[caller]+n > b.share:
		return nil, stagedFullCaller
	case b.held+n > b.max:
		return nil, stagedFullReplica
	}
	b.held += n
	b.byCaller[caller] += n
	b.m.stagedBytes.Set(float64(b.held))
	return &stagedHold{b: b, caller: caller, n: n}, ""
}

// release gives the hold's bytes back.
func (h *stagedHold) release() {
	if h == nil {
		return
	}
	h.once.Do(func() {
		b := h.b
		b.mu.Lock()
		defer b.mu.Unlock()
		b.held -= h.n
		if b.byCaller[h.caller] -= h.n; b.byCaller[h.caller] <= 0 {
			delete(b.byCaller, h.caller)
		}
		b.m.stagedBytes.Set(float64(b.held))
	})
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

// stagedLength is what a staged fill reserves: its announced length, or for one of unknown length the remote's limit; at most what
// 10,000 parts hold, beyond which the stager refuses the body anyway.
func (f *fetcher) stagedLength(contentLength int64) int64 {
	most := f.e.o.Stager.PartSize() * stagedMaxParts
	n := contentLength
	if n < 0 {
		n = most
		if lim := f.limit(); lim > 0 {
			n = lim
		}
	}
	return min(n, most)
}

// inStagedRoom runs fill under the room of a staged fill (Q-STOR-716): a fill the stager stages reserves its length first and gives it
// back when fill returns or panics; one that is not staged runs as it is. A fill that finds no room runs not at all: a fill larger than
// the share is refused for good with 502 upstream_item_too_large, any other answers 503 with Retry-After, and a background request waits
// as one the spool refused (spool_busy, R-REPO-052).
func (f *fetcher) inStagedRoom(contentLength int64, fill func() flightResult) flightResult {
	if !f.stages(contentLength) {
		return fill()
	}
	n := f.stagedLength(contentLength)
	if b := f.e.staged; contentLength < 0 && b != nil {
		n = min(n, b.share) // a body of unknown length is not refused for good before its first byte
	}
	caller := stagedCaller(f.charge)
	h, reason := f.e.staged.reserve(caller, n)
	if reason == "" {
		defer h.release()
		return fill()
	}
	return f.stagedRefused(reason, caller, n)
}

// stagedRefused is the answer, the count and the log line of a fill that found no room.
func (f *fetcher) stagedRefused(reason, caller string, n int64) flightResult {
	b := f.e.staged
	f.e.m.stagedRefuse.WithLabelValues(reason).Inc()
	if f.e.throttle("staged_fills\x00"+reason, time.Minute) {
		total, own := b.reserved(caller)
		f.e.log.Warn("a remote fill found no room among the fills this replica stages in the object store",
			"repo", f.rq.Remote.Repo.Name, "reason", reason, "caller", caller, "size", n, "caller_bytes", own, "share_bytes", b.share,
			"reserved_bytes", total, "max_bytes", b.max)
	}
	switch {
	case reason == stagedTooLarge:
		return flightResult{err: errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
			"The upstream item of "+strconv.FormatInt(n, 10)+" bytes is larger than one caller's share of the fills this replica stages ("+
				strconv.FormatInt(b.share, 10)+" bytes) and is never stored; an operator raises proxy.staged_fills.max_bytes or max_caller_percent.")}
	case f.rq.background():
		return flightResult{own: &BackgroundWait{Reason: WaitSpoolBusy, After: spoolBusyWait}}
	case reason == stagedFullCaller:
		return flightResult{err: errs.E(errs.Unavailable, errs.CodeUnavailable,
			"The fills you started hold your share of what this replica stages from upstreams (proxy.staged_fills.max_caller_percent); retry once one of them has ended.",
			errs.WithRetryAfter(stagedRetryAfter))}
	default:
		return flightResult{err: errs.E(errs.Unavailable, errs.CodeUnavailable,
			"The fills in progress hold what this replica stages from upstreams (proxy.staged_fills.max_bytes); retry shortly.",
			errs.WithRetryAfter(stagedRetryAfter))}
	}
}
