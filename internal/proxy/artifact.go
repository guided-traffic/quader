package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/servefacts"
	"github.com/guided-traffic/quader/internal/vuln/enforce"
)

// errDigestChanged is returned by the fill transaction of an artifact whose entry
// already holds other content: the upsert refuses a different digest (R-REPO-041).
var errDigestChanged = errors.New("proxy: the entry holds a different digest")

// Artifact is the request path of R-REPO-025 for an artifact: a stored artifact is
// served, a missing one is fetched once per cluster under the collapsing protocol,
// verified, stored as an item of the repository and then served. The response is
// written to w; Range and conditional requests are served from the stored item
// (rq.Serve). An error is returned only before the status line; once the leader has
// started streaming, a failure aborts the connection with http.ErrAbortHandler so
// that no client completes an unverified download (R-REPO-041).
func (e *Engine) Artifact(ctx context.Context, rq Request, w http.ResponseWriter, r *http.Request) error {
	if err := e.validate(rq, Artifact); err != nil {
		return err
	}
	if rq.Serve == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "proxy: an artifact request needs a Serve function")
	}
	rem := rq.Remote
	it, state, err := e.lookupHit(ctx, rq, true)
	if err != nil {
		return err
	}
	if state == hitStored { // step 4: an artifact entry is served
		served := e.serveItem(ctx, rq, w, CacheStatus{Hit: true, TTL: -1}, it, true)
		if !items.ContentLost(served) {
			e.m.lookup(rem.Repo.Name.String(), Artifact, resultHit)
			return served
		}
		// The read found the object missing or damaged and marked its blob (R-STOR-027); nothing was written. The item is
		// read again: a marked one is a cache miss that is filled again (Q-REPO-202). One that reads ok was filled again by
		// another request meanwhile, or the mark did not reach its row: it is served once more, and a second loss is the answer.
		rq.Hit = nil
		if it, state, err = e.lookupHit(ctx, rq, true); err != nil {
			return err
		}
		if state == hitStored {
			e.m.lookup(rem.Repo.Name.String(), Artifact, resultHit)
			return e.serveItem(ctx, rq, w, CacheStatus{Hit: true, TTL: -1}, it, true)
		}
	}
	// Gone packages (R-REPO-029): a cached artifact was served above whatever the upstream deleted; one that is not cached, or whose
	// stored copy is lost, is not asked of an upstream that no longer has its package.
	if blocked, err := e.goneGate(ctx, rq); err != nil || blocked != nil {
		if err == nil && state == hitDamaged {
			return lostContent(ctx, it.ContentStatus, "the upstream no longer has its package", errLost)
		}
		return firstError(err, blocked)
	}
	// Step 5a (R-CUR-003): an artifact that is not stored, or whose stored copy is lost, of a version the rules do not deliver is
	// refused before anything is asked of the upstream; a stored one was decided at the serve point above.
	if rq.Undelivered != nil {
		e.m.lookup(rem.Repo.Name.String(), Artifact, resultMiss)
		return rq.Undelivered
	}
	pass := passesThrough(rq)
	switch state {
	case hitDamaged:
		if !pass { // a remote that passes through fills nothing again: the lost item is a miss that passes through
			return e.refillArtifact(ctx, rq, w, r, it)
		}
	case hitEntryOnly:
		e.m.lookup(rem.Repo.Name.String(), Artifact, resultHit)
		return errs.NotFoundBecause("the cache entry names an item that does not exist")
	}
	// Step 5.
	switch rq.Mode {
	case CacheView, OnlyIfCached:
		e.m.lookup(rem.Repo.Name.String(), Artifact, resultMiss)
		return notStored(rq.Mode)
	}
	// Step 6.
	if e.offline(rem) {
		return e.linkOrRefuse(ctx, rq, w, r, !e.o.GlobalOffline(), offlineMiss(rem))
	}
	// Step 7.
	circuit, err := e.circuitPeek(ctx, rem)
	if err != nil {
		return err
	}
	if circuit.open {
		return e.linkOrRefuse(ctx, rq, w, r, true, circuit.refusal(rq))
	}
	// Step 8.
	if _, hit := e.neg.lookup(ctx, rem, rq.Path, rq.Variant); hit {
		e.m.lookup(rem.Repo.Name.String(), Artifact, resultNegative)
		return withStatus(errs.UpstreamMissing(),
			CacheStatus{Hit: true, Negative: true, Detail: detailNegative})
	}
	// Step 9.
	if !e.mayFill(ctx, rq) {
		return e.denyFill(ctx, rq)
	}
	// The remote miss of the vulnerability scanning (R-VULN-015): the version the path maps to is evaluated before anything
	// is fetched; a blocked version is not fetched, not stored and not served, and no upstream is contacted for it.
	miss := missOf(rq)
	miss.Head = r.Method == http.MethodHead
	provisional, err := e.o.Enforce.GateMiss(ctx, miss)
	if err != nil {
		return err
	}
	// A verdict the stored file may change holds the fill: the client is answered from the store, whose serve point applies the block the
	// commit's evaluation sets. What passes through is never stored, so nothing is gained by a wait.
	if provisional && !pass {
		rq.HoldFill, rq.BodyGate = true, e.unstoredMiss(miss, rq.BodyGate)
	}
	// What this replica refused of the path is answered from memory, before the package's document or a HEAD costs a request (Q-REPO-744).
	if err := e.refusedBefore(rq); err != nil {
		e.m.lookup(rem.Repo.Name.String(), Artifact, resultRefused)
		return withStatus(err, refusedStatus())
	}
	e.m.lookup(rem.Repo.Name.String(), Artifact, resultMiss)
	// An artifact named by its package's document is asked at the address the document gives, never at a derived one (Q-REPO-552).
	if err := e.documentFirst(ctx, rq); err != nil {
		return err
	}
	if r.Method == http.MethodHead {
		return e.head(ctx, rq, w)
	}
	return e.fetchArtifact(ctx, rq, w, r, pass)
}

