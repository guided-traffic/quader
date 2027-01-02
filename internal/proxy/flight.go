package proxy

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The reasons a fetch goes on without the cross-replica lock
// (quader_flight_lock_bypass_total, R-ARCH-033).
const (
	bypassValkey      = "valkey_unavailable" //nolint:gosec // G101: a metric label, not a credential
	bypassWaitTimeout = "wait_timeout"
	bypassDraining    = "draining"
	// bypassHolderLong: the holder said that its fetch goes on, and a client of this replica reads one beside it from the first byte on.
	bypassHolderLong = "holder_long"
)

// The roles of the flight_role field of the upstream log (R-OPS-011, Q-REPO-92). The
// role says how the request that sent the upstream request got to be the one that
// sends it.
const (
	// roleLeader: it fetches without having joined or waited for another request's
	// flight first: it holds the cross-replica lock, or no lock was needed or
	// available.
	roleLeader = "leader"
	// roleFollower: it first joined a flight of this replica, which ended without an
	// entry to read, and then fetched itself.
	roleFollower = "follower"
	// roleWaiter: it first waited for another replica's flight, which ended without
	// an entry (the holder failed, its lock expired, or the wait bound ran out) or
	// goes on (errBeside), and then fetched itself.
	roleWaiter = "waiter"
)

// maxRounds bounds how often a request joins a new flight after the previous one
// ended with nothing for it to read.
const maxRounds = 3

// flightResult is what a flight hands to everybody who waited for it.
type flightResult struct {
	// doc is the metadata document the flight stored, or served unstored.
	doc *Document
	// negative: the upstream answered 404 or 410 and a negative entry was recorded.
	negative bool
	// askedAt is when the upstream was asked for what a negative result says it lacks, on the clock of the replica that asked.
	askedAt time.Time
	// stored: an artifact entry exists now; the requests read it.
	stored bool
	// linked: the entry is the content of another path of the repository, linked without an upstream request (Q-OCI-280).
	linked bool
	// unstored is the object store's error for which what was fetched is not stored: a document is served all the same (doc), an artifact
	// went to the clients that read it while it arrived (sent), and to nobody of a background fetch. It answers nobody else
	// ([unstoredAnswer]); err is set beside it where nobody else may fetch for itself either.
	unstored error
	sent     bool
	// err: the fetch failed; every request applies its own fallback (stale copy).
	err error
	// status is the upstream status of a failed fetch, for Cache-Status.
	status int
	// own is an outcome only the background request that led the flight understands: it was pre-empted, the circuit is
	// open, the spool refused admission, or the upstream rate-limited it. It answers nobody else, so a client that joined
	// the flight finds the result empty and fetches for itself with the classification of R-REPO-029 (R-REPO-055).
	own error
	// unrepaired: the fill committed and left the entry lost (a format kept the stored document, Q-REPO-205); err says so.
	// The flight is released stored, so that a waiter elsewhere does not fetch the same again.
	unrepaired bool
	// passed: the artifact went to its client whole and was not stored, as pass-through asks (R-REPO-044); it is in no flight.
	passed bool
}

// usable reports whether the result answers the requests that waited for it. An
// empty result (an artifact streamed to its leader's client only, a refresh that
// could not be stored, an outcome of a background request that is its own) leaves the followers to fetch themselves.
func (r flightResult) usable() bool { return r.err != nil || r.usableStored() }

// usableStored reports whether the flight left something to read: a document, an artifact or a negative entry.
func (r flightResult) usableStored() bool { return r.doc != nil || r.negative || r.stored }

