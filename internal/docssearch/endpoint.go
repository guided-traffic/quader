package docssearch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prometheus/client_golang/prometheus"
)

// MCPPath is the public endpoint's path (R-AGENT-021).
const MCPPath = "/mcp"

// Searcher answers the two tools: an Index, or a test's stand-in.
type Searcher interface {
	SearchDocs(ctx context.Context, a SearchArgs) (SearchResult, error)
	ReadPage(ctx context.Context, a ReadArgs) (PageText, error)
}

// EndpointOptions configure NewEndpoint.
type EndpointOptions struct {
	// Limits are the bounds of R-AGENT-022; a zero field takes its default.
	Limits Limits
	// Version is the binary's, the MCP server's implementation version.
	Version string
	// Logger takes one line per request and a tool's failure; nil logs nothing.
	Logger *slog.Logger
	// Metrics counts the tools' calls and the refusals; nil counts nothing.
	Metrics *Metrics
	// Now is the limiter's clock, time.Now when nil.
	Now func() time.Time
}

// Metrics are the endpoint's counters (R-AGENT-022). No label holds a client's address or a query.
type Metrics struct {
	requests *prometheus.CounterVec
	refused  *prometheus.CounterVec
}

// The outcomes of a tool's call, and the reasons of a refusal.
const (
	OutcomeOK          = "ok"
	OutcomeInvalid     = "invalid_argument"
	OutcomeUnknownPage = "unknown_page"
	OutcomeError       = "error"
	RefusedRate        = "rate"
	RefusedConcurrency = "concurrency"
	RefusedBody        = "body"
	RefusedBatch       = "batch"
)

// NewMetrics registers the endpoint's counters with reg.
func NewMetrics(reg prometheus.Registerer) (*Metrics, error) {
	m := &Metrics{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_docs_search_requests_total",
			Help: "Calls of the public endpoint's tools, by tool and outcome (ok, invalid_argument, unknown_page, error).",
		}, []string{"tool", "outcome"}),
		refused: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_docs_search_refused_total",
			Help: "Requests the public endpoint refused, by reason: rate (429), concurrency (503), body (413) or batch (400).",
		}, []string{"reason"}),
	}
	for _, c := range []prometheus.Collector{m.requests, m.refused} {
		if err := reg.Register(c); err != nil {
			return nil, err
		}
	}
	for _, tool := range []string{"search_docs", "read_page"} {
		for _, o := range []string{OutcomeOK, OutcomeInvalid, OutcomeUnknownPage, OutcomeError} {
			m.requests.WithLabelValues(tool, o)
		}
	}
	for _, r := range []string{RefusedRate, RefusedConcurrency, RefusedBody, RefusedBatch} {
		m.refused.WithLabelValues(r)
	}
	return m, nil
}

func (m *Metrics) call(tool, outcome string) {
	if m != nil {
		m.requests.WithLabelValues(tool, outcome).Inc()
	}
}

func (m *Metrics) refuse(reason string) {
	if m != nil {
		m.refused.WithLabelValues(reason).Inc()
	}
}

// NewEndpoint is the search's public listener (R-AGENT-021, R-AGENT-022): MCP over streamable HTTP at /mcp in the go-sdk's stateless
// mode, with the tools search_docs and read_page and nothing else, anonymous, behind a token bucket per client address, a bound of
// requests at once and of a body's bytes; every other path answers 404. One log line per request holds its method, path, status,
// duration and bytes, never an address, a header or a query. The limiter forgets the addresses whose buckets have refilled every minute
// until ctx ends.
func NewEndpoint(ctx context.Context, s Searcher, o EndpointOptions) (http.Handler, error) {
	lim := DefaultLimits()
	if o.Limits.Rate != 0 {
		lim.Rate = o.Limits.Rate
	}
	if o.Limits.Burst != 0 {
		lim.Burst = o.Limits.Burst
	}
	if o.Limits.MaxBuckets != 0 {
		lim.MaxBuckets = o.Limits.MaxBuckets
	}
	if o.Limits.MaxConcurrent != 0 {
		lim.MaxConcurrent = o.Limits.MaxConcurrent
	}
	lim.TrustedProxies = o.Limits.TrustedProxies
	if err := lim.check(); err != nil {
		return nil, err
	}
	logger := o.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	srv := newMCPServer(s, o.Version, logger, o.Metrics)
	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{
		Stateless:           true,
		JSONResponse:        true,
		MaxRequestBodyBytes: MaxRequestBytes,
	})
	g := &gate{
		next:    mcpHandler,
		limiter: NewLimiter(lim.Rate, lim.Burst, lim.MaxBuckets, o.Now),
		slots:   make(chan struct{}, lim.MaxConcurrent),
		trusted: lim.TrustedProxies,
		metrics: o.Metrics,
	}
	go g.limiter.Run(ctx)
	mux := http.NewServeMux()
	mux.Handle(MCPPath, g)
	return logged(mux, logger), nil
}

