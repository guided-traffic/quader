package proxy

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
)

// retryPause is the wait before the one retry of a connection failure that happened
// before a request byte was sent (R-REPO-029).
const retryPause = 250 * time.Millisecond

// statusBox holds the Cache-Status of the response a fetch ends in, for the
// upstream log record that is written when the request completes (R-OPS-011).
type statusBox struct {
	mu sync.Mutex
	v  string
}

func (b *statusBox) set(s string) {
	b.mu.Lock()
	b.v = s
	b.mu.Unlock()
}

func (b *statusBox) get() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.v
}

// fetcher is one fetch of an upstream item: the flight's work (R-REPO-026 step 3
// onward). It holds the facts the steps share.
type fetcher struct {
	e   *Engine
	rq  Request
	st  *reqState
	fl  *flight
	cl  *upstream.Client
	box statusBox

	// sentAt is when the upstream request was sent, on this replica's clock: the "c"
	// of a negative entry (R-REPO-028).
	sentAt time.Time
	target *url.URL
	// stored is the entry this fetch revalidates, if it is not marked gone.
	stored     entry
	haveStored bool
	// marked: the repository stores the document, marked gone.
	marked bool
	// readUs is the validated_at of the document the fetch read, stored or marked gone; 0 for none. A 404 counts for that one alone
	// (Q-REPO-206370).
	readUs int64
	// hs is the handshake the request ran, nil when it ran none (Q-OCI-127).
	hs          *handshake
	conditional bool

	// hold is the slot hold whose repository share the fetch returns when its upstream exchange ends (Q-REPO-235): its own, or
	// the background slot's when the fetch is the slot's item. Nil for a fetch that holds none or leaves the share to another.
	hold *slotHold
	// auth is the handshake of a request that has no adapter of its own (a pass-through query, a pass's request); nil takes the
	// adapter's, if it has one (authenticator.go). noPath says the request has no repository path to hand the format.
	auth   Authenticator
	noPath bool
	// query: the fetch is a pass-through query, whose failures count toward the circuit of the remote's queries under queryKey,
	// the key of its upstream URL, and never toward the repository's circuit (Q-REPO-498).
	query    bool
	queryKey int64
	// wait is the wait for the fetch's own slot, reported by its first upstream request as slot_wait_ms; hasWait tells a
	// fetch that took a slot from one that took none (null).
	wait    time.Duration
	hasWait bool
	// waitReported: a request of the fetch has reported the wait already; the challenged request's retry, a revalidation
	// request and the GET after it report 0 (Q-REPO-236).
	waitReported bool
	// paceWait is how long the fetch waited for the turns of its exchanges under the remote's pace (pace.go), and turnWait the wait of the
	// exchange being sent, reported by its first request as pace_wait_ms.
	paceWait, turnWait time.Duration
	// plain is the GET plainRequest built, kept for the request that follows a revalidation.
	plain *http.Request
	// access is what the format's request of a source on another host needs beside itself (upstream.SourceAccess, formats/terraform.md
	// R-TF-017); nil for every other request.
	access *upstream.SourceAccess
	// unconditional: the next GET carries no validators of the stored copy (a revalidation said the document moved).
	unconditional bool
	// charge is what the fetch charges to the download limits: the leader's charge, or the system's for a background request
	// (R-LIM-006). Nil counts nothing. exchanges counts the upstream requests the fetch sent; step 9a counted the first.
	charge    *limits.Charge
	exchanges int
	// admitted is the upstream request step 9a admitted for the fetch, given back when the fetch then sends nothing (nil for a
	// background request).
	admitted *limits.Fetch
	// cut is the epoch of the global offline switch the fetch's upstream exchanges run under, taken when it sends its first request;
	// nil before (Q-REPO-606).
	cut context.Context
	// res is what the fetch does with the stage of a cut fill of its item (resume.go); kept are the bytes of the file its own cut left
	// staged.
	res  resumption
	kept int64
	// found is what the look-up of that stage found, which runs once ([fetcher.seekStage]).
	found foundStage
	// room is the room of a staged fill of unknown length, which grows with its body (staged_bound.go); nil for every other fetch.
	room *stagedHold
	// part is the part of a staged fill the spool holds, on its caller's share; nil where it counts on nobody (staged_bound.go).
	part *blob.PartHold
	// tagDropped: the last answer's entity tag was above what is kept ([keepHead]), so the answer names no validator and none it lacks.
	tagDropped bool
	// transfer is the progress of the artifact (takeover.go); nil before the answer and for a fetch that is not measured.
	transfer *transfer
	// paced says that the rate of the caller that leads the fetch paces its body (R-LIM-023); set by bodyReader.
	paced bool
	// arriving is the file the fetch spools or keeps a window of, for the requests that read it meanwhile; nil when it is offered to none (arriving.go).
	arriving *arriving
	// win is the window the fetch keeps of a staged file, nil for none; tee the first client's stream, nil where nothing is written to it
	// ([fetcher.offerWindow]).
	win *blob.Window
	tee *stream
	// leaderReads: the request that leads the fetch reads that file, and nothing else writes to its client.
	leaderReads bool
	// slowedByClient: the upstream ended a body whose fetch had waited for its own client for most of the time (H-5145).
	slowedByClient bool
	// read hashes the body under a format's own reader (refused.go); nil for an answer the format reads as it comes.
	read *readBody
}

// epoch is the epoch of the global offline switch the fetch runs under ([Options.OfflineCut]), taken at its first call: an exchange
// sent under it ends when the switch takes hold, and an epoch that has ended already sends nothing.
func (f *fetcher) epoch() context.Context {
	if f.cut == nil {
		f.cut = f.e.o.OfflineCut()
	}
	return f.cut
}

