package engine

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/answers"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/errs"
)

// The link route at a Bastion (R-BAS-139, storage.md R-STOR-113): GET and HEAD of /files/-/<link>/<name> answer the one stored file
// the link opens to whoever holds it. The link in the path is the request's one credential, handled as a token is (R-BAS-019 to
// R-BAS-027): checked by its form before any request, keyed by its SHA-256, its answers dropped by a token entry of the feed, which
// a revocation and the delete of its file raise. What differs from a token:
//
//   - The path names no repository: the main installation's marking names it, and the Bastion keeps the cache entry, the URL answer
//     and the download events under it. No shape answer is asked or kept: the check never decides a link.
//   - The cache key holds the link's SHA-256 in place of the link, so neither the cache store nor Valkey holds a link, and a link's
//     entry is reached with that link's URL answer only: no other caller is ever served from it.
//   - Every refusal is the one 404 of the main installation's link route, its body and headers, never a challenge; a throttled
//     address and an outage are answered as what they are. Every answer carries the route's headers.
//   - A link is charged at the Bastion's place to the client address, as the main installation charges it (R-LIM-001).

// methodLink is the request log's method of a link (R-OPS-013): the credential of the path.
const methodLink = "link"

// linkHeaders are the headers of every answer of the link route, the main installation's (R-STOR-113): no page the file is opened
// from sends the link on as a referrer, no search engine indexes it, and no shared cache keeps it.
func linkHeaders(h http.Header) {
	h.Set("Cache-Control", "private, no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex")
}

// linkParts cuts the escaped path of the link route into the link and the file's escaped name: exactly one non-empty segment after
// the link, as the main installation reads it.
func linkParts(p string) (secret, name string, ok bool) {
	secret, name, ok = strings.Cut(strings.TrimPrefix(p, iface.LinkPrefix), "/")
	return secret, name, ok && secret != "" && name != "" && !strings.Contains(name, "/")
}

// parseLink reads the credential of the link route from its escaped path (R-BAS-139): a link of the type lnk whose syntax and
// checksum hold, before any request. ok is false for every other path below /files/-/, which the Bastion refuses itself and counts
// as a failed authentication, as the main installation counts it (R-BAS-036, R-AUTH-038).
func parseLink(p string) (credential, bool) {
	secret, _, ok := linkParts(p)
	if !ok {
		return credential{method: methodLink, link: true}, false
	}
	if typ, valid := mainclient.TokenType(secret); !valid || typ != "lnk" {
		return credential{method: methodLink, link: true}, false
	}
	return credential{token: secret, key: credentialKey(secret), hint: secret[:hintLength], method: methodLink, link: true}, true
}

// linkTarget is the request's target as the cache key holds it: the link replaced by its SHA-256, the name and the query as
// received. Nothing the Bastion keeps names a link.
func linkTarget(r *http.Request, key string) string {
	_, name, _ := linkParts(r.URL.EscapedPath())
	t := iface.LinkPrefix + key + "/" + name
	if r.URL.RawQuery != "" {
		t += "?" + r.URL.RawQuery
	}
	return t
}

// maskedLink is the request as the link route's answers name it: the path without the link, so that no problem echoes it in its
// instance, as the main installation masks it (Q-STOR-537).
func maskedLink(r *http.Request) *http.Request {
	m := *r
	u := *r.URL
	u.Path, u.RawPath = iface.LinkPrefix, ""
	m.URL = &u
	return &m
}

// linkDownloadPath is the path of a download event of the link route: the route and the file's name, without the link (R-BAS-139).
func linkDownloadPath(r *http.Request) string {
	_, name, _ := linkParts(r.URL.EscapedPath())
	if n, err := url.PathUnescape(name); err == nil {
		name = n
	}
	return iface.LinkPrefix + name
}

// errLinkRefusal is the one refusal of the link route: the 404 of a missing resource (R-STOR-113, Q-STOR-537).
func errLinkRefusal() *errs.Error {
	return errs.E(errs.NotFound, errs.CodeNotFound, errs.DetailNotFound)
}

