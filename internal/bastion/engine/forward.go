package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/answers"
	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/guard"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
)

// maxDocumentBytes is the memory bound of a document (R-BAS-021): a shared document above it is spooled by its
// content address (Q-BAS-173), any other answer above it passed through.
const maxDocumentBytes = 64 << 20

// baseline is what a conditional request validated: the cache entry, the caller's private copy, or a fill that runs
// on this replica and that the caller follows once the main installation said 304 (R-BAS-054).
type baseline struct {
	ent  *cache.Entry
	priv *privDoc
	run  *fillRun
}

// forward sends the caller's request to the main installation with the caller's credential and handles the
// response (R-BAS-021). validator is the Bastion's own If-None-Match of a conditional request.
func (e *engine) forward(q *rq, kind mainclient.Kind, validator string, bl *baseline) {
	if !e.d.Link.Reachable() {
		e.unreachable(q)
		return
	}
	if v := e.d.Guard.Miss(q.ctx(), q.addr, guard.Credentialed(!q.cred.anonymous)); !v.Allowed {
		e.refuseVerdict(q, v)
		return
	}
	if !e.chargeUpstream(q) {
		return
	}
	e.send(q, kind, validator, bl)
}

// send is the forward after the guard admitted the miss: the request with the caller's credential, the Bastion's own
// conditional and, where R-BAS-072 allows it, the offer to take a handover; then the answer by its marking.
func (e *engine) send(q *rq, kind mainclient.Kind, validator string, bl *baseline) {
	resp, sent, done, err := e.ask(q, kind, validator, bl)
	if err != nil {
		e.mainError(q, err)
		return
	}
	defer done()
	e.process(q, resp, sent, bl)
	if resp.Marked {
		e.learnShape(q, resp.Status, resp.Marking)
	}
}

// ask sends the request to the main installation and returns its answer, the time it was sent and the function that ends the
// request once the answer is handled.
func (e *engine) ask(q *rq, kind mainclient.Kind, validator string, bl *baseline) (*mainclient.Response, time.Time, func(), error) {
	sent := e.now()
	// The request to the main installation ends with the client until its answer is in. An answer a fill may take is the fill's
	// from then on: the fill reads on at the main installation's speed when the client is slow or gone (Q-BAS-123), also when the
	// client leaves before the fill has started (Q-BAS-573). Every other answer ends with the client.
	hold := e.newHold(q.ctx())
	q.hold = hold
	q.offer = e.offerFor(q, kind, bl)
	source, sourceRange := e.sourceAsk(q, bl)
	resp, err := e.d.Main.Do(hold.ctx, mainclient.Forward{
		Request: e.forwardRequest(q), Class: e.budgetClass(q), Kind: kind, ClientAddress: q.clientText, IfNoneMatch: validator,
		Offer: q.offer, ForHead: q.asGet, Source: source, SourceRange: sourceRange,
	})
	if err != nil {
		hold.release()
		return nil, sent, nil, err
	}
	if q.fillable(resp) {
		hold.keep()
	}
	return resp, sent, func() {
		hold.release()
		_ = resp.Body.Close() // the body of a fill that took the response over is replaced by an empty one
	}, nil
}

// sentMethod is the method of the request the Bastion sent to the main installation: a GET for a HEAD it sends as one
// (rq.asGet), the caller's method otherwise. What an answer does to the cache follows it; what reaches the caller follows the
// caller's method.
func (q *rq) sentMethod() string {
	if q.asGet {
		return http.MethodGet
	}
	return q.r.Method
}

// fillable reports whether process may give an answer to a fill: a handover, or a 200 to a GET of an artifact or a shared
// document (R-BAS-021, R-BAS-074). What process passes through of these after all binds the request to the client again
// (passThrough).
func (q *rq) fillable(resp *mainclient.Response) bool {
	if !resp.Marked {
		return false
	}
	switch resp.Marking.Class {
	case iface.ClassHandover:
		return true
	case iface.ClassArtifact, iface.ClassShared:
		return !q.passOnly && resp.Status == http.StatusOK && q.sentMethod() == http.MethodGet
	}
	return false
}

// mainHold is the context of a request to the main installation (Q-BAS-123, Q-BAS-573). It ends with the client's request
// while the answer is awaited; an answer a fill may take is kept from the client (keep) until a fill takes it (take) or the
// request ends (release); a hard disable ends it whoever holds it (R-BAS-133).
type mainHold struct {
	ctx    context.Context
	cancel context.CancelFunc
	client context.Context
	mu     sync.Mutex
	// unbind ends the client's binding; nil while the client's going away does not end the request.
	unbind func() bool
	taken  bool
	ended  bool
}

