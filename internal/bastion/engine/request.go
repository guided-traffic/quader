package engine

import (
	"context"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/guided-traffic/quader/internal/bastion/answers"
	"github.com/guided-traffic/quader/internal/bastion/budget"
	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/guard"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/bastion/settings"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
)

// rq is one request on its way through the flow.
type rq struct {
	w    http.ResponseWriter
	sw   *statusWriter
	out  *countingWriter
	r    *http.Request
	e    *engine
	span trace.Span

	// unbind releases the context a hard disable cancels; running says the request counts as running (R-BAS-133).
	unbind  func()
	running bool

	start      time.Time
	peer       netip.Addr
	client     netip.Addr
	clientText string
	addr       string // the guard's key of the client: an IPv6 address as its /64

	hasAuth bool
	cred    credential
	// credOK is false for a credential the Bastion refuses itself (parseCredential), read once the family is known.
	credOK  bool
	credAns *answerVal
	subject iface.Subject
	// otherCaller says that the answer in hand names another caller than the request's credential (credential.names): nothing of it
	// is kept for the caller.
	otherCaller bool
	// challenge marks a request without a credential that the Bastion answers with its own challenge (challenged): it takes a token of
	// the challenge class and is no request of a budget. attempt clears it for one that is answered otherwise (chargeLate).
	challenge bool
	// form is the body of POST /v2/_token, read before the limits: its password is the credential (R-BAS-051).
	form []byte
	// refusal is what reading the path or the token form refused, with its reason; it is answered after the request limit, so
	// that a path the Bastion does not serve counts against its address like every other request (R-BAS-018, Q-BAS-525).
	refusal       *errs.Error
	refusalReason string

	format, repo string
	fam          forwardable.Family
	core         string
	facts        iface.HandshakeFormat
	classified   bool
	target       string
	// baseKey is the target alone; cacheKey is it with the values of the headers the target's Vary names.
	baseKey  string
	cacheKey string
	// sent is what of the caller's header the main installation receives (sentHeader).
	sent http.Header

	class, result, reason string
	counted               bool
	mainRequestID         string
	limiter               string

	// collapsed is set once the request has waited for a fetch, asked once it has waited for another request's conditional request
	// (firstRead): it waits for neither again, but once more for the fetch of kept bytes that could not be opened (refetch, R-BAS-025).
	collapsed, asked bool
	// refetched is set once the request fetched kept bytes that could not be opened after the main installation confirmed them, and
	// confirmed is that confirmation as a URL answer of this request alone, nil without one (refetch).
	refetched bool
	confirmed *answerVal

	// flight is the flight this request leads, nil if it leads none; hold is the context of the request to the
	// main installation, which a fill takes over from the request (Q-BAS-123). call is the flight's call, through
	// which the waiters of the flight follow a fill (R-BAS-054).
	flight *handle
	hold   *mainHold
	call   *call
	// endFirst ends the collapse of firstRead this request leads once its answer's marking is recorded, nil if it leads none.
	endFirst func()
	// passOnly is set for a core route of the registry root: its answer is passed on and nothing of it is kept or
	// collapsed (R-BAS-051).
	passOnly bool
	// asGet is set for a HEAD whose request to the main installation is sent as a GET, so that the document it addresses is
	// kept and the HEAD answered from it (R-BAS-021, Q-BAS-476): the fill of a HEAD answered 200 for a document, and the
	// conditional request of a kept document or of the caller's copy. What the answer does is a GET's; what reaches the caller
	// is a HEAD's.
	asGet bool
	// offer is the handover offer the request's last forward carried (R-BAS-072); noOffer keeps every further forward of
	// the request without one (the forward that replaces a failed handover). handoverOutcome gives the request log's
	// bastion_handover once the request received a handover (R-BAS-075).
	offer           iface.HandoverOffer
	noOffer         bool
	handoverOutcome func() string

	// charge is the request's subject at the Bastion's place (R-BAS-096), nil until it is known; pendingUpstream counts the
	// requests to the main installation sent before it was (Q-BAS-471); budgetRefused marks a refusal of a budget, which is no
	// refused request (R-LIM-008).
	charge          *budget.Charge
	pendingUpstream int
	budgetRefused   bool
	// headReadRefused marks a GET for a HEAD the caller's uncached bytes refused (Q-BAS-549): the request asks no second time.
	headReadRefused bool
	// xorb is set for a GET of a Xet xorb's link with its grant (Q-BAS-570): the request is kept and answered as the file it is
	// synthesized from (xet.go).
	xorb *xorbView

	// pair is set for a request of a document its format pairs with a signature, or of that signature (pair.go), and pairedUp once
	// the request has completed the pair. forPair marks a request of the Bastion's own for one half, which half then holds.
	pair     *pairing
	pairedUp bool
	forPair  bool
	half     *half
}