// missOf is the request's file as the gate of the remote miss reads it (R-VULN-015): with the repository's rows for its path where they, and
// not the file's name, say its version. One the remote passes through is never stored, and a background request has no client.
func missOf(rq Request) enforce.Miss {
	return enforce.Miss{
		Repo: rq.Remote.Repo, Addressed: rq.Addressed, Package: rq.Package, Version: rq.Version, Path: rq.Path,
		AtPath: rq.Facts.Kind.VersionAtPath(), Actor: auditActor(rq.Caller), Source: rq.Caller.Source, Endpoint: rq.Caller.Endpoint,
		NoClient: rq.background(), Unstored: passesThrough(rq), Unheld: !rq.Held(),
	}
}

// unstoredMiss is the gate of the body of a miss whose verdict waits for the stored file: when the object store cannot take the body, no
// stored file ever answers, so the verdict on what the path says holds (R-VULN-015).
func (e *Engine) unstoredMiss(m enforce.Miss, gate func(context.Context, [32]byte) error) func(context.Context, [32]byte) error {
	m.Unstored = true
	return func(ctx context.Context, digest [32]byte) error {
		if gate != nil {
			if err := gate(ctx, digest); err != nil {
				return err
			}
		}
		_, err := e.o.Enforce.GateMiss(ctx, m)
		return err
	}
}

// fetchArtifact is step 10 of a miss that may fetch: the capacity guard, then the fetch, in a flight or, for an artifact the remote passes
// through, on its own (R-REPO-044), and the answer.
func (e *Engine) fetchArtifact(ctx context.Context, rq Request, w http.ResponseWriter, r *http.Request, pass bool) error {
	rem := rq.Remote
	// The capacity guard (storage.md R-STOR-029, P10 of #68): at its refusal level nothing new is fetched into the store. A quota
	// never refuses a fill (the owner's O1 of #68), and the product's own system repositories are never refused.
	if e.o.Capacity != nil && !rem.Repo.Upstream.System() && !pass {
		if err := e.o.Capacity.AdmitFill(ctx); err != nil {
			return err
		}
	}
	// Step 10. Step 9a, the budget of the download limits, is the fetch's own first act (fetcher.run): only the request that
	// fetches passes it, a follower of the flight pays cached bytes only (R-LIM-006, R-LIM-022). An artifact passed through has no
	// stored copy to answer a Range from: its client gets the whole body, 200, as RFC 9110 lets a server ignore Range (Q-REPO-597).
	st := &reqState{role: roleLeader, get: r.Method == http.MethodGet}
	if st.get && (pass || r.Header.Get("Range") == "") {
		st.stream = newStream(w, e.now)
		st.stream.charge = limits.FromContext(ctx)
	}
	if st.get {
		st.begins = firstByte(rq, r.Header)
	}
	if st.get && !pass && mayRead(rq) {
		st.reader = w
	}
	var (
		res flightResult
		end waitEnd
	)
	if pass {
		res, end = e.passArtifact(ctx, rq, st)
	} else {
		res, end = e.collapse(ctx, rq, st)
	}
	if st.stream != nil {
		st.stream.detach() // the handler is about to return: nothing writes to w afterwards
	}
	return e.artifactAnswer(ctx, rq, st, w, res, end)
}

// artifactAnswer ends the request: the leader's own client has its response already
// (and an incomplete one is aborted), the others are served from the stored entry.
func (e *Engine) artifactAnswer(ctx context.Context, rq Request, st *reqState, w http.ResponseWriter, res flightResult, end waitEnd) error {
	rem := rq.Remote
	started, done := false, false
	if st.stream != nil {
		started, done = st.stream.state()
	}
	switch end {
	case endGone:
		return ctx.Err()
	case endAnswered:
		if st.fromOthers() {
			e.m.collapsed.WithLabelValues(rem.Repo.Name.String()).Inc()
		}
		return st.answer
	}
	if done {
		if st.streamed != nil && rq.Streamed != nil {
			rq.Streamed(ctx, *st.streamed)
		}
		return nil
	}
	if started {
		// The status line is out and the entry is not: the fetch failed, was refused
		// or lost to a duplicate flight. Nothing may complete.
		AttemptLogOf(ctx).cutBy(res.err)
		flushTo(st.stream.ctl) // detached: only the server still holds bytes of it
		panic(http.ErrAbortHandler)
	}
	if st.collapsed {
		e.m.collapsed.WithLabelValues(rem.Repo.Name.String()).Inc()
	}
	switch {
	case st.budget != nil:
		// Step 9a refused this request's own fetch: nothing is fetched, no negative entry, the circuit untouched (R-LIM-022).
		return withStatus(st.budget, CacheStatus{})
	case st.share != nil:
		return withStatus(st.share, failedStatus(st.share, res.status))
	case res.err != nil:
		return withStatus(res.err, failedStatus(res.err, res.status))
	case res.negative:
		return withStatus(errs.UpstreamMissing(),
			CacheStatus{Hit: true, Negative: true, Detail: detailNegative, Collapsed: st.collapsed})
	case res.stored:
		return e.serveStored(ctx, rq, w, storedStatus(st, res))
	}
	return errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail,
		"The artifact could not be stored and a ranged request cannot be answered from the transfer; retry.", errs.WithRetryAfter(5*time.Second))
}