// newHold binds the request to the main installation to the client's request and to the next hard disable, which also ends the
// fill that took it over (R-BAS-133).
func (e *engine) newHold(client context.Context) *mainHold {
	ctx, cancel := context.WithCancel(context.WithoutCancel(client))
	stopCut := context.AfterFunc(e.op.current(), cancel)
	h := &mainHold{ctx: ctx, cancel: func() { stopCut(); cancel() }, client: client}
	h.unbind = context.AfterFunc(client, h.cancel)
	return h
}

// keep ends the client's binding once the answer is in and a fill may take it. A client that went away while the answer was
// still awaited has ended the request already; keep makes that visible to take at once.
func (h *mainHold) keep() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.detach()
}

// detach ends the client's binding; the caller holds h.mu.
func (h *mainHold) detach() {
	if h.unbind != nil && !h.unbind() {
		h.cancel() // the client went away first: the request is ended, or is being ended by the binding
	}
	h.unbind = nil
}

// follow binds a kept request to the client again: its answer is passed through, and nothing reads it once the client is gone.
func (h *mainHold) follow() {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.taken || h.ended || h.unbind != nil {
		return
	}
	h.unbind = context.AfterFunc(h.client, h.cancel)
}

// release ends the request to the main installation once the request that sent it is done, unless a fill took it over.
func (h *mainHold) release() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.taken {
		return
	}
	h.ended = true
	if h.unbind != nil {
		h.unbind()
		h.unbind = nil
	}
	h.cancel()
}

// take gives the request to the main installation to a fill: the client going away no longer ends it, and the returned function
// does. ok is false when the request has ended already: its client went away before the answer was in, or a hard disable cut it.
// A hard disable that comes while take runs may be reported as ok; it still ends the fill's source.
func (h *mainHold) take() (end func(), ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.detach()
	h.taken = true
	return h.cancel, h.ctx.Err() == nil
}

// forwardRequest is the caller's request without a body and with the method the Bastion sends. Which of its headers go is the main
// client's (mainclient.ForwardedHeader).
func (e *engine) forwardRequest(q *rq) *http.Request {
	fr := q.r.Clone(q.ctx())
	fr.Method = q.sentMethod()
	if q.cred.dropped {
		// An anonymous registry token is the anonymous caller: the main installation serves the request without a
		// credential where the artifacts are public (R-BAS-052, Q-BAS-168).
		fr.Header.Del("Authorization")
	}
	fr.Body, fr.ContentLength = nil, 0
	return fr
}

// process handles the main installation's response by its marking (R-BAS-021).
func (e *engine) process(q *rq, resp *mainclient.Response, sent time.Time, bl *baseline) {
	q.mainRequestID = resp.Header.Get("X-Request-Id")
	if err := e.locationError(resp.Header); err != nil {
		e.mainError(q, err)
		return
	}
	if !resp.Marked {
		// The answer of a proxy in front of the main installation.
		if resp.Status >= 500 {
			e.fail(q, mainclient.ErrUnreachable)
			return
		}
		e.passThrough(q, resp, nil, metrics.ClassPass, metrics.ResultMiss)
		return
	}
	m := resp.Marking
	e.recordAnswers(q, resp, sent)
	if q.endFirst != nil {
		// The waiters of firstRead decide again with the answers this marking taught, not after the serve (Q-BAS-123).
		q.endFirst()
	}
	if q.fam == forwardable.FamilyLink && m.Class == iface.ClassPass && resp.Status == http.StatusNotFound && bl != nil && bl.ent != nil {
		// The link opens nothing any more: its entry, which only its own URL answer reached, goes (R-BAS-139).
		e.dropEntry(q.ctx(), q.cacheKey)
	}
	if q.passOnly && m.Class != iface.ClassHandover {
		e.onPassOnly(q, resp)
		return
	}
	e.settleKey(q, resp, bl)
	switch m.Class {
	case iface.ClassHandover:
		// Never passed to a caller: the answer is consumed, and a value the engine cannot use ends in the forward
		// without the offer (R-BAS-073, R-BAS-075).
		e.onHandover(q, resp, sent)
	case iface.ClassArtifact:
		e.onArtifact(q, resp, sent, bl)
	case iface.ClassShared:
		e.onShared(q, resp, sent, bl)
	case iface.ClassPrivate:
		e.onPrivate(q, resp, sent, bl)
	case iface.ClassAbsent:
		e.onAbsent(q, resp, bl)
	default:
		e.onPass(q, resp, sent, bl)
	}
}