// flight is the fetch of one cache entry on this replica: one request leads, the
// others on this replica join it (R-REPO-026 step 2).
type flight struct {
	done   chan struct{}
	joined atomic.Int64
	res    flightResult
	// bg is the background slot of the request that leads the flight, nil for a client's: a client's request that finds the flight
	// takes it over while its upstream exchange runs (R-REPO-078 rule 1). Set when the flight is made, never changed.
	bg *bgSlot
	// key is the flight's key, by which the replica remembers that its background fetch was taken over ([takenOver]).
	key string
	// runEnded says that the fetch was cancelled because the background request that led it has gone.
	runEnded atomic.Bool
	flightTakeover
	// arriving is the file the flight receives, for the requests that read it meanwhile; arrived closes when it is there, and is nil for a
	// fetch nobody joins (arriving.go).
	arriving atomic.Pointer[arriving]
	arrived  chan struct{}
	lead     leadReader
	// contest is whose request leads the flight, and whether another caller waits for it; nil for a fetch nobody joins.
	contest *contest
	// version is the version of its repository's settings that the request which leads the flight holds ([flight.staleSettings]).
	version int64
	// streams counts the requests that wait for the flight and would read a fetch of its own from the first byte on ([flight.streamsTo]).
	streams atomic.Int64
	// near counts the requests that wait for the flight and are no part far into the file ([Engine.farPart]).
	near atomic.Int64
	// asks are the client's requests that wait for the flight, behind says that it waits for a background fetch of another process, and told
	// what that process was told of them, nil for nothing ([Engine.raiseTakeover]). mu guards them.
	asks   map[*reqState]Request
	behind bool
	told   *client

	// The fetch's place while it waits (R-REPO-026): until the fetch holds its slot, it is cancelled with errAbandoned when the
	// last request that waits for it has lost its client, so that a fetch nobody waits for does not queue outside
	// server.max_in_flight and the memory guard. Once it holds its slot it runs to its end, bounded by the slots (R-REPO-040).
	mu        sync.Mutex
	waiting   int                     // the requests that wait and whose client is still there
	committed bool                    // the fetch holds its slot
	abandoned bool                    // the last waiter left before the fetch held its slot
	cancel    context.CancelCauseFunc // the fetch's context, set by runFlight
}

// awaited says that a client waits for the flight: a follower of this replica, or one of another that the flight's background fetch let
// wait ([Engine.takeOver]).
func (fl *flight) awaited() bool { return fl.joined.Load() > 0 || fl.watched.Load() }

// errAbandoned ends a fetch whose every waiter left before it held its slot, and one whose background run ended while nobody waited: an
// outcome of the flight's own, so a request that joins it late finds it empty and fetches for itself.
var errAbandoned = errors.New("proxy: every request that waited for the fetch has gone")

// enter counts a request that waits for the flight.
func (fl *flight) enter() {
	fl.mu.Lock()
	fl.waiting++
	fl.mu.Unlock()
}

// leave is a waiter whose client has gone: the last one cancels a fetch that does not hold its slot yet.
func (fl *flight) leave() {
	fl.mu.Lock()
	defer fl.mu.Unlock()
	if fl.waiting--; fl.waiting > 0 || fl.committed {
		return
	}
	fl.abandoned = true
	if fl.cancel != nil {
		fl.cancel(errAbandoned)
	}
}

// bind gives the fetch a context the last waiter's leaving cancels; a flight its waiters left before it began is cancelled at once.
func (fl *flight) bind(ctx context.Context) (context.Context, context.CancelCauseFunc) {
	c, cancel := context.WithCancelCause(ctx)
	fl.mu.Lock()
	fl.cancel = cancel
	if fl.abandoned {
		cancel(errAbandoned)
	}
	fl.mu.Unlock()
	return c, cancel
}

// commit records that the fetch holds its slot, from which on it outlives its clients. It reports false when the fetch was
// abandoned before: the caller gives the slot back and sends nothing.
func (fl *flight) commit() bool {
	fl.mu.Lock()
	defer fl.mu.Unlock()
	if fl.abandoned {
		return false
	}
	fl.committed = true
	return true
}

