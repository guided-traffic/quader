package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
)

// The background request of a mirror's pass (repositories-and-proxy.md R-REPO-053 to R-REPO-055, Q-REPO-149 to Q-REPO-152): a
// Request whose Priority is PriorityBackground. It takes a background slot (slots.go), never the clients' queue; its outcomes
// neither move nor reset the circuit of R-REPO-029 and it never probes; a rate-limit answer is a [*upstream.RateLimitError]
// and not the client classification; a client fetch can pre-empt it. The outcomes only the background request itself
// understands travel as flightResult.own, so that a client that joined the flight is never handed one of them.

// ErrPreempted is the error of a background request that a client fetch pre-empted (R-REPO-055), or that the yield of another
// process pre-empted: its upstream request was cancelled, nothing was stored and no negative entry was written. The mirror
// repeats the item later; it is neither a failure nor a rate limit.
var ErrPreempted = errors.New("proxy: the background fetch was pre-empted by a client fetch")

// The reasons of a [BackgroundWait].
const (
	// WaitCircuitOpen: the circuit of the repository is open (R-REPO-029, R-REPO-054): nothing was sent.
	WaitCircuitOpen = "circuit_open"
	// WaitUpstreamPause: the circuit is open because the upstream answered 429 and asked for a pause (R-REPO-029): nothing was sent.
	WaitUpstreamPause = errs.CodeUpstreamPause
	// WaitSpoolBusy: the spool refused admission (R-STOR-004, R-REPO-052): nothing was stored.
	WaitSpoolBusy = "spool_busy"
	// WaitServerBusy: the read of the fetched content found no room in the replica's memory (architecture.md Q-ARCH-1566): nothing was
	// stored.
	WaitServerBusy = errs.CodeServerBusy
	// WaitPace is in pace.go.
)

// spoolBusyWait is how long a background request that the spool, or the replica's memory, refused waits (R-REPO-052).
const spoolBusyWait = 5 * time.Second

// circuitWaitMax caps the wait for an open circuit: a client's success may close it at any time, so the mirror looks again at
// least this often (Q-REPO-150).
const circuitWaitMax = 5 * time.Second

// BackgroundWait is the error of a background request that was not sent, or whose body the spool refused, and that can be
// repeated after a wait: the circuit is open (the request reads it and never probes), the remote's pace has no turn to spare, the
// spool refused admission, or the replica's memory had no room.
type BackgroundWait struct {
	// Reason is [WaitCircuitOpen], [WaitUpstreamPause], [WaitSpoolBusy], [WaitServerBusy] or [WaitPace].
	Reason string
	// After is how long to wait before the request is repeated.
	After time.Duration
}

func (e *BackgroundWait) Error() string {
	return "proxy: the background request waits (" + e.Reason + ") for " + e.After.String()
}

// wait is the wait of a background request for an open circuit: until its next state change, at most [circuitWaitMax], at least a
// second.
func (c circuitHold) wait() *BackgroundWait {
	reason := WaitCircuitOpen
	if c.paused {
		reason = WaitUpstreamPause
	}
	return &BackgroundWait{Reason: reason, After: min(max(c.retryAfter, time.Second), circuitWaitMax)}
}

// refusal is the error of a request that finds the circuit open (R-REPO-025 step 7): a client is told that the upstream is assumed
// offline, or that it asked for a pause; a background request is told to wait.
func (c circuitHold) refusal(rq Request) error {
	if rq.Priority == PriorityBackground {
		return c.wait()
	}
	return c.miss()
}

// backgroundOutcome reports whether err is an outcome only a background request understands.
func backgroundOutcome(err error) bool {
	var w *BackgroundWait
	var rl *upstream.RateLimitError
	return errors.Is(err, ErrPreempted) || errors.As(err, &w) || errors.As(err, &rl)
}

// resultOf is the flightResult of an error: an outcome of a background request goes to the flight's leader alone, any other
// error is the flight's for everybody who waited for it.
func resultOf(err error) flightResult {
	if backgroundOutcome(err) {
		return flightResult{own: err}
	}
	return flightResult{err: err}
}