// settleKey removes what the answer makes stale under the request's cache key and then lets a 200 teach the Vary of the target,
// which decides the key everything after it is kept under. A 304 teaches nothing: it need not name the Vary (RFC 9110 section
// 15.4.5), and it renews what the request found under the key it had.
func (e *engine) settleKey(q *rq, resp *mainclient.Response, bl *baseline) {
	class := resp.Marking.Class
	private, toMark := class == iface.ClassPrivate, class == iface.ClassPass && q.marked()
	if bl != nil && bl.priv != nil && !private && !toMark {
		// The main installation no longer filters a document for this caller: the copy is stale. A pass answer to a loop mark says
		// nothing about it.
		e.priv.remove(privKey(q.cred.key, q.cacheKey))
	}
	if resp.Status != http.StatusOK {
		return
	}
	if private {
		// The caller has a rendition of its own: an earlier 304 that named the shared entry as it is over.
		e.answers.drop(q.ctx(), answers.URL, urlKey(q.cred.key, q.cacheKey))
	}
	switch class {
	case iface.ClassArtifact, iface.ClassShared, iface.ClassHandover, iface.ClassPrivate:
		e.learnVary(q, class, resp.Header)
	}
}

// recordSubject takes what a marked response says of the caller's credential, for a GET as for a read with a body: a token's caller is
// charged (learnSubject) and its credential answer kept (R-BAS-020); a credential the main installation rejected is kept as invalid
// and counted as a failed authentication (R-BAS-036). Only a 401 rejects one: an answer before the credential was checked, the main
// installation's throttle or an outage, carries the subject invalid too and says nothing about the credential, and neither does the
// registry's insufficient_scope (R-BAS-052). An answer that names another caller than the request's credential, because something on
// the way read the credential otherwise, says nothing of this caller: it is passed on, and nothing of it is kept for the caller, neither
// its shape, a URL answer nor a copy of its document (Q-BAS-15530).
func (e *engine) recordSubject(q *rq, resp *mainclient.Response, sent time.Time) {
	sub := resp.Marking.Subject
	q.otherCaller = !q.cred.names(sub)
	if q.otherCaller {
		e.log.Debug("the main installation's answer names another caller than the request's credential and is not kept for the caller",
			"subject", string(sub.Kind), "anonymous_request", q.cred.anonymous, "main_request_id", q.mainRequestID)
		return
	}
	switch sub.Kind {
	case iface.SubjectToken:
		q.subject = sub
		e.learnSubject(q, sub)
		if !q.cred.anonymous && q.cred.keeps() {
			e.answers.put(q.ctx(), answers.Credential, q.cred.key, &answerVal{Answer: answerBase(answers.Credential, sent, sub, ""), Subject: sub})
		}
	case iface.SubjectInvalid:
		if resp.Status == http.StatusUnauthorized && !insufficientScope(resp.Status, resp.Header) {
			e.keepInvalid(q, sent)
		}
	}
}

// recordAnswers keeps what a marked response says of the credential (recordSubject) and the shape and package answers it carries
// (R-BAS-020, R-BAS-084). A package answer is recorded only from a marking of the request's own repository and only while the
// caller's shape on it is partial: a full shape covers every package.
func (e *engine) recordAnswers(q *rq, resp *mainclient.Response, sent time.Time) {
	m, ctx := resp.Marking, q.ctx()
	sub := m.Subject
	if q.fam == forwardable.FamilyLink {
		e.recordLink(q, resp, sent)
		return
	}
	e.recordSubject(q, resp, sent)
	if q.otherCaller {
		return
	}
	if q.cred.keeps() && m.Read.Valid() && q.repo != "" && m.Repository == q.repo && (sub.Kind == iface.SubjectToken || sub.Kind == iface.SubjectAnonymous) {
		read := capRead(q.cred, m.Read)
		status := 0
		if read == iface.ReadNone {
			status = resp.Status
		}
		e.keepShape(ctx, q.cred, q.addr, q.repo, &answerVal{Answer: answerBase(answers.Shape, sent, sub, q.repo), Read: read, Status: status})
		if read == iface.ReadPartial && m.Package != "" {
			e.putPackage(ctx, q.cred, q.repo, m.Package, m.PackageRead, sent, sub)
		}
	}
}

