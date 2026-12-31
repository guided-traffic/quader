package observability

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// Field limits of the request record (R-OPS-010). The values come from the
// client; without a bound, a 60 KiB User-Agent made every record and every
// ring-buffer slot 60 KiB (and six times that as escaped JSON).
const (
	MaxUserAgent = 512
	MaxPath      = 2 << 10
	// MaxHost bounds the host field (R-EP-009).
	MaxHost = 255
	// MaxCertName bounds the principal, the subject of a client certificate, and the issuer of a client certificate
	// (formats/clamav.md R-CLAMAV-010).
	MaxCertName = 255
	// MaxExtraField bounds a field a protocol adds with RequestInfo.SetField.
	MaxExtraField = 128
	maxMethod     = 32
	// maxReason bounds deny_reason, whose values are constants of the code (errs.WithReason).
	maxReason = 64
	// TruncatedMarker ends a field that was cut.
	TruncatedMarker = "…[truncated]"
)

// clipField bounds client-supplied text for a log record or a span: invalid
// UTF-8 is replaced (a run by one U+FFFD), secrets are scrubbed, and text above
// max bytes is cut at a rune boundary and ends in TruncatedMarker. The text is
// scrubbed before the cut so that a secret is never cut into a fragment the
// patterns no longer recognise; to bound the work for a huge header, only the
// first 8×max bytes are scrubbed, and a secret would have to start in the kept
// part and be longer than 7×max to lose its redaction.
func clipField(s string, maxBytes int, scrub *Scrubber) string {
	precut := len(s) > 8*maxBytes
	if precut {
		s = s[:8*maxBytes]
	}
	s = strings.ToValidUTF8(s, "\uFFFD")
	if scrub != nil {
		s = scrub.String(s)
	}
	if len(s) <= maxBytes {
		if precut {
			return s + TruncatedMarker
		}
		return s
	}
	end := maxBytes
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end] + TruncatedMarker
}

// RequestOption configures RequestLog.
type RequestOption func(*requestOptions)

type requestOptions struct {
	listener   string
	endpoint   string
	records    bool
	scrub      *Scrubber
	remoteAddr func(*http.Request) string
	window     *RequestWindow
	draining   func() bool
}

// WithListener sets the listener label and field: "client" (default) or "ops".
func WithListener(name string) RequestOption { return func(o *requestOptions) { o.listener = name } }

// WithEndpoint names the endpoint the listener belongs to: the endpoint label of
// the metrics and the endpoint field of the record (R-EP-009). The name is the
// listener's, fixed when the chain is built; nothing in a request changes it.
// Without it a client listener is the default endpoint and the ops listener has
// none.
func WithEndpoint(name string) RequestOption { return func(o *requestOptions) { o.endpoint = name } }

// WithRequestRecords switches the log records off (log.request.enabled false,
// or the ops listener without log.request.ops_listener). Metrics are still
// counted.
func WithRequestRecords(enabled bool) RequestOption {
	return func(o *requestOptions) { o.records = enabled }
}

// WithRequestScrubber sets the scrubber for the path field.
func WithRequestScrubber(s *Scrubber) RequestOption { return func(o *requestOptions) { o.scrub = s } }

// WithRequestWindow also counts every request in w, the window of the replica
// registry's runtime snapshot (Q-OPS-175): in flight while it is served, then
// its status and duration as the metrics see them. The composition root passes
// it to the client listener's chains only.
func WithRequestWindow(w *RequestWindow) RequestOption {
	return func(o *requestOptions) { o.window = w }
}

// WithDraining tells the middleware while the replica drains (R-ARCH-024): the replica itself then ends the contexts of the requests it
// cuts, so a failed answer keeps its status and is not taken for a client that left.
func WithDraining(f func() bool) RequestOption { return func(o *requestOptions) { o.draining = f } }

// WithRemoteAddr sets the function that resolves the client address after the
// trusted-proxy rule (R-OPS-005). A handler may also call RequestInfo.SetRemoteAddr.
func WithRemoteAddr(f func(*http.Request) string) RequestOption {
	return func(o *requestOptions) { o.remoteAddr = f }
}