// storedStatus is the status of an answer from the item a flight left stored: forwarded where the request's own fetch asked the upstream,
// else a hit, also for a request that led its flight and found the file stored when its turn came (R-REPO-047).
func storedStatus(st *reqState, res flightResult) CacheStatus {
	switch {
	case res.linked: // from content the cache held: nothing was forwarded (Q-OCI-280)
		return CacheStatus{Hit: true, Stored: true, Collapsed: st.collapsed, Detail: detailShared}
	case st.fetched.Load():
		return CacheStatus{Forwarded: "uri-miss", FwdStatus: http.StatusOK, Stored: true}
	}
	return CacheStatus{Hit: true, Collapsed: st.collapsed, TTL: -1}
}

// serveStored serves the item a fill stored, with the status header.
func (e *Engine) serveStored(ctx context.Context, rq Request, w http.ResponseWriter, cs CacheStatus) error {
	it, found, err := e.o.Items.Live(ctx, e.liveRef(rq.Remote.Repo, rq.Facts), rq.Path)
	if err != nil {
		return err
	}
	if !found {
		return errs.NotFoundBecause("the item the fill stored does not exist")
	}
	return e.serveItem(ctx, rq, w, cs, it, false)
}

// serveItem serves the item of a stored artifact with the status header. cached says the request read the item from the cache:
// the announced digests are then compared with the stored ones (R-REPO-041).
func (e *Engine) serveItem(ctx context.Context, rq Request, w http.ResponseWriter, cs CacheStatus, it items.Item, cached bool) error {
	if cached {
		e.checkAnnounced(ctx, rq, it)
	}
	w.Header().Set("Cache-Status", cs.Header())
	return rq.Serve(ctx, w, it)
}

// hitState is what the lookup of a cached artifact found.
type hitState uint8

const (
	// hitNone: no cache entry, or no item for it to serve with: the request misses.
	hitNone hitState = iota
	// hitStored: the cache entry and its item.
	hitStored
	// hitEntryOnly: the entry exists and the item it names does not.
	hitEntryOnly
	// hitDamaged: the cache entry and its item, whose blob has no usable object (content_status missing or corrupt): a cache
	// miss that is filled again (R-STOR-027, Q-REPO-202).
	hitDamaged
)

// hitOf classifies a cached item that has its entry.
func hitOf(it items.Item) hitState {
	if damagedStatus(it.ContentStatus) {
		return hitDamaged
	}
	return hitStored
}

// classify is hitOf for a request that may ask the object store: an item marked missing whose object is back, found by the
// recheck that runs at most once per interval and blob (Q-STOR-153), is a hit again and costs no upstream fetch. The engine of
// a View asks no store.
func (e *Engine) classify(ctx context.Context, it items.Item) (items.Item, hitState) {
	if hitOf(it) == hitStored || e.readOnly {
		return it, hitOf(it)
	}
	if usable, err := e.o.Items.Usable(ctx, it); err == nil {
		return usable, hitStored
	}
	return it, hitDamaged
}

// lookupHit reads the cached artifact of a request in one statement (R-ARCH-027): the item, whether its cache entry exists, the
// verdict of the vulnerability scanning and the rows the format's serve check decides on all come with the item lookup. Only a
// path that holds no item asks for the entry itself, to tell a miss from an entry whose item is gone (an answer only the request
// that serves needs: asEntry). A caller that read the artifact already hands it in as rq.Hit.
func (e *Engine) lookupHit(ctx context.Context, rq Request, asEntry bool) (items.Item, hitState, error) {
	if rq.Hit != nil {
		it, state := e.classify(ctx, *rq.Hit)
		return it, state, nil
	}
	ref := e.liveRef(rq.Remote.Repo, rq.Facts)
	ref.Entry = &items.EntryProbe{Variant: rq.Variant}
	it, found, err := e.o.Items.Live(ctx, ref, rq.Path)
	if err != nil {
		return items.Item{}, hitNone, err
	}
	if found {
		if it.EntryStored {
			it, state := e.classify(ctx, it)
			return it, state, nil
		}
		return items.Item{}, hitNone, nil
	}
	if !asEntry {
		return items.Item{}, hitNone, nil
	}
	en, entryFound, err := e.getEntry(ctx, rq.Remote, rq.Path, rq.Variant)
	if err != nil || !entryFound || en.Gone() {
		return items.Item{}, hitNone, err
	}
	// The entry exists now, and the lookup above ran before it: a fill (on this or another replica) can have committed between
	// the two statements, and its item and entry become visible together. The item is read again, as the entry was read before
	// the item when the hit took two statements, so that an entry is never found without the item of the same commit.
	it, found, err = e.o.Items.Live(ctx, ref, rq.Path)
	if err != nil {
		return items.Item{}, hitNone, err
	}
	if found {
		it, state := e.classify(ctx, it)
		return it, state, nil
	}
	return items.Item{}, hitEntryOnly, nil
}

// Cached reads the cache tier of an artifact and never contacts the upstream. The
// item is returned also when the upstream deleted its package: what the cache holds stays
// served (R-REPO-029, Q-REPO-494). An item
// whose object is missing or damaged, and not back (Q-STOR-153), is not served by the
// cache tier: the answer is a 503 content_unavailable that [IsLost] recognises. A
// caller that can fill the item again treats it as a miss, and the request path fills
// it (R-STOR-027, Q-REPO-202); every other caller answers it, so that a lost item is
// never the 404 of an item the cache does not hold (Q-REPO-205).
func (e *Engine) Cached(ctx context.Context, rq Request) (items.Item, bool, error) {
	if err := e.validate(rq, Artifact); err != nil {
		return items.Item{}, false, err
	}
	it, state, err := e.lookupHit(ctx, rq, false)
	switch {
	case err != nil:
		return items.Item{}, false, err
	case state == hitDamaged:
		return items.Item{}, false, lostContent(ctx, it.ContentStatus, "the cache cannot serve it until its upstream fills it again", errLost)
	}
	return it, state == hitStored, nil
}

