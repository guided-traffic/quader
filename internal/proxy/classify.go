package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// failure is the classification of an upstream outcome (R-REPO-029): what the client
// is told, whether the circuit counts it, and which security event it is.
type failure struct {
	err *errs.Error
	// count: toward the circuit.
	count bool
	// own: Quader ended the request (ownEnd): no failed download of a client's.
	own bool
	// retryAfter: a 429 that opens the circuit for this long at once.
	retryAfter time.Duration
	// status is the upstream's HTTP status, 0 for a transport error.
	status int
	// event is the security event the failure writes, "" for none.
	event string
	// sourceNetwork: counts quader_remote_source_network_unavailable_total.
	sourceNetwork bool
	// egress: counts quader_remote_egress_denied_total.
	egress bool
	// host is the host a security event names; "" is the host of the fetch's request. A token service's refusal names the
	// service's host.
	host string
	// x is what the exchange told for the failure in words of R-CUR-011 (failure.go); a zero Step attaches nothing.
	x Exchange
}

// classifyStatus maps the status of an upstream response that is neither a success
// nor a 404 or 410 (R-REPO-029 table).
func classifyStatus(rem Remote, resp *http.Response) failure {
	return classifyStatusSniffed(rem, resp, nil)
}

// classifyStatusSniffed is classifyStatus for an answer of which sniffed bytes of the body were read already.
func classifyStatusSniffed(rem Remote, resp *http.Response, sniffed []byte) failure {
	f := failure{status: resp.StatusCode, x: Exchange{Step: remotecuration.StepStatus, Status: resp.StatusCode, Excerpt: excerptOf(resp, sniffed)}}
	if resp.Request != nil {
		f.x.Address = answeredAddress(resp, nil)
	}
	if d, ok := upstream.ParseRetryAfter(resp.Header.Get("Retry-After"), time.Now()); ok {
		f.x.RetryAfter = d
	}
	switch s := resp.StatusCode; s {
	case http.StatusUnauthorized, http.StatusForbidden:
		var opts []errs.Option
		if errs.ForbidsPath(s, resp.Header) {
			opts = append(opts, errs.WithCause(errs.ErrUpstreamForbidden))
		}
		f.err = errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed,
			"The upstream of "+rem.Repo.Name.String()+" refused the repository's credentials.", opts...)
	case http.StatusTooManyRequests:
		f.count = true
		f.retryAfter = retryAfterOf(resp.Header, time.Duration(rem.Settings.Availability.CircuitOpenSeconds)*time.Second)
		f.err = errs.E(errs.Unavailable, errs.CodeUpstreamRateLimited,
			"The upstream of "+rem.Repo.Name.String()+" is rate limiting Quader.", errs.WithRetryAfter(f.retryAfter))
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		f.count = true
		f.err = errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream of "+rem.Repo.Name.String()+" answered "+strconv.Itoa(s)+".")
	default:
		var opts []errs.Option
		if s < 500 && s != http.StatusRequestTimeout || s == http.StatusNotImplemented {
			opts = append(opts, errs.WithCause(errs.ErrUpstreamNotServed))
		}
		f.err = errs.E(errs.UpstreamFailed, errs.CodeUpstreamUnexpectedStatus,
			"The upstream of "+rem.Repo.Name.String()+" answered "+strconv.Itoa(s)+", which Quader does not act on.", opts...)
	}
	return f
}

// RefusalReader is an optional interface of an [Adapter]: the format reads an upstream's 401 or 403 as an answer of its own (R-REPO-078
// rule 3, Q-REPO-512): missing, or a refusal of its own; neither, and an adapter without it, leave the classification of R-REPO-029
// (502 upstream_auth_failed). formathost adapts formats.RefusalReader to it.
type RefusalReader interface {
	// ReadRefusal reads the 401 or 403 status with its headers for the request made for path ("" for a request without one).
	ReadRefusal(path string, status int, header http.Header) (missing bool, refusal *errs.Error)
}

// readRefusal asks the request's adapter about an upstream's 401 or 403. ok is false when the format reads nothing of it.
func (f *fetcher) readRefusal(resp *http.Response) (missing bool, refusal *errs.Error, ok bool) {
	s := resp.StatusCode
	rr, has := f.rq.Adapter.(RefusalReader)
	if !has || (s != http.StatusUnauthorized && s != http.StatusForbidden) {
		return false, nil, false
	}
	missing, refusal = rr.ReadRefusal(f.rq.Path, s, resp.Header)
	if refusal != nil && f.access != nil {
		// A key its allow-list held back is the likely reason of the refusal (formats/terraform.md Q-TF-22290).
		if why := f.cl.KeyWithheld(f.target, *f.access); why != "" {
			c := *refusal
			c.Detail += why
			refusal = &c
		}
	}
	return missing, refusal, missing || refusal != nil
}

