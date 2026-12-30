package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/qname"
)

// A document and its detached signature are kept as one pair (R-BAS-023, Q-BAS-45060). A format declares which documents it publishes
// so (iface.HandshakeFormat.PairedDocuments); the Bastion knows no more of them. Two rules hold a pair together:
//
//   - Neither half is served without a request unless the other one is kept too and is of the same generation (paired). The document
//     carries the proof: the SHA-256 of the signature the main installation served for exactly these bytes.
//   - Whoever fetches or revalidates one half does the same with the other before it answers (pairUp), so the next client finds both.
//
// The main installation replaces both in one step, so a half that is the same before and after the other one was fetched belongs to
// the same generation as that other one. That is all pairUp relies on; what other requests keep meanwhile can make a pair unservable,
// never wrong.

// pairLag is how much longer than its document a signature is served without a request: a client that read a document at the end of its
// period asks for the signature a moment later and gets the one it belongs to, not the next one.
const pairLag = 10 * time.Second

// pairTurns bounds the requests of one pairUp. Three are needed when a build replaced the pair since the last look, one more for each
// build that commits while they run.
const pairTurns = 6

// pairing says which half of a pair a request asks for, and where the other one is.
type pairing struct {
	signature bool
	other     string // the escaped path of the other half
	// lag is pairLag for a request of the signature and what is looked up for it.
	lag time.Duration
}

// half is one half of a pair as the Bastion keeps it: an entry, or the anonymous caller's copy.
type half struct {
	ent  *cache.Entry
	priv *privDoc
}

// signature is the SHA-256 of the signature the document belongs with, cache.NoSignature, or empty while it is not known.
func (h half) signature() string {
	if h.ent != nil {
		return h.ent.Signature
	}
	return h.priv.Signature
}

func (h half) sum() string {
	if h.ent != nil {
		return h.ent.SHA256
	}
	sum := sha256.Sum256(h.priv.Body)
	return hex.EncodeToString(sum[:])
}

// findPair sets the request's pairing from its format's facts.
func (e *engine) findPair(q *rq) {
	if q.fam != forwardable.FamilyAPI || len(q.facts.PairedDocuments) == 0 || q.r.URL.RawQuery != "" {
		return
	}
	path := q.r.URL.EscapedPath()
	a, ok := qname.ParseAddress(path)
	if !ok {
		return
	}
	other, signature, ok := q.facts.Pair(a.Rest)
	if !ok {
		return
	}
	q.pair = &pairing{signature: signature, other: strings.TrimSuffix(path, a.Rest) + other}
	if signature {
		q.pair.lag = min(pairLag, e.cfg.Cache.MetadataRevalidateAfter)
	}
}

// halfRequest is a request of the Bastion's own for a half of q's pair, with q's caller, credential and budget: a HEAD that is sent as
// a GET, as the Bastion does for a client's HEAD of a document (R-BAS-021), answered to nobody.
func (e *engine) halfRequest(q *rq, path string, signature bool) *rq {
	r := q.r.Clone(q.ctx())
	r.Method, r.Header, r.RequestURI = http.MethodHead, q.sentHeader().Clone(), path
	r.URL.RawPath = path
	if p, err := url.PathUnescape(path); err == nil {
		r.URL.Path = p
	}
	sw := &statusWriter{ResponseWriter: nobody{}}
	h := &rq{
		w: sw, sw: sw, r: r, e: e, span: q.span, start: q.start, peer: q.peer, client: q.client, clientText: q.clientText, addr: q.addr,
		hasAuth: q.hasAuth, cred: q.cred, credOK: q.credOK, credAns: q.credAns, subject: q.subject,
		format: q.format, repo: q.repo, fam: q.fam, facts: q.facts, classified: true, target: path, sent: q.sentHeader(),
		counted: true, collapsed: true, charge: q.charge, forPair: true,
		pair: &pairing{signature: signature, lag: q.pair.lag},
	}
	if signature {
		h.pair.lag = min(pairLag, e.cfg.Cache.MetadataRevalidateAfter)
	}
	h.out = &countingWriter{ResponseWriter: sw, q: h}
	return h
}

// nobody is the client of a halfRequest.
type nobody struct{}

func (nobody) Header() http.Header         { return http.Header{} }
func (nobody) Write(p []byte) (int, error) { return len(p), nil }
func (nobody) WriteHeader(int)             {}

// freshEntry is fresh for the entry a request asks for: a signature is fresh a little longer than its document (pairLag).
func (e *engine) freshEntry(q *rq, ent cache.Entry) bool {
	if q.pair == nil || ent.Kind != cache.EntryDocument {
		return e.fresh(ent)
	}
	return e.freshFor(ent.ValidatedAt, ent.Repository, e.cfg.Cache.MetadataRevalidateAfter+q.pair.lag)
}

// freshCopy is freshEntry for the anonymous caller's copy.
func (e *engine) freshCopy(q *rq, d *privDoc) bool {
	period := e.cfg.Cache.MetadataRevalidateAfter
	if q.pair != nil {
		period += q.pair.lag
	}
	return e.freshFor(d.ObtainedAt, d.Repository, period)
}