// liveRef is the reference a stored artifact is read with: the repository and its download policy, so that the lookup reads
// the blocking finding of the artifact's version in the same statement (R-VULN-015), and the key of the rows the format's
// serve check decides on (R-ARCH-027). The verdict is applied where the item is served (the host's Serve), for the remote hit,
// the cache view and the tiers of a virtual repository alike.
func (e *Engine) liveRef(r repository.Repository, facts servefacts.Key) items.RepoRef {
	ref := items.RepoOf(r)
	ref.Vuln = e.o.Enforce.PolicyOf(r)
	ref.Facts = facts
	return ref
}

// checkAnnounced is the "immutable stays immutable" rule (R-REPO-041): the upstream's
// metadata now announces another digest for an artifact that is cached. The cached
// artifact is kept and served, and the security event names both.
func (e *Engine) checkAnnounced(ctx context.Context, rq Request, it items.Item) {
	if !rq.Held() {
		return
	}
	have := blob.Digests{SHA256: it.Digest}
	copy(have.SHA512[:], it.SHA512)
	copy(have.SHA1[:], it.SHA1)
	copy(have.MD5[:], it.MD5)
	if storedMatches(rq.Expected, have) {
		return
	}
	e.m.integrity.WithLabelValues(rq.Remote.Repo.Name.String(), "digest_changed").Inc()
	key := rq.Remote.Repo.Name.String() + "\x00" + rq.Path + "\x00" + hex.EncodeToString(rq.Expected.SHA512) + hex.EncodeToString(rq.Expected.SHA1) +
		hex.EncodeToString(rq.Expected.MD5)
	if !e.throttle(key, time.Hour) {
		return
	}
	e.o.Audit.Record(ctx, e.event(rq, audit.EventProxyUpstreamDigestChanged, map[string]any{
		"path": rq.Path, "cachedSha256": hex.EncodeToString(it.Digest[:]), "announced": announcedJSON(rq.Expected),
	}))
}

// head answers a HEAD request for an uncached artifact from the upstream's HEAD
// answer under steps 1 to 10, and stores nothing (R-REPO-025). Where the upstream
// takes no HEAD, the head of its answer to a GET decides ([fetcher.ask]).
func (e *Engine) head(ctx context.Context, rq Request, w http.ResponseWriter) error {
	rem := rq.Remote
	f := &fetcher{e: e, rq: rq, st: &reqState{role: roleLeader}, fl: &flight{done: make(chan struct{})}}
	if err := f.discover(ctx); err != nil {
		return err
	}
	cl, err := e.o.Clients.For(ctx, rem.Repo, rem.Settings)
	if err != nil {
		return err
	}
	f.cl = cl
	// Step 9a: the HEAD the engine forwards is an upstream request of the caller (R-LIM-006, R-LIM-022).
	fetch, err := limits.FromContext(ctx).MayFetch(ctx, rem.id, false)
	if err != nil {
		return withStatus(err, CacheStatus{})
	}
	f.admitted = fetch
	// A second exchange, the GET after a refused HEAD, is charged to the caller as well (R-LIM-006).
	f.charge = limits.FromContext(ctx)
	f.charge.Hold()
	defer f.charge.Release()
	hold, err := e.clientSlot(ctx, rem, slotAsk{caller: rq.Caller.SpoolKey})
	if err != nil {
		fetch.NotSent(ctx) // nothing was sent: the upstream request is given back (R-LIM-022)
		return err
	}
	defer hold.release()
	f.wait, f.hasWait = hold.wait, true
	adm, err := e.circuitAdmit(ctx, rem)
	if err != nil {
		fetch.NotSent(ctx)
		return err
	}
	if adm.open {
		fetch.NotSent(ctx)
		return adm.miss()
	}
	defer adm.release()
	req, err := f.request(ctx)
	if err != nil {
		return err
	}
	req.Method = http.MethodHead
	resp, rcancel, _, err := f.ask(ctx, req)
	if err != nil {
		res := f.transportFailure(ctx, err, false)
		return withStatus(res.err, failedStatus(res.err, 0))
	}
	defer rcancel()
	defer func() { _ = resp.Body.Close() }()
	switch s := resp.StatusCode; {
	case s >= 200 && s < 300:
		e.circuitSuccess(ctx, rem)
		h := w.Header()
		for _, k := range []string{"Content-Type", "Content-Length", "ETag", "Last-Modified", "Accept-Ranges"} {
			if v := resp.Header.Get(k); v != "" {
				h.Set(k, v)
			}
		}
		h.Set("Cache-Status", CacheStatus{Forwarded: "uri-miss", FwdStatus: s}.Header())
		w.WriteHeader(s)
		return nil
	case s == http.StatusNotFound || s == http.StatusGone || f.stoodMissing(resp):
		return withStatus(errs.UpstreamMissing(), CacheStatus{Forwarded: "uri-miss", FwdStatus: s})
	}
	if missing, refusal, ok := f.readRefusal(resp); ok {
		// The format's reading of a 401 or 403 (R-REPO-078 rule 3): a HEAD stores nothing, so missing writes no negative entry here.
		if missing {
			refusal = errs.UpstreamMissing()
		}
		return withStatus(refusal, CacheStatus{Forwarded: "uri-miss", FwdStatus: resp.StatusCode})
	}
	res := f.failed(ctx, classifyStatus(rem, resp))
	return withStatus(res.err, CacheStatus{Forwarded: "uri-miss", FwdStatus: resp.StatusCode})
}