// isServerBusy reports whether err is the memory guard's refusal of a charge: Quader's own, never the upstream's (Q-ARCH-1566).
func isServerBusy(err error) bool {
	ee, ok := errs.As(err)
	return ok && ee.Code == errs.CodeServerBusy
}

// roomless logs a fetch that ended because its format found no room in the replica's memory, and tells a background request to
// wait and ask again, as when the spool is full; a client's request keeps the 503.
func (f *fetcher) roomless(res flightResult) flightResult {
	if !isServerBusy(res.err) {
		return res
	}
	f.e.log.Warn("the replica has no room now for what a remote fetches; it is not stored", "repo", f.rq.Remote.Repo.Name, "path", f.rq.Path)
	if f.rq.background() {
		return flightResult{own: &BackgroundWait{Reason: WaitServerBusy, After: spoolBusyWait}}
	}
	return res
}

// background reports whether the request is a mirror's.
func (r Request) background() bool { return r.Priority == PriorityBackground }

// rateLimited classifies the answer of the upstream to a background request as a rate limit (R-REPO-054): the typed error
// instead of the client classification. It reads at most [upstream.SlowDownSniffBytes] of the body of a 503. A client request
// never comes here, so a client's 503 SlowDown stays upstream_error.
func (f *fetcher) rateLimited(resp *http.Response) (flightResult, bool, []byte) {
	var body []byte
	switch resp.StatusCode {
	case http.StatusServiceUnavailable:
		body, _ = io.ReadAll(io.LimitReader(resp.Body, upstream.SlowDownSniffBytes))
	case http.StatusTooManyRequests, http.StatusForbidden:
		// The start of the answer is the failure's excerpt of a row of the download queue (R-CUR-011): the upstream's own words.
		body, _ = io.ReadAll(io.LimitReader(resp.Body, excerptBytes))
	default:
		return flightResult{}, false, nil
	}
	rl, ok := upstream.RateLimitOf(resp.StatusCode, resp.Header, body, f.e.now())
	if !ok {
		return flightResult{}, false, body
	}
	rl.Address, rl.Body = answeredAddress(resp, f.target), body
	return flightResult{own: &upstream.RateLimitError{RateLimit: rl, Repo: f.rq.Remote.Repo.Name.String()}, status: resp.StatusCode}, true, body
}

// roleMirror is the flight_role of the upstream log record of a background request (R-REPO-057).
const roleMirror = "mirror"

// The signal mirror_yield (R-REPO-055, Q-ARCH-286).

// Signals is what the engine needs of the signal path: raise mirror_yield and listen to it. *cluster.Signals implements it.
type Signals interface {
	Publish(area, payload string)
	Subscribe(ctx context.Context, area string, h cluster.SignalHandler) (cancel func(), err error)
}

// yieldEvery bounds how often a replica raises the signal for one repository (R-REPO-055).
const yieldEvery = time.Second

// raiseYield tells the processes that run background fetches of repository repoID that a client fetch of it waits for a slot:
// at most once per second and repository. The signal is simply lost while Valkey is unavailable (the path of
// cluster.Signals); a replica without signals raises none.
func (e *Engine) raiseYield(repoID int64) {
	if e.o.Signals == nil {
		return
	}
	id := strconv.FormatInt(repoID, 10)
	if !e.throttle("mirror_yield\x00"+id, yieldEvery) {
		return
	}
	e.o.Signals.Publish(cluster.AreaMirrorYield, id)
}

// onYield is the handler of mirror_yield: a payload names a repository, a batch without one counts for all of them.
func (e *Engine) onYield(payloads []string, coarse bool) {
	if coarse {
		e.slots.yieldAll()
	}
	for _, p := range payloads {
		if id, err := strconv.ParseInt(p, 10, 64); err == nil {
			e.slots.yield(id)
		}
	}
}