// renewed is the entry a 304 renews: validated at sent, with the package and the transfer mark of the marking, which are the main
// installation's last word on them, and counted when either serving was: a 304 carries no count, and what a download is depends on the
// path, the method and the format (R-BAS-059), which are the key's. A marking of another repository than the entry's (a bound path after
// the binding moved, Q-BAS-580) makes it that repository's entry, since the main installation has just said the bytes are that
// repository's.
func renewed(ent cache.Entry, q *rq, m iface.Marking, sent time.Time) cache.Entry {
	ent.ValidatedAt = sent
	ent.Transfer = m.Transfer || m.Class == iface.ClassArtifact // an artifact is a transfer by its class and carries no mark
	ent.Package = entryPackage(q, m)                            // replaced by every 304, cleared by one without a package (R-BAS-084)
	if m.Repository != "" {
		ent.Repository = m.Repository
	}
	ent.Counted = ent.Counted || m.Counted
	return ent
}

// decidedFor is the repository the main installation decided an answer for, which everything the Bastion keeps of the answer carries
// (Q-BAS-580): the one its marking names. A marking names none only on a pass answer that addresses no repository; the refusal kept of
// it is kept for the request's repository.
func decidedFor(q *rq, m iface.Marking) string {
	if m.Repository != "" {
		return m.Repository
	}
	return q.repo
}

// entryPackage is the package of the entry a 200 or a 304 writes or renews (R-BAS-084): the marking's, when the marking is
// of the request's repository, and none otherwise, so a marking without a package clears it.
func entryPackage(q *rq, m iface.Marking) string {
	if m.Repository != q.repo {
		return ""
	}
	return m.Package
}

// putURL keeps the URL answer v of this credential and cache key, for the repository the answer with the marking m was decided for
// (decidedFor): allowed, with the bytes a document's answer confirmed, or the refusal; none for a credential whose answers are not
// kept (credential.keeps) and none from an answer for another caller.
func (e *engine) putURL(q *rq, m iface.Marking, sent time.Time, v answerVal) {
	if !q.cred.keeps() || q.otherCaller {
		return
	}
	e.answers.put(q.ctx(), answers.URL, urlKey(q.cred.key, q.cacheKey), e.urlAnswer(q, m, sent, v))
}

// urlAnswer is the URL answer v with what the validity rules read of it: the caller, the time and the repository it was decided for.
func (e *engine) urlAnswer(q *rq, m iface.Marking, sent time.Time, v answerVal) *answerVal {
	sub := q.subject
	if q.cred.anonymous {
		sub = iface.Subject{Kind: iface.SubjectAnonymous}
	}
	v.Answer = answerBase(answers.URL, sent, sub, decidedFor(q, m))
	return &v
}

// passThrough replays the main installation's response to the caller: its status, headers and body, without
// the headers of the interface (R-BAS-021). pre holds bytes already read from the body. What an answer leaves for others (an
// answer of the caller's, a negative entry, a mark) is written before the call: the flight and the fetch lock end here, so nobody
// waits for this caller's client (R-BAS-025, Q-BAS-123).
func (e *engine) passThrough(q *rq, resp *mainclient.Response, pre []byte, class, result string) {
	q.hold.follow() // a kept answer no fill took ends with the client again
	q.flight.done()
	if q.xorb != nil && class == metrics.ClassArtifact && resp.Status == http.StatusOK && q.r.Method == http.MethodGet {
		// The source of a xorb the cache took no fill of: the xorb is synthesized from the body (Q-BAS-570).
		e.passXorb(q, resp, pre)
		return
	}
	if (class == metrics.ClassArtifact || resp.Marking.Transfer || q.fam == forwardable.FamilyFiles || q.xorb != nil) &&
		(resp.Status == http.StatusOK || resp.Status == http.StatusPartialContent) && !e.admitTransfer(q, false) {
		return
	}
	q.finish(class, result)
	copyHeader(q.w.Header(), replayHeader(resp.Header, q.facts.ReplayHeaders))
	q.out.source = metrics.SourceMain
	q.w.WriteHeader(resp.Status)
	if q.r.Method == http.MethodHead || resp.Status == http.StatusNoContent || resp.Status == http.StatusNotModified {
		return
	}
	if len(pre) > 0 {
		if _, err := q.out.Write(pre); err != nil {
			return
		}
	}
	buf := make([]byte, 32<<10)
	q.out.floor = e.newFloor(q.out, resp, int64(len(pre)))
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := q.out.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err == io.EOF {
			return
		}
		if err != nil {
			panic(http.ErrAbortHandler)
		}
	}
}