// reqState is what a request carries through the collapsing protocol.
type reqState struct {
	// role is the flight_role of the request's upstream request.
	role string
	// collapsed: the response comes from another request's fetch.
	collapsed bool
	// firstValidatedUs is the validated_at the request read at step 4, 0 when it
	// found no entry. An entry whose validated_at differs counts as fresh for the
	// request whatever its period (R-REPO-027).
	firstValidatedUs int64
	// restoredAt is the restore bound of EnsureCurrent; zero for none.
	restoredAt time.Time
	// refresh bounds the client's wait for a refresh when it has a stale copy to serve
	// (R-REPO-027); zero waits for the flight.
	refresh time.Duration
	// stream is the client of a request for the whole artifact, nil for any other request: its own fetch writes to it while it stages the
	// file or passes it on, and what it could not store.
	stream *stream
	// streamed is the body the stream gave the leader's client whole, stored or not: the download Request.Streamed records
	// (Q-REPO-331, Q-REPO-605). Written by the fetch before the flight's result, read after it.
	streamed *Delivered
	// reader is the client of a request that is answered from the file while it arrives, nil for one that waits for the stored entry; answer
	// is what that answer returned, read after endAnswered (arriving.go).
	reader http.ResponseWriter
	answer error
	// lost says that the request found its item lost (its object missing or damaged) before it entered the flight, and
	// sawLost that a re-check under the flight found it lost still (Q-REPO-205).
	lost, sawLost bool
	// damage is the content state of the lost item of a client's request (missing or corrupt): the cause of its fetch, which a
	// failure of the fetch names (Q-REPO-701); "" for every other request.
	damage string
	// fetched is set when this request's own fetch ran, as the flight's leader or outside a flight. A request that joined
	// a flight and led a later round has collapsed and fetched; Fill repeats a client's failed flight only if it fetched nothing
	// itself (Q-REPO-180).
	fetched atomic.Bool
	// begins is the first byte of what a client's GET asks for, 0 for the whole file and where its headers do not say it ([firstByte]).
	begins int64
	// get says the client's request is a GET: an artifact fetch for it takes the parallel lease at step 9a (R-LIM-021).
	get bool
	// budget is the refusal of step 9a of this request's own fetch (R-LIM-022), written by the fetch before the flight's
	// result: the flight ends with an outcome of its own, so a request that waited fetches for itself under its own budget.
	budget error
	// share is the refusal of this request's own fetch because its caller's other requests hold a share of the caller's own
	// ([ownShare]), written as budget is: whoever waited for the flight has a share of its own and fetches for itself.
	share error
	// holdsStale says that the client's request has a stored document it may be served when the refresh finds no turn of the remote's pace
	// (pace.go): the refresh does not wait for one.
	holdsStale bool
	// beside says that this request's own fetch runs beside another replica's, whose lock says that it goes on: it looks for no stage
	// ([fetcher.resume]). Written before the fetch, on the flight's goroutine.
	beside bool
}

// fromOthers says that the answer comes from another request's fetch alone: a request that joined a flight and led a later round fetched
// for itself.
func (st *reqState) fromOthers() bool { return st.collapsed && !st.fetched.Load() }

type waitEnd uint8

const (
	endDone waitEnd = iota
	// endTimeout: the refresh timeout ran out; serve the stale copy.
	endTimeout
	// endGone: the client's context ended.
	endGone
	// endAnswered: the request was answered from the arriving file.
	endAnswered
)

// staleSettings says that the flight ended because the request that led it holds settings of its repository that are not the stored ones,
// and that rq holds newer ones (Q-REPO-8400): the refusal is the leader's own.
func (fl *flight) staleSettings(rq Request) bool {
	return rq.Remote.Repo.Version > fl.version && errors.Is(fl.res.err, upstream.ErrVersionNotStored)
}

// joinOrLead returns the flight of key on this replica, or makes one that rq leads.
func (e *Engine) joinOrLead(key string, rq Request) (*flight, bool) {
	e.fmu.Lock()
	defer e.fmu.Unlock()
	if fl, ok := e.flights[key]; ok {
		return fl, false
	}
	fl := &flight{
		done: make(chan struct{}), arrived: make(chan struct{}),
		bg: slotLeader(rq), key: key, contest: newContest(rq.spoolKey()), version: rq.Remote.Repo.Version,
	}
	e.flights[key] = fl
	return fl, true
}

func (e *Engine) endFlight(key string, fl *flight) {
	e.fmu.Lock()
	if e.flights[key] == fl {
		delete(e.flights, key)
	}
	e.fmu.Unlock()
	e.endTakeover(fl)
	close(fl.done)
}