// countingWriter counts the body bytes served by their source (quader_bastion_bytes_served_total) and charges them to the
// request's subject (R-BAS-096): bytes of the cache as cached bytes, every other as uncached, and none the subject has paid as they were
// read (paid). A download in Enforce is paced to
// its subject's bytes per second before its bytes are written (Q-BAS-330); paced is how long it waited, and floor, when set, is the
// pace a pass-through asks of its client.
type countingWriter struct {
	http.ResponseWriter
	q      *rq
	source string
	paced  time.Duration
	floor  *paceFloor
	paid   prepaid
}

// prepaid is how many of the next bytes are charged already, as they were read for the caller (Q-BAS-182330).
type prepaid int64

// everyByte is the prepaid of a fill's leader: the fill charges what it reads, and what the caller takes of it costs nothing more.
const everyByte prepaid = math.MaxInt64

// add counts n bytes more as charged, up to everyByte.
func (p *prepaid) add(n int64) { *p = min(*p, everyByte-prepaid(n)) + prepaid(n) }

// due is how many of n bytes are still to be charged.
func (p *prepaid) due(n int64) int64 {
	paid := min(int64(*p), n)
	*p -= prepaid(paid)
	return n - paid
}

func (c *countingWriter) Write(p []byte) (int, error) {
	ch := c.q.charge
	if ch != nil {
		if waited := ch.Pace(c.q.ctx(), len(p)); waited > 0 {
			c.paced += waited
		}
	}
	if c.floor != nil {
		c.floor.before(c)
	}
	n, err := c.ResponseWriter.Write(p)
	if n > 0 {
		c.q.e.d.Metrics.BytesServed.WithLabelValues(c.source).Add(float64(n))
		if ch != nil {
			ch.Served(c.q.ctx(), c.source == metrics.SourceCache, c.paid.due(int64(n)))
		}
	}
	if c.floor != nil && err == nil {
		c.floor.after(c, n)
	}
	return n, err
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (c *countingWriter) Unwrap() http.ResponseWriter { return c.ResponseWriter }

// Flush implements http.Flusher.
func (c *countingWriter) Flush() {
	if f, ok := c.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (q *rq) ctx() context.Context { return q.r.Context() }

// finish records the class and result of the request once; the first call wins.
func (q *rq) finish(class, result string) {
	if q.counted {
		return
	}
	q.counted, q.class, q.result = true, class, result
	q.e.d.Metrics.Requests.WithLabelValues(class, result).Inc()
}

// ServeHTTP implements [http.Handler]: the steps of R-BAS-018 in their order, the first that answers ends it. Every request past the
// host and the block list takes a token of its address's request limit before anything else answers it (R-BAS-035, Q-BAS-525): the
// path and the token form are read first, because they choose the limit's class, and what they refuse is answered after the limit.
func (e *engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := e.newRq(w, r)
	defer q.end()
	if !e.stepHost(q) || !e.stepBlocked(q) {
		return
	}
	e.readPath(q)
	e.readTokenForm(q)
	if !e.stepLimits(q) || !e.stepRefusal(q) || !e.stepDisabled(q) {
		return
	}
	if q.fam == forwardable.FamilyLink {
		e.serveLink(q)
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if q.core == forwardable.CoreVersion && !q.hasAuth {
			e.versionChallenge(q)
			return
		}
		if e.answerConstant(q) {
			return
		}
		if !e.stepCredentials(q) || !e.stepBudget(q) || !e.stepKeptInvalid(q) {
			return
		}
		if q.core != "" {
			e.core(q)
			return
		}
		e.read(q)
	case http.MethodOptions:
		e.refuse(q, errs.E(errs.MethodNotAllowed, errs.CodeMethodNotAllowed, "This address serves GET and HEAD.", errs.WithAllow(http.MethodGet, http.MethodHead)), metrics.RefusedNotServed)
	default:
		if anonymousTokenRequest(q) {
			if e.stepCredentials(q) && e.stepBudget(q) {
				e.answerAnonymousToken(q)
			}
			return
		}
		e.write(q)
	}
}

// core answers a read of a core route of the registry root (R-BAS-051): an anonymous token request and the anonymous catalog at the
// Bastion itself (R-BAS-094, R-BAS-099 row 14), an anonymous HEAD of the token service with the token service's own 405, every other
// one forwarded. A credential whose kept answer is invalid never comes here (stepKeptInvalid).
func (e *engine) core(q *rq) {
	switch {
	case anonymousTokenRequest(q):
		e.answerAnonymousToken(q)
	case q.core == forwardable.CoreCatalog && q.cred.anonymous:
		e.answerAnonymousCatalog(q)
	case q.core == forwardable.CoreToken && !q.hasAuth:
		e.refuse(q, errs.E(errs.MethodNotAllowed, errs.CodeMethodNotAllowed, "The token service answers GET and POST.", errs.WithAllow(http.MethodGet, http.MethodPost)), metrics.RefusedNotServed)
	default:
		e.passCore(q)
	}
}

func (e *engine) newRq(w http.ResponseWriter, r *http.Request) *rq {
	// Every problem the Bastion answers has the type about:blank and names no party (R-BAS-029, R-BAS-099, Q-BAS-321); the
	// client listener's chain marks its requests so too, and the engine marks them for a handler that runs without it.
	r = r.WithContext(errs.WithBastionAnswer(r.Context()))
	// The request reads the configuration once, at its start: every decision it makes is made with the same figures, the old
	// ones or the new ones of a handshake that swaps them meanwhile (R-BAS-093).
	r = r.WithContext(settings.With(r.Context(), e.d.Link.Configuration().Current()))
	// A hard disable cuts the request wherever it is (R-BAS-133).
	ctx, unbind := e.op.bind(r.Context())
	r = r.WithContext(ctx)
	sw := &statusWriter{ResponseWriter: w}
	q := &rq{w: sw, sw: sw, r: r, e: e, start: e.now(), span: trace.SpanFromContext(r.Context()), unbind: unbind}
	q.out = &countingWriter{ResponseWriter: sw, q: q, source: metrics.SourceMain}
	q.peer, q.client = e.addresses(r)
	if q.client.IsValid() {
		q.clientText = q.client.Unmap().String()
		q.addr = guard.AddressKey(q.client)
	} else {
		q.addr = "invalid"
	}
	q.hasAuth = strings.TrimSpace(r.Header.Get("Authorization")) != ""
	q.target = r.RequestURI
	if !strings.HasPrefix(q.target, "/") {
		q.target = r.URL.EscapedPath()
		if r.URL.RawQuery != "" {
			q.target += "?" + r.URL.RawQuery
		}
	}
	return q
}

// addresses returns the TCP peer and the client address as the chain resolved them (R-ARCH-006 with the
// Bastion's own trusted proxies); without a chain the peer is the client.
func (e *engine) addresses(r *http.Request) (peer, client netip.Addr) {
	info := httpserver.InfoFrom(r.Context())
	peer, client = info.Peer, info.Client
	if !peer.IsValid() {
		if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
			peer = ap.Addr()
		} else if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			peer, _ = netip.ParseAddr(host)
		}
	}
	if !client.IsValid() {
		client = peer
	}
	return peer.Unmap(), client
}