// cutOff reports whether the global offline switch took hold since the fetch sent its first request: nothing it received is stored
// from then on, and whatever step failed answers as a request after the switch does (Q-REPO-606).
func (f *fetcher) cutOff() bool { return f.cut != nil && f.cut.Err() != nil }

// cutAnswer is the answer of a fetch the switch cut: a pass-through query's is that of a query the offline mode refuses.
func (f *fetcher) cutAnswer() error {
	if f.query {
		return ErrOffline
	}
	return offlineCut(f.rq.Remote)
}

// uncut gives the result of a fetch the switch cut the answer of a request after the switch, unless the fetch left something to read
// that committed before it: the cut ends the upstream exchange wherever it was, so the step that saw it says nothing of the upstream.
func (f *fetcher) uncut(res flightResult) flightResult {
	if !f.cutOff() || res.usableStored() || res.passed || res.unrepaired {
		return res
	}
	return flightResult{err: f.cutAnswer()}
}

// exchanged returns the repository's share of the fetch's slot: its upstream exchange has ended.
func (f *fetcher) exchanged() { f.hold.exchanged() }

// fetch runs the fetch of an item under the flight fl: slots, circuit, the request
// to the upstream, classification, verification, storage (R-REPO-025 step 10).
func (e *Engine) fetch(ctx context.Context, rq Request, st *reqState, fl *flight) flightResult {
	st.fetched.Store(true)
	if AttemptLogOf(ctx) == nil {
		ctx = WithAttemptLog(ctx) // a client's fetch is an attempt of its own; a run of the download queue brings its record (R-CUR-034)
		AttemptLogOf(ctx).Begin() // what it asks is the client's file: its exchange has the role file (R-CUR-035)
	}
	f := &fetcher{e: e, rq: rq, st: st, fl: fl}
	res := f.uncut(f.roomless(f.run(ctx)))
	if res.usableStored() || res.passed {
		e.forgetRefusal(rq)
	}
	return res
}

func (f *fetcher) run(ctx context.Context) flightResult {
	e, rq := f.e, f.rq
	rem := rq.Remote
	if rq.Kind == Artifact && !admitsDigests(rq) {
		e.m.integrity.WithLabelValues(rem.Repo.Name.String(), "missing").Inc()
		return flightResult{err: errs.E(errs.UpstreamFailed, errs.CodeUpstreamDigestMissing,
			"The upstream announces no SHA-256 or stronger digest for the item, which "+rem.Repo.Name.String()+" requires.")}
	}
	// Content the repository holds under another path the format names is linked, not fetched: nothing is sent, so no budget, slot or
	// circuit is asked (Q-OCI-280).
	if res, linked := f.linkShared(ctx); linked {
		return res
	}
	if rq.slot != nil {
		// The pass's request holds its background slot already (Q-REPO-179): the fetch runs under the slot's fate.
		var done func()
		ctx, done = rq.slot.link(ctx, f.fl)
		defer done()
		if rq.slot.owns(rq) {
			f.hold = rq.slot.hold // the discovery document resolved under the slot returns nothing
		}
	}
	if err := f.discover(ctx); err != nil {
		switch {
		case ownShare(err):
			return f.shareHeld(err)
		case isBudget(err): // step 9a refused the discovery document's fetch: the leader's own, as below
			f.st.budget = err
			return flightResult{own: err}
		}
		return resultOf(err)
	}
	// Step 9a (R-LIM-022): the fetch is an upstream request of the request that leads it, checked against its budget key and
	// the remote's ceiling before anything is sent. A refusal is the leader's own: a request that waited for the flight
	// fetches for itself under its own budget. A background request passes no 9a; its exchanges are the system's (Q-LIM-19),
	// those of the person who started the download, decided when the API was called, or, for a probe's background download, the
	// system's counted in the remote's ceiling of the probe caller's class (R-LIM-037, Q-LIM-315). send counts each exchange.
	f.charge = limits.FromContext(ctx)
	switch {
	case rq.background() && rq.Charge != nil:
		f.charge = rq.Charge
	case rq.background():
		f.charge = e.o.Limits.System(rem.id)
		defer f.charge.Done()
	}
	// The fetch charges its leader's budget key also after the leader's client left (a detached fetch, Q-LIM-5), and holds the
	// leader's place until it has ended, from step 9a on (R-LIM-024).
	f.charge.Hold()
	defer f.charge.Release()
	if !rq.background() {
		adm, err := f.charge.MayFetch(ctx, rem.id, rq.Kind == Artifact && f.st.get)
		if err != nil {
			f.st.budget = err
			return flightResult{own: err}
		}
		f.admitted = adm
	}
	cl, err := e.o.Clients.For(ctx, rem.Repo, rem.Settings)
	if err != nil {
		f.admitted.NotSent(ctx)
		return flightResult{err: err}
	}
	f.cl = cl
	if rq.background() {
		// A pass reads the circuit and waits while it is open; it takes no slot for that (R-REPO-054).
		if circuit, err := e.circuitPeek(ctx, rem); err != nil {
			return flightResult{err: err}
		} else if circuit.open {
			return flightResult{own: circuit.wait()}
		}
	}
	if rq.slot == nil {
		// The wait for a stage another fill's claim holds comes before the slot, which others can use meanwhile (R-STOR-118); the address is
		// read under the slot.
		if err := f.seekStageFirst(ctx); err != nil {
			f.admitted.NotSent(context.WithoutCancel(ctx))
			return resultOf(err)
		}
		var hold *slotHold
		var err error
		if ctx, hold, err = e.acquireSlot(ctx, rq, f.fl); err != nil {
			// The queue timed out, or every waiter left (R-REPO-026): nothing was sent (R-LIM-022).
			f.admitted.NotSent(context.WithoutCancel(ctx))
			if ownShare(err) {
				return f.shareHeld(err)
			}
			return resultOf(err)
		}
		defer hold.release()
		f.hold, f.wait, f.hasWait = hold, hold.wait, true
	}
	if !f.fl.commit() {
		// Every waiter left while the slot was taken: the fetch gives it back unused.
		f.admitted.NotSent(context.WithoutCancel(ctx))
		return flightResult{own: errAbandoned}
	}
	res := f.inSlot(ctx)
	if rq.background() && errors.Is(context.Cause(ctx), ErrPreempted) && !res.stored && res.doc == nil && !res.negative {
		// A client fetch (or the yield of another process) took the slot: the upstream request was cancelled with ctx, the
		// partial body is gone with the spool, and no entry of any kind was written. The flight is released with failed, so
		// whoever waits for it fetches for itself at once (R-REPO-055).
		f.cutShort(ctx)
		return flightResult{own: ErrPreempted}
	}
	return res
}