// await waits for a flight, for the end of the refresh timeout, or for the client.
func (e *Engine) await(ctx context.Context, fl *flight, deadline time.Time) waitEnd {
	var timeout <-chan time.Time
	if !deadline.IsZero() {
		t := time.NewTimer(time.Until(deadline))
		defer t.Stop()
		timeout = t.C
	}
	select {
	case <-fl.done:
		return endDone
	case <-timeout:
		return endTimeout
	case <-ctx.Done():
		return endGone
	}
}

// awaitOrLeave is await for a request that entered the flight: a request whose client has gone leaves it (R-REPO-026). A request
// whose refresh timeout ended serves its stale copy and stays counted: the fetch refreshes an entry the cache holds, which no caller
// multiplies by inventing names.
func (e *Engine) awaitOrLeave(ctx context.Context, fl *flight, deadline time.Time) waitEnd {
	end := e.await(ctx, fl, deadline)
	if end == endGone {
		fl.leave()
	}
	return end
}

// collapse is steps 2 to 6 of R-REPO-026 for a request that has found nothing it can
// serve: it joins the flight of the replica, or leads one. It returns when the
// flight has ended and its result is the request's answer, or earlier when the
// refresh timeout ends, the client goes, or the request was answered from the file while
// it arrived.
//
// A request whose client request came back from a remote's upstream (the installation's own loop mark, R-REPO-025) is refused
// here, before it joins a flight: it may be the inner request of the very flight it would join, which waits for its answer, so
// joining would end only at the read timeout. Every fetch of an artifact, a document and a background fill passes here; a stored
// copy was served before, and nothing of the refusal reaches the circuit or the negative cache.
func (e *Engine) collapse(ctx context.Context, rq Request, st *reqState) (flightResult, waitEnd) {
	if err := e.o.HopMark.Refuse(ctx); err != nil {
		return flightResult{err: err}, endDone
	}
	f := rq.Remote.flightKey(rq.Path, rq.Variant)
	key := f.String()
	var deadline time.Time
	if st.refresh > 0 {
		deadline = time.Now().Add(st.refresh)
	}
	for round := 0; ; round++ {
		fl, leader := e.joinOrLead(key, rq)
		fl.enter()
		left := e.counts(fl, rq, st)
		if leader {
			fl.lead.waits = readsOwn(rq, st) // before the fetch begins
			panics.Go(e.log, "a remote's fetch", func() { e.runFlight(ctx, f, key, fl, rq, st) }, nil)
			end := e.awaitReading(ctx, fl, deadline, rq, st, true)
			left()
			if end == endDone {
				return fl.res, end
			}
			return flightResult{}, end
		}
		st.collapsed = true
		if !rq.background() {
			fl.contest.join(rq.Caller.SpoolKey)
		}
		e.preemptFlight(rq, st, fl)
		fl.joined.Add(1)
		end := e.awaitReading(ctx, fl, deadline, rq, st, false)
		left()
		if end != endDone {
			return flightResult{}, end
		}
		if fl.res.usable() && !fl.staleSettings(rq) {
			res := fl.res
			res.err = errs.ForRequest(res.err, observability.RequestID(ctx))
			return res, endDone
		}
		if !rq.background() && fl.contest.answers(fl.res.own, rq.Caller.SpoolKey) {
			st.share = fl.res.own
			return fl.res, endDone
		}
		// The flight served its own client only (pass-through), stored nothing or was refused for its leader's older settings: look
		// again, and fetch ourselves when there is still nothing to read.
		res, ok, err := e.recheck(ctx, rq, st)
		if err != nil {
			return flightResult{err: err}, endDone
		}
		if ok {
			return res, endDone
		}
		st.role = roleFollower
		if round+1 >= maxRounds {
			return e.fetchDirect(ctx, rq, st, deadline)
		}
	}
}