// artifact handles a 2xx for an artifact: the checks before the first byte, the
// transfer to the spool or the stage (and from a staged one to the leader's client, except for the withheld tail),
// the verification, and the commit of the item and its entry (R-REPO-025 step 10).
//
// From the first byte on, the transfer is a download from the upstream: the replica's tracker sees its begin, every byte read before
// the spool and its end with the fetch's result (operations-and-observability.md R-OPS-049). A fill the stager stages holds its room of
// the replica's staged fills until it ends (inStagedRoom, storage.md R-STOR-118).
func (f *fetcher) artifact(ctx context.Context, resp *http.Response, idle *atomic.Bool) flightResult {
	if res, ok := f.admitBody(ctx, resp); !ok {
		return res
	}
	return f.inStagedRoom(ctx, resp.ContentLength, func() flightResult {
		dl := f.beginDownload(resp)
		var res flightResult
		if passesThrough(f.rq) {
			res = f.passBody(ctx, resp, idle)
		} else {
			resp.Body = f.measure(resp)
			res = f.artifactBody(ctx, resp, idle)
		}
		endDownload(ctx, dl, res)
		return res
	})
}

// artifactBody is the transfer of an admitted artifact's body, its verification and its commit.
func (f *fetcher) artifactBody(ctx context.Context, resp *http.Response, idle *atomic.Bool) flightResult {
	e, rq := f.e, f.rq
	rem := rq.Remote
	// The upstream log record completes with the body, before this function returns:
	// it reads the status of the response the client is going to get.
	f.box.set(CacheStatus{Forwarded: "uri-miss", FwdStatus: resp.StatusCode, Stored: true}.Header())
	f.win, f.tee = f.offerWindow(ctx, resp)
	window, tee := f.win, f.tee
	defer func() {
		f.arriving.end()
		window.Finish(errWithheld) // of a fetch that panicked: nobody waits for its bytes
		_ = window.Close()
	}()
	body, bodyDone := f.bodyReader(ctx, resp, bodySink(window, tee))
	f.transfer.pace(f.pacedNow) // what it reads is set from here on
	sp, fill, err := f.ingest(ctx, body, resp)
	bodyDone()
	window.Finish(err)
	if err != nil {
		return f.bodyFailure(ctx, err, idle)
	}
	if fill != nil {
		defer func() { _ = fill.Close() }() // a staged fill that is not committed is aborted (R-STOR-118)
	} else {
		defer func() { _ = sp.Close() }()
	}
	f.exchanged() // the body is read: the upstream's share ends, the commit below is quader's own work (Q-REPO-235)
	if !f.res.stage.Whole || !f.res.continuing() {
		f.success(ctx)
	}

	if verify(rq, sp.Digests) != verdictOK {
		return f.integrityMismatch(ctx, sp)
	}
	var payload any
	if inspects(rq) {
		if payload, err = rq.Adapter.InspectFill(ctx, rq.Path, sp); err != nil {
			return f.fillRefused(ctx, err, resp.StatusCode, sp)
		}
	}
	if tailFree(rq) {
		f.arriving.release(sp.SHA256, false)
	}
	early := f.tailAtVerification(ctx, tee, sp)
	var changed [32]byte
	declared := expectedOf(rq.Expected)
	from := f.fetchedFrom(resp)
	spec := items.CommitSpec{
		Repo: rem.Repo, Path: repository.Cleaned{Path: rq.Path}, Spooled: sp, MediaType: resp.Header.Get("Content-Type"),
		Declared: declared, Verified: heldTo(rq), Origin: items.OriginFill, Upstream: from, MayOverwrite: true, Payload: payload,
		Actor: auditActor(rq.Caller), Source: rq.Caller.Source, Endpoint: rq.Caller.Endpoint,
		Extra: f.artifactEntry(sp, resp, from, &changed),
	}
	var committed items.CommitResult
	if fill != nil {
		committed, err = commitStaged(ctx, e.o.Items, fill, rq, spec)
	} else {
		committed, err = commitInspected(ctx, rq, sp, spec, e.o.Items.Commit)
	}
	again := (*inspectError)(nil)
	switch {
	case errors.As(err, &again):
		return f.fillRefused(ctx, again.err, resp.StatusCode, sp)
	case errors.Is(err, errDigestChanged):
		return f.digestChanged(ctx, sp, changed)
	case err != nil:
		if ee, ok := errs.As(err); ok && ee.Code == errs.CodeObjectStoreUnavail {
			// The body has no verdict of its own: the row of its digest decides whether it may pass (R-MAL-013). A refused body
			// that already streamed is cut, which the answer of the flight does with a started stream.
			if refused := f.unstoredRefusal(ctx, sp, early); refused != nil {
				return flightResult{err: refused, status: resp.StatusCode}
			}
			f.arriving.release(sp.SHA256, true)
			f.arriving.settle(f.unstored(sp.Digests))
			if fill != nil && tee == nil {
				return flightResult{err: err} // a staged body is in the store that cannot be asked, not in the spool: nothing to pass on
			}
			if tee == nil && f.st.stream != nil && !f.leaderReads && resp.ContentLength >= 0 {
				// Verified, and inspected where the format inspects, so the leader's client, which waited for the stored file, may have
				// it now; its status line leaves after the commit failed, so it is known to count nothing (Q-BAS-576).
				f.uncounted(ctx)
				tee = f.replay(sp, resp)
			}
			return f.passThrough(tee, sp.Digests)
		}
		return flightResult{err: err}
	}
	if waited, _ := window.Waited(); waited == 0 && !f.pacedNow() {
		f.settled() // no client's pace and no caller's rate lies between the last byte and here
	}
	stored := &Delivered{Item: committed.Item, Stored: true}
	// The window ends before the last bytes are released: a reader that waits for them wakes then, and gets them from the stored file
	// whichever of the two goroutines runs first.
	window.End()
	f.arriving.release(sp.SHA256, false)
	f.arriving.settle(stored)
	if f.finishTail(tee, early) { // the leader's client has the whole body: a download of the stored item (Q-REPO-331)
		f.st.streamed = stored
	}
	f.box.set(CacheStatus{Forwarded: "uri-miss", FwdStatus: resp.StatusCode, Stored: true}.Header())
	return flightResult{stored: true, status: resp.StatusCode}
}