// inSlot is the fetch from the moment it holds its slot: the circuit, the request, the classification and the storage.
func (f *fetcher) inSlot(ctx context.Context) flightResult {
	e, rq := f.e, f.rq
	rem := rq.Remote
	if rq.background() {
		// No probe and no claim on the half-open circuit: the request reads the circuit and waits (R-REPO-054, Q-REPO-139).
		circuit, err := e.circuitPeek(ctx, rem)
		if err != nil {
			return flightResult{err: err}
		}
		if circuit.open {
			return flightResult{own: circuit.wait()}
		}
	} else {
		adm, err := e.circuitAdmit(ctx, rem)
		if err != nil {
			f.admitted.NotSent(ctx)
			return flightResult{err: err}
		}
		if adm.open {
			f.admitted.NotSent(ctx) // the open circuit answers: nothing was sent (R-LIM-022)
			return flightResult{err: adm.miss()}
		}
		defer adm.release()
	}

	if rq.Kind == Metadata {
		if en, found, err := e.getEntry(ctx, rem, rq.Path, rq.Variant); err != nil {
			return flightResult{err: err}
		} else if found {
			f.marked, f.readUs = en.Gone(), unixMicro(en.ValidatedAt)
			if !f.marked {
				f.stored, f.haveStored = en, true
			}
		}
	}
	if res, done := f.appendTail(ctx); done {
		return res
	}
	if res, done := f.revalidate(ctx); done {
		return res
	}
	req, err := f.request(ctx)
	if err != nil {
		return flightResult{err: err}
	}
	// A fill of the item that was cut left what it staged: the request asks for the rest (Q-STOR-851).
	if err := f.resume(ctx, req); err != nil {
		return f.transportFailure(ctx, err, false)
	}
	defer f.leaveStage(ctx)
	if f.res.held && f.res.stage.Whole {
		f.admitted.NotSent(ctx)                              // every byte is staged: the commit asks the upstream nothing
		return f.artifact(ctx, f.staged(), new(atomic.Bool)) //nolint:bodyclose // http.NoBody: nothing was opened
	}
	resp, rcancel, idle, err := f.ask(ctx, req) //nolint:bodyclose // respond closes the body
	if err != nil {
		return f.transportFailure(ctx, err, false)
	}
	defer func() { rcancel() }()
	if f.ranged(ctx, resp) {
		_ = resp.Body.Close()
		rcancel()
		if req, err = f.request(ctx); err != nil {
			return flightResult{err: err}
		}
		if resp, rcancel, idle, err = f.send(ctx, req); err != nil { //nolint:bodyclose // respond closes the body
			rcancel = func() {}
			return f.transportFailure(ctx, err, false)
		}
	}
	return f.respond(ctx, resp, idle)
}

// acquireSlot takes the fetch slot of the request (R-REPO-040, R-REPO-055): a client's from the clients' queue, within its
// caller's part, with the queue wait observed; a mirror's background slot, at most the background share of the repository, under a context that
// a client's pre-emption cancels. The returned context is the one the fetch runs under; the hold's wait is how long the fetch
// waited.
func (e *Engine) acquireSlot(ctx context.Context, rq Request, fl *flight) (context.Context, *slotHold, error) {
	rem := rq.Remote
	budget := rem.Settings.Limits.MaxConcurrentFetches
	if rq.background() {
		ceiling := rq.Ceiling
		if ceiling <= 0 {
			ceiling = BackgroundShare(budget, rem.Settings.Mirror.Concurrency)
		}
		// A follower of this replica that joins the fetch's flight keeps it from being pre-empted (R-REPO-055).
		return e.slots.acquireBackgroundJoined(ctx, rem.id, budget, ceiling, func() bool { return fl.joined.Load() > 0 }, rq.IgnoresYield)
	}
	hold, err := e.clientSlot(ctx, rem, slotAsk{caller: rq.Caller.SpoolKey, contested: fl.contest.others()})
	return ctx, hold, err
}

// systemPopulate is the populate check of a request the engine makes for itself, with no
// caller behind it: the discovery document a probe needs.
type systemPopulate struct{}

func (systemPopulate) May(context.Context) bool              { return true }
func (systemPopulate) Deny(context.Context) error            { return nil }
func (systemPopulate) Record(context.Context, meta.Tx) error { return nil }
func (systemPopulate) Endpoint() (string, bool)              { return "", true }

