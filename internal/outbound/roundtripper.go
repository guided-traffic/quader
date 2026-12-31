package outbound

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/hopmark"
	"github.com/guided-traffic/quader/internal/tlsfiles"
)

// roundTripper wraps the transport of one client with the User-Agent, trace
// propagation, the client span, the upstream log record and the metrics.
type roundTripper struct {
	f       *Factory
	purpose string
	attrs   []slog.Attr
	base    http.RoundTripper
	hop     HopPolicy
	contact func(*url.URL) string // WithContact; nil names none
	// bare is the pool whose handshakes never present the client certificate, and cert decides which requests use it; both nil for
	// a client without a certificate to withhold (Q-REPO-594).
	bare http.RoundTripper
	cert *certChoice
	// What a connection test reads of the client (conntest.go).
	again    func() *http.Client
	check    func(netip.Addr) error // nil: the purpose's dialer applies no address policy
	trust    *tlsfiles.Reloader
	withCert bool
}

// CloseIdleConnections lets http.Client.CloseIdleConnections reach the pools.
func (rt *roundTripper) CloseIdleConnections() {
	for _, b := range []http.RoundTripper{rt.base, rt.bare} {
		if c, ok := b.(interface{ CloseIdleConnections() }); ok {
			c.CloseIdleConnections()
		}
	}
}

func (rt *roundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	ctx := req.Context()
	if rt.purpose == PurposeRemote {
		// The loop mark (R-REPO-025): a request caused by one that came back to this installation is not sent.
		if err := rt.f.hop.Refuse(ctx); err != nil {
			(&record{rt: rt, req: req, start: start, endSpan: func(int, error) {}, call: callFrom(ctx)}).finish(0, 0, err)
			return nil, err
		}
	}
	out := req.Clone(withRoute(ctx))
	hop := hopOf(req)
	if rt.hop != nil {
		if r, ok := rt.hop.(HopRefuser); ok {
			if err := r.Refuse(out, hop); err != nil {
				(&record{rt: rt, req: req, start: start, endSpan: func(int, error) {}, call: callFrom(ctx)}).finish(0, 0, err)
				return nil, err
			}
		}
		rt.hop.Decorate(out, hop)
	}
	base := rt.base
	if rt.cert != nil && !rt.cert.presents(out, hop) {
		base = rt.bare
	}
	if out.Header.Get("User-Agent") == "" {
		out.Header.Set("User-Agent", rt.userAgent(out.URL))
	}
	if own := rt.f.hop.Get(); own != "" && rt.purpose == PurposeRemote {
		// The loop mark (R-REPO-025): the installation refuses this request if it comes back to it.
		out.Header.Set(hopmark.Header, hopmark.Value(hopmark.Received(ctx), own))
	}
	endSpan := func(int, error) {}
	if rt.f.tracer != nil {
		var sctx context.Context
		sctx, endSpan = rt.f.tracer.StartClient(out.Context(), req)
		out = out.WithContext(sctx)
		rt.f.tracer.Inject(sctx, out.Header)
	}
	pr := probeFrom(ctx)
	if pr != nil {
		pr.sent(req, rt.f.scrub.RequestURL(req))
	}
	resp, err := base.RoundTrip(out)
	rec := &record{rt: rt, req: req, start: start, endSpan: endSpan, call: callFrom(ctx)}
	if err != nil {
		err = headTooLarge(err)
		rec.finish(0, 0, err)
		return nil, err
	}
	if pr != nil {
		pr.answered(resp)
	}
	resp.Body = &trackedBody{ReadCloser: resp.Body, rec: rec, status: resp.StatusCode}
	return resp, nil
}

// userAgent is Quader's User-Agent for a request to u, with the contact address WithContact answers for it as an RFC 9110 comment.
func (rt *roundTripper) userAgent(u *url.URL) string {
	own := rt.f.userAgent()
	if rt.contact == nil {
		return own
	}
	if address := rt.contact(u); address != "" {
		return own + " (mailto=" + address + ")"
	}
	return own
}

// headTooLarge marks the transport's refusal of an answer's head past [MaxResponseHeadBytes] with [ErrResponseHeadTooLarge]; any other
// error stays. The transport exports neither error, so its words are read, here alone: the first are HTTP/1.1's, the second HTTP/2's, the
// cause at the end of a stream error. Only the innermost error's own words count: the transport quotes what a server sent into others.
// HTTP/2 says them only when the field that crosses the bound stands in the head's last frame; a head that goes on after it, or one
// value longer than the bound, ends as a protocol error of the connection, which is not told from a real one.
func headTooLarge(err error) error {
	inner := err
	for next := errors.Unwrap(inner); next != nil; next = errors.Unwrap(inner) {
		inner = next
	}
	words := inner.Error()
	if strings.HasPrefix(words, "net/http: server response headers exceeded ") ||
		strings.HasPrefix(words, "stream error: ") && strings.HasSuffix(words, "; http2: response header list larger than advertised limit") {
		return fmt.Errorf("%w: %w", ErrResponseHeadTooLarge, err)
	}
	return err
}