// paceFloor is the pace a pass-through asks of its client: the budget slot is held until the body ends, so a client that takes a chunk
// too late, or the body slower than the floor, does not keep it (R-BAS-025, Q-BAS-123). The waits of the throughput and of the
// subject's pace are no slowness of the client (R-BAS-097, Q-BAS-330).
type paceFloor struct {
	e      *engine
	began  time.Time
	sent   int64
	pacing mainclient.Pacing // the throughput's pacing of the answer's body, nil without a cap
	idle   time.Duration     // the waits before began
}

// newFloor starts the pace of the answer resp written to w, of which the client has sent bytes already.
func (e *engine) newFloor(w *countingWriter, resp *mainclient.Response, sent int64) *paceFloor {
	p := &paceFloor{e: e, began: time.Now(), sent: sent, pacing: resp.Pacing}
	p.idle = p.waited(w)
	return p
}

// waited is how long the transfer has waited for the throughput and for the subject's pace since the floor began.
func (p *paceFloor) waited(w *countingWriter) time.Duration {
	d := w.paced - p.idle
	if p.pacing != nil {
		d += p.pacing.Waited()
	}
	return d
}

// before gives the next chunk its time: one that the client does not take in it ends the transfer.
func (p *paceFloor) before(w *countingWriter) {
	_ = http.NewResponseController(w.ResponseWriter).SetWriteDeadline(time.Now().Add(p.e.paceChunk))
}

// after counts n written bytes and cuts the transfer when the client has fallen below the floor.
func (p *paceFloor) after(w *countingWriter, n int) {
	p.sent += int64(n)
	if p.e.tooSlow(p.began, p.sent, p.waited(w)) {
		p.e.log.Warn("a pass-through transfer is cut: the client takes it slower than the floor", "bytes", p.sent, "after", time.Since(p.began).Round(time.Second).String())
		panic(http.ErrAbortHandler)
	}
}

// tooSlow reports whether a pass-through transfer has taken longer than the grace period and moved fewer bytes
// per second, on average since it began, than the floor. The time its read waited for the throughput's cap does not count: a
// transfer the cap slows is never cut for it (R-BAS-097).
func (e *engine) tooSlow(began time.Time, sent int64, paced time.Duration) bool {
	el := time.Since(began) - paced
	return el > e.paceGrace && float64(sent) < el.Seconds()*float64(e.paceMinRate)
}

// onPass handles every other answer: nothing is kept but a refusal of the read (R-BAS-020). A 403 is kept, unless it
// says Cache-Control: no-store: the refusal of a remote's delivery rules (403 not_allowed_in_repository, R-CUR-004) is
// lifted by an allow, which no feed entry announces, so a kept copy would outlive the allow by up to the answer period
// (Q-CUR-44). A 404 that is not marked absent is never kept, whether it answers a plain fetch or a conditional request:
// it may be a missing name or one the caller may not see, and replaying it only for names the Bastion holds would show
// a narrowed reader which hidden names are cached (R-BAS-024, Q-BAS-42, Q-BAS-124). A 304 to the Bastion's own condition is no
// answer to a caller that sent none: a document answered to the installation's own loop mark is pass, and the request is sent once
// more without the condition.
func (e *engine) onPass(q *rq, resp *mainclient.Response, sent time.Time, bl *baseline) {
	if resp.Status == http.StatusNotModified && bl != nil {
		_ = resp.Body.Close()
		q.asGet = false
		e.forward(q, mainclient.KindForward, "", nil)
		return
	}
	switch {
	case resp.Status >= http.StatusBadRequest || q.marked():
		e.markVolatileFor(q) // a refusal and an answer to a loop mark are this caller's: another caller is answered otherwise
	case q.xorb != nil && q.xorb.alone:
		// The xorb came alone because it was asked for so. The marks of its file end by themselves (markNoRoom), and the file is then
		// asked for once.
	default:
		e.markVolatile(q.cacheKey) // a search or another answer that is nobody's to share
	}
	keepable := resp.Status == http.StatusForbidden && !noStore(resp.Header)
	if q.sentMethod() == http.MethodGet && keepable {
		body, rest, whole := readBounded(resp.Body, maxRefusalBody)
		q.payRead(int64(len(body)))
		if whole {
			h := replayHeader(resp.Header, q.facts.ReplayHeaders)
			h.Del("Content-Length")
			e.putURL(q, resp.Marking, sent, answerVal{Refusal: &refusal{Status: resp.Status, Header: h, Body: body}})
		}
		e.passThroughRest(q, resp, body, rest, metrics.ClassPass)
		return
	}
	e.passThrough(q, resp, nil, metrics.ClassPass, metrics.ResultMiss)
}