// held is the half that would answer a halfRequest without a request to the main installation, as fromEntry and fromAnonymousCopy
// decide it.
func (e *engine) held(q *rq) (half, bool) {
	ctx := q.ctx()
	e.computeKey(q)
	e.learnVaryFromCache(ctx, q)
	if ent, ok := e.loadEntry(ctx, q.cacheKey); ok && ent.Kind == cache.EntryDocument {
		shape, read := e.answers.shape(ctx, q.cred.key, q.repo), e.answers.url(ctx, q.cred.key, q.cacheKey)
		if e.allowed(q, ent, shape, read) && !e.withdrawn(ent) && e.freshEntry(q, ent) {
			return half{ent: &ent}, true
		}
	}
	if q.cred.anonymous {
		if d := e.privGet(q.cred.key, q.cacheKey); d != nil && keptFor(q, d.Repository) && e.freshCopy(q, d) {
			return half{priv: d}, true
		}
	}
	return half{}, false
}

// paired reports whether the half h the request asks for may be served without a request: the other half would be too, and the two are
// of one generation. A document without a signature needs none, and a path of no pair is always served.
func (e *engine) paired(q *rq, h half) bool {
	if q.pair == nil || (h.ent != nil && h.ent.Kind != cache.EntryDocument) {
		return true
	}
	if !q.pair.signature {
		switch h.signature() {
		case "":
			return false
		case cache.NoSignature:
			return true
		}
	}
	other, ok := e.held(e.halfRequest(q, q.pair.other, !q.pair.signature))
	if !ok {
		return false
	}
	doc, sig := h, other
	if q.pair.signature {
		doc, sig = other, h
	}
	return doc.signature() == sig.sum()
}

// pairUp completes the pair of the half h, which the main installation's answer to q has just confirmed and the Bastion has kept. It
// fetches the other half and asks for the two in turn until one of them is the same before and after the other, and keeps that proof
// with the document. It returns the half to answer q with when a build replaced h meanwhile, nil when h stands.
//
// It does nothing for a caller who is served nothing of the pair without a request (a caller with a token whose documents are
// filtered): each answer they get is the main installation's of that moment. What it cannot complete, because a budget, a limit or the
// main installation refuses a request, stays unpaired and is asked for again by the next client.
func (e *engine) pairUp(q *rq, h half) *half {
	if q.forPair {
		q.half = &h
		return nil
	}
	if q.pair == nil || q.pairedUp || (h.priv != nil && !q.cred.anonymous) || (!q.pair.signature && h.signature() == cache.NoSignature) {
		return nil
	}
	q.pairedUp = true
	sides := [2]*rq{e.halfRequest(q, q.target, q.pair.signature), e.halfRequest(q, q.pair.other, !q.pair.signature)}
	if _, ok := e.held(sides[0]); !ok {
		return nil
	}
	docSide := 0
	if q.pair.signature {
		docSide = 1
	}
	first := h.sum()
	kept := [2]half{h}
	for turn := 1; turn <= pairTurns; turn++ {
		i := turn % 2
		got, status := e.fetchHalf(sides[i])
		if got == nil {
			if i == 1 && docSide == 0 && status >= http.StatusBadRequest && status < http.StatusInternalServerError && status != http.StatusTooManyRequests {
				e.keepSignature(sides[0], kept[0], cache.NoSignature)
			}
			break
		}
		same := turn > 1 && got.sum() == kept[i].sum()
		kept[i] = *got
		doc, sig := kept[docSide], kept[1-docSide].sum()
		if doc.signature() == sig {
			break
		}
		if same {
			e.keepSignature(sides[docSide], doc, sig)
			break
		}
	}
	if kept[0].sum() == first {
		return nil
	}
	return &kept[0]
}

// fetchHalf asks the main installation for a half, conditionally when the Bastion keeps one, and returns what the answer confirmed or
// nil with the status the request was answered. The request is admitted as the GET of a client's HEAD is (admitFill).
func (e *engine) fetchHalf(q *rq) (*half, int) {
	q.half, q.sw.status, q.asGet = nil, 0, true
	e.computeKey(q)
	e.learnVaryFromCache(q.ctx(), q)
	if !e.admitFill(q) {
		return nil, 0
	}
	kind, validator, bl := mainclient.KindForward, "", (*baseline)(nil)
	if d := e.privGet(q.cred.key, q.cacheKey); d != nil && d.ETag != "" {
		q.asGet = half{priv: d}.readsAsGet(e.docMemory)
		kind, validator, bl = mainclient.KindConditional, d.ETag, &baseline{priv: d}
	} else if ent, ok := e.loadEntry(q.ctx(), q.cacheKey); ok {
		q.asGet = half{ent: &ent}.readsAsGet(e.docMemory)
		kind, validator, bl = mainclient.KindConditional, entryETag(ent), &baseline{ent: &ent}
	}
	e.send(q, kind, validator, bl)
	return q.half, q.sw.status
}

// keepSignature keeps a document with the signature it belongs with.
func (e *engine) keepSignature(q *rq, doc half, signature string) {
	if doc.ent != nil {
		ent := *doc.ent
		ent.Signature = signature
		_ = e.saveEntry(q.ctx(), q.baseKey, q.cacheKey, ent)
		return
	}
	d := *doc.priv
	d.Signature = signature
	e.privPut(q.cred.key, q.cacheKey, &d)
}

// serveHalf answers a request with the half pairUp returned; false when its bytes are gone.
func (e *engine) serveHalf(q *rq, h *half, result string) bool {
	if h.ent != nil {
		return e.serveEntry(q, *h.ent, result)
	}
	return e.servePrivate(q, h.priv, result)
}