// discover resolves the discovery document of a format whose upstream addressing follows
// one (WP3.0b) and binds the parsed data to the fetch's adapter. The document is an
// ordinary metadata entry of the repository: stored, fresh or revalidated, collapsed and
// counted like every other, and it is resolved before the fetch takes its slot, so a
// repository limited to one concurrent fetch cannot wait for itself. The caller's
// populate check applies: a caller that may not fill the cache gets the stored document
// or the refusal. A stored copy of another address of the repository binds nothing ([DiscoveryRefused]). A request for the discovery
// document itself needs no discovery.
func (f *fetcher) discover(ctx context.Context) error {
	rq := f.rq
	path, variant, ok := rq.Adapter.DiscoveryDocument()
	if !ok || (rq.Path == path && rq.Variant == variant) {
		return nil
	}
	pop := rq.Populate
	if pop == nil {
		pop = systemPopulate{}
	}
	doc, err := f.e.Metadata(ctx, Request{
		Remote: rq.Remote, Path: path, Variant: variant, Kind: Metadata, Mode: rq.Mode, Populate: pop,
		MaxBytes: rq.MaxBytes, Adapter: rq.Adapter, Caller: rq.Caller, Priority: rq.Priority, Ceiling: rq.Ceiling, JobID: rq.JobID,
		IgnoresYield: rq.IgnoresYield, slot: rq.slot,
	})
	if err != nil {
		return err
	}
	if err := DiscoveryRefused(rq.Remote.Repo.Name.String(), doc); err != nil {
		return err
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return err
	}
	bound, err := rq.Adapter.Discover(ctx, b)
	if err != nil {
		return asUpstreamError(err)
	}
	f.rq.Adapter = bound
	return nil
}

// plainRequest builds the upstream request without the validators of a stored copy: the format's, with the URL map applied, the
// foreign-host check and the identity encoding.
func (f *fetcher) plainRequest(ctx context.Context) (*http.Request, error) {
	if f.plain != nil {
		// Built once per fetch: the format's request and the URL map's transaction are not repeated by the revalidation and the GET.
		return f.plain.Clone(ctx), nil
	}
	req, err := f.buildRequest(ctx)
	if err != nil {
		return nil, err
	}
	f.plain = req
	return req.Clone(ctx), nil
}

func (f *fetcher) buildRequest(ctx context.Context) (*http.Request, error) {
	rq := f.rq
	f.access = nil // of the address read now
	rem := rq.Remote
	// The URL map holds the upstream URL a document named for a path of the same package
	// (R-REPO-043): an artifact's, and a metadata document's, such as a page of a listing
	// that the index does not inline (WP3.0b). The foreign-host check below applies to it.
	mapped, err := f.e.upstreamURL(ctx, rem, rq.Path)
	if err != nil {
		return nil, err
	}
	if _, _, named := namingDocument(rq); mapped == "" && named {
		// The row is the only address of an artifact named by a document (Q-REPO-552): one that a refresh of the document removed
		// since [Engine.documentFirst] read it is not asked at an address the format derives.
		return nil, notNamedByDocument()
	}
	req, err := rq.Adapter.UpstreamRequest(ctx, UpstreamBase{URL: f.cl.Origin()}, rq.Path, rq.Variant)
	if err != nil {
		return nil, err
	}
	if mapped != "" {
		u, err := url.Parse(mapped)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The recorded upstream URL of the item is not usable.")
		}
		req.URL, req.Host = u, ""
	}
	if a, ok := upstream.SourceAccessOf(req.Context()); ok {
		// A source the upstream's document names (formats/terraform.md R-TF-017): an ssh:// address on a pinned host, an http:// one the
		// format marked; its credential is the client's to add (sendOnce).
		if err := f.cl.AllowedSource(req.URL, a); err != nil {
			return nil, err
		}
		f.access = &a
	} else if err := f.cl.Allowed(req.URL); err != nil {
		return nil, err
	}
	req.Header.Del("Authorization") // the client's hop policy alone adds the credential
	req.Header.Set("Accept-Encoding", "identity")
	f.target = req.URL
	return req, nil
}

// request builds the upstream request: the format's, with the foreign-host check, the identity encoding and the validators of the
// stored copy.
func (f *fetcher) request(ctx context.Context) (*http.Request, error) {
	rq := f.rq
	req, err := f.plainRequest(ctx)
	if err != nil {
		return nil, err
	}
	// A stored document whose object is missing or damaged is fetched whole: a 304 would renew an entry that has no bytes
	// to serve (Q-REPO-202). One that a revalidation said has moved is fetched whole as well, and one that was asked at another address,
	// whose validators say nothing here (Q-REPO-206370).
	if f.haveStored && rq.Kind == Metadata && !f.stored.moved && !f.stored.Damaged() && !f.unconditional {
		switch {
		case f.stored.ETag != "":
			req.Header.Set("If-None-Match", f.stored.ETag)
			f.conditional = true
		case !f.stored.LastModified.IsZero():
			req.Header.Set("If-Modified-Since", f.stored.LastModified.UTC().Format(http.TimeFormat))
			f.conditional = true
		}
	}
	f.target = req.URL
	return req, nil
}