// noStore reports whether a response's Cache-Control carries the directive no-store (RFC 9111 section 5.2.2.5).
func noStore(h http.Header) bool {
	for _, v := range h.Values("Cache-Control") {
		for d := range strings.SplitSeq(v, ",") {
			name, _, _ := strings.Cut(strings.TrimSpace(d), "=")
			if strings.EqualFold(name, "no-store") {
				return true
			}
		}
	}
	return false
}

// passThroughRest continues a pass-through after a prefix of the body was read.
func (e *engine) passThroughRest(q *rq, resp *mainclient.Response, pre []byte, rest io.Reader, class string) {
	resp.Body = readCloser{Reader: rest, Closer: resp.Body}
	e.passThrough(q, resp, pre, class, metrics.ResultMiss)
}

type readCloser struct {
	io.Reader
	io.Closer
}

// readBounded reads up to limit bytes of r. whole is true when the end of r was reached within the limit;
// otherwise rest continues after the bytes returned.
func readBounded(r io.Reader, limit int64) (body []byte, rest io.Reader, whole bool) {
	body, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || int64(len(body)) > limit {
		return body, r, false
	}
	return body, strings.NewReader(""), true
}

// onAbsent handles a 404 marked absent: kept per cache key for the negative period and replayed to full readers
// (R-BAS-024). It removes a cache entry the main installation says no longer exists (R-BAS-022).
func (e *engine) onAbsent(q *rq, resp *mainclient.Response, bl *baseline) {
	if bl != nil && bl.ent != nil {
		e.dropEntry(q.ctx(), q.cacheKey)
	}
	if q.sentMethod() != http.MethodGet || resp.Status != http.StatusNotFound {
		e.markVolatile(q.cacheKey)
		e.passThrough(q, resp, nil, metrics.ClassAbsent, metrics.ResultMiss)
		return
	}
	body, rest, whole := readBounded(resp.Body, maxRefusalBody)
	q.payRead(int64(len(body)))
	if whole {
		h := replayHeader(resp.Header, q.facts.ReplayHeaders)
		h.Del("Content-Length")
		e.negPut(q.ctx(), q.cacheKey, &negEntry{Repository: resp.Marking.Repository, StoredAt: e.now(), Refusal: refusal{Status: resp.Status, Header: h, Body: body}})
	} else {
		e.markVolatile(q.cacheKey)
	}
	e.passThroughRest(q, resp, body, rest, metrics.ClassAbsent)
}