// RequestLog returns the middleware that counts every request in m and writes
// the log=request record of R-OPS-010 at INFO. Install it inside Tracing's
// middleware so that the record carries the trace ID; without Tracing it makes
// up a request ID and sends it as X-Request-Id itself.
func RequestLog(log *slog.Logger, m *Metrics, opts ...RequestOption) func(http.Handler) http.Handler {
	o := requestOptions{listener: "client", records: true, scrub: defaultScrubber}
	for _, f := range opts {
		f(&o)
	}
	rlog := log.With("log", StreamRequest, "component", "http")
	if o.listener == "client" && o.endpoint == "" {
		o.endpoint = config.DefaultEndpoint
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ctx, ri := WithRequestInfo(r.Context())
			if RequestID(ctx) == "" {
				id := randomHex(16)
				ctx = context.WithValue(ctx, requestIDKey{}, id)
				w.Header().Set("X-Request-Id", id)
			}
			var body *countingBody
			if r.Body != nil && r.Body != http.NoBody {
				body = &countingBody{ReadCloser: r.Body}
				r.Body = body
			}
			rec := recorderFor(w)
			reqCtx := r.Context() // the connection's: a stage behind this one may end a context of its own
			rec.gone = func() bool { return errs.ClientLeft(reqCtx) && (o.draining == nil || !o.draining()) }
			g := m.inFlight.WithLabelValues(o.listener, m.endpointLabel(o.endpoint))
			g.Inc()
			defer g.Dec()
			o.window.enter()
			defer o.window.leave()

			// A handler that panics, http.ErrAbortHandler among it (a client that left mid-body, an upstream that broke
			// after the status line), still gets its record and its count before the panic travels on: the outer
			// recover stage answers 500 when nothing was written, and otherwise the connection breaks. An abort with
			// nothing written, of a request whose client has left, is no failure; any other panic is one.
			completed := false
			defer func() {
				if completed {
					return
				}
				p := recover()
				if p == nil {
					return // runtime.Goexit: no answer leaves, so there is nothing to record
				}
				status := http.StatusInternalServerError
				if err, ok := p.(error); rec.status == 0 && ok && errors.Is(err, http.ErrAbortHandler) {
					rec.unanswered = rec.clientGone()
				}
				if rec.status != 0 || rec.unanswered {
					status = rec.recorded()
				}
				o.record(ctx, rlog, m, r, rec, body, ri, start, status, "request aborted")
				panic(p)
			}()
			next.ServeHTTP(rec, r.WithContext(ctx))
			completed = true
			msg := "request completed"
			if rec.unanswered {
				msg = "request aborted"
			}
			o.record(ctx, rlog, m, r, rec, body, ri, start, rec.recorded(), msg)
		})
	}
}

