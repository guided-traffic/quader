package engine

import (
	"time"

	"github.com/guided-traffic/quader/internal/bastion/answers"
	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
)

// read is the read flow of R-BAS-018 step 6 (R-BAS-020 to R-BAS-025): the cache entry for the cache key and
// the caller's answers decide between a hit, a check and a miss.
func (e *engine) read(q *rq) {
	// A round that waited is decided again with what it waited for. A request waits once for another request's conditional request
	// (rq.asked) and once for a fetch (rq.collapsed), so the third round answers, and a result that is not shared (a private document,
	// a refusal) costs each waiter its own request, never a queue (R-BAS-025).
	for range 3 {
		if !e.attempt(q) {
			return
		}
		if e.rejectedMeanwhile(q) {
			e.stepKeptInvalid(q)
			return
		}
	}
}

// rejectedMeanwhile reads the answer of the credential again for a request that waited for another request's fetch, and reports
// whether it is invalid now: the main installation has then said so to the request that led the fetch, and the waiter sends none of
// its own (R-BAS-020, Q-BAS-600).
func (e *engine) rejectedMeanwhile(q *rq) bool {
	if q.cred.anonymous || !q.cred.keeps() {
		return false
	}
	a := e.answers.credential(q.ctx(), q.cred.key)
	if a == nil || a.Subject.Kind != iface.SubjectInvalid {
		return false
	}
	q.credAns, q.subject = a, a.Subject
	return true
}

// stepKeptInvalid refuses a credential whose kept answer is invalid, before every flow that reads one: a document, a file, a core
// route of the registry root and a read with a body. It costs the main installation one request per period and its address one failed
// authentication, and nothing in the failed-authentication timeout, which lets a credential with an answer pass (R-BAS-020,
// R-BAS-036). A link has the route's own 404 (serveLink).
func (e *engine) stepKeptInvalid(q *rq) bool {
	if q.credAns == nil || q.credAns.Subject.Kind != iface.SubjectInvalid {
		return true
	}
	e.refuse(q, e.errInvalidToken(q), metrics.RefusedInvalid)
	return false
}

// refetch serves a request whose kept bytes the main installation has just confirmed with the marking m and that could not be opened:
// it fetches them as a miss does, so the requests that find them gone or refused share one fetch (R-BAS-025), and each is served on its
// own permission (allowed), to which the confirmation of its own request belongs (rq.confirmed). A request comes here once; the second
// time it forwards for itself, so a store that loses every object costs one request more and no loop.
func (e *engine) refetch(q *rq, m iface.Marking, sent time.Time, ent cache.Entry) {
	if q.refetched {
		e.forward(q, mainclient.KindForward, "", nil)
		return
	}
	q.refetched, q.collapsed = true, false
	if !q.otherCaller {
		q.confirmed = e.urlAnswer(q, m, sent, answerVal{Allowed: true, SHA256: ent.SHA256})
	}
	if !e.miss(q) {
		return
	}
	// The request has waited for a fetch: this round answers it.
	link, rejected := q.fam == forwardable.FamilyLink, e.rejectedMeanwhile(q)
	switch {
	case link && rejected:
		e.refuseLink(q, metrics.RefusedInvalid)
	case link:
		e.attemptLink(q)
	case rejected:
		e.stepKeptInvalid(q)
	default:
		e.attempt(q)
	}
}

// attempt decides once; it reports true when what the request waited for ended and the decision is to be made again.
func (e *engine) attempt(q *rq) (again bool) {
	ctx := q.ctx()
	shape := e.shapeFor(ctx, q)
	if !shape.challenges() && !e.chargeLate(q) {
		return false
	}
	if shape != nil && shape.Read == iface.ReadNone {
		e.refuseNone(q, shape)
		return false
	}
	e.computeKey(q) // a fetch the request waited for may have taught the Vary of the target
	e.learnVaryFromCache(ctx, q)
	url := e.answers.url(ctx, q.cred.key, q.cacheKey)
	if url.refuses(q) {
		q.finish(metrics.ClassPass, metrics.ResultHit)
		e.writeRefusal(q, url.Refusal, metrics.SourceCache)
		return false
	}
	if ent, ok := e.loadEntry(ctx, q.cacheKey); ok {
		if done, again := e.fromEntry(q, ent, shape, url); done || again {
			return again
		}
	}
	shape = e.shapeFor(ctx, q)
	if e.fromNegative(q, shape) {
		return false
	}
	return e.fromPrivateOrMiss(q)
}