// fetchDirect fetches outside any flight: the request has waited for flights that
// left nothing to read and nothing is shared afterwards. The fetch runs as a flight's does, on a goroutine of its own, and the request
// leaves it as it leaves a flight: when its client has gone or its refresh timeout ends.
func (e *Engine) fetchDirect(ctx context.Context, rq Request, st *reqState, deadline time.Time) (flightResult, waitEnd) {
	fl := &flight{done: make(chan struct{})}
	fl.enter()
	e.direct.Add(1)
	panics.Go(e.log, "a remote's fetch", func() {
		e.runDetached(ctx, fl, rq, func(ctx context.Context) flightResult { return e.fetch(ctx, rq, st, fl) }, func() {
			e.direct.Add(-1)
			close(fl.done)
		})
	}, nil)
	if end := e.awaitOrLeave(ctx, fl, deadline); end != endDone {
		return flightResult{}, end
	}
	return fl.res, endDone
}

// contained runs a fetch, and the format's code under it, so that a panic there is the fetch's failure: the internal error a
// handler's panic answers, logged with its stack (R-ARCH-028). Nothing of the fetch is recorded for it: no negative entry, no failure
// of the circuit, since the upstream did not fail.
func (e *Engine) contained(fetch func() flightResult) flightResult {
	var res flightResult
	if err := panics.Contain(e.log, "a remote's fetch", func() { res = fetch() }); err != nil {
		return flightResult{err: errs.Wrap(err, "proxy.fetch")}
	}
	return res
}

// quiesced classifies the result of a flight (or of fetchDirect, which runs outside one) after Quiesce. The detached context does
// not end with the request, so while the engine is cancelled a context.Canceled in the result is the shutdown, whichever step saw it
// first: the flight's checks (the entry, the circuit, the wait for another replica's holder) return the raw error, only the fetch
// itself maps it (classifyError). A deadline is not touched (upstream_timeout stays one). A raw cancellation would be a failure of
// the item to a mirror pass, written under the pass's fence with a retry a minute later, and the pass that takes the job over would
// wait for it. A background fetch can also be cancelled by a pre-emption or the end of its pass (bgSlot.link); those carry their
// own cause and are not the shutdown unless the engine is cancelled as well.
func (e *Engine) quiesced(res flightResult) flightResult {
	if res.err != nil && errors.Is(res.err, context.Canceled) && e.base.Err() != nil {
		res.err = errs.E(errs.Unavailable, errs.CodeShuttingDown, "The replica is shutting down; retry.", errs.WithRetryAfter(time.Second))
	}
	return res
}

// repeatable reports whether a flight's failure is one that a background fill may try again with a fetch of its own: any failure
// but a negative answer, an unrepaired item, the shutdown (nothing is started under a cancelled engine) and the cut of the global
// offline switch (nothing is sent while it is on).
func repeatable(res flightResult) bool {
	return res.err != nil && !res.negative && !errors.Is(res.err, errUnrepaired) && !isShuttingDown(res.err) && !isOfflineCut(res.err)
}

// isShuttingDown reports whether err is the shutdown's answer: a fetch is not repeated under a cancelled engine.
func isShuttingDown(err error) bool {
	ee, ok := errs.As(err)
	return ok && ee.Code == errs.CodeShuttingDown
}

// detached returns a context that outlives the client but ends at Quiesce: the
// fetch is the flight's, not the request's (R-REPO-026 "detached fetch"). After Quiesce it is cancelled on return, not in the
// goroutine of context.AfterFunc, so that a flight that starts late runs no check or lock on a live context. The returned function also
// ends what the context carries of the flight's own ([Options.Detach]).
func (e *Engine) detached(ctx context.Context) (context.Context, context.CancelFunc) {
	base, end := context.WithoutCancel(ctx), func() {}
	if e.o.Detach != nil {
		base, end = e.o.Detach(base)
	}
	base = workmem.LastOf(base, context.Background()) // what the work that asks was handed last is not the fetch's to give back
	c, cancel := context.WithCancel(base)
	if e.base.Err() != nil {
		cancel()
		return c, end
	}
	stop := context.AfterFunc(e.base, cancel)
	return c, func() { stop(); cancel(); end() }
}