// onPrivate handles a document filtered for the caller (R-BAS-023): the caller's last copy is kept in memory,
// validated with a conditional request on every use; the anonymous caller's for the metadata period (R-BAS-094).
func (e *engine) onPrivate(q *rq, resp *mainclient.Response, sent time.Time, bl *baseline) {
	// The caller's rendition is the shared entry's bytes: a fetch of them is as shareable as the entry.
	entrysBytes := resp.Status == http.StatusNotModified && bl != nil && bl.priv == nil && bl.ent != nil
	if !entrysBytes {
		e.markVolatileFor(q) // the document is filtered for this caller; a full reader's fetch is shareable
	}
	sub := q.subject
	if resp.Status == http.StatusNotModified && bl != nil && bl.priv != nil {
		_ = resp.Body.Close()
		d := *bl.priv
		// The repository is the marking's, as an entry's is (renewed, Q-BAS-580); a counted copy stays one.
		d.Transfer, d.Repository = resp.Marking.Transfer, decidedFor(q, resp.Marking)
		if !q.otherCaller {
			d.ObtainedAt = sent
			e.privPut(q.cred.key, q.cacheKey, &d)
			if newer := e.pairUp(q, half{priv: &d}); newer != nil && e.serveHalf(q, newer, metrics.ResultChecked) {
				return
			}
		}
		e.servePrivate(q, &d, metrics.ResultChecked)
		return
	}
	if entrysBytes {
		// The Bastion's own condition named the shared entry's validator and the main installation answered 304 for
		// this caller: the caller's rendition is the entry's bytes (R-NPM-013's validators are derived from what the
		// caller may read). The entry is served as this caller's 200, without renewing it: it is not this caller's
		// to renew (R-BAS-023). Passing the 304 on would answer a request that carried no condition. For the anonymous caller,
		// whose answers every anonymous caller shares, the 304 is kept as its URL answer for these bytes: the entry serves the
		// anonymous callers while it holds them and is fresh, as their kept copy would (R-BAS-094), and not one conditional
		// request per read: since the anonymous caller never fills a remote repository, its shape on a public remote, and on a
		// virtual repository over one, is partial (Q-BAS-531).
		_ = resp.Body.Close()
		ent := *bl.ent
		// For this serve: the entry itself takes the mark and the repository at its own renewal.
		ent.Transfer, ent.Repository = resp.Marking.Transfer, decidedFor(q, resp.Marking)
		if q.cred.anonymous {
			e.putURL(q, resp.Marking, sent, answerVal{Allowed: true, SHA256: ent.SHA256})
			if newer := e.pairUp(q, half{ent: &ent}); newer != nil && e.serveHalf(q, newer, metrics.ResultChecked) {
				return
			}
		}
		if !e.serveEntry(q, ent, metrics.ResultChecked) {
			e.refetch(q, resp.Marking, sent, ent)
		}
		return
	}
	limit := min(e.docMemory, int64(e.cfg.Cache.PrivateDocumentsMaxBytes))
	// A copy without a validator is of no use to a caller whose copy is validated on every use; the anonymous caller's is served
	// for the metadata period without one, and fetched again after it (Q-BAS-437). A copy that varies by what the Bastion cannot
	// key on is not kept.
	_, keep := varyNames(resp.Header)
	kept := keep && !q.otherCaller && (resp.Header.Get("Etag") != "" || q.cred.anonymous)
	if kept && limit > 0 && e.fillForHead(q, resp, limit) {
		return
	}
	if q.sentMethod() != http.MethodGet || resp.Status != http.StatusOK || limit <= 0 {
		e.passThrough(q, resp, nil, metrics.ClassPrivate, metrics.ResultMiss)
		return
	}
	if !e.admitRead(q, resp) {
		return
	}
	body, rest, whole := readBounded(resp.Body, limit)
	q.payRead(int64(len(body)))
	if !whole {
		e.passThroughRest(q, resp, body, rest, metrics.ClassPrivate)
		return
	}
	if kept {
		d := &privDoc{Answer: answerBase(answers.URL, sent, sub, decidedFor(q, resp.Marking)), Status: resp.Status, Header: replayHeader(resp.Header, q.facts.ReplayHeaders), Body: body, ETag: resp.Header.Get("Etag"), Transfer: resp.Marking.Transfer}
		if resp.Marking.Counted {
			sum := sha256.Sum256(body)
			d.Download = hex.EncodeToString(sum[:])
		}
		e.privPut(q.cred.key, q.cacheKey, d)
		_ = resp.Body.Close() // the slot is free for the other half
		if newer := e.pairUp(q, half{priv: d}); newer != nil && e.serveHalf(q, newer, metrics.ResultMiss) {
			return
		}
	}
	e.serveBuffered(q, resp, body, metrics.ClassPrivate)
}

// serveBuffered answers from a document held in memory, with the conditionals of the caller: the document came
// from the main installation, so its bytes count as served from there.
func (e *engine) serveBuffered(q *rq, resp *mainclient.Response, body []byte, class string) {
	h := replayHeader(resp.Header, q.facts.ReplayHeaders)
	h.Del("Content-Length")
	src := bytesSource(h, body)
	src.label, src.transfer = metrics.SourceMain, q.isTransfer(resp.Marking)
	q.finish(class, metrics.ResultMiss)
	e.serveSource(q, src)
}