// refuseNone answers a read-shape answer none with the stored status, without a request (R-BAS-022).
func (e *engine) refuseNone(q *rq, shape *answerVal) {
	e.refuse(q, e.errShapeNone(q, shape.Status), "")
}

// isFull reports whether the shape answer lets the caller read every cached item of the repository.
func isFull(shape *answerVal) bool { return shape != nil && shape.Read == iface.ReadFull }

// keptFor reports whether what the Bastion kept under the request's cache key (an entry, a URL answer, a copy of a document) was
// kept for the request's repository. A key names its repository except on a bound host, whose paths are the bound repository's:
// after the binding moved, the key the new repository's read asks for can hold what the old repository's read kept, which serves
// only after the conditional request in which the main installation decides the read (R-BAS-057, Q-BAS-580).
func keptFor(q *rq, repo string) bool { return repo == q.repo }

// fromEntry decides for a request whose cache key has an entry (R-BAS-022, R-BAS-023, and the steps of R-BAS-085): serve
// it or send the conditional request. done is false when the entry turned out to be unusable; again is true when the
// request waited for the conditional request of the same caller and key and is to be decided again (firstRead).
//
//   - Step 2, allowed: the entry was kept for the request's repository (keptFor), and the caller's shape on the repository is
//     full, or the entry names a package and the caller's package answer on it is full, or the caller's URL answer allows the
//     artifact at the key, or these bytes of a document (answerVal.allows).
//   - Step 3: allowed, not withdrawn, fresh and with the other half of its pair, if it has one (paired), or the main installation
//     unreachable: served. Not allowed, the anonymous
//     caller's fresh copy of the document is served (R-BAS-094).
//   - Steps 4 to 6: everything else is the conditional request, also for a caller without a usable shape answer: it costs one
//     round trip as the forward of an uncached path does, so no timing tells a caller a cached path from an uncached one, and
//     the marking of the answer supplies the shape and the package answer. A refusal carries no shape; the shape is then
//     learned in the background (learnShape), as after the forward of an uncached path (Q-BAS-544).
func (e *engine) fromEntry(q *rq, ent cache.Entry, shape, url *answerVal) (done, again bool) {
	unreachable := !e.d.Link.Reachable()
	// The grace period of R-BAS-027 extends the validity of an answer, never past a withdrawal: a content entry
	// of the feed received after validatedAt - 15 s makes the entry unservable while unreachable as well
	// (Q-BAS-122).
	if e.allowed(q, ent, shape, url) && !e.withdrawn(ent) && (unreachable || (e.freshEntry(q, ent) && e.paired(q, half{ent: &ent}))) {
		if !e.serveEntry(q, ent, metrics.ResultHit) {
			return false, false
		}
		if isFull(shape) {
			e.refreshShape(q, shape)
		}
		return true, false
	}
	if e.fromAnonymousCopy(q) {
		return true, false
	}
	if unreachable {
		if priv := e.privGet(q.cred.key, q.cacheKey); priv != nil && keptFor(q, priv.Repository) && e.privUsable(priv) {
			return e.servePrivate(q, priv, metrics.ResultHit), false
		}
		e.unreachable(q)
		return true, false
	}
	if shape == nil && !q.collapsed && !q.asked {
		return e.firstRead(q, &ent)
	}
	return e.conditional(q, &ent, e.privGet(q.cred.key, q.cacheKey)), false
}

// allowed is step 2 of fromEntry: the caller may read the entry's bytes. A running fill is judged by the entry it writes
// (followFill). A request that fetches bytes the main installation confirmed for it has that answer too, also where none is kept for
// its credential, a download grant's until the grant ends (refetch, confirmedFor).
func (e *engine) allowed(q *rq, ent cache.Entry, shape, url *answerVal) bool {
	if !keptFor(q, ent.Repository) {
		return false
	}
	return isFull(shape) || isFull(e.packageAnswer(q.ctx(), q, ent.Repository, ent.Package, shape)) ||
		(url.allows(ent.Kind, ent.SHA256) && keptFor(q, url.Repository)) ||
		e.confirmedFor(q, ent)
}