// listenSignals subscribes the engine to mirror_yield and flight_takeover. A replica without signals, or whose subscription fails,
// runs without: the background keeps within its share (R-REPO-055), and a client on another replica waits for the background fetch it
// would take over (R-REPO-026).
func (e *Engine) listenSignals() {
	if e.o.Signals == nil {
		return
	}
	var stops []func()
	for _, l := range []struct {
		area string
		h    cluster.SignalHandler
	}{{cluster.AreaMirrorYield, e.onYield}, {cluster.AreaFlightTakeover, e.onTakeover}} {
		cancel, err := e.o.Signals.Subscribe(e.base, l.area, l.h)
		if err != nil {
			e.log.Warn("subscribing to a signal of the background fetches failed; they keep within their share", "area", l.area, "error", err)
			continue
		}
		stops = append(stops, cancel)
	}
	e.stopSignals = func() {
		for _, stop := range stops {
			stop()
		}
	}
}

// A client's request takes an artifact from a background fetch (R-REPO-078 rule 1, Q-REPO-510): a background fetch of the item a
// client asks for, whose upstream exchange has not ended, is pre-empted at once instead of being waited for, and the client's request
// leads a fetch of its own once the flight is released. On this replica the client finds the flight ([Engine.preemptFlight]); on
// another replica it finds the flight lock held by a background fetch and raises flight_takeover with the flight's key, which the
// holder's process answers by pre-empting that fetch alone ([Engine.raiseTakeover], [Engine.onTakeover]). A background fetch past its
// exchange holds no running background fetch any more ([slotHold.exchanged]) and is waited for (H-2927).
//
// A take-over opens no yield window (Q-REPO-604): the client is not short of a slot, it takes the item's fetch over, so the remote's
// other background fetches go on. Its own fetch then takes a slot as any client fetch does, and raises mirror_yield if it has to wait
// for one (R-REPO-055).

// preemptFlight is rule 1 on this replica: a client's request that joins the flight of a background request pre-empts that request's
// fetch while its exchange runs. One whose own fetch would find its caller's part held waits for that fetch ([Engine.mayTakeOver]).
func (e *Engine) preemptFlight(rq Request, st *reqState, fl *flight) {
	if fl.bg == nil || !e.mayTakeOver(rq) {
		return
	}
	e.takeOver(fl, e.clientOf(rq, st))
}

// onTakeover is the handler of flight_takeover: a payload is a flight's key, with the mark of its client, and the background fetch
// that leads that flight on this process is taken over ([Engine.takeOver]). Anything else does nothing, a batch without payloads
// included: it names no flight, and no replica raises one.
func (e *Engine) onTakeover(payloads []string, _ bool) {
	type take struct {
		fl *flight
		c  client
	}
	var takes []take
	e.fmu.Lock()
	for _, p := range payloads {
		key, c := readTakeover(p)
		if fl, ok := e.flights[key]; ok && fl.bg != nil {
			takes = append(takes, take{fl, c})
		}
	}
	e.fmu.Unlock()
	for _, t := range takes {
		e.takeOver(t.fl, t.c)
	}
}

// slotLeader is the background slot a request leads its flight under: the slot of the item it was taken for. A discovery document
// resolved under the item's slot leads under none, so a client that asks for that document does not pre-empt the item's fetch.
func slotLeader(rq Request) *bgSlot {
	if rq.slot == nil || !rq.slot.owns(rq) {
		return nil
	}
	return rq.slot
}

// acquireFlight takes the cross-replica lock of a flight; the lock of a background request's item names its holder as one.
func (e *Engine) acquireFlight(ctx context.Context, f kv.FlightKey, rq Request) (*kv.FlightHold, bool, error) {
	if slotLeader(rq) != nil {
		return e.o.Flights.AcquireBackground(ctx, f)
	}
	return e.o.Flights.Acquire(ctx, f)
}