// record is the completion of one outbound request: log, metrics, span.
type record struct {
	rt      *roundTripper
	req     *http.Request
	start   time.Time
	endSpan func(int, error)
	call    Call
	once    sync.Once
}

func (r *record) finish(status int, respBytes int64, err error) {
	r.once.Do(func() {
		if cause := context.Cause(r.req.Context()); cause != nil && errors.Is(err, context.Canceled) {
			err = cause // who ended the request, where its caller says so: a client that took a background fetch over (R-REPO-078)
		}
		f := r.rt.f
		dur := time.Since(r.start)
		code := "error"
		if status > 0 {
			code = strconv.Itoa(status)
		}
		if f.requests != nil {
			f.requests.WithLabelValues(r.rt.purpose, code).Inc()
			f.duration.WithLabelValues(r.rt.purpose).Observe(dur.Seconds())
		}
		r.endSpan(status, err)
		if f.upstreamLog == nil {
			return
		}
		reqBytes := r.req.ContentLength
		if r.req.Body == nil || r.req.Body == http.NoBody {
			reqBytes = 0
		}
		attrs := []slog.Attr{
			slog.String("purpose", r.rt.purpose),
			slog.String("method", r.req.Method),
			// The one form of an address (R-OPS-013 rule 7): a redirect's target loses every value of its query.
			slog.String("url", f.scrub.RequestURL(r.req)),
			slog.Int("status", status),
			slog.Int64("request_bytes", reqBytes),
			slog.Int64("response_bytes", respBytes),
			slog.Float64("duration_ms", float64(dur.Microseconds())/1000),
			slog.Int("attempt", r.call.Attempt),
			slog.String("on_behalf_of", r.call.OnBehalfOf),
		}
		if err != nil {
			attrs = append(attrs, slog.String("error", f.scrub.Error(err)))
		} else {
			attrs = append(attrs, slog.Any("error", nil))
		}
		have := map[string]bool{}
		for _, a := range r.rt.attrs {
			have[a.Key] = true
		}
		if r.call.Repo != "" {
			attrs = append(attrs, slog.String("repo", r.call.Repo))
			have["repo"] = true
		}
		attrs = append(attrs, nullable("collapsed_waiters", r.call.CollapsedWaiters != nil, func() any { return r.call.CollapsedWaiters() }))
		if r.rt.purpose == PurposeRemote {
			attrs = append(attrs,
				nullable("flight_role", r.call.FlightRole != "", func() any { return r.call.FlightRole }),
				nullable("cache_status", r.call.CacheStatus != nil && r.call.CacheStatus() != "", func() any { return r.call.CacheStatus() }))
			attrs = append(attrs, nullable("slot_wait_ms", r.call.SlotWait != nil, func() any { return float64(r.call.SlotWait.take().Microseconds()) / 1000 }))
			attrs = append(attrs, nullable("pace_wait_ms", r.call.PaceWait != nil, func() any { return float64(r.call.PaceWait.take().Microseconds()) / 1000 }))
			if r.call.JobID != "" {
				attrs = append(attrs, slog.String("job_id", r.call.JobID))
			}
		}
		for _, k := range []string{"repo", "subscription"} {
			if !have[k] {
				attrs = append(attrs, slog.Any(k, nil))
			}
		}
		for _, a := range r.rt.attrs {
			if a.Key != "repo" || r.call.Repo == "" {
				attrs = append(attrs, a)
			}
		}
		level := slog.LevelInfo
		switch {
		case errors.Is(err, ErrEgressDenied):
			level = slog.LevelWarn // a security event (R-REPO-038)
		case r.call.Quiet != nil && r.call.Quiet(status, err):
			level = slog.LevelDebug // a probe's own request that passed (Q-OPS-492)
		}
		f.upstreamLog.With("component", componentOf(r.rt.purpose)).LogAttrs(r.req.Context(), level, "upstream request completed", attrs...)
	})
}

// trackedBody counts the response body and finishes the record when the body
// ends or is closed, because the duration includes the body.
type trackedBody struct {
	io.ReadCloser
	rec    *record
	status int
	n      int64
}

func (b *trackedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.n += int64(n)
	if err != nil {
		if errors.Is(err, io.EOF) {
			b.rec.finish(b.status, b.n, nil)
		} else {
			b.rec.finish(b.status, b.n, err)
		}
	}
	return n, err
}

func (b *trackedBody) Close() error {
	err := b.ReadCloser.Close()
	b.rec.finish(b.status, b.n, nil)
	return err
}

// componentOf maps a purpose to the log component of R-OPS-012.
func componentOf(purpose string) string {
	switch purpose {
	case PurposeWebhook:
		return "webhooks"
	case PurposeOIDCDiscovery, PurposeJWKS:
		return "auth"
	case PurposeObjectStore:
		return "storage"
	case PurposeAgentModel, PurposeDocsSearch:
		return "agent"
	case PurposeReleaseCheck:
		return "release-check"
	}
	return "proxy"
}

// nullable is the attribute key with the value, or null when there is none.
func nullable(key string, ok bool, v func() any) slog.Attr {
	if !ok {
		return slog.Any(key, nil)
	}
	return slog.Any(key, v())
}