// confirmedFor reports whether the 304 of the request's own conditional request (refetch) lets it read the entry: the same bytes and the
// same repository, while the answer would hold as a URL answer and, for a download grant, while the grant itself holds.
func (e *engine) confirmedFor(q *rq, ent cache.Entry) bool {
	c := q.confirmed
	return c.allows(ent.Kind, ent.SHA256) && keptFor(q, c.Repository) && e.state().Usable(c.Answer) &&
		(!q.cred.grant || e.now().Before(q.cred.expires))
}

// firstRead sends the conditional request of a caller without a usable shape answer (R-BAS-022, Q-BAS-544), collapsed per
// credential and cache key as the check it replaces was: a concurrent request of the same caller for the same key waits for
// that answer and is decided again with what its marking taught, once (rq.asked); it sends a request of its own only when the
// marking taught nothing that serves it, and joins the fetch of bytes that turned out to be gone as any miss does. The collapse ends
// once the marking is recorded (process), never with the client's speed (Q-BAS-123).
func (e *engine) firstRead(q *rq, ent *cache.Entry) (done, again bool) {
	key := "first|" + q.cred.key + "|" + q.cacheKey
	c, leader := e.checks.join(key)
	if !leader {
		q.asked = e.waitFirst(q, c)
		return !q.asked, q.asked
	}
	q.endFirst = func() { e.checks.finish(key, c) }
	defer q.endFirst()
	return e.conditional(q, ent, e.privGet(q.cred.key, q.cacheKey)), false
}

// waitFirst waits for the conditional request firstRead leads for the same caller and key and reports true when it ended. A
// wait that outlasts collapseWait answers 503 busy with Retry-After, as a wait for a fetch does (Q-BAS-123).
func (e *engine) waitFirst(q *rq, c *call) bool {
	t := time.NewTimer(e.collapseWait)
	defer t.Stop()
	select {
	case <-c.done:
		return true
	case <-q.ctx().Done():
		q.finish(metrics.ClassPass, metrics.ResultError)
	case <-t.C:
		e.refuse(q, errBusy(), metrics.RefusedBusy)
	}
	return false
}

// fromNegative replays a negative entry to a caller whose full read of the repository is confirmed (R-BAS-024, Q-BAS-42). A
// caller without a shape answer is not asked the check first: its request is forwarded as the request for an unknown path is,
// one round trip whether the path has a negative entry or not, and the marking of the answer, or the check learnShape sends in
// the background after a refusal, supplies its shape for the next read (Q-BAS-545).
func (e *engine) fromNegative(q *rq, shape *answerVal) bool {
	if !isFull(shape) {
		return false
	}
	n := e.negGet(q.ctx(), q.cacheKey)
	if n == nil || n.Repository != q.repo {
		return false
	}
	q.finish(metrics.ClassAbsent, metrics.ResultHit)
	ref := n.Refusal
	e.writeRefusal(q, &ref, metrics.SourceCache)
	return true
}

// fromPrivateOrMiss handles a request without a usable entry: the anonymous caller's fresh copy is served, the caller's
// private copy is validated with a conditional request, anything else is a miss.
func (e *engine) fromPrivateOrMiss(q *rq) (again bool) {
	if e.fromAnonymousCopy(q) {
		return false
	}
	if priv := e.privGet(q.cred.key, q.cacheKey); priv != nil {
		if !e.d.Link.Reachable() {
			if keptFor(q, priv.Repository) && e.privUsable(priv) {
				e.servePrivate(q, priv, metrics.ResultHit)
			} else {
				e.unreachable(q)
			}
			return false
		}
		e.conditional(q, nil, priv)
		return false
	}
	return e.miss(q)
}

// serveEntry serves a cache entry to a caller the main installation allowed (a hit, or after a check). A serve of an
// entry whose fill the main installation counted as a download is reported (R-BAS-039, R-BAS-059): what a download
// is, is the main installation's rule for every format.
func (e *engine) serveEntry(q *rq, ent cache.Entry, result string) bool {
	if q.xorb != nil {
		return e.serveXorbEntry(q, ent, result)
	}
	src := e.entrySource(q.ctx(), q.cacheKey, ent)
	class := metrics.ClassShared
	if ent.Kind == cache.EntryArtifact {
		class = metrics.ClassArtifact
	}
	if ent.Counted {
		src.download = func(q *rq) { e.downloadEvent(q, ent.Repository, ent.SHA256) }
	}
	src.transfer = ent.Kind == cache.EntryArtifact || ent.Transfer || q.fam == forwardable.FamilyFiles
	if !e.serveSource(q, src) {
		return false
	}
	q.finish(class, result)
	return true
}