// raiseTakeover is rule 1 across replicas: a flight that is about to wait for another process's, held for a background fetch, raises
// flight_takeover with the flight's key and the mark of its clients, at most once a second per flight and kind of mark. The holder pre-empts
// that fetch unless it is past its exchange, and releases the flight failed, which ends the wait. The fetch that follows is that of rq,
// which leads the flight: while it could not run ([Engine.mayTakeOver]), nothing is raised, whoever waits. A lock that cannot be read raises
// nothing: the flight waits as R-REPO-026 says.
func (e *Engine) raiseTakeover(ctx context.Context, f kv.FlightKey, rq Request, fl *flight) {
	if e.o.Signals == nil || rq.background() {
		return
	}
	m, err := e.o.Flights.Marks(ctx, f)
	fl.mu.Lock()
	fl.behind, fl.told = err == nil && m.Background, nil
	fl.mu.Unlock()
	if err == nil && m.Background && e.mayTakeOver(rq) {
		e.tellHolder(f, fl, e.takesOver(fl))
	}
}

// tellHolder raises the signal for the clients c of fl, unless one of its kind went out within the second: [Engine.tellsMore] finds then
// that the holder was not told.
func (e *Engine) tellHolder(f kv.FlightKey, fl *flight, c client) {
	if !e.throttle("flight_takeover\x00"+f.String()+c.mark(), yieldEvery) {
		return
	}
	e.o.Signals.Publish(cluster.AreaFlightTakeover, takeoverPayload(f, c))
	fl.mu.Lock()
	defer fl.mu.Unlock()
	fl.told = &c
}

// tellsMore says that a background fetch holds the lock fl waits for and that its process does not know yet what fl's clients would get of
// the fetch of rq, which leads fl: the signal was left out, a client joined that gets more, or rq could not fetch before.
func (e *Engine) tellsMore(rq Request, fl *flight) (c client, ok bool) {
	fl.mu.Lock()
	behind, told := fl.behind, fl.told
	fl.mu.Unlock()
	if !behind || !e.mayTakeOver(rq) {
		return client{}, false
	}
	c = e.takesOver(fl)
	if told != nil {
		c = told.with(c)
	}
	return c, told == nil || c != *told
}

// takesOver is what the clients that wait for fl would get of a fetch that one of them leads, all in one.
func (e *Engine) takesOver(fl *flight) (c client) {
	fl.mu.Lock()
	defer fl.mu.Unlock()
	for st, rq := range fl.asks {
		c = c.with(e.clientOf(rq, st))
	}
	return c
}

// The marks end the payload of a flight_takeover, by what the client would get early of a fetch of its own ([client]): nothing, only a file
// that is spooled (it asks for a part, and the replica keeps no window of a staged file), only one that is staged (it asks for the whole
// file with what the stored file answers), or a file from a byte on, whose number follows. Without a mark it is the file from its start.
const (
	heldMark   = ".held"
	partMark   = ".part"
	stagedMark = ".staged"
	fromMark   = ".from="
)

// mark is the kind of the client's mark, "" for none.
func (c client) mark() string {
	switch {
	case c.spooled && c.staged && c.from > 0:
		return fromMark
	case c.spooled && c.staged:
		return ""
	case c.spooled:
		return partMark
	case c.staged:
		return stagedMark
	}
	return heldMark
}

// takeoverPayload is the payload of flight_takeover: the flight's key, and the mark of its client.
func takeoverPayload(f kv.FlightKey, c client) string {
	p := f.String() + c.mark()
	if c.mark() == fromMark {
		p += strconv.FormatInt(c.from, 10)
	}
	return p
}

// readTakeover reads a payload of flight_takeover.
func readTakeover(p string) (key string, c client) {
	key, mark, marked := strings.Cut(p, ".")
	if n, ok := strings.CutPrefix("."+mark, fromMark); ok {
		if from, err := strconv.ParseInt(n, 10, 64); err == nil && from > 0 {
			return key, client{spooled: true, staged: true, from: from}
		}
		return p, client{}
	}
	switch "." + mark {
	case partMark:
		return key, client{spooled: true}
	case stagedMark:
		return key, client{staged: true}
	case heldMark:
		return key, client{}
	}
	if marked {
		return p, client{} // no payload of a replica: it names no flight
	}
	return key, client{spooled: true, staged: true}
}