// refuseLink answers a link the Bastion refuses itself (a malformed link, a link the main installation called invalid within the
// answer period): the main installation's refusal of the route byte for byte, the problem without a request ID, with the instance
// /files/-/ and the route's headers, and the counters of a refusal (R-BAS-139).
func (e *engine) refuseLink(q *rq, reason string) {
	q.finish(metrics.ClassRefused, metrics.ResultRefused)
	if reason != "" {
		q.reason = reason
		e.d.Metrics.Refused.WithLabelValues(reason).Inc()
	}
	linkHeaders(q.w.Header())
	errs.Write(q.w, maskedLink(q.r), errLinkRefusal(), "", nil)
}

// recordLink keeps what a marked answer of the link route says (R-BAS-139): the link's credential answer, and the repository the
// marking names, under which the URL answer, the entry and the download events are kept; the main installation's refusal of a link
// that opens nothing (its 404 with the subject invalid) as the invalid answer, counted as a failed authentication (R-BAS-036). A
// throttled address and an outage say nothing about the link. No shape answer is kept: the link flow never reads one.
func (e *engine) recordLink(q *rq, resp *mainclient.Response, sent time.Time) {
	m := resp.Marking
	switch {
	case m.Subject.Kind == iface.SubjectLink:
		q.subject = m.Subject
		e.answers.put(q.ctx(), answers.Credential, q.cred.key, &answerVal{Answer: answerBase(answers.Credential, sent, m.Subject, ""), Subject: m.Subject})
	case m.Subject.Kind == iface.SubjectInvalid && resp.Status == http.StatusNotFound:
		e.keepInvalid(q, sent)
	}
	if m.Repository != "" {
		q.repo = m.Repository
	}
}

// serveLink answers a request of the link route after the limits (R-BAS-018 steps 4 to 6): a method other than GET and HEAD is the
// route's 405 without its credential read, as at the main installation; a read takes the credential step and the budget, then the
// read flow of the link.
func (e *engine) serveLink(q *rq) {
	if q.r.Method != http.MethodGet && q.r.Method != http.MethodHead {
		e.refuse(q, errs.E(errs.MethodNotAllowed, errs.CodeMethodNotAllowed, "A link is only read.", errs.WithAllow(http.MethodGet, http.MethodHead)),
			metrics.RefusedNotServed)
		return
	}
	if !e.stepCredentials(q) || !e.stepBudget(q) {
		return
	}
	e.readLink(q)
}

// readLink is the read flow of the link route: a link the main installation called invalid is refused without a request; otherwise
// the entry of the cache key and the link's URL answer decide between a hit and a request, the conditional one when an entry is
// held. A request that waited for a collapsed fetch decides once more with what it left (R-BAS-025).
func (e *engine) readLink(q *rq) {
	if q.credAns != nil && q.credAns.Subject.Kind == iface.SubjectInvalid {
		e.refuseLink(q, metrics.RefusedInvalid)
		return
	}
	for attempt := 0; attempt < 2; attempt++ {
		if !e.attemptLink(q) {
			return
		}
		q.collapsed = true
		if e.rejectedMeanwhile(q) {
			e.refuseLink(q, metrics.RefusedInvalid)
			return
		}
	}
}

// attemptLink decides once; it reports true when a collapsed fetch ended and the decision is to be made again. An entry is served
// while the link's URL answer allows it and the entry is fresh and not withdrawn, or while the main installation is unreachable
// within the answer's grace (R-BAS-022, R-BAS-027); a stale one is validated with a conditional request; without one the request is
// a miss.
func (e *engine) attemptLink(q *rq) (again bool) {
	ctx := q.ctx()
	e.computeKey(q)
	e.learnVaryFromCache(ctx, q)
	unreachable := !e.d.Link.Reachable()
	if ent, ok := e.loadEntry(ctx, q.cacheKey); ok {
		q.repo = ent.Repository
		url := e.answers.url(ctx, q.cred.key, q.cacheKey)
		switch {
		case url.allows(ent.Kind, ent.SHA256) && !e.withdrawn(ent) && (unreachable || e.fresh(ent)):
			if e.serveEntry(q, ent, metrics.ResultHit) {
				return false
			}
			// The entry's bytes are gone: fetched again below.
		case unreachable:
			e.unreachable(q)
			return false
		default:
			e.conditional(q, &ent, nil)
			return false
		}
	}
	if unreachable {
		e.unreachable(q)
		return false
	}
	return e.miss(q)
}