// refused ends a fetch whose upstream's 401 or 403 the format read (R-REPO-078 rule 3): missing is the upstream's 404 with a negative
// entry, unless a stored document is revalidated, which keeps being served as after any failure and gets no gone mark (as a stood 401,
// Q-OCI-127); a refusal of the format's own is every waiting request's answer. Neither counts toward the circuit and the refusal is not
// cached.
func (f *fetcher) refused(ctx context.Context, resp *http.Response, missing bool, refusal *errs.Error) flightResult {
	if missing && !f.haveStored {
		return f.notFound(ctx, resp)
	}
	f.exchanged() // no body is read: the upstream's share ends (Q-REPO-235)
	if refusal == nil {
		refusal = errs.UpstreamMissing()
	}
	f.clientFailure(ctx, refusal)
	return flightResult{err: refusal, status: resp.StatusCode}
}

// retryAfterOf reads Retry-After (seconds or an HTTP date), else the t of the structured field RateLimit, as huggingface.co sends its
// wait (R-REPO-078 rule 4, as RateLimitOf reads it for a mirror pass), capped at max; a missing or unreadable value is max, so the
// circuit does not reopen faster than the operator configured.
func retryAfterOf(h http.Header, max time.Duration) time.Duration {
	d, ok := upstream.ParseRetryAfter(h.Get("Retry-After"), time.Now())
	if !ok {
		d, ok = upstream.RateLimitWait(h.Get("RateLimit"))
	}
	if !ok {
		d = max
	}
	if max > 0 && d > max {
		d = max
	}
	return max0(d)
}

func max0(d time.Duration) time.Duration {
	if d < time.Second {
		return time.Second
	}
	return d
}

// classifyError maps a failure to send the request or to read its body. asked is the context the engine was asked under ([Engine.ownEnd]).
func (e *Engine) classifyError(asked context.Context, rem Remote, target *url.URL, err error, idle bool) failure {
	f, own := e.ownEnd(asked, err, idle)
	if !own {
		f = e.classifyTransport(rem, target, err, idle)
	}
	if f.x.Step == "" && f.err != nil && f.err.Code != errs.CodeShuttingDown {
		f.x = Exchange{Step: stepOf(err, idle), Address: addressOf(target)}
	}
	return f
}

// ownEnd is the failure of a request Quader ended itself: whoever asked the engine stopped waiting, by a cancel, a cancel with a cause or
// a deadline, or the replica shuts down. It says nothing of the upstream, so it counts toward no circuit and is not called the upstream's
// (R-REPO-029, Q-REPO-53350). The question is asked of the context and not of the error, which is whatever cause the caller gave. asked
// therefore never carries a bound the engine sets for the upstream (the idle cut, the probe's time): those count while asked is alive.
func (e *Engine) ownEnd(asked context.Context, err error, idle bool) (failure, bool) {
	ended := asked.Err() != nil
	switch {
	case idle:
		return failure{}, false
	case errors.Is(err, errShuttingDown), ended && e.base.Err() != nil:
		return failure{own: true, err: errs.E(errs.Unavailable, errs.CodeShuttingDown, "The replica is shutting down; retry.", errs.WithRetryAfter(time.Second))}, true
	case !ended:
		return failure{}, false
	}
	return failure{own: true, err: requestEnded(asked)}, true
}

// requestEnded is the answer of a request whose context ended before the upstream answered; the context's cause is the error's.
func requestEnded(ctx context.Context) *errs.Error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the upstream answered.", errs.WithCause(context.Cause(ctx)))
}