// runFlight is the flight: it runs detached from the request that leads it, on a goroutine of its own. A panic under it, the
// format's code included, ends the flight with the internal error every waiter answers, as a handler's panic would (R-ARCH-028);
// the flight is released all the same.
func (e *Engine) runFlight(reqCtx context.Context, f kv.FlightKey, key string, fl *flight, rq Request, st *reqState) {
	e.runDetached(reqCtx, fl, rq, func(ctx context.Context) flightResult { return e.lead(ctx, f, rq, st, fl) }, func() { e.endFlight(key, fl) })
}

// runDetached runs fetch for fl, a flight or a fetch outside any, writes its result to fl, and then calls end, which releases who waits.
func (e *Engine) runDetached(reqCtx context.Context, fl *flight, rq Request, fetch func(context.Context) flightResult, end func()) {
	dctx, cancel := e.detached(reqCtx)
	defer cancel()
	ctx, abandon := fl.bind(dctx)
	defer abandon(nil)
	if rq.slot != nil {
		// A pre-emption ends every step of a background request's flight, a wait for another replica's holder included, not only its
		// fetch (R-REPO-078 rule 1).
		stop := context.AfterFunc(rq.slot.ctx, func() {
			if cause := context.Cause(rq.slot.ctx); errors.Is(cause, ErrPreempted) {
				abandon(cause)
			}
		})
		defer stop()
	}
	defer func() {
		cancel() // the flight's memory is given back before its waiters read what it stored
		end()
	}()
	fl.res = e.contained(func() flightResult { return e.quiesced(fetch(ctx)) })
	switch {
	case errors.Is(context.Cause(ctx), errAbandoned) && dctx.Err() == nil:
		// Every waiter left before the fetch held its slot: nothing was sent, and whatever step saw the cancellation answers nobody.
		fl.res = flightResult{own: errAbandoned}
	case rq.slot != nil && errors.Is(context.Cause(rq.slot.ctx), ErrPreempted) && !fl.res.usableStored():
		// A client's request pre-empted the background fetch before its fetch ran under the slot (R-REPO-078 rule 1): whatever step saw
		// the cancellation is the leader's own, so the client that pre-empted it fetches for itself.
		fl.res = flightResult{own: ErrPreempted}
	case fl.runEnded.Load() && dctx.Err() == nil && !fl.res.usableStored():
		// The run ended before a client joined its download: its end is no answer for that client, which fetches for itself.
		fl.res = flightResult{own: errAbandoned}
	}
}

// streamsTo counts a request that waits for the flight until left is called, if a fetch that began now would send its client the file from
// the first byte on: a whole GET of an artifact that nothing holds (c is its [Engine.clientOf]). A second fetch begins at the file's start
// and reaches a part no sooner than the first, and a held request gets nothing early of either.
func (fl *flight) streamsTo(rq Request, st *reqState, c client) (left func()) {
	if rq.Kind != Artifact || st.stream == nil || !c.spooled || !c.staged {
		return func() {}
	}
	fl.streams.Add(1)
	return func() { fl.streams.Add(-1) }
}