// send sends the request ([fetcher.sendOnce]) with the format's token handshake when it has one (R-REPO-033, Q-OCI-82): with the
// token the last challenge of the repository names, and, when the upstream answers 401, with the token that challenge names. The
// returned cancel ends the request and its body.
func (f *fetcher) send(ctx context.Context, req *http.Request) (resp *http.Response, cancel context.CancelFunc, idle *atomic.Bool, err error) {
	// One exchange is one upstream request of the download limits, its handshake, redirects and retry included (R-LIM-006):
	// step 9a counted the fetch's first; a later one (the GET after a revalidation) and every exchange of a background
	// request reach the counters at the flush, once each: a person's download is the one whose first exchange its decision
	// counted (limits.Charge.Exchange, Q-LIM-54).
	if f.epoch().Err() != nil {
		// The global offline switch took hold before this request left: it is not sent (Q-REPO-606).
		return nil, nil, new(atomic.Bool), errOfflineCut
	}
	if err := f.takeTurn(ctx, req.URL); err != nil {
		return nil, nil, new(atomic.Bool), err
	}
	if f.epoch().Err() != nil {
		return nil, nil, new(atomic.Bool), errOfflineCut // the switch took hold while the request waited for its turn
	}
	f.exchanges++
	switch {
	case f.rq.background():
		f.charge.Exchange()
	case f.exchanges > 1:
		f.charge.AddUpstream(1)
	}
	// A repository whose credential is exchanged at a single-sign-on realm sends the exchanged token and never the credential (Q-ANS-51).
	if resp, cancel, idle, handled, err := f.sendExchanged(ctx, req); handled {
		return resp, cancel, idle, err
	}
	h := f.handshakeFor()
	if h == nil {
		return f.sendOnce(ctx, req)
	}
	f.hs = h
	used := f.e.preemptive(ctx, h, req)
	sctx := ctx
	if used != nil {
		sctx = outbound.WithAuthorization(ctx, used.value)
	}
	resp, cancel, idle, err = f.sendOnce(sctx, req)
	if err != nil {
		if used != nil && ctx.Err() == nil {
			f.e.dropToken(used.key, used.value)
		}
		return resp, cancel, idle, err
	}
	if resp.StatusCode != http.StatusUnauthorized {
		return resp, cancel, idle, nil
	}
	return f.e.authenticate(ctx, h, req, resp, cancel, idle, func(ctx context.Context) (*http.Response, context.CancelFunc, *atomic.Bool, error) {
		return f.sendOnce(ctx, req)
	}, used)
}

// sendOnce sends the request with the one retry of R-REPO-029 and the call facts of the
// upstream log. The returned cancel ends the request and its body.
func (f *fetcher) sendOnce(ctx context.Context, req *http.Request) (resp *http.Response, cancel context.CancelFunc, idle *atomic.Bool, err error) {
	e, rq := f.e, f.rq
	rem := rq.Remote
	idle = new(atomic.Bool)
	f.sentAt = e.now()
	if f.access != nil {
		if ctx, err = f.cl.SourceContext(ctx, req.URL, *f.access); err != nil {
			return nil, nil, idle, err
		}
	}
	for attempt := 1; ; attempt++ {
		rctx, rcancel := underCut(ctx, f.epoch()) // the switch's epoch ends the request and its body wherever they are (Q-REPO-606)
		var wrote atomic.Bool
		trace := &httptrace.ClientTrace{WroteHeaderField: func(string, []string) { wrote.Store(true) }}
		rctx = httptrace.WithClientTrace(rctx, trace)
		call := f.call(attempt)
		if w, ok := f.slotWait(attempt); ok {
			call.SlotWait = outbound.NewSlotWait(w)
		}
		if rem.Settings.Limits.MaxUpstreamRequestsPerMinute != nil {
			call.PaceWait = outbound.NewSlotWait(f.turnWait)
			f.turnWait = 0
		}
		rctx = outbound.WithCall(rctx, call)
		if f.namesByRedirect() {
			rctx = outbound.WithRedirectsWithinOrigin(rctx)
		}
		start := time.Now()
		AttemptLogOf(ctx).sending()
		resp, err = f.cl.HTTP().Do(req.Clone(rctx))
		if err == nil {
			f.e.m.request(rem.Repo.Name.String(), resp.StatusCode)
			f.tagDropped = keepHead(resp)
			resp.Body = recordAnswer(ctx, req.Method, req.URL, resp, start) // the attempt's record of what it saw (R-CUR-034)
			resp.Body = newIdleBody(resp.Body, time.Duration(rem.Settings.ReadTimeoutMs)*time.Millisecond, rcancel, idle, func() {
				f.e.m.upstreamDur.WithLabelValues(rem.Repo.Name.String()).Observe(time.Since(start).Seconds())
			})
			return resp, rcancel, idle, nil
		}
		rcancel()
		f.e.m.request(rem.Repo.Name.String(), 0)
		if attempt >= 2 || wrote.Load() || !retryable(err) || ctx.Err() != nil {
			return nil, nil, idle, err
		}
		select {
		case <-time.After(retryPause):
		case <-ctx.Done():
			return nil, nil, idle, ctx.Err()
		}
	}
}

// call is the record of the fetch's upstream request at attempt: its caller, repository and role.
func (f *fetcher) call(attempt int) outbound.Call {
	rq := f.rq
	c := outbound.Call{
		OnBehalfOf: rq.Caller.Principal, Repo: rq.Remote.Repo.Name.String(), Attempt: attempt, FlightRole: f.st.role,
		CollapsedWaiters: func() int { return int(f.fl.joined.Load()) }, CacheStatus: f.box.get,
	}
	if rq.background() {
		// The record of a pass's request names the pass's job and no caller (R-REPO-057).
		c.FlightRole, c.OnBehalfOf, c.JobID = roleMirror, "", rq.JobID
	}
	return c
}

// slotWait is the slot_wait_ms of the upstream request of an attempt (Q-REPO-236): the first request sent under a slot reports
// the wait for it, every later one 0. A fetch that took no slot reports none.
func (f *fetcher) slotWait(attempt int) (time.Duration, bool) {
	switch {
	case f.rq.slot != nil:
		return f.rq.slot.takeWait(), true
	case !f.hasWait:
		return 0, false
	case attempt > 1, f.waitReported:
		return 0, true
	}
	f.waitReported = true
	return f.wait, true
}