// end finishes the request: the counter, the request log fields and the span of R-BAS-042.
func (q *rq) end() {
	defer q.unbind()
	if q.running {
		q.e.op.running.Add(-1)
	}
	q.e.endCharge(q)
	if !q.counted {
		q.finish(metrics.ClassPass, metrics.ResultError)
	}
	if ri := observability.RequestInfoFrom(q.ctx()); ri != nil {
		ri.SetRemoteAddr(q.clientText)
		if q.repo != "" {
			ri.SetRepo(q.repo, q.format)
		}
		ri.SetCache(q.result)
		if q.subject.TokenID != "" {
			ri.SetToken(q.subject.TokenID, q.cred.method)
		}
		if q.reason != "" {
			ri.SetDenyReason(q.reason)
		}
		if q.limiter != "" {
			ri.SetLimit(q.limiter, "bastion")
		}
		ri.SetField("bastion_class", q.class)
		ri.SetField("bastion_result", q.result)
		if q.cred.hint != "" {
			ri.SetField("token_hint", q.cred.hint)
		}
		if q.mainRequestID != "" {
			ri.SetField("main_request_id", q.mainRequestID)
		}
		if q.handoverOutcome != nil {
			ri.SetField("bastion_handover", q.handoverOutcome())
		}
	}
	q.span.SetAttributes(attribute.String("quader.bastion.class", q.class), attribute.String("quader.bastion.result", q.result))
	if q.reason != "" {
		q.span.SetAttributes(attribute.String("quader.bastion.refusal", q.reason))
	}
}

