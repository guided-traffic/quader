package proxy

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/cluster/kv"
)

// A part that begins storage.uploads.part_size or more into a file waits on for a fetch on another replica that moves and that nothing of
// its own request paces (R-REPO-026, Q-REPO-142110): a fetch of this replica's own begins at the file's first byte and reaches the part's
// place no sooner. The holder says so with the second mark of its flight lock, and takes it back when that changes.
//
//	holder: marked its lock (beside.go), then every half [paceWindow] ──▶ moves and unpaced? sets .free : takes it back
//
//	waiter: the bound ends, every request of the flight is such a part, .free stands ──▶ looks at the entry, waits on
//	             every [takeoverGrace]: .free gone, or a request of another kind joined ──▶ looks at the entry, then fetches

// errFollowed ends a wait past the bound for a client's fetch that says no longer that it moves unpaced, or that a request joined which
// does not follow it.
var errFollowed = errors.New("proxy: the holder's fetch is followed no longer")

// firstByte is where what a client's GET asks of the file for rq begins: the lowest first byte of its ranges. 0 is the file's start, and
// stands for a header that does not say it as well: a range from the end, of a file whose length nobody knows yet, one that is no byte
// range, and ranges that an If-Range may set aside, since only a digest announced beforehand names the stored file's validator.
func firstByte(rq Request, h http.Header) int64 {
	if ir := strings.TrimSpace(h.Get("If-Range")); ir != "" && ir != streamedETag(rq) {
		return 0
	}
	unit, ranges, ok := strings.Cut(h.Get("Range"), "=")
	if !ok || !strings.EqualFold(strings.TrimSpace(unit), "bytes") {
		return 0
	}
	lowest := int64(math.MaxInt64)
	for spec := range strings.SplitSeq(ranges, ",") {
		first, last, ok := strings.Cut(strings.TrimSpace(spec), "-")
		from, err := strconv.ParseInt(first, 10, 64)
		if !ok || err != nil || from < 0 {
			return 0
		}
		if to, err := strconv.ParseInt(last, 10, 64); last != "" && (err != nil || to < from) {
			return 0
		}
		lowest = min(lowest, from)
	}
	return lowest
}

// farPart says that a request asks for a part that begins a part of a staged fill or more into the file. A replica without a stager knows
// none.
func (e *Engine) farPart(rq Request, st *reqState) bool {
	return rq.Kind == Artifact && e.o.Stager != nil && st.begins >= max(e.o.Stager.PartSize(), 1)
}

// counts notes a request that waits for fl until left is called: as one that would read a fetch of its own as it comes
// ([flight.streamsTo]), as one that may take over a background fetch the flight waits for, and as one that waits no longer than the bound.
func (e *Engine) counts(fl *flight, rq Request, st *reqState) (left func()) {
	unstream, unask := fl.streamsTo(rq, st, e.clientOf(rq, st)), fl.asksFor(rq, st)
	if e.farPart(rq, st) {
		return func() { unask(); unstream() }
	}
	fl.near.Add(1)
	return func() { fl.near.Add(-1); unask(); unstream() }
}

// asksFor notes a client's request that waits for the flight until left is called.
func (fl *flight) asksFor(rq Request, st *reqState) (left func()) {
	if rq.background() {
		return func() {}
	}
	fl.mu.Lock()
	defer fl.mu.Unlock()
	if fl.asks == nil {
		fl.asks = map[*reqState]Request{}
	}
	fl.asks[st] = rq
	return func() {
		fl.mu.Lock()
		defer fl.mu.Unlock()
		delete(fl.asks, st)
	}
}

// follow says on the lock of a client's flight whether its fetch moves and nothing of its own request paces it.
func (e *Engine) follow(fl *flight, t *transfer) {
	_, moves := e.moving(fl)
	e.say(fl, moves && !t.isPaced())
}

// say puts on the lock of fl whether its fetch may be followed.
func (e *Engine) say(fl *flight, on bool) {
	switch h := fl.lock.Load(); {
	case h == nil:
	case e.followHold != nil:
		e.followHold(h, on)
	default:
		h.Follow(on)
	}
}

// waitsFor is who answers for a wait past proxy.fetch_wait_timeout_seconds, which would fetch the whole file beside the holder.
type waitsFor uint8

const (
	// waitsForNobody: the bound ends the wait.
	waitsForNobody waitsFor = iota
	// waitsForBackground: a background fetch that let the client wait and goes on while it moves (Q-REPO-734).
	waitsForBackground
	// waitsForClient: a client's fetch that moves unpaced, for a flight every request of which is a part far into the file.
	waitsForClient
)

// waitsOn says who answers for the wait of fl when its bound ends, by one read of the lock. On a replica that drains nobody does.
func (e *Engine) waitsOn(ctx context.Context, f kv.FlightKey, fl *flight) waitsFor {
	if e.draining.Load() {
		return waitsForNobody
	}
	m, err := e.o.Flights.Marks(ctx, f)
	switch {
	case err != nil:
		return waitsForNobody
	case m.Watched && m.Background:
		return waitsForBackground
	case m.Free && fl.near.Load() == 0:
		return waitsForClient
	}
	return waitsForNobody
}

// unfollowed says that the holder of a client's fetch took back that it moves unpaced. A lock that is gone, one that a new holder has just
// taken, and a Valkey that does not answer are the wait's own to see.
func unfollowed(m kv.Marks) bool { return m.Watched && !m.Free }