// transportFailure turns an error of the transfer into the fetch's result: the
// answer, the circuit, the metrics and the security events. ctx is the context the
// fetch was asked under, never one with a bound of the engine's own for the upstream
// ([Engine.ownEnd]).
func (f *fetcher) transportFailure(ctx context.Context, err error, idle bool) flightResult {
	e, rq := f.e, f.rq
	if res, ok := f.notSent(ctx, err); ok {
		return res
	}
	if he, ok := asHandshakeError(err); ok && he.rate != nil && rq.background() {
		return flightResult{own: he.rate} // the token service rate limits a mirror's request: R-REPO-054 applies
	}
	fail := e.classifyError(ctx, rq.Remote, f.target0(), err, idle)
	return f.failed(ctx, fail)
}

func (f *fetcher) target0() *url.URL {
	if f.target != nil {
		return f.target
	}
	return f.cl.Origin()
}

// failed applies a classified failure.
func (f *fetcher) failed(ctx context.Context, fail failure) flightResult {
	e, rq := f.e, f.rq
	rem := rq.Remote
	if f.cutOff() {
		// The switch ended the exchange: the failure is the cut's, not the upstream's, and counts nowhere (Q-REPO-606).
		return flightResult{err: f.cutAnswer()}
	}
	// A background request counts toward the circuit nowhere: the circuit is the clients' (R-REPO-054, Q-REPO-139). A query counts
	// toward the circuit of the remote's queries alone (Q-REPO-498). A transfer its own client slowed says nothing of the upstream.
	switch {
	case !fail.count || rq.background() || f.slowedByClient:
	case f.query:
		if d := e.qcircuit.failure(rem, f.queryKey, fail.retryAfter, e.now()); d > 0 {
			e.log.Warn("the pass-through queries of a remote repository are held back; searches are answered from the cache", "repo", rem.Repo.Name,
				"open_for", d)
		}
	default:
		why := ""
		if fail.err != nil {
			why = fail.err.Code
		}
		e.circuitFailure(context.WithoutCancel(ctx), rem, why, pathKey(rq.Path), fail.retryAfter)
	}
	if fail.sourceNetwork {
		e.m.sourceNet.WithLabelValues(rem.Repo.Name.String()).Inc()
	}
	if fail.egress {
		e.m.egressDenied.WithLabelValues(rem.Repo.Name.String()).Inc()
	}
	host := fail.host
	if host == "" {
		host = f.target0().Hostname()
	}
	e.failureEvent(ctx, rq, fail.event, host)
	if fail.x.Step != "" {
		if fail.x.Address == "" {
			fail.x.Address = addressOf(f.target0())
		}
		fail.err = withExchange(fail.err, fail.x)
	}
	if fail.err != nil && !fail.own {
		f.clientFailure(ctx, fail.err)
	}
	return flightResult{err: fail.err, status: fail.status}
}

// respond handles the response by status.
func (f *fetcher) respond(ctx context.Context, resp *http.Response, idle *atomic.Bool) flightResult {
	defer func() { _ = resp.Body.Close() }()
	s := resp.StatusCode
	switch {
	case s == http.StatusNotModified && f.conditional:
		return f.notModified(ctx, resp, 0)
	case s >= 300 && s < 400 && f.namesByRedirect():
		// The redirect that leaves the upstream's origin names the file (Q-GENERIC-42); the answer past it states its digest.
		return f.metadata(ctx, f.pastOrigin(ctx, resp), idle) //nolint:bodyclose // pastOrigin closed the body of its answer
	case s >= 200 && s < 300:
		if f.rq.Kind == Artifact {
			return f.artifact(ctx, resp, idle)
		}
		return f.metadata(ctx, resp, idle)
	case s == http.StatusNotFound || s == http.StatusGone:
		return f.notFound(ctx, resp)
	case !f.haveStored && f.stoodMissing(resp):
		// A miss: a negative entry. A document that is stored keeps serving stale (the 401 is a failure of the revalidation), and no gone
		// mark is set from a 401, which would stop the cached manifests and blobs of the image being served (R-REPO-029, Q-OCI-127).
		return f.notFound(ctx, resp)
	}
	if missing, refusal, ok := f.readRefusal(resp); ok {
		return f.refused(ctx, resp, missing, refusal) // the format's reading of a 401 or 403 (R-REPO-078 rule 3)
	}
	var sniffed []byte
	if f.rq.background() {
		// The mirror's own classification of a throttling answer (R-REPO-054); a client keeps R-REPO-029's.
		res, ok, sniff := f.rateLimited(resp)
		if ok {
			return res
		}
		sniffed = sniff
	}
	return f.failed(ctx, classifyStatusSniffed(f.rq.Remote, resp, sniffed))
}

// pastOrigin follows the redirect to another origin that ended a name's question, for what the upstream states there about the file
// (formats/generic.md R-GENERIC-013, Q-GENERIC-51): one more request of the same exchange, under the client's rules of a redirect and with
// no credential (outbound.FollowPastOrigin). Its 2xx, whose request leads back through the last hop within the origin, is the answer the
// adapter reads; a refused hop, a failure and any other status leave the redirect the answer, as before, and none of them is a failure of
// the fetch or moves the circuit.
//
//	HEAD x ──302──▶ (within the origin) ──302 to another origin──▶ HEAD there ──2xx──▶ AcceptResponse reads the 2xx and its chain
//	                                                                          └─refused, failed or not 2xx──▶ AcceptResponse reads the 302
func (f *fetcher) pastOrigin(ctx context.Context, stopped *http.Response) *http.Response {
	resp, err := outbound.FollowPastOrigin(outbound.WithCall(ctx, f.call(1)), f.cl.HTTP(), stopped)
	if err != nil {
		return stopped // the upstream log and the outbound metrics record a hop that was sent and failed
	}
	f.e.m.request(f.rq.Remote.Repo.Name.String(), resp.StatusCode)
	_ = resp.Body.Close() // the record of the request completes; a HEAD has no body, and a GET's is not the name's
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return stopped
	}
	keepHead(resp)
	resp.Body = http.NoBody
	return resp
}