// lead is the cross-replica part of the protocol (R-REPO-026 steps 3 to 6): it
// acquires the flight or waits for the holder, repeats the checks of R-REPO-025
// steps 4 to 8 after every wait, and fetches when it holds the flight or has to go
// on without it.
func (e *Engine) lead(ctx context.Context, f kv.FlightKey, rq Request, st *reqState, fl *flight) flightResult {
	waitUntil := time.Now().Add(e.o.Config.FetchWaitTimeout())
	var (
		hold   *kv.FlightHold
		bypass string
		// waited says that a wait for the holder ended without its outcome: what the holder stored since, nobody looked at yet.
		waited bool
		// follows says that the wait goes on for a client's fetch past the bound.
		follows bool
	)
	// The checks of step 4 to 8 once more under the flight, for a flight that began
	// after another one committed.
	if res, ok, err := e.recheck(ctx, rq, st); err != nil {
		return flightResult{err: err}
	} else if ok {
		return res
	}
loop:
	for {
		if e.draining.Load() {
			// A draining replica leads no new cross-replica flight (Q-REPO-7): it joins
			// the flight another replica holds, and fetches under its own single-flight
			// when none does.
			res, ok, stop := e.waitOnce(ctx, f, rq, st, waitUntil, nil, false)
			if ok {
				return res
			}
			bypass = bypassDraining
			if stop != "" {
				bypass, waited = stop, true
			}
			break loop
		}
		h, ok, err := e.acquireFlight(ctx, f, rq)
		switch {
		case err != nil && ctx.Err() != nil:
			// The flight was pre-empted (R-REPO-078 rule 1) or its last client left (R-REPO-026) while it took the lock: it fetches
			// nothing, and Acquire gave back a key it took meanwhile (Q-REPO-618). Valkey did not fail: no bypass is counted.
			return flightResult{err: ctx.Err()}
		case err != nil && errors.Is(err, kv.ErrUnavailable):
			bypass = bypassValkey
			break loop
		case err != nil:
			e.log.Warn("acquiring a flight lock failed; fetching without it", "error", err)
			bypass = bypassValkey
			break loop
		case ok:
			hold = h
			fl.lock.Store(h)
			break loop
		}
		st.role = roleWaiter // another replica holds the flight: whatever follows, we waited
		e.raiseTakeover(ctx, f, rq, fl)
		res, decided, stop := e.waitOnce(ctx, f, rq, st, waitUntil, fl, follows)
		if decided {
			return res
		}
		by := waitsForNobody
		if stop == bypassWaitTimeout && rq.Kind == Artifact {
			by = e.waitsOn(ctx, f, fl)
		}
		if by != waitsForNobody {
			// The holder answers for the wait, so it is asked again. The entry is looked at first: another fetch may have
			// stored it while the lock stands, and the wait itself sees the lock and its outcome alone.
			if res, ok, err := e.recheck(ctx, rq, st); err != nil {
				return flightResult{err: err}
			} else if ok {
				st.collapsed = true
				return res
			}
			waitUntil, follows = time.Now().Add(e.o.Config.FetchWaitTimeout()), by == waitsForClient
			continue
		}
		if stop != "" {
			bypass, waited = stop, true
			break loop
		}
		if ctx.Err() != nil {
			return flightResult{err: ctx.Err()}
		}
		// The holder failed or its lock expired: acquire it ourselves.
	}
	outcome := kv.OutcomeFailed
	if hold != nil {
		// The hold is given back on every way out from here, a panic included (R-ARCH-028 contains it further up): a hold left
		// behind would be extended until the Valkey client closes, and every later fetch of the item would wait for it (R-ARCH-033).
		defer func() { e.releaseFlight(hold, outcome) }()
	}
	if hold != nil || waited {
		// A holder may have stored the entry and released the flight before this one took it, or while the wait for it ended: only a
		// wait that ends without a valid entry fetches without the lock (R-REPO-026 step 4).
		if res, ok, err := e.recheck(ctx, rq, st); err != nil {
			return flightResult{err: err}
		} else if ok {
			outcome, st.collapsed = kv.OutcomeStored, st.collapsed || waited
			return res
		}
	}
	if hold == nil {
		e.m.bypass.WithLabelValues(bypass).Inc()
	}
	st.beside = bypass == bypassHolderLong
	res := e.contained(func() flightResult { return e.fetch(ctx, rq, st, fl) }) // a panic releases the lock as failed
	if res.stored || res.doc != nil || res.negative || res.unrepaired {
		outcome = kv.OutcomeStored
	}
	return res
}