// bgSlot is the background slot a pass's request holds while it goes through the flights of R-REPO-026 (Q-REPO-179). It is taken
// before the request enters collapse, so that a request that may not run yet (the share is full, a client waits, the yield window of
// the signal is open) holds no cross-replica lock and no flight a client could join. The fetch that the request leads runs under the
// slot's fate: a pre-emption cancels it; the end of the pass's context cancels it unless a follower of this replica joined its flight
// (a client then waits for it, and it finishes).
type bgSlot struct {
	ctx context.Context
	// hold is the slot's hold; the fetch of the item the slot was taken for returns its share when its upstream exchange ends
	// (Q-REPO-235).
	hold *slotHold
	// path, variant and kind identify that item: a discovery document resolved under the same slot is another one.
	path    string
	variant string
	kind    Kind
	// waitTaken is set by the first upstream request sent under the slot, which reports the slot's wait; later ones report 0.
	waitTaken atomic.Bool
	mu        sync.Mutex
	fls       []*flight
}

// owns reports whether the request is the one the slot was taken for.
func (b *bgSlot) owns(rq Request) bool {
	return rq.Path == b.path && rq.Variant == b.variant && rq.Kind == b.kind
}

// takeWait returns the slot's wait for the first upstream request sent under it, 0 for every later one.
func (b *bgSlot) takeWait() time.Duration {
	if b.waitTaken.Swap(true) {
		return 0
	}
	return b.hold.wait
}

// joined reports whether a client waits for a flight the slot's request leads.
func (b *bgSlot) joined() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, fl := range b.fls {
		if fl.awaited() {
			return true
		}
	}
	return false
}

// link returns the context a fetch under the slot runs under, and the function that ends the link.
func (b *bgSlot) link(ctx context.Context, fl *flight) (context.Context, func()) {
	c, cancel := context.WithCancelCause(ctx)
	b.mu.Lock()
	b.fls = append(b.fls, fl)
	b.mu.Unlock()
	stop := context.AfterFunc(b.ctx, func() {
		cause := context.Cause(b.ctx)
		if errors.Is(cause, ErrPreempted) || !fl.awaited() {
			fl.runEnded.Store(true) // a client may join from here on, and wait for what is cancelled ([Engine.runFlight])
			cancel(cause)
		}
	})
	return c, func() {
		stop()
		b.mu.Lock()
		b.fls = slices.DeleteFunc(b.fls, func(x *flight) bool { return x == fl })
		b.mu.Unlock()
		cancel(nil)
	}
}

// holdBackground takes the background slot of a background request before it enters the flights; a request that holds one
// already (the discovery document a fetch resolves) and every client request pass through. The returned context is the one the
// request waits under: a pre-emption ends it with the cause ErrPreempted.
func (e *Engine) holdBackground(ctx context.Context, rq Request) (Request, context.Context, func(), error) {
	if !rq.background() || rq.slot != nil {
		return rq, ctx, func() {}, nil
	}
	rem := rq.Remote
	budget := rem.Settings.Limits.MaxConcurrentFetches
	ceiling := rq.Ceiling
	if ceiling <= 0 {
		ceiling = BackgroundShare(budget, rem.Settings.Mirror.Concurrency)
	}
	b := &bgSlot{path: rq.Path, variant: rq.Variant, kind: rq.Kind}
	sctx, hold, err := e.slots.acquireBackgroundJoined(ctx, rem.id, budget, ceiling, b.joined, rq.IgnoresYield)
	if err != nil {
		return rq, ctx, nil, err
	}
	b.ctx, b.hold = sctx, hold
	rq.slot = b
	return rq, sctx, hold.release, nil
}