// tees says that the leader's client has the whole body while the fetch receives it, of a file that is staged and cannot be read back
// (Q-STOR-856): from a window that waits for it, else written to it by the fetch ([fetcher.offerWindow]). Every other client reads the
// window, and every client a spooled file from the spool, so that none of them paces the fetch ([fetcher.offers]). The upstream must have
// announced the length: a body of unknown length can cross the size limit after the status line is out, and R-REPO-040 owes the client a
// 502, not a cut transfer.
func (f *fetcher) tees(contentLength int64) bool {
	return f.st.stream != nil && contentLength >= 0 && f.stages(contentLength) && !f.res.continuing() && !fillHeld(f.rq, contentLength)
}

// fillHeld says that no client gets a byte of a fetched artifact while it arrives: the leader is served from the stored entry
// once it is committed, as every request that waited is.
//
// An artifact that the format inspects before it is stored (the fill hook) reaches no client before the hook ran, so a refusal answers
// 502 to all of them (WP3.0a), unless the adapter streams it (StreamedFill): the hook then runs before the withheld tail goes out.
//
// Nor does a body that fits in the withheld tail: no byte of it would leave before the commit, so streaming it gains nothing, and the
// stored entry answers it with every header of a stored answer, the validators included (Q-NUGET-86).
//
// Nor does a fill that is held because a gate judges the stored item: a strict malware gate's, which scans it before its first byte leaves
// (R-MAL-015), or one of a miss whose vulnerability verdict is provisional (R-VULN-015). The host's Serve applies either.
func fillHeld(rq Request, contentLength int64) bool {
	return inspectedHeld(rq) || contentLength <= withheldTail || rq.HoldFill
}

// inspectedHeld says that the format's fill hook holds the artifact back from the leader's client until it ran.
func inspectedHeld(rq Request) bool {
	if !inspects(rq) {
		return false
	}
	s, ok := rq.Adapter.(StreamedFill)
	return !ok || !s.StreamsFill(rq.Path)
}

// earlyTail is what became of the withheld tail at verification (R-REPO-078 rule 2, Q-REPO-726).
type earlyTail struct {
	// sent: the tail left before the commit; complete: the leader's client received the whole body.
	sent, complete bool
	// asked: the gate of the body (Request.BodyGate) decided at verification; refused is its refusal, after which the leader's client
	// never completes.
	asked   bool
	refused error
}

// tailAtVerification is the streamed body at verification. It first passes the gate of its digest's row (Request.BodyGate, R-MAL-013):
// the body has no verdict of its own yet and reaches its client through no serve point, so without the gate a digest already known
// infected would complete at the leader while every later request is refused (Q-REPO-726); a refusal is the leader's answer and cuts
// the stream. The withheld tail then leaves before the commit (R-REPO-078 rule 2, Q-REPO-511) when the request's address fixes a digest
// of SHA-256 or stronger that binds and that the body was verified against: two flights of one address verify one digest, so no client
// completes with other bytes than the store keeps, and a commit that fails or loses costs the store its entry and the client nothing.
// Everything else keeps the tail until the commit (R-REPO-041).
func (f *fetcher) tailAtVerification(ctx context.Context, tee *stream, sp *items.Spooled) earlyTail {
	rq := f.rq
	if tee == nil {
		return earlyTail{}
	}
	var t earlyTail
	if rq.BodyGate != nil {
		if t.asked, t.refused = true, rq.BodyGate(ctx, sp.SHA256); t.refused != nil {
			return t
		}
	}
	if !tailFree(rq) {
		return t
	}
	t.sent, t.complete = true, tee.finish()
	return t
}

// tailFree says that the withheld tail of a verified body leaves before the commit (R-REPO-078 rule 2).
func tailFree(rq Request) bool {
	return rq.DigestFixed && rq.Expected.Strong() && binding(rq.Remote.Settings.Integrity.ChecksumPolicy, rq.AlwaysVerify)
}

// unstoredRefusal is the gate of a body the object store could not take (R-MAL-013): asked once, at verification when the body
// streamed, else here.
func (f *fetcher) unstoredRefusal(ctx context.Context, sp *items.Spooled, early earlyTail) error {
	switch {
	case early.refused != nil:
		return early.refused
	case early.asked || f.rq.BodyGate == nil:
		return nil
	}
	return f.rq.BodyGate(ctx, sp.SHA256)
}

// finishTail releases the withheld tail after the commit, unless it left at verification or the gate refused the body there, and
// reports whether the leader's client received the whole body.
func (f *fetcher) finishTail(tee *stream, early earlyTail) bool {
	switch {
	case tee == nil || early.refused != nil:
		return false // a refused body that streamed is cut by the flight's answer (artifactAnswer)
	case early.sent:
		return early.complete
	}
	// The fetch has ended: the last write of a tail that leaves after the commit holds no slot (R-REPO-040); a tail that left at
	// verification was written under it, before the commit.
	f.hold.release()
	return tee.finish()
}