// waitOnce waits for the holder of the flight once (R-REPO-026 step 4) and repeats
// the checks. decided says that they answer the request. stop is the bypass reason
// when the wait cannot go on: Valkey is unavailable, the wait bound is spent, or the
// holder says that its fetch goes on and a client of fl streams (nil asks nothing), or, of
// a wait past the bound that follows a client's fetch, that it is followed no longer. The
// checks are not repeated then; lead does before it fetches without the lock.
func (e *Engine) waitOnce(ctx context.Context, f kv.FlightKey, rq Request, st *reqState, until time.Time, fl *flight, follows bool) (res flightResult, decided bool, stop string) {
	remaining := time.Until(until)
	if remaining <= 0 {
		return flightResult{}, false, bypassWaitTimeout
	}
	wctx, cancel := context.WithTimeout(ctx, remaining)
	defer cancel()
	wctx, end := context.WithCancelCause(wctx)
	defer end(nil)
	if fl != nil && rq.Kind == Artifact {
		e.lookBeside(wctx, f, rq, fl, follows, end)
	}
	outcome, err := e.o.Flights.Wait(wctx, f)
	switch {
	case err == nil:
		// The holder released or its lock is gone: the entry is the answer.
	case errors.Is(err, kv.ErrUnavailable):
		return flightResult{}, false, bypassValkey
	case ctx.Err() != nil:
		return flightResult{err: ctx.Err()}, true, ""
	case errors.Is(context.Cause(wctx), errBeside):
		return flightResult{}, false, bypassHolderLong
	default: // the wait bound ended, or the fetch it waited on for is followed no longer
		return flightResult{}, false, bypassWaitTimeout
	}
	res, ok, rerr := e.recheck(ctx, rq, st)
	if rerr != nil {
		return flightResult{err: rerr}, true, ""
	}
	if ok {
		st.collapsed = true
	}
	if !ok && outcome == kv.OutcomeStored && st.lost && st.sawLost {
		// The holder's fill of an item this request found lost committed, and the item is lost still: the upstream serves
		// other bytes for it, or the format kept the stored document. Fetching it here would end the same (Q-REPO-205).
		e.noteUnrepaired(rq)
		return flightResult{err: unrepairedError(ctx, unrepairedBackoff)}, true, ""
	}
	return res, ok, ""
}

// releaseFlight gives a hold lead took back: release, or the stand-in a test put in its place.
func (e *Engine) releaseFlight(h *kv.FlightHold, o kv.Outcome) {
	if e.releaseHold != nil {
		e.releaseHold(h, o)
		return
	}
	e.release(h, o)
}

// release gives the flight back on a context of its own: a cancelled fetch must
// still release (R-ARCH-033).
func (e *Engine) release(h *kv.FlightHold, o kv.Outcome) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := h.Release(ctx, o, ""); err != nil && !errors.Is(err, kv.ErrUnavailable) {
		e.log.Warn("releasing a flight lock failed; it expires on its own", "error", err)
	}
}

// recheck repeats the checks of R-REPO-025 steps 4 to 8 for a request that waited:
// an entry that serves, an open circuit, a negative entry, a remembered refusal. ok is false when none
// decides and the request has to fetch.
func (e *Engine) recheck(ctx context.Context, rq Request, st *reqState) (res flightResult, ok bool, err error) {
	rem := rq.Remote
	en, found, err := e.getEntry(ctx, rem, rq.Path, rq.Variant)
	if err != nil {
		return flightResult{}, false, err
	}
	if found && !en.Gone() && en.Damaged() {
		st.sawLost = true
	}
	if found && !en.Gone() && !en.Damaged() { // a damaged entry is a miss until a fill wrote its object again (Q-REPO-202)
		if rq.Kind == Artifact {
			return flightResult{stored: true}, true, nil
		}
		// A document stored since the request looked is the flight's answer, unless it is of another address (Q-REPO-206370).
		if e.fresh(rem, rq.Path, en, st.restoredAt) || !en.moved && en.ValidatedAt.UnixMicro() != st.firstValidatedUs {
			return flightResult{doc: e.document(en, hitStatus(en.TTL))}, true, nil
		}
	}
	circuit, err := e.circuitPeek(ctx, rem)
	if err != nil {
		return flightResult{}, false, err
	}
	if circuit.open {
		return resultOf(circuit.refusal(rq)), true, nil
	}
	if v, hit := e.neg.lookup(ctx, rem, rq.Path, rq.Variant); hit {
		return flightResult{negative: true, askedAt: v.sentAt}, true, nil
	}
	if err := e.refusedBefore(rq); err != nil {
		return flightResult{err: err}, true, nil //nolint:nilerr // the result of the flight it waited for, or of one that ended before
	}
	return flightResult{}, false, nil
}