// classifyTransport is classifyError of a request Quader did not end, without the exchange's words.
func (e *Engine) classifyTransport(rem Remote, target *url.URL, err error, idle bool) failure {
	host := target.Hostname()
	if he, ok := asHandshakeError(err); ok {
		return he.failure() // the token service's failure is the answer; the circuit describes the registry
	}
	if idle {
		return failure{count: true, err: errs.E(errs.UpstreamTimeout, errs.CodeUpstreamTimeout,
			"The upstream of "+rem.Repo.Name.String()+" stopped sending.")}
	}
	if ee, ok := errs.As(err); ok {
		switch ee.Code {
		case errs.CodeUpstreamSecretUnavailable, errs.CodeUpstreamLoop:
			// Nothing was sent (the loop mark: the remote client refused a request caused by one that came back, R-REPO-025): the
			// upstream did not fail, and the circuit does not count it.
			return failure{err: ee}
		case errs.CodeUpstreamSSHHostKeyRefused, errs.CodeUpstreamAuthFailed, errs.CodeUpstreamError, errs.CodeUpstreamUnreachable:
			// A source on another host refused the remote's access, showed a host key that is not pinned, signs only with SHA-1 (Q-TF-790),
			// or does not speak what Quader fetches with (formats/terraform.md Q-TF-105 to Q-TF-107): the source's answer, which says nothing about the upstream.
			return failure{err: ee}
		}
	}
	if errors.Is(err, outbound.ErrResponseHeadTooLarge) {
		// A bound of Quader's own refused the answer (Q-ARCH-1594): the upstream did not fail, and the circuit does not count it.
		const limit = outbound.MaxResponseHeadBytes
		return failure{err: errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
			"The answer of the upstream of "+rem.Repo.Name.String()+" has a head larger than "+strconv.Itoa(limit)+" bytes, the most Quader reads of one.",
			errs.WithBound(errs.BoundUpstreamHeadBytes, limit, limit+1), errs.WithCause(err))}
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		// The answer ended before the bytes its Content-Length announced (R-CUR-034): the connection broke, not the upstream's answer.
		return failure{count: true, err: errs.E(errs.UpstreamFailed, errs.CodeUpstreamBodyShort,
			"The upstream of "+rem.Repo.Name.String()+" ended its answer before the bytes it announced.", errs.WithCause(err))}
	}
	why := upstream.Classify(err)
	if pt := (*outbound.ProxyTLSError)(nil); errors.As(err, &pt) && (why == upstream.CodeTLSUntrusted || why == upstream.CodeTLSFailed) {
		// The TLS of the outbound proxy, not of the upstream: nothing toward the upstream's circuit. The answer names no proxy; the cause,
		// which the log holds, does.
		fail := failure{err: errs.E(errs.UpstreamFailed, errs.CodeOutboundProxyTLSFailed,
			"The outbound proxy of this connection ended the secure connection, or its certificate is not trusted.", errs.WithCause(err))}
		if why == upstream.CodeTLSUntrusted {
			fail.event = "tls_proxy"
		}
		return fail
	}
	switch why {
	case upstream.CodeEgressDenied:
		return failure{egress: true, event: "egress", err: errs.E(errs.UpstreamFailed, errs.CodeEgressDenied,
			"The address of "+host+" is refused by the egress address policy.")}
	case upstream.CodeSourceNetwork:
		return failure{sourceNetwork: true, err: errs.E(errs.UpstreamFailed, errs.CodeSourceNetworkUnavailable,
			"This replica has no interface address inside the sourceNetwork of "+rem.Repo.Name.String()+".")}
	case upstream.CodeTLSUntrusted:
		return failure{event: "tls", err: errs.E(errs.UpstreamFailed, errs.CodeTLSUntrusted,
			"The certificate of "+host+" is not trusted.")}
	case upstream.CodeTLSFailed:
		// A refused handshake is the configuration of the client certificate, not an outage: it does not count toward the circuit.
		return failure{err: errs.E(errs.UpstreamFailed, errs.CodeUpstreamTLSFailed,
			"The upstream of "+rem.Repo.Name.String()+" ended the TLS handshake; it may require a client certificate the repository does not present.")}
	case upstream.CodeTooManyRedirects:
		return failure{err: errs.E(errs.UpstreamFailed, errs.CodeTooManyRedirects, "The upstream redirected more often than proxy.max_redirects allows.")}
	case upstream.CodeInsecureRedirect:
		return failure{err: errs.E(errs.UpstreamFailed, errs.CodeInsecureRedirect, "The upstream redirected from https to http, which Quader refuses.")}
	case upstream.CodeForeignHostDenied:
		if t := (*upstream.RefusedTarget)(nil); errors.As(err, &t) {
			// A format that holds redirects to the repository's hosts (catalog.Facts.RedirectsHeldToHosts): the failure names the target.
			return failure{err: errs.E(errs.UpstreamFailed, errs.CodeForeignHostDenied, "The upstream redirected to the host "+t.Host()+
				", which is neither the upstream of the repository "+rem.Repo.Name.String()+" nor one of its extraHosts; Quader did not follow.",
				errs.WithCause(t))}
		}
		return failure{err: errs.E(errs.UpstreamFailed, errs.CodeForeignHostDenied, "The discovery host "+host+" redirected to another host, which Quader does not follow.")}
	case upstream.CodeConnectTimeout:
		return failure{count: true, err: errs.E(errs.UpstreamTimeout, errs.CodeUpstreamTimeout,
			"The upstream of "+rem.Repo.Name.String()+" accepted no connection within the connect timeout.")}
	case upstream.CodeTimeout:
		return failure{count: true, err: errs.E(errs.UpstreamTimeout, errs.CodeUpstreamTimeout, "The upstream of "+rem.Repo.Name.String()+" did not answer in time.")}
	}
	return failure{count: true, err: errs.E(errs.UpstreamFailed, errs.CodeUpstreamUnreachable,
		"The upstream of "+rem.Repo.Name.String()+" cannot be reached.", errs.WithCause(err))}
}

// retryable reports whether a failure before any request byte was sent is one of
// the connection failures that get the one immediate retry (R-REPO-029). A connect
// timeout is not (Q-REPO-499): TCP retransmitted its SYN within connectTimeoutMs
// already, and a second attempt would only double the stall.
func retryable(err error) bool {
	if errors.Is(err, outbound.ErrResponseHeadTooLarge) {
		return false // the same head comes again
	}
	switch upstream.Classify(err) {
	case upstream.CodeDNSError, upstream.CodeConnectionRefused, upstream.CodeTimeout, upstream.CodeRequestFailed:
		return !errors.Is(err, context.Canceled) && !errors.Is(err, outbound.ErrSourceNetworkUnavailable)
	}
	return false
}

var errShuttingDown = errors.New("proxy: shutting down")