// fillRefused ends a fetch whose fill hook refused the artifact: nothing is stored, no
// negative entry is written, the circuit does not count it (the upstream answered; it
// answered with something else than was asked) and every request of the flight gets the
// refusal, 502 unless the hook named another answer (WP3.0a). It is a client's failed download, and the
// replica remembers it ([fetcher.refuse]). A refusal because the bytes are not
// those the format knows of the artifact (upstream_integrity_mismatch: a Go version's files against
// its checksum database, a Hugging Face file against its commit's listing) writes the security event
// and counts the mismatch, as an announced digest's mismatch does (R-REPO-041).
func (f *fetcher) fillRefused(ctx context.Context, err error, status int, sp *items.Spooled) flightResult {
	e, rq := f.e, f.rq
	if isServerBusy(err) {
		return flightResult{err: err, status: status} // Quader's own refusal, not the format's ([fetcher.roomless])
	}
	e.log.Warn("the format refused a fetched artifact", "repo", rq.Remote.Repo.Name, "path", rq.Path, "error", err)
	if ee, ok := errs.As(err); ok && ee.Code == errs.CodeUpstreamIntegrityMismatch {
		e.IntegrityMismatch(ctx, rq, sp.SHA256[:])
	}
	return f.refuse(ctx, asUpstreamError(err), sp.SHA256, status)
}

// IntegrityMismatch writes the security event of an artifact whose bytes are not those its format knows of it, with the path and
// the bytes' SHA-256, and counts the mismatch (R-REPO-041): a fill the format refused (fillRefused) and a stored artifact the format
// found contradicted when it checked it again (formats.RemoteFetcher.IntegrityMismatch, Q-GO-45).
func (e *Engine) IntegrityMismatch(ctx context.Context, rq Request, sha256 []byte) {
	e.m.integrity.WithLabelValues(rq.Remote.Repo.Name.String(), "mismatch").Inc()
	e.o.Audit.Record(ctx, e.event(rq, audit.EventProxyIntegrityMismatch, map[string]any{
		"path": rq.Path, "computedSha256": hex.EncodeToString(sha256),
	}))
}

// replay hands the spooled body to the leader's client: the artifact could not be stored
// because the object store is unavailable and the client waited for the stored entry: for the fill hook,
// which has accepted the body, because the body fits in the withheld tail, or because only a stored file answers its request.
// The client is written to without a fetch slot: the file lies whole in the spool (R-REPO-040).
func (f *fetcher) replay(sp *items.Spooled, resp *http.Response) *stream {
	f.hold.release()
	tee := f.begin(resp)
	_, _ = io.Copy(tee, sp.Reader()) // the stream drops a client that went away and never fails
	return tee
}

// begin fixes the headers of the answer streamed to the leader's own client: the upstream's
// media type and length, the Cache-Status, the headers of a stored answer the host names
// that do not depend on the body (Request.Headers, Q-NUGET-86), and the strong ETag of an
// announced SHA-256 that binds the fill (streamedETag).
func (f *fetcher) begin(resp *http.Response) *stream {
	tee := f.st.stream
	more := f.rq.Headers
	if etag := streamedETag(f.rq); etag != "" {
		host := f.rq.Headers
		more = func(h http.Header) {
			if host != nil {
				host(h)
			}
			h.Set("ETag", etag)
		}
	}
	tee.begin(resp.Header.Get("Content-Type"), resp.ContentLength, CacheStatus{Forwarded: "uri-miss", FwdStatus: resp.StatusCode, Stored: true}.Header(), more)
	return tee
}

// streamedETag is the ETag of the answer the leader's own client gets while the artifact is fetched: the content address of a
// stored answer (R-STOR-012, `"<sha256 hex>"`) when the upstream announced the SHA-256 and the remote's policy binds it (R-REPO-041).
// Only a body of that digest reaches its last byte, since the withheld tail waits for the verification, so the validator is known from
// the status line on, and a Bastion keeps the first answer of a miss (bastion.md R-BAS-021, Q-BAS-588). Empty without such a digest.
func streamedETag(rq Request) string {
	if len(rq.Expected.SHA256) != sha256.Size || !binding(rq.Remote.Settings.Integrity.ChecksumPolicy, rq.AlwaysVerify) {
		return ""
	}
	return `"` + hex.EncodeToString(rq.Expected.SHA256) + `"`
}

// bodySink is who gets the body of a fetch beside the store, nil for nobody: the window of a staged file first, then the leader's client,
// whose write may take its time.
func bodySink(w *blob.Window, s *stream) io.Writer {
	switch {
	case w == nil && s == nil:
		return nil
	case w == nil:
		return s
	case s == nil:
		return w
	}
	return io.MultiWriter(w, s)
}

// passThrough ends a fetch whose artifact could not be stored because the object
// store is unavailable: the verified body goes to the leader's client and nothing is
// stored; the requests that waited fetch for themselves (R-REPO-025).
func (f *fetcher) passThrough(tee *stream, d blob.Digests) flightResult {
	f.e.log.Warn("the object store is unavailable: an artifact is streamed and not stored", "repo", f.rq.Remote.Repo.Name)
	if tee != nil { // only a client's hold: a background one ends the context its request waits under ([slotHold.release])
		f.hold.release() // as in finishTail
		if tee.finish() {
			f.deliveredUnstored(d)
		}
	}
	return flightResult{}
}

// deliveredUnstored notes that the leader's client received the whole body of an artifact the engine did not store: a download of the
// audit trail that no item counts (Request.Streamed, Q-REPO-605).
func (f *fetcher) deliveredUnstored(d blob.Digests) { f.st.streamed = f.unstored(d) }

// unstored is the download of a body the engine did not store.
func (f *fetcher) unstored(d blob.Digests) *Delivered {
	rem := f.rq.Remote
	return &Delivered{Item: items.Item{RepoID: rem.id, Repository: rem.Repo.Name, Path: f.rq.Path, Size: d.Size, Digest: d.SHA256}}
}