// fromAnonymousCopy serves the anonymous caller's copy of a document without a request while it is fresh (R-BAS-094,
// R-BAS-023): the main installation's decision for the anonymous subject is the same for every anonymous caller (R-BAS-019,
// R-AUTHZ-029), so the copy it filtered for one of them is every anonymous caller's, and it is kept like a shared document: for
// bastion.cache.metadata_revalidate_after since its last validation, and no longer once a content or grants entry of the feed
// that names its repository was received after it (rule 3 of R-BAS-020), judged as a cache entry is (freshCopy, paired). It reports
// whether it answered the request. A copy of a caller with a token is still validated on every use.
func (e *engine) fromAnonymousCopy(q *rq) bool {
	if !q.cred.anonymous {
		return false
	}
	d := e.privGet(q.cred.key, q.cacheKey)
	if d == nil || !keptFor(q, d.Repository) {
		return false
	}
	return e.freshCopy(q, d) && e.paired(q, half{priv: d}) && e.servePrivate(q, d, metrics.ResultHit)
}

// copySource is the source of a caller's private copy; a serve of one whose answer the main installation counted as a download is
// reported, as one of an entry is (R-BAS-059).
func (e *engine) copySource(d *privDoc) *source {
	src := bytesSource(d.Header, d.Body)
	if d.Download != "" {
		src.download = func(q *rq) { e.downloadEvent(q, d.Repository, d.Download) }
	}
	return src
}

// servePrivate serves the caller's private copy of a document.
func (e *engine) servePrivate(q *rq, d *privDoc, result string) bool {
	src := e.copySource(d)
	src.transfer = d.Transfer
	if !e.serveSource(q, src) {
		return false
	}
	q.finish(metrics.ClassPrivate, result)
	return true
}

// checkResult is what a check answered and when it was sent.
type checkResult struct {
	answer iface.CheckAnswer
	sentAt time.Time
}

func (e *engine) budgetClass(q *rq) mainclient.Class {
	if q.cred.anonymous {
		return mainclient.Anonymous
	}
	return mainclient.Authenticated
}

// keepInvalid keeps the main installation's statement that a credential is invalid, like an allowance, and counts the failed
// authentication (R-BAS-020, R-BAS-036): once per answer period, however many requests with the credential were under way, and every
// time for a credential whose answers are not kept.
func (e *engine) keepInvalid(q *rq, o time.Time) {
	sub := iface.Subject{Kind: iface.SubjectInvalid}
	if q.cred.anonymous {
		return
	}
	if q.cred.keeps() && !e.answers.putInvalid(q.ctx(), q.cred.key, &answerVal{Answer: answerBase(answers.Credential, o, sub, ""), Subject: sub}) {
		return
	}
	e.d.Guard.FailedAuth(q.ctx(), q.addr)
}

// conditional sends the conditional request of R-BAS-022 and R-BAS-023: the caller's own credential and the
// validator of the cached bytes, or of the caller's private copy.
func (e *engine) conditional(q *rq, ent *cache.Entry, priv *privDoc) bool {
	validator := ""
	switch {
	case priv != nil:
		validator = priv.ETag
	case ent != nil:
		validator = entryETag(*ent)
	}
	q.asGet = e.headAsGet(q, ent, priv)
	e.forward(q, mainclient.KindConditional, validator, &baseline{ent: ent, priv: priv})
	return true
}

// miss forwards the request; concurrent misses for one cache key share one fetch per replica and, with Valkey
// and the bucket backend, across replicas (R-BAS-025). It reports true when the request waited for a fetch and
// is to be decided again; the request then waits for no other fetch (rq.collapsed). When the fetch it waited for was refused to its
// leader, it joins the next one in the same round, once: one of the waiters leads it and the others follow (Q-BAS-182330).
func (e *engine) miss(q *rq) (again bool) {
	if q.collapsed || e.isVolatileFor(q) {
		e.forward(q, mainclient.KindForward, "", nil)
		return false
	}
	again, refused := e.fetchShared(q)
	if refused {
		e.computeKey(q) // the refused answer may have taught the Vary of the target
		e.learnVaryFromCache(q.ctx(), q)
		if !e.isVolatileFor(q) {
			again, _ = e.fetchShared(q)
		}
	}
	q.collapsed = again
	return again
}