// namesByRedirect says that the fetch asks the upstream for the name it gives the path by a redirect within its origin ([RedirectNamer]).
func (f *fetcher) namesByRedirect() bool {
	rn, ok := f.rq.Adapter.(RedirectNamer)
	return ok && f.rq.Kind == Metadata && rn.NamesByRedirect(f.rq.Path, f.rq.Variant)
}

// success records a 2xx or a 304 for the circuit: a client's request does, a background request never does, whatever the
// upstream answered (R-REPO-054, Q-REPO-139).
func (f *fetcher) success(ctx context.Context) {
	if !f.rq.background() {
		f.e.circuitSuccess(ctx, f.rq.Remote)
	}
}

// stoodMissing reports whether the format reads a 401 that stood after the handshake as the upstream's missing resource.
func (f *fetcher) stoodMissing(resp *http.Response) bool {
	if resp.StatusCode != http.StatusUnauthorized {
		return false
	}
	return f.hs != nil && f.hs.stoodMissing(resp)
}

// notFound records the upstream's 404 or 410: a negative entry before the flight is
// released, and for a stored document the gone mark (R-REPO-028, R-REPO-029). Neither
// counts toward the circuit. The entry counts for the address that answered; the mark is
// refused where the repository has left that address (holdRepository, Q-REPO-85600). For an adapter bound to the address, an answer
// to settings the repository has left is neither (stillAsked).
func (f *fetcher) notFound(ctx context.Context, resp *http.Response) flightResult {
	e, rq := f.e, f.rq
	rem := rq.Remote
	_ = resp.Body.Close()
	f.exchanged() // no body is read: the upstream's share ends (Q-REPO-235)
	if f.cutOff() {
		return flightResult{err: f.cutAnswer()} // the switch took hold since: neither the negative entry nor the gone mark (Q-REPO-606)
	}
	if err := f.stillAsked(ctx); err != nil {
		return flightResult{err: err}
	}
	// The mark first: a negative entry would keep the next request from setting one that failed.
	if rq.Kind == Metadata && (f.haveStored || f.marked) {
		if _, err := f.markGone(ctx); err != nil {
			return flightResult{err: err}
		}
	}
	if err := e.neg.record(ctx, rem, rq.Path, rq.Variant, resp.StatusCode, f.sentAt); err != nil {
		e.log.Warn("recording a negative entry failed", "repo", rem.Repo.Name, "error", err)
	}
	if rq.Kind == Metadata {
		f.versionsDeleted(ctx)
	}
	return flightResult{negative: true, askedAt: f.sentAt, status: resp.StatusCode}
}

// versionsDeleted hands the upstream's 404 or 410 for a document to the adapter's [DeletionHook], which marks the versions the document
// took with it as no longer offered (R-REPO-079); f.haveStored says that the cache held the document (Q-REPO-661). The mark is a fact for
// the screens: a failure to record it is logged and changes neither the answer nor the negative entry, and the answer of an address or of
// settings the repository has left marks nothing (holdRepository), nor does one beside a document that was stored since the fetch looked or
// that another address's mark stands on: another answer spoke of its versions (Q-REPO-206370).
func (f *fetcher) versionsDeleted(ctx context.Context) {
	e, rq, stored := f.e, f.rq, f.haveStored
	h, ok := rq.Adapter.(DeletionHook)
	if !ok || !h.DeletesVersions(rq.Path, rq.Variant, stored) {
		return
	}
	err := e.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if err := f.holdRepository(ctx, tx, qs); err != nil {
			return err
		}
		now, err := qs.ProxyEntryLock(ctx, q.ProxyEntryLockParams{RepoID: rq.Remote.id, Path: rq.Path, Variant: rq.Variant})
		if err != nil || len(now) > 0 && (now[0].ValidatedUs != f.readUs || now[0].GoneUs != 0 && now[0].GoneRemoteUrl != f.cl.Settings().URL) {
			return err
		}
		return h.DocumentDeleted(ctx, tx, rq.Path, rq.Variant, stored)
	})
	if err != nil && !errors.Is(err, upstream.ErrVersionNotStored) {
		e.log.Warn("recording the versions a deleted document took with it failed", "repo", rq.Remote.Repo.Name, "path", rq.Path, "error", err)
	}
}

// contentTypeBlocked applies R-REPO-042: a response whose media type is on the
// blocked list is refused unless the format expects it or the repository allows it.
func (f *fetcher) contentTypeBlocked(resp *http.Response) bool {
	rem := f.rq.Remote
	if !rem.Settings.Integrity.BlockUnexpectedContentTypes {
		return false
	}
	mt := mediaType(resp.Header.Get("Content-Type"))
	if !slices.Contains(f.e.o.Config.BlockedContentTypes, mt) {
		return false
	}
	if slices.Contains(rem.Settings.Integrity.AllowedContentTypes, mt) {
		return false
	}
	if x, ok := f.rq.Adapter.(ExpectedTypes); ok && x.ExpectsType(f.rq.Path, mt) {
		return false
	}
	return true
}