// integrityMismatch ends a fetch whose body does not match the announced digest:
// nothing is stored, the security event is written, the client that streamed has its
// connection aborted, and the same bytes refused twice are remembered (R-REPO-041).
func (f *fetcher) integrityMismatch(ctx context.Context, sp *items.Spooled) flightResult {
	e, rq := f.e, f.rq
	e.m.integrity.WithLabelValues(rq.Remote.Repo.Name.String(), "mismatch").Inc()
	e.o.Audit.Record(ctx, e.event(rq, audit.EventProxyIntegrityMismatch, map[string]any{
		"path": rq.Path, "announced": announcedJSON(rq.Expected), "computedSha256": hex.EncodeToString(sp.SHA256[:]),
	}))
	return f.refuse(ctx, errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch,
		"The artifact does not match the digest the upstream announced; it was not stored."), sp.SHA256, 0)
}

// digestChanged ends a fetch that lost to a duplicate flight: another flight
// committed different content under the same path, the entry upsert refuses this one
// and everybody is served the committed entry (R-REPO-026). The same ends the refill of
// a lost item whose upstream serves other bytes now; its recorded digest stays
// (R-REPO-041, Q-REPO-202). The security event is written once an hour per item and
// pair of digests on a replica, as the check of announced digests is: the counter
// counts every fetch (Q-REPO-205).
func (f *fetcher) digestChanged(ctx context.Context, sp *items.Spooled, cached [32]byte) flightResult {
	e, rq := f.e, f.rq
	e.m.integrity.WithLabelValues(rq.Remote.Repo.Name.String(), "digest_changed").Inc()
	key := rq.Remote.Repo.Name.String() + "\x00" + rq.Path + "\x00" + hex.EncodeToString(cached[:]) + hex.EncodeToString(sp.SHA256[:])
	if e.throttle(key, time.Hour) {
		e.o.Audit.Record(ctx, e.event(rq, audit.EventProxyUpstreamDigestChanged, map[string]any{
			"path": rq.Path, "cachedSha256": hex.EncodeToString(cached[:]), "fetchedSha256": hex.EncodeToString(sp.SHA256[:]),
			"announced": announcedJSON(rq.Expected),
		}))
	}
	return flightResult{stored: true}
}

// artifactEntry is the Extra of the item commit of a fetched artifact ([fetcher.entryWriter]).
func (f *fetcher) artifactEntry(sp *items.Spooled, resp *http.Response, from items.UpstreamAddress, changed *[32]byte) func(context.Context, meta.Tx, items.Ref) error {
	return f.entryWriter(entryFacts{
		sha256: sp.SHA256, size: sp.Size, upstream: from, etag: resp.Header.Get("ETag"), lastModified: lastModified(resp.Header),
	}, changed)
}

// entryFacts are what the cache entry of an artifact and its artifact.cached event record.
type entryFacts struct {
	sha256       [32]byte
	size         int64
	upstream     items.UpstreamAddress
	etag         string
	lastModified time.Time
	// linkedFrom is the path of the repository whose content a shared artifact was linked to (Q-OCI-280); "" for a fetched one.
	linkedFrom string
}

// entryWriter is the Extra of the item commit of an artifact: in the transaction that wrote the item row it locks the artifact's
// entry, refuses an entry that holds other content, inserts the entry, writes the populate event and the artifact.cached event.
func (f *fetcher) entryWriter(en entryFacts, changed *[32]byte) func(context.Context, meta.Tx, items.Ref) error {
	e, rq := f.e, f.rq
	rem := rq.Remote
	return func(ctx context.Context, tx meta.Tx, ref items.Ref) error {
		if f.cutOff() {
			return errOfflineCut // the global offline switch took hold since the fetch was sent: nothing is stored (Q-REPO-606)
		}
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		locked, err := qs.ProxyEntryLock(ctx, q.ProxyEntryLockParams{RepoID: rem.id, Path: rq.Path, Variant: rq.Variant})
		if err != nil {
			return err
		}
		if len(locked) > 0 {
			if !bytes.Equal(locked[0].BlobSha256, en.sha256[:]) {
				copy(changed[:], locked[0].BlobSha256)
				return errDigestChanged
			}
		} else if _, err := qs.ProxyArtifactInsert(ctx, q.ProxyArtifactInsertParams{
			RepoID: rem.id, Path: rq.Path, Variant: rq.Variant, ItemID: ref.ID, BlobSha256: en.sha256[:],
			UpstreamUrl: en.upstream.URL, UpstreamPublic: en.upstream.Public, UpstreamEtag: en.etag, LastModifiedUs: unixMicro(en.lastModified),
		}); err != nil {
			return err
		}
		if rq.Populate != nil {
			if err := rq.Populate.Record(ctx, tx); err != nil {
				return err
			}
		}
		details := map[string]any{
			"path": rq.Path, "name": rq.Package, "sha256": hex.EncodeToString(en.sha256[:]), "size": en.size, "upstreamUrl": en.upstream.URL,
		}
		if en.linkedFrom != "" {
			details["linkedFrom"] = en.linkedFrom
		}
		return e.o.Audit.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventArtifactCached, Actor: auditActor(rq.Caller), Outcome: audit.Success, Source: rq.Caller.Source,
			Subject:    audit.Subject{Kind: "repository", ID: rem.Repo.ID, Name: rem.Repo.Name.String()},
			Repository: rem.Repo.Name.String(), Path: rq.Path, Endpoint: rq.Caller.Endpoint, Details: mustJSON(details),
		})
	}
}