// fetchShared leads the fetch of the request's cache key or waits for the one another request leads. again is true when it waited, and
// refused when that fetch ended with its leader's refusal.
func (e *engine) fetchShared(q *rq) (again, refused bool) {
	if q.cacheKey != q.baseKey {
		// A fetch that began before this replica knew the Vary of the target leads under the plain key, and its
		// entry is not stored yet, although the names are known since the response arrived: a request that
		// computed the full key meanwhile would otherwise lead a second fetch of the same document.
		if c := e.fetches.running(q.baseKey); c != nil {
			return e.waitLeader(q, c)
		}
	}
	key := q.cacheKey
	c, leader := e.fetches.join(key)
	if !leader {
		return e.waitLeader(q, c)
	}
	if e.leftEntry(q) {
		// The flight this request would have waited for ended between its look at the cache and its join: the
		// leader's entry is there now, so decide again instead of fetching a second time (R-BAS-018, R-BAS-025).
		e.fetches.finish(key, c)
		return true, false
	}
	held, release := e.remoteLock(q)
	// The flight ends when the request begins to answer its client or returns, or, for an artifact fill that outlives the
	// request, when the fill is committed or lost: the waiters wait for the main installation's speed, never for a client's.
	q.flight = newHandle(func() {
		if release != nil {
			release()
		}
		e.fetches.finish(key, c)
	})
	defer q.flight.done()
	if !held {
		// Another replica fetches the key: wait for it, then decide again.
		return e.waitRemote(q), false
	}
	q.call = c // a fill of the answer is handed to the waiters of this flight (R-BAS-054)
	e.forward(q, mainclient.KindForward, "", nil)
	return false, false
}

// leftEntry reports whether a fetch that ended after this request looked at the cache has left an entry for it. The
// request decided "miss" on what it read before, and only a request that joins as the leader can have missed the
// end of a flight that way: the leader stores its entry before it ends the flight, so a flight that is gone has
// left its entry. The Vary of the target is learned again first, because the entry is kept under the key it names.
func (e *engine) leftEntry(q *rq) bool {
	e.computeKey(q)
	e.learnVaryFromCache(q.ctx(), q)
	_, ok := e.loadEntry(q.ctx(), q.cacheKey)
	return ok
}

// waitLeader waits for the fetch another request of this replica leads for the same cache key. Once the leader's
// answer became a fill of the request's cache key, the request follows the fill from its spool on its own permission
// and does not wait for its end (R-BAS-054, Q-BAS-172). A wait for the leader's answer that outlasts collapseWait is
// not extended and not turned into a request of its own, which would multiply the load on a main installation that is
// slow: it answers 503 busy with Retry-After, and the retry finds the entry or joins the fetch again
// (R-BAS-025, Q-BAS-123). refused tells that the leader was refused the download it fetched.
func (e *engine) waitLeader(q *rq, c *call) (again, refused bool) {
	t := time.NewTimer(e.collapseWait)
	defer t.Stop()
	started := c.started
	for {
		select {
		case <-c.done:
			return true, c.refused.Load()
		case <-started:
			// The fill's bytes answer the request only when they are the variant of its own cache key.
			started = nil
			e.computeKey(q)
			e.learnVaryFromCache(q.ctx(), q)
			if c.run.key != q.cacheKey {
				continue
			}
			if !e.followFill(q, c.run) {
				return false, false
			}
			// The fill was gone, or the caller may not follow it: decide again once the flight ended.
			select {
			case <-c.done:
				return true, c.refused.Load()
			case <-q.ctx().Done():
				q.finish(metrics.ClassPass, metrics.ResultError)
				return false, false
			}
		case <-q.ctx().Done():
			q.finish(metrics.ClassPass, metrics.ResultError)
			return false, false
		case <-t.C:
			e.refuse(q, errBusy(), metrics.RefusedBusy)
			return false, false
		}
	}
}

// isVolatileFor reports whether recent fetches of the request's cache key left nothing shareable (a search, a
// document or an artifact that cannot be kept) or nothing shareable for this caller (a private document, a refusal): such a fetch
// is not collapsed, so no waiter pays a second round trip for nothing. A mark that depends on the caller is the
// caller's own and never switches collapsing off for anyone else (Q-BAS-125).
func (e *engine) isVolatileFor(q *rq) bool {
	return e.isVolatile(q.cacheKey) || e.isVolatile(volatileKeyOf(q))
}