// newMCPServer is the MCP server of the two tools. A caller's mistake (an argument out of bounds, a page the index lacks) is the
// tool's error with its message; any other failure is logged without the arguments and answered as a failed search.
func newMCPServer(s Searcher, version string, logger *slog.Logger, m *Metrics) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "quader-docs-search", Title: "Quader's manual", Version: version}, &mcp.ServerOptions{
		Instructions: "Searches the manual of Quader, a self-hosted repository for packages, container images and files. search_docs " +
			"finds the sections that answer a question; read_page reads a page or one section of it. Every hit names the release " +
			"whose manual it is from.",
	})
	closed := false
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closed}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "search_docs",
		Title:       "Search Quader's manual",
		Description: "Finds the sections of Quader's manual that answer a question, best first: each with its page, heading, anchor, a snippet, the release and its address.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, a SearchArgs) (*mcp.CallToolResult, SearchResult, error) {
		res, err := s.SearchDocs(ctx, a)
		return nil, res, outcome(ctx, "search_docs", err, logger, m)
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "read_page",
		Title:       "Read a page of Quader's manual",
		Description: "Reads a page of Quader's manual as Markdown, or one section of it by its anchor, as search_docs names them; at most 64 KiB.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, a ReadArgs) (*mcp.CallToolResult, PageText, error) {
		res, err := s.ReadPage(ctx, a)
		return nil, res, outcome(ctx, "read_page", err, logger, m)
	})
	return srv
}

// errSearchFailed is what a caller reads of a failure of the server.
var errSearchFailed = errors.New("the search failed; try again later")

// outcome counts a tool's call and answers the error its caller reads.
func outcome(ctx context.Context, tool string, err error, logger *slog.Logger, m *Metrics) error {
	switch {
	case err == nil:
		m.call(tool, OutcomeOK)
		return nil
	case errors.Is(err, ErrInvalidArgument):
		m.call(tool, OutcomeInvalid)
		return err
	case errors.Is(err, ErrUnknownPage):
		m.call(tool, OutcomeUnknownPage)
		return err
	}
	m.call(tool, OutcomeError)
	logger.LogAttrs(ctx, slog.LevelError, "a tool failed", slog.String("tool", tool), slog.String("error", err.Error()))
	return errSearchFailed
}

// gate refuses, in this order, a request beyond its client's bucket (429), with a body above MaxRequestBytes (413) or with a JSON-RPC
// batch (400), and beyond the requests at once (503), before the MCP handler reads it. The slot is taken once the body is there, so a
// body that arrives slowly, which the server's ReadTimeout ends, keeps nobody out (Q-AGENT-74). A batch would make one token pay for as
// many calls as 16 KiB hold; go-sdk serves batches to a client of a protocol version before 2025-06-18.
type gate struct {
	next    http.Handler
	limiter *Limiter
	slots   chan struct{}
	trusted []netip.Prefix
	metrics *Metrics
}

func (g *gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if ok, wait := g.limiter.Allow(ClientAddress(r, g.trusted)); !ok {
		g.metrics.refuse(RefusedRate)
		refuse(w, http.StatusTooManyRequests, wait, "Too many requests from this address; retry after the time Retry-After names.")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, MaxRequestBytes+1))
	if err != nil {
		http.Error(w, "The request's body could not be read.", http.StatusBadRequest)
		return
	}
	if len(body) > MaxRequestBytes {
		g.metrics.refuse(RefusedBody)
		http.Error(w, fmt.Sprintf("The request's body exceeds %d bytes.", MaxRequestBytes), http.StatusRequestEntityTooLarge)
		return
	}
	if trimmed := bytes.TrimLeft(body, " \t\r\n"); len(trimmed) > 0 && trimmed[0] == '[' {
		g.metrics.refuse(RefusedBatch)
		http.Error(w, "A JSON-RPC batch is not served: send one message per request.", http.StatusBadRequest)
		return
	}
	select {
	case g.slots <- struct{}{}:
		defer func() { <-g.slots }()
	default:
		g.metrics.refuse(RefusedConcurrency)
		refuse(w, http.StatusServiceUnavailable, time.Second, "The search is busy; retry in a second.")
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	g.next.ServeHTTP(w, r)
}

// refuse answers status with Retry-After in whole seconds, at least one.
func refuse(w http.ResponseWriter, status int, wait time.Duration, msg string) {
	w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
	http.Error(w, msg, status)
}