// record counts the request in m and writes its log=request record (R-OPS-010) under msg: "request completed" for a
// handler that returned, "request aborted" for one that panicked or failed after its client had left.
func (o requestOptions) record(
	ctx context.Context, rlog *slog.Logger, m *Metrics, r *http.Request, rec *recorder,
	body *countingBody, ri *RequestInfo, start time.Time, status int, msg string,
) {
	dur := time.Since(start)
	facts := ri.get()
	recv := requestBytes(r, body)
	m.observeRequest(o.listener, o.endpoint, facts.handler, r.Method, status, dur, recv, rec.bytes, RequestID(ctx), Sampled(ctx))
	o.window.observe(status, dur)
	if !o.records {
		return
	}
	handler := facts.handler
	if handler == "" {
		handler = "unmatched"
	}
	remote := facts.remoteAddr
	if remote == "" && o.remoteAddr != nil {
		remote = o.remoteAddr(r)
	}
	peer := peerHost(r.RemoteAddr)
	if remote == "" {
		remote = peer
	}
	principal, ptype, auth := facts.principal, facts.principalType, facts.authMethod
	if principal == "" {
		principal = "anonymous"
	}
	if ptype == "" {
		ptype = "anonymous"
	}
	if auth == "" {
		auth = "none"
	}
	attrs := []slog.Attr{
		slog.String("trace_id", RequestID(ctx)),
		nullable("span_id", SpanID(ctx)),
		slog.String("listener", o.listener),
		endpointAttr(o),
		nullable("host", clipField(facts.host, MaxHost, nil)),
		slog.String("remote_addr", remote),
		slog.String("peer_addr", peer),
		slog.String("method", clipField(r.Method, maxMethod, nil)),
		slog.String("path", clipField(r.URL.RequestURI(), MaxPath, o.scrub)),
		slog.String("handler", handler),
		slog.Int("status", status),
		slog.Int64("request_bytes", recv),
		slog.Int64("response_bytes", rec.bytes),
		slog.Float64("duration_ms", float64(dur.Microseconds())/1000),
		slog.String("user_agent", clipField(r.UserAgent(), MaxUserAgent, o.scrub)),
		slog.String("principal", clipField(principal, MaxCertName, nil)),
		slog.String("principal_type", ptype),
		nullable("principal_id", facts.principalID),
		nullable("token_id", facts.tokenID),
		slog.String("auth_method", auth),
		nullable("client_cert_serial", clipField(facts.certSerial, MaxCertName, nil)),
		nullable("client_cert_issuer", clipField(facts.certIssuer, MaxCertName, nil)),
		nullable("project", projectOf(facts.repo)),
		nullable("repo", facts.repo),
		nullable("format", facts.format),
		nullable("cache", facts.cache),
		nullable("deny_reason", clipField(facts.denyReasonOf(status), maxReason, nil)),
		nullable("limiter", facts.limiter),
		nullable("limit_mode", facts.limitMode),
		nullable("delivery", facts.delivery),
	}
	attrs = append(attrs, limitsAttrs(facts.limits)...)
	for _, f := range facts.extra {
		attrs = append(attrs, nullable(f.name, clipField(f.value, MaxExtraField, o.scrub)))
	}
	rlog.LogAttrs(ctx, slog.LevelInfo, msg, attrs...)
}

// projectOf is the project key of a repository's qualified name <projectKey>/<repoKey>.
func projectOf(repo string) string {
	if i := strings.IndexByte(repo, '/'); i > 0 {
		return repo[:i]
	}
	return ""
}

// limitsAttrs are the download limits' fields (R-OPS-010, R-LIM-030): every key present, null off the protocol paths.
func limitsAttrs(f *LimitsFields) []slog.Attr {
	if f == nil {
		return []slog.Attr{
			slog.Any("limits_subject", nil), slog.Any("limits_place", nil), slog.Any("limits_rule", nil),
			slog.Any("limits_outcome", nil), slog.Any("bytes_cached", nil), slog.Any("bytes_uncached", nil),
		}
	}
	return []slog.Attr{
		nullable("limits_subject", f.Subject), nullable("limits_place", f.Place), nullable("limits_rule", f.Rule),
		nullable("limits_outcome", f.Outcome), slog.Int64("bytes_cached", f.BytesCached), slog.Int64("bytes_uncached", f.BytesUncached),
	}
}

// endpointAttr is the endpoint field: the name on a client listener, null on the
// ops listener.
func endpointAttr(o requestOptions) slog.Attr { return nullable("endpoint", o.endpoint) }

// requestBytes reports the body bytes received: the count of bytes the handler
// read, or -1 when the length is unknown (a chunked body nobody read).
func requestBytes(r *http.Request, body *countingBody) int64 {
	if body == nil {
		return 0
	}
	n := body.n.Load()
	if n == 0 && r.ContentLength < 0 {
		return -1
	}
	return n
}

// nullable renders an empty value as JSON null so every key is always present.
func nullable(key, v string) slog.Attr {
	if v == "" {
		return slog.Any(key, nil)
	}
	return slog.String(key, v)
}