// isVolatile reports whether the mark of a key is set and has not run out.
func (e *engine) isVolatile(key string) bool {
	until, ok := e.volatile.get(key)
	return ok && e.now().Before(until)
}

// volatileKeyOf is the mark of the caller for the request's cache key; a cache key starts with "/", a
// credential key never does, so the two kinds of mark cannot meet. An anonymous caller is its client address here, as for a kept
// refusal (keepShape): how a path refused to one address is fetched for another says nothing about it (Q-BAS-560). The senders of a
// loop mark are callers of their own: what one of them receives for a mark says nothing about the others' answers.
func volatileKeyOf(q *rq) string {
	owner := q.cred.key
	if q.cred.anonymous {
		owner = anonymousAt(q.addr)
	}
	if q.marked() {
		return "marked|" + owner + "|" + q.cacheKey
	}
	return owner + "|" + q.cacheKey
}

// markVolatile marks the cache key for every caller: what the main installation answered does not depend on
// who asked.
func (e *engine) markVolatile(key string) { e.volatile.put(key, e.now().Add(volatileTTL), 0) }

// markVolatileFor marks the cache key for this caller alone: the answer depended on the caller's rights.
func (e *engine) markVolatileFor(q *rq) {
	e.volatile.put(volatileKeyOf(q), e.now().Add(volatileTTL), 0)
}

// foundNoRoom reports whether the spool had no room for the file of a cache key within the last minute: its callers are passed through
// without asking for room again (Q-BAS-131).
func (e *engine) foundNoRoom(key string) bool {
	until, ok := e.noRoom.get(key)
	return ok && e.now().Before(until)
}

// markNoRoom marks a cache key whose file the spool has no room for, for every caller. Its fetches are not collapsed while the mark
// stands, since none of them leaves anything to share; both marks end together, so one caller then tries again and the others follow.
func (e *engine) markNoRoom(key string) {
	e.noRoom.put(key, e.now().Add(volatileTTL), 0)
	e.markVolatile(key)
}

// remoteLock takes the fetch lock across replicas when Valkey and the bucket backend make a fetch of one
// replica useful to the others (R-BAS-025). held is true when the caller fetches; a lock that cannot be taken
// for any reason other than another holder only makes this replica fetch itself.
func (e *engine) remoteLock(q *rq) (held bool, release func()) {
	if !e.remoteCollapsing() {
		return true, nil
	}
	ok, rel, err := e.d.Shared.Flights.TryAcquire(q.ctx(), hashKey(q.cacheKey))
	if err != nil {
		// Valkey could not be asked: held is true and the lock is an optimization, so this replica fetches
		// itself (R-BAS-034).
		e.log.Debug("the fetch lock could not be asked; fetching without it", "error", err)
		return true, rel
	}
	return ok, rel
}

func (e *engine) remoteCollapsing() bool {
	return e.cfg.Cache.Backend == "bucket" && e.d.Shared != nil && e.d.Shared.Flights != nil && e.d.Shared.Shared != nil && e.d.Shared.Shared()
}

// remoteWaitMax is how long a replica waits for another replica's fetch when bastion.cache.fill_wait_max is not set:
// the lifetime of the lock.
const remoteWaitMax = 30 * time.Second

// waitRemote waits until the fetch lock of the key is free, then reports true so the request is decided again: a hit
// once the other replica's fill committed. The holder extends its lock while its fill runs (kv.FlightLock), so
// the wait lasts as long as the fill, sending nothing, up to bastion.cache.fill_wait_max; then the replica fetches
// itself (R-BAS-054, H-1245). A lock whose holder is gone expires and is free.
func (e *engine) waitRemote(q *rq) (again bool) {
	deadline := time.NewTimer(e.fillWaitMax)
	defer deadline.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-q.ctx().Done():
			q.finish(metrics.ClassPass, metrics.ResultError)
			return false
		case <-deadline.C:
			e.forward(q, mainclient.KindForward, "", nil)
			return false
		case <-tick.C:
			ok, rel, err := e.d.Shared.Flights.TryAcquire(q.ctx(), hashKey(q.cacheKey))
			if err != nil || ok {
				// The lock is free, or Valkey cannot say (then it is an optimization that is skipped).
				if rel != nil {
					rel()
				}
				return true
			}
		}
	}
}