// onShared handles a document the same for every full reader (R-BAS-023): kept under its cache key.
func (e *engine) onShared(q *rq, resp *mainclient.Response, sent time.Time, bl *baseline) {
	if resp.Status == http.StatusNotModified && bl != nil && bl.ent != nil {
		_ = resp.Body.Close() // the slot is free while the cached bytes are served
		ent := renewed(*bl.ent, q, resp.Marking, sent)
		_ = e.saveEntry(q.ctx(), q.baseKey, q.cacheKey, ent)
		if newer := e.pairUp(q, half{ent: &ent}); newer != nil && e.serveHalf(q, newer, metrics.ResultChecked) {
			return
		}
		if !e.serveEntry(q, ent, metrics.ResultChecked) {
			e.refetch(q, resp.Marking, sent, ent)
		}
		return
	}
	if resp.Status == http.StatusNotModified && bl != nil && bl.ent == nil && bl.priv != nil {
		// The Bastion's own condition named the validator of the caller's private copy and the main installation
		// no longer filters the document for the caller: the copy is current, and it answers the caller, who sent
		// no condition, as a 200. The copy itself is gone (process); the shared entry is not this caller's to
		// renew (R-BAS-023, Q-BAS-107).
		_ = resp.Body.Close()
		d := *bl.priv
		d.Repository = decidedFor(q, resp.Marking) // whose download this serve is
		src := e.copySource(&d)
		src.transfer = resp.Marking.Transfer
		if e.serveSource(q, src) {
			q.finish(metrics.ClassShared, metrics.ResultChecked)
			return
		}
	}
	limit := min(e.docMemory, int64(e.cfg.Cache.DocumentsMaxBytes))
	if e.fillForHead(q, resp, limit) {
		return
	}
	if q.sentMethod() != http.MethodGet || resp.Status != http.StatusOK {
		e.passThrough(q, resp, nil, metrics.ClassShared, metrics.ResultMiss)
		return
	}
	if !e.admitRead(q, resp) {
		return
	}
	body, rest, whole := readBounded(resp.Body, limit)
	q.payRead(int64(len(body)))
	if !whole {
		if sha, size := e.spoolable(resp); sha != "" {
			// Above the memory bound with a content address: filled through the spool like an artifact, kept in the
			// documents' area and revalidated like a document (Q-BAS-173).
			e.fillSpool(q, resp, body, sha, size, sent, cache.EntryDocument)
			return
		}
		e.markVolatile(q.cacheKey)
		e.passThroughRest(q, resp, body, rest, metrics.ClassShared)
		return
	}
	if _, keep := varyNames(resp.Header); keep {
		if ent, kept := e.storeDocument(q, resp, body, sent); kept {
			_ = resp.Body.Close() // the slot is free for the other half
			if newer := e.pairUp(q, half{ent: &ent}); newer != nil && e.serveHalf(q, newer, metrics.ResultMiss) {
				return
			}
		}
	} else {
		e.markVolatile(q.cacheKey)
	}
	e.serveBuffered(q, resp, body, metrics.ClassShared)
}

// spoolable returns the content address and the length of a shared document above the memory bound that can be filled
// through the spool (Q-BAS-173): a strong ETag that is a content address, a Content-Length within max_object_bytes and
// within documents_max_bytes (the cache's bound of a document), and a Vary the Bastion can key on. sha is empty for any
// other.
func (e *engine) spoolable(resp *mainclient.Response) (sha string, size int64) {
	size = contentLength(resp.Header)
	limit := min(int64(e.cfg.Cache.MaxObjectBytes), int64(e.cfg.Cache.DocumentsMaxBytes))
	if _, keep := varyNames(resp.Header); !keep || size < 0 || size > limit {
		return "", 0
	}
	return contentAddress(resp.Header.Get("Etag")), size
}

// storeDocument writes a shared document through a cache fill and its entry under the key its Vary decided (settleKey); a
// failure of the backend, counted by the cache, only means it is not kept (R-BAS-030). It returns the entry it kept.
func (e *engine) storeDocument(q *rq, resp *mainclient.Response, body []byte, sent time.Time) (ent cache.Entry, kept bool) {
	ctx := context.WithoutCancel(q.ctx())
	sha, err := e.keepBytes(ctx, cache.EntryDocument, body)
	if err != nil {
		return cache.Entry{}, false
	}
	h := keepHeader(resp.Header, q.facts.ReplayHeaders)
	ent = cache.Entry{
		Kind: cache.EntryDocument, SHA256: sha, Size: int64(len(body)), Header: h, Repository: resp.Marking.Repository,
		Status: resp.Status, ValidatedAt: sent, Counted: resp.Marking.Counted, Transfer: resp.Marking.Transfer, Package: entryPackage(q, resp.Marking),
	}
	return ent, e.saveEntry(ctx, q.baseKey, q.cacheKey, ent) == nil
}

// contentAddress reads the SHA-256 of a strong ETag that is a content address (R-STOR-012: ETag "<sha256 hex>"; the
// registry's "sha256:<hex>", R-BAS-053). A weak validator is none.
func contentAddress(etag string) string {
	if strings.HasPrefix(etag, "W/") {
		return ""
	}
	etag = strings.TrimPrefix(strings.Trim(etag, `"`), "sha256:")
	if len(etag) != 64 {
		return ""
	}
	for i := 0; i < len(etag); i++ {
		c := etag[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return ""
		}
	}
	return etag
}

// contentLength reads a response's Content-Length, -1 when absent or malformed.
func contentLength(h http.Header) int64 {
	n, err := strconv.ParseInt(h.Get("Content-Length"), 10, 64)
	if err != nil || n < 0 {
		return -1
	}
	return n
}