// stepHost is step 1: the effective host must be the host of server.base_url (421 misdirected_request).
func (e *engine) stepHost(q *rq) bool {
	if e.effectiveHost(q) == e.baseHost {
		return true
	}
	e.refuse(q, errs.E(errs.Misdirected, errs.CodeMisdirectedRequest, "This address does not answer for the host of the request."), metrics.RefusedNotServed)
	return false
}

// effectiveHost is the request's host, or the host a trusted proxy forwarded (R-ARCH-006, R-EP-003). An IP
// literal and a missing host are never the Bastion's host.
func (e *engine) effectiveHost(q *rq) string {
	h := q.r.Host
	if e.trustedPeer(q.peer) {
		if fh := e.forwardedHost(q.r.Header); fh != "" {
			h = fh
		}
	}
	h = strings.ToLower(strings.TrimSuffix(hostOnly(h), "."))
	if h == "" {
		return ""
	}
	if _, err := netip.ParseAddr(strings.Trim(h, "[]")); err == nil {
		return ""
	}
	return h
}

func (e *engine) trustedPeer(a netip.Addr) bool {
	for _, p := range e.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func hostOnly(h string) string {
	if host, _, err := net.SplitHostPort(h); err == nil {
		return host
	}
	return h
}

// forwardedHost reads the host the right-most hop reports, from the family server.forwarded_header selects.
func (e *engine) forwardedHost(h http.Header) string {
	if !e.forwarded {
		vals := h.Values("X-Forwarded-Host")
		if len(vals) == 0 {
			return ""
		}
		parts := strings.Split(vals[len(vals)-1], ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	vals := h.Values("Forwarded")
	if len(vals) == 0 {
		return ""
	}
	elems := strings.Split(vals[len(vals)-1], ",")
	for _, pair := range strings.Split(elems[len(elems)-1], ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if ok && strings.EqualFold(k, "host") {
			return strings.Trim(v, `"`)
		}
	}
	return ""
}

// stepBlocked is step 2: a blocked address answers 429 address_blocked.
func (e *engine) stepBlocked(q *rq) bool {
	return e.admit(q, e.d.Guard.Blocked(q.ctx(), q.addr))
}

// readPath is step 3: only /api/<format>/<projectKey>/<repoKey>/…, /files/<projectKey>/<repoKey>/… and the registry root
// /v2/…, and on a bound host the bound format's declared paths and /v2/ as the bound repository, are served (R-BAS-003, R-BAS-050,
// R-BAS-051, R-BAS-057, Q-BAS-563). A path that is not served is answered 404 by stepRefusal, after the request limit; below /v2/
// NAME_UNKNOWN in the distribution's shape. The credential of the request is read once the family is known, because a registry token
// is a credential below /v2/ only (R-BAS-052); it is read for a path that is not served too, because its syntax chooses the class of
// the limit that counts the request (Q-BAS-529). A signed token request on the token service and a download grant in the query of a
// request without Authorization are credentials of their own (Q-BAS-563); a grant's read is kept under grantTarget.
func (e *engine) readPath(q *rq) {
	e.cutMatrix(q)
	c, ok := e.classifyRq(q)
	if !ok {
		q.fam = c.Family
		q.refusal, q.refusalReason = errs.E(errs.NotFound, errs.CodeNotFound, "Nothing is served at this address."), metrics.RefusedNotServed
	}
	if q.fam == forwardable.FamilyLink {
		// The link in the path is the request's one credential (R-BAS-139): Authorization is not read, every answer carries the
		// route's headers, and the cache key holds the link's SHA-256, never the link.
		q.sw.link = true
		q.cred, q.credOK = parseLink(q.r.URL.EscapedPath())
		q.hasAuth = true
		if q.credOK {
			q.target = linkTarget(q.r, q.cred.key)
		}
		return
	}
	q.cred, q.credOK = parseCredential(q.r.Header, q.fam, q.format)
	e.refusePassword(q)
	if c, ok := signedRequest(q.r.Header, q.core, q.r.Method); ok && !q.credOK {
		q.cred, q.credOK = c, true
	}
	if c, present, ok := grantCredential(q.r, q.hasAuth); present {
		q.cred, q.credOK, q.hasAuth = c, ok, true
		q.target = grantTarget(q.r)
	}
	// A Xet read of a Hugging Face repository: the Xet token of a reconstruction, the file a xorb is synthesized from (Q-BAS-570).
	readXet(q)
	// An anonymous registry token is no credential: the request takes the anonymous limits and slots (Q-BAS-168).
	q.hasAuth = q.hasAuth && !q.cred.dropped
}

// cutMatrix reads an address with matrix parameters after the repository key of a format the handshake's table says takes them
// (matrixParameters, formats/maven.md Q-MVN-51) as the address without them, with the cut the main installation's dispatcher makes
// (qname.CutAddressMatrix): the request's path, its cache key and the forward lose them. Maven reads its documents from a deploy URL
// that carries properties, and the main installation serves such a read without them; a write of such an address is refused as every
// write is (R-BAS-095). Another format's key with ";" stays no key: the path is not served.
func (e *engine) cutMatrix(q *rq) {
	table := e.d.Link.State().Formats
	cut, ok := qname.CutAddressMatrix(q.r.URL.EscapedPath(), func(format string) bool { return table.Lookup(format).MatrixParameters })
	if !ok {
		return
	}
	path, err := url.PathUnescape(cut)
	if err != nil {
		return
	}
	u := *q.r.URL
	u.Path, u.RawPath = path, cut
	q.r.URL = &u
	q.target = cut
	if u.RawQuery != "" {
		q.target += "?" + u.RawQuery
	}
}

// stepRefusal answers what readPath or readTokenForm refused, once the request limit has counted it (Q-BAS-525).
func (e *engine) stepRefusal(q *rq) bool {
	if q.refusal == nil {
		return true
	}
	e.refuse(q, q.refusal, q.refusalReason)
	return false
}

// classifyRq classifies the request's path once and keeps the result on the request.
func (e *engine) classifyRq(q *rq) (forwardable.Class, bool) {
	c, ok := e.classify(q.r.URL.EscapedPath())
	if ok {
		q.classified = true
		q.fam, q.core, q.format, q.repo, q.facts = c.Family, c.Core, c.Format, c.Repo, c.Facts
		e.findPair(q)
	}
	return c, ok
}

// factsOf returns the format facts of the request, classifying its path when an earlier step refuses before step 3:
// the block list's refusal takes the status of the format's rate limit too (R-BAS-056).
func (e *engine) factsOf(q *rq) iface.HandshakeFormat {
	if q.classified {
		return q.facts
	}
	c, ok := e.classify(q.r.URL.EscapedPath())
	q.fam = c.Family
	if !ok {
		return iface.HandshakeFormats(nil).Lookup(c.Format)
	}
	return c.Facts
}

// stepLimits is step 4, first half: the per-address request limit of the class (R-BAS-035), asked for every request that passed
// the host and the block list, a path that is not served included (Q-BAS-525). A request the Bastion answers with its own challenge
// takes the class challenge.
func (e *engine) stepLimits(q *rq) bool {
	if q.challenge = e.challenged(q); q.challenge {
		return e.admit(q, e.d.Guard.Challenge(q.ctx(), q.addr))
	}
	return e.admit(q, e.d.Guard.Request(q.ctx(), q.addr, q.limitClass()))
}

// challenged reports whether the Bastion answers the request with its own challenge (R-BAS-035), decided before the limit from what the
// replica holds in memory, without a round trip: a GET or HEAD of a served path without a credential, which is the version check of the
// registry root, or any read while the main installation admits no anonymous request, or a read of a repository whose refusal 401 this
// replica holds for the address. A constant route is answered to everybody and is none of them.
func (e *engine) challenged(q *rq) bool {
	if q.hasAuth || q.refusal != nil || q.fam == forwardable.FamilyLink || (q.r.Method != http.MethodGet && q.r.Method != http.MethodHead) {
		return false
	}
	if q.core == forwardable.CoreVersion {
		return true
	}
	st := e.d.Link.State()
	if _, constant := e.constantRoute(q); constant || !st.Handshaken {
		return false
	}
	if !st.AnonymousReads {
		return true
	}
	return q.core == "" && q.repo != "" && e.answers.held(answers.Shape, shapeKey(anonymousKey, q.repo)) == nil &&
		e.answers.held(answers.Shape, shapeKey(anonymousAt(q.addr), q.repo)).challenges()
}

// limitClass is the class of the request limit of a request that is not challenged (R-BAS-035, Q-BAS-529): authenticated for a request
// that carries a credential of a form the Bastion reads, the form's password of a token request included; anonymous for one without, and
// for one whose header or password the Bastion refuses itself (no scheme it reads, an unreadable Basic, an unknown prefix, a failed
// checksum, an empty token, a Bastion token, a password where the main installation accepts none). The syntax and the checksum are read
// before the limit (readPath, readTokenForm); a well-formed credential stays in the authenticated class until the main installation
// refuses it, which R-BAS-036 counts.
func (q *rq) limitClass() guard.Credentialed { return guard.Credentialed(q.hasAuth && q.credOK) }

// stepCredentials is step 4, second half (R-BAS-019, R-BAS-036): the credential of a read, refused before any
// request when it is malformed, a Bastion token or of an unknown type; anonymous only while the main
// installation admits anonymous requests; the failed-authentication timeout for a credential the Bastion has
// no usable answer for. A credential refused by its form is no failed authentication: it is never sent, so it tries nothing at the
// main installation, and counting it would refuse the others behind its address (Q-BAS-603). The anonymous request limit bounds it.
func (e *engine) stepCredentials(q *rq) bool {
	c, ok := q.cred, q.credOK
	if !ok {
		if c.grant {
			e.refuse(q, e.errInvalidGrant(q), metrics.RefusedInvalid)
			return false
		}
		if c.link {
			e.refuseLink(q, metrics.RefusedInvalid)
			return false
		}
		e.refuse(q, e.errInvalidToken(q), metrics.RefusedInvalid)
		return false
	}
	if c.registry && !c.anonymous && e.registryTokenExpired(c) {
		// The end of a registry token's life, which a client answers with a new token request: no request, and no
		// failed authentication (R-BAS-052).
		e.refuse(q, e.errInvalidToken(q), metrics.RefusedInvalid)
		return false
	}
	if c.grant && !e.now().Before(c.expires) {
		// An expired grant, which the client answers with a new request to the API that named it: no request, and no failed
		// authentication (Q-BAS-563).
		e.refuse(q, e.errInvalidGrant(q), metrics.RefusedInvalid)
		return false
	}
	if c.anonymous {
		st := e.d.Link.State()
		switch {
		case !st.Handshaken:
			// The main installation has not said yet whether it admits anonymous requests (Q-BAS-99).
			e.unreachable(q)
			return false
		case !st.AnonymousReads:
			e.refuse(q, e.errCredentialsRequired(q), metrics.RefusedInvalid)
			return false
		}
		return true
	}
	if q.credAns = e.answers.credential(q.ctx(), c.key); q.credAns != nil {
		q.subject = q.credAns.Subject
		return true
	}
	return e.admit(q, e.d.Guard.AuthTimeout(q.ctx(), q.addr))
}

// admit renders the guard's verdict: nil for an admitted request.
func (e *engine) admit(q *rq, v guard.Verdict) bool {
	if v.Allowed {
		return true
	}
	e.refuseVerdict(q, v)
	return false
}

// refuseVerdict renders a refusal of the guard as the problem details of R-BAS-029 with Retry-After and the
// RateLimit-Policy and RateLimit fields of R-API-016. The wait is rounded once ([oneWait]); Retry-After and the RateLimit
// field's t tell at most the longest wait the format of the request declares (R-BAS-058), and the detail names the true
// wait, so a client of NuGet, Ansible Galaxy or Conan that is blocked for an hour comes back within 30 s and its user reads the hour.
func (e *engine) refuseVerdict(q *rq, v guard.Verdict) {
	if v.Quiet {
		MarkQuiet(q.ctx())
	}
	// Every refusal of the guard is a 429 (guard.Verdict.Status says so), or the status the format declares for a rate
	// limit on its family: 503 for a format whose clients take a 429 badly (R-BAS-056, R-BAS-058).
	code := v.Code
	if code == "" {
		code = iface.CodeRateLimited
	}
	facts := e.factsOf(q)
	kind := errs.RateLimited
	if facts.RateLimitedStatus == http.StatusServiceUnavailable {
		kind = errs.Unavailable
	}
	name, quota, window := e.policyOf(q, v.Reason, !q.challenge && !bool(q.limitClass()))
	wait := oneWait(v.RetryAfter)
	told := facts.CapRetryAfter(wait)
	q.limiter = name
	err := errs.E(kind, code, refusalDetail(code, wait),
		errs.WithRetryAfter(told),
		errs.WithHeader("RateLimit-Policy", `"`+name+`";q=`+strconv.Itoa(quota)+";w="+strconv.Itoa(window)),
		errs.WithHeader("RateLimit", `"`+name+`";r=0;t=`+strconv.FormatInt(int64(told/time.Second), 10)))
	e.refuse(q, err, v.Reason)
}

// oneWait rounds the wait of a refusal up once, as the main installation's refusals do (usage-and-limits.md Q-LIM-291): to
// whole seconds below two minutes, at least one, and to whole minutes from there. The rounded wait is the one Retry-After, the
// RateLimit field's t and the detail name, so a client that waits it is never early.
func oneWait(d time.Duration) time.Duration {
	s := max((d+time.Second-1)/time.Second, 1) * time.Second
	if s < 2*time.Minute {
		return s
	}
	return (s + time.Minute - 1) / time.Minute * time.Minute
}

// refusalDetail is the detail of a refusal of the guard: what refused, and the true wait in words (R-BAS-029), which a
// format's cap of Retry-After does not shorten (R-BAS-058).
func refusalDetail(code string, wait time.Duration) string {
	again := "Try again in " + waitWords(wait) + "."
	switch code {
	case iface.CodeAddressBlocked:
		return "Requests from this address are refused for a while after too many refused requests. " + again
	case iface.CodeAuthTimeout:
		return "Too many failed authentications from this address: a credential that cannot be checked now is refused. " + again
	}
	return "Too many requests from this address. " + again
}

// waitWords names a wait that oneWait rounded: "45 seconds", "14 minutes", "3 hours", "2 hours 1 minute".
func waitWords(d time.Duration) string {
	plural := func(n int64, unit string) string {
		if n == 1 {
			return "1 " + unit
		}
		return strconv.FormatInt(n, 10) + " " + unit + "s"
	}
	if d < 2*time.Minute {
		return plural(int64(d/time.Second), "second")
	}
	m := int64(d / time.Minute)
	if m < 120 {
		return plural(m, "minute")
	}
	if m%60 == 0 {
		return plural(m/60, "hour")
	}
	return plural(m/60, "hour") + " " + plural(m%60, "minute")
}

// policyOf names the limit that refused and its quota and window in seconds, for the RateLimit-Policy field: the figures of
// the configuration the request read (R-BAS-093).
func (e *engine) policyOf(q *rq, reason string, anonymous bool) (name string, quota, window int) {
	f := e.d.Link.Configuration().For(q.ctx()).Flood
	switch reason {
	case metrics.RefusedMissLimited:
		quota = f.Authenticated.MissesPerMinute
		if anonymous {
			quota = f.Anonymous.MissesPerMinute
		}
		return "misses", quota, 60
	case metrics.RefusedAuthTimeout:
		return "failed-auth", f.FailedAuth.MaxFailures, int(f.FailedAuth.Window / time.Second)
	case metrics.RefusedBlocked:
		return "blocking", f.Blocking.Threshold, int(f.Blocking.Window / time.Second)
	}
	burst, rps := f.Authenticated.Burst, f.Authenticated.RequestsPerSecond
	if anonymous {
		burst, rps = f.Anonymous.Burst, f.Anonymous.RequestsPerSecond
	}
	return "requests", burst, max(1, (burst+rps-1)/rps)
}