// admitBody applies the checks that precede the first byte: the adapter's, the
// content type and the announced length against the limit. A refusal is the fetch's
// result.
func (f *fetcher) admitBody(ctx context.Context, resp *http.Response) (flightResult, bool) {
	rem := f.rq.Remote
	if f.res.stage.Whole && f.res.continuing() {
		return flightResult{}, true // the first answer passed these checks, and no byte is read
	}
	// A refusal before the body costs a request and no transfer: a client's failed download, and nothing to remember (Q-REPO-744).
	refused := func(err error) (flightResult, bool) {
		f.clientFailure(ctx, err)
		return flightResult{err: err, status: resp.StatusCode}, false
	}
	if read, err := f.accept(resp); err != nil {
		switch {
		case errors.Is(err, errs.ErrUpstreamMoved):
			return flightResult{err: err, status: resp.StatusCode}, false // the format asks for the file where it is: no download failed
		case read && f.read.err != nil:
			return f.transportFailure(ctx, f.read.err, false), false // the transfer broke off while the format read it
		case read:
			return f.refuse(ctx, asUpstreamError(err), f.read.sum(), resp.StatusCode), false // the format read the body itself
		}
		return refused(asUpstreamError(err))
	}
	if f.contentTypeBlocked(resp) {
		return f.failed(ctx, failure{count: true, status: resp.StatusCode, err: errs.E(errs.UpstreamFailed, errs.CodeUpstreamContentTypeBlocked,
			"The upstream of "+rem.Repo.Name.String()+" answered with a media type that is not expected for the item.")}), false
	}
	if lim := f.limit(); lim > 0 && resp.ContentLength > lim {
		return refused(f.tooLarge(resp.ContentLength))
	}
	if f.stages(resp.ContentLength) {
		return flightResult{}, true // the spool holds one part of it at a time (R-STOR-118)
	}
	if passesThrough(f.rq) && !passSpools(f.rq, resp.ContentLength) {
		return flightResult{}, true // streamed through a hash: no spool holds it (R-REPO-044)
	}
	if err := f.e.o.Spool.Admits(resp.ContentLength); err != nil {
		return refused(beyondSpool(err))
	}
	return flightResult{}, true
}

// beyondSpool is the answer to an item the replica's spool can never hold (storage.md R-STOR-114, Q-STOR-701): 502
// upstream_item_too_large, final, naming the size, the spool's budget and what an operator raises; nil for any other error.
func beyondSpool(err error) error {
	var be *blob.BeyondSpoolError
	if !errors.As(err, &be) {
		return nil
	}
	size := "of unknown length"
	if be.Size >= 0 {
		size = "of " + strconv.FormatInt(be.Size, 10) + " bytes"
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
		"The upstream item "+size+" is larger than the whole spool of this replica ("+strconv.FormatInt(be.Budget, 10)+
			" bytes) and is never stored; an operator raises "+be.Raise()+".", errs.WithCause(err),
		errs.WithBound(errs.BoundSpoolBytes, be.Budget, max(be.Size, be.Budget+1)))
}

// spool reads a fetched body into the replica's spool: a fill, which f.limit has bounded already (bodyReader) and the spool's
// budget and its caller's share of it bound as well, not storage.upload.max_size (R-STOR-114, Q-STOR-700, H-14).
func (f *fetcher) spool(ctx context.Context, body io.Reader, contentLength int64) (*items.Spooled, error) {
	return f.e.o.Items.Spool(ctx, body, items.IngestOptions{ContentLength: contentLength, Caller: f.rq.spoolKey(), Fill: true})
}

// shareHeld ends a fetch whose caller's other requests hold a share of the caller's own ([ownShare]). The refusal is the leader's own, as
// step 9a's is: whoever waited for the flight fetches for itself, on its own share.
func (f *fetcher) shareHeld(err error) flightResult {
	f.st.share = err
	return flightResult{own: err}
}

// spoolKey is whose share of the spool the request's own fetch counts on: its caller's, and nobody's for a background request, whoever
// started it.
func (r Request) spoolKey() string {
	if r.background() {
		return ""
	}
	return r.Caller.SpoolKey
}

// asUpstreamError keeps an *errs.Error and gives any other error of an adapter the
// shape of an upstream error, but one of the replica's own disk, from which a hook
// reads the spooled body: that is Quader's (Q-CUR-46470).
func asUpstreamError(err error) error {
	if _, ok := errs.As(err); ok {
		return err
	}
	var file *fs.PathError
	var sys syscall.Errno
	if errors.As(err, &file) && errors.As(file.Err, &sys) {
		return errs.E(errs.Internal, errs.CodeInternal, "Quader could not read its own copy of the file.", errs.WithCause(err))
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered with something the format cannot use.", errs.WithCause(err))
}

// bodyReader returns the reader the item is spooled from: the response body bounded
// by the size limit.
//
// The bytes read are the uncached bytes of the request that leads the fetch (R-LIM-006), counted here once, also those its
// client receives as the whole answer; with an uncachedBytesPerSecond the read is paced, and with it every request that reads the
// file or waits for it (R-LIM-023). A tee paces it as well: its client's writes, and a window's wait for its leader (H-5145). The caller
// ends the pace with done.
func (f *fetcher) bodyReader(ctx context.Context, resp *http.Response, tee io.Writer) (r io.Reader, done func()) {
	counted := f.charge.Reader(ctx, &limitReader{r: resp.Body, max: f.limit()})
	f.paced = counted.Paced() // asked now: the pace ends with the body
	r = counted
	if tee != nil {
		r = io.TeeReader(r, tee)
	}
	return r, counted.Done
}
