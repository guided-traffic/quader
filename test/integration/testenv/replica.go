package testenv

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/guided-traffic/quader/internal/app"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/webui/dist"
)

// SyncBuffer is a log sink that is safe to read while a replica writes.
type SyncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

// Write implements io.Writer.
func (s *SyncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

// String returns everything written so far.
func (s *SyncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// ReplicaOptions describe one replica.
type ReplicaOptions struct {
	// Name is the replica's instance name (QUADER_POD_NAME); it must be unique in
	// the stack.
	Name string
	// Role is web (default), worker, scanner or all.
	Role string
	// Env is appended to the stack's environment for this replica only.
	Env []string
	// Endpoints is the JSON of server.endpoints (QUADER_SERVER_ENDPOINTS); empty
	// keeps the default endpoint only.
	Endpoints string
	// Extra registers more routes on every endpoint's router before the route
	// table is checked (app.Options.Extra). A route under /api/v1/ must be in the
	// document, so a test resource lives elsewhere.
	Extra func(*httpserver.Router)
	// Vuln replaces ports of the vulnerability scanning (app.Options.Vuln).
	Vuln *app.VulnOverride
	// Malware replaces the signature database of a malware scanner (app.Options.Malware).
	Malware *app.MalwareOverride
	// Pair is the role or kind whose pair the replica serves and presents on a stack with TLS; empty is Role. A scanner names its kind:
	// vuln-scanner-trivy or malware-scanner-clamav, each a process of the role scanner (R-HA-065, R-HA-068, Q-HA-372).
	Pair string
	// Mirror replaces the host, the clock and the jitter of the mirror engine (app.Options.Mirror).
	Mirror *app.MirrorOverride
	// DialOverride connects the outbound clients to other addresses than the URLs name ("registry.npmjs.org:443" to the
	// stub's "127.0.0.1:port"), app.Options.DialOverride; the egress policy still applies to the address connected to,
	// so the stack's allow list has to admit it.
	DialOverride map[string]string
	// Database adds options to the replica's database pools (app.Options.Database), such as the tracer of a
	// RequestTransactions counter.
	Database []postgres.Option
	// UI replaces the UI build the binary embeds (app.Options.UIAssets): two replicas with different trees stand for two
	// releases with different bundles (R-HA-020). Nil serves the committed placeholder page alone (placeholderUI), as the
	// pipeline's binaries do, also in a checkout that built the UI.
	UI fs.FS
	// Docs replaces the documentation site's files below /docs/_/ (app.Options.DocsAssets). Nil serves and publishes none of them
	// (Q-ARCH-1083): the pages render, without their stylesheet, script and screenshots' pictures.
	Docs fs.FS
	// BastionSwitches answers a Bastion registration's switches gui and docs by its name (app.Options.BastionSwitches), until a
	// registration stores a configuration of its own.
	BastionSwitches func(name string) iface.Switches
}

// placeholderUI is the UI tree of a binary built without the web build: the committed internal/webui/dist/index.html alone. A
// replica of the harness whose options name no UI serves it (Q-ARCH-582). A checkout that built the UI embeds its 375 files as
// well, and every replica published them into the installation's shared asset store before it turned ready, about 1.7 s per
// installation that the pipeline, which builds no UI, never paid.
var placeholderUI = sync.OnceValues(func() (fs.FS, error) {
	index, err := fs.ReadFile(dist.FS(), "index.html")
	if err != nil {
		return nil, fmt.Errorf("the committed placeholder page: %w", err)
	}
	return fstest.MapFS{"index.html": &fstest.MapFile{Data: index}}, nil
})

// noDocs is the documentation's files of a replica whose options name none (Q-ARCH-1083): publishing the embedded screenshots cost
// every installation 0.4 s locally and 1 to 1.5 s on a runner, for files no test but its own reads.
var noDocs fs.FS = fstest.MapFS{}

// Replica is one in-process replica started through app.New.
type Replica struct {
	Name string
	Role string
	App  *app.App
	Logs *SyncBuffer

	stack  *Stack
	cancel context.CancelFunc
	stop   sync.Once
	err    error
	// down is set once Stop began; fallback is what refused a request on the replica's share instead of Valkey's count, read
	// just before it stopped (fallbackRefused, Q-ARCH-1321).
	down     atomic.Bool
	fallback []string
}

// Start brings up one replica through app.New, waits until it has passed the
// start-up check (R-ARCH-024 step 10) and shuts it down gracefully when the test
// ends. The tail of its log is printed when the test failed.
func (s *Stack) Start(tb testing.TB, o ReplicaOptions) *Replica {
	tb.Helper()
	if o.Role == "" {
		o.Role = "web"
	}
	if o.Name == "" {
		tb.Fatal("a replica needs a name")
	}
	// The ops listener's address must differ from server.listen as written, so it
	// gets a free port of its own.
	environ := append(append([]string{}, s.base...), "QUADER_POD_NAME="+o.Name, "QUADER_SERVER_OPS_LISTEN="+FreeAddr(tb))
	pairRole := o.Pair
	if pairRole == "" {
		pairRole = o.Role
	}
	if p, ok := s.pairs[pairRole]; ok {
		// The pair of the replica's role (StackOptions.TLS, R-HA-063).
		environ = append(environ, `QUADER_SERVER_TLS_CERTIFICATES=[{"cert_file":`+strconv.Quote(p[0])+`,"key_file":`+strconv.Quote(p[1])+`}]`)
	}
	if o.Endpoints != "" {
		environ = append(environ, "QUADER_SERVER_ENDPOINTS="+o.Endpoints)
	}
	if o.Role == "worker" {
		// A worker calls the scanner while the image scanning is on (R-VULN-041) and must name it; nothing answers on this port, so
		// a call is put off with scanner_unavailable. The suite of the image scanning starts a scanner replica and names it in Env.
		// The role all leaves it empty: it builds no image scanner, and its job ends at once (Q-ARCH-563).
		environ = append(environ, "QUADER_VULNERABILITIES_IMAGES_SCANNER_URL=http://"+closedAddr)
	}
	environ = mergeTasks(tb, append(environ, o.Env...))
	if o.UI == nil {
		ui, err := placeholderUI()
		if err != nil {
			tb.Fatal(err)
		}
		o.UI = ui
	}
	if o.Docs == nil {
		o.Docs = noDocs
	}
	loaded, err := config.Load(config.Options{Environ: environ, Flags: map[string]string{"process.role": o.Role}, Command: config.CommandServe})
	if err != nil {
		tb.Fatalf("config: %v", err)
	}
	logs := &SyncBuffer{}
	a, err := app.New(app.Options{Loaded: loaded, Role: o.Role, Environ: environ, LogWriter: logs, Extra: o.Extra, Vuln: o.Vuln, Malware: o.Malware, Mirror: o.Mirror, DialOverride: o.DialOverride, Database: o.Database, UIAssets: o.UI, DocsAssets: o.Docs, BastionSwitches: o.BastionSwitches})
	if err != nil {
		tb.Fatalf("new %s: %v", o.Name, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &Replica{Name: o.Name, Role: o.Role, App: a, Logs: logs, stack: s, cancel: cancel}
	if err := a.Start(ctx); err != nil {
		cancel()
		tb.Fatalf("start %s: %v\n%s", o.Name, err, logs.String())
	}
	tb.Cleanup(func() {
		if err := r.Stop(); err != nil {
			tb.Errorf("stop %s: %v", o.Name, err)
		}
		if len(r.fallback) > 0 {
			tb.Errorf("%s refused requests on its share instead of Valkey's count (%s) on a stack without Valkey: a test of a cluster "+
				"limiter runs on a stack with Valkey and asserts its cluster mode (Stack.ExpectClusterLimiter); a test of the fallback "+
				"says so with StackOptions.LimiterFallback (Q-ARCH-1321)", o.Name, strings.Join(r.fallback, ", "))
		}
		if tb.Failed() {
			tb.Logf("log of %s:\n%s", o.Name, Tail(logs.String(), 40))
			if f := Failures(logs.String(), 20); f != "" {
				tb.Logf("errors and 5xx answers of %s:\n%s", o.Name, f)
			}
		}
	})
	select {
	case <-a.Started():
	case err := <-a.Failed():
		tb.Fatalf("%s failed to start: %v\n%s", o.Name, err, Tail(logs.String(), 40))
	case <-time.After(90 * time.Second):
		tb.Fatalf("%s did not start\n%s", o.Name, Tail(logs.String(), 40))
	}
	s.mu.Lock()
	s.reps = append(s.reps, r)
	s.mu.Unlock()
	return r
}

// Stop shuts the replica down with the full sequence of R-ARCH-024 and returns
// its error. It is idempotent, and the cleanup of the test calls it too.
func (r *Replica) Stop() error {
	r.stop.Do(func() {
		r.fallback = r.fallbackRefused()
		r.down.Store(true)
		r.cancel()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		r.err = r.App.Shutdown(ctx)
	})
	return r.err
}

// stopped reports whether Stop began.
func (r *Replica) stopped() bool { return r.down.Load() }

// Addr is the address of the listener of an endpoint ("default" or a configured
// name); empty if the replica serves none of that name (a worker serves none).
func (r *Replica) Addr(endpoint string) string { return r.App.EndpointAddr(endpoint) }

// OpsAddr is the address of the ops listener.
func (r *Replica) OpsAddr() string { return r.App.OpsAddr().String() }

// ScannerAddr is the address of the scanner's listener of a replica of the role scanner (R-ARCH-036); empty for every other.
func (r *Replica) ScannerAddr() string {
	if a := r.App.ScannerAddr(); a != nil {
		return a.String()
	}
	return ""
}

// Origin is the origin of a listener address of the replica's stack: https on a stack with TLS, http otherwise.
func (s *Stack) Origin(addr string) string {
	if s.tls {
		return "https://" + addr
	}
	return "http://" + addr
}

// client is the harness's client of the stack: Client, or one that verifies against the stack's CA on a stack with TLS. It reads
// no test: its TLS configuration was built when the stack was made.
func (s *Stack) client() *http.Client {
	if !s.tls {
		return Client
	}
	return &http.Client{
		Transport: &http.Transport{DisableKeepAlives: true, MaxIdleConnsPerHost: -1, TLSClientConfig: s.clientTLS},
		Timeout:   Client.Timeout,
	}
}

// Metrics reads the replica's /metrics.
func (r *Replica) Metrics(tb testing.TB) string {
	tb.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, r.stack.Origin(r.OpsAddr())+"/metrics", nil)
	if err != nil {
		tb.Fatal(err)
	}
	res, err := r.stack.client().Do(req)
	if err != nil {
		tb.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

// MetricValue returns the value of a series line of a metrics text, -1 if the
// series is absent.
func MetricValue(text, series string) float64 {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, series+" ") {
			v, _ := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(line, series)), 64)
			return v
		}
	}
	return -1
}

// Tail returns the last n lines of s.
func Tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// status5xx finds the status of a request line that answered 5xx.
var status5xx = regexp.MustCompile(`"status":5\d\d[,}]`)

// Failures returns what a failed test needs of a replica's JSON log beside its tail, which a busy replica fills with later lines:
// the first n lines of level ERROR, and the first n request lines that answered 5xx, each after the lines that carry its trace ID
// as trace_id or request_id (the line that logged the cause, at whatever level). Empty when the log has neither.
func Failures(log string, n int) string {
	lines := strings.Split(strings.TrimRight(log, "\n"), "\n")
	var errorLines []string
	traces := map[string]bool{}
	for _, l := range lines {
		if strings.Contains(l, `"level":"ERROR"`) && len(errorLines) < n {
			errorLines = append(errorLines, l)
		}
		if len(traces) < n && status5xx.MatchString(l) {
			if id := traceOf(l); id != "" {
				traces[id] = true
			}
		}
	}
	var b strings.Builder
	if len(errorLines) > 0 {
		b.WriteString("lines of level ERROR:\n" + strings.Join(errorLines, "\n") + "\n")
	}
	if len(traces) > 0 {
		b.WriteString("5xx answers with the lines of their trace IDs:\n")
		kept := 0
		for _, l := range lines {
			if kept < 4*n && traces[traceOf(l)] {
				b.WriteString(l + "\n")
				kept++
			}
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// traceOf is the trace ID a log line names: its trace_id, else its request_id; empty for a line that is no JSON object.
func traceOf(line string) string {
	if !strings.Contains(line, "trace_id") && !strings.Contains(line, "request_id") {
		return ""
	}
	var rec struct {
		TraceID   string `json:"trace_id"`
		RequestID string `json:"request_id"`
	}
	if json.Unmarshal([]byte(line), &rec) != nil {
		return ""
	}
	if rec.TraceID != "" {
		return rec.TraceID
	}
	return rec.RequestID
}

// Client is the HTTP client of the harness: no connection is reused, so every
// request is a new connection to the listener the test names and a replica that
// stops is noticed at once.
var Client = &http.Client{Transport: &http.Transport{DisableKeepAlives: true, MaxIdleConnsPerHost: -1}, Timeout: 30 * time.Second}

// Answer is one response, read.
type Answer struct {
	Status int
	Header http.Header
	Body   []byte
}

// JSON decodes the body as a JSON object.
func (a Answer) JSON(tb testing.TB) map[string]any {
	tb.Helper()
	var m map[string]any
	if err := json.Unmarshal(a.Body, &m); err != nil {
		tb.Fatalf("answer %d is not a JSON object: %v\n%s", a.Status, err, a.Body)
	}
	return m
}

// Code is the "code" member of a problem body.
func (a Answer) Code(tb testing.TB) string {
	tb.Helper()
	c, _ := a.JSON(tb)["code"].(string)
	return c
}

// Problem returns the problem body without its per-request members, so two
// answers compare equal when they say the same.
func (a Answer) Problem(tb testing.TB) string {
	tb.Helper()
	m := a.JSON(tb)
	delete(m, "requestId")
	delete(m, "instance")
	b, _ := json.Marshal(m)
	return string(b)
}

// DefaultHost is the Host of the default endpoint's base URL.
const DefaultHost = "quader.test"

// Do sends one request to the default endpoint of a replica, with the Host of
// its base URL and an optional bearer token. A JSON-marshalable body is sent as
// JSON, a []byte as it is; answers of the management API are validated against
// the document.
func (s *Stack) Do(r *Replica, method, path, token string, body any, hdr ...string) Answer {
	s.tb.Helper()
	return s.DoAt(r.Addr("default"), DefaultHost, method, path, token, body, hdr...)
}

// DoSetup is Do for a request that sets a test up and is not what the test asserts: an answer that the handler's bound cut
// (CutByBound) is asked again, up to three attempts in all. On a host at a load of 40 and more, a fresh replica's first request
// took longer than the stack's api.handler_timeout of 5 s (HandlerTimeoutEnv), most of it before the handler started, and the
// test failed in its setup (2026-12-16). A cut request may have done its work before the cut: cut is true for an answer of a later
// attempt, so that the caller can take a conflict with what the cut attempt left for done.
func (s *Stack) DoSetup(r *Replica, method, path, token string, body any) (a Answer, cut bool) {
	s.tb.Helper()
	for attempt := 1; ; attempt++ {
		a = s.Do(r, method, path, token, body)
		if attempt == 3 || !CutByBound(a) {
			return a, attempt > 1
		}
		s.tb.Logf("%s %s: the handler's bound cut attempt %d, asking again", method, path, attempt)
	}
}

// SetupDone reports whether a setup request of DoSetup did its work: a 2xx answer, or, for an answer of a later attempt, a 409 with
// code, the conflict with the state the cut attempt left.
func SetupDone(tb testing.TB, a Answer, cut bool, code string) bool {
	tb.Helper()
	return a.Status/100 == 2 || cut && a.Status == http.StatusConflict && a.Code(tb) == code
}

// CutByBound reports whether an answer is the handler's bound cutting a request off: 503 handler_timeout (R-API-017).
func CutByBound(a Answer) bool {
	return a.Status == http.StatusServiceUnavailable && bytes.Contains(a.Body, []byte(`"handler_timeout"`))
}

// DoAt is Do against an address and a Host, for a further endpoint.
func (s *Stack) DoAt(addr, host, method, path, token string, body any, hdr ...string) Answer {
	tb := s.tb
	tb.Helper()
	var rd io.Reader
	var raw []byte
	switch b := body.(type) {
	case nil:
	case []byte:
		raw = b
	case string:
		raw = []byte(b)
	default:
		var err error
		if raw, err = json.Marshal(b); err != nil {
			tb.Fatal(err)
		}
	}
	if raw != nil {
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, s.Origin(addr)+path, rd)
	if err != nil {
		tb.Fatal(err)
	}
	req.Host = host
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if raw != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	res, err := s.client().Do(req)
	if err != nil {
		tb.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	a := Answer{Status: res.StatusCode, Header: res.Header, Body: b}
	if strings.HasPrefix(path, "/api/v1/") && host == DefaultHost {
		check, _ := http.NewRequestWithContext(context.Background(), method, "http://"+DefaultHost+path, nil)
		if _, err := s.val.Check(check, a.Status, a.Header, a.Body); err != nil {
			tb.Errorf("response validation: %v\n%s", err, a.Body)
		}
	}
	return a
}

// Redirect sends a GET to the replica's default endpoint, with an optional bearer token, without following a redirect: the status and
// the Location of the answer.
func (s *Stack) Redirect(r *Replica, path, token string) (int, string) {
	s.tb.Helper()
	status, hdr := s.getOnce(r, path, token)
	return status, hdr.Get("Location")
}

// getOnce is a GET on the replica's default endpoint that follows no redirect: the status and the headers, the body read and closed.
func (s *Stack) getOnce(r *Replica, path, token string) (int, http.Header) {
	tb := s.tb
	tb.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, s.Origin(r.Addr("default"))+path, nil)
	if err != nil {
		tb.Fatal(err)
	}
	req.Host = DefaultHost
	req.Header.Set("Accept-Language", "en")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	c := *s.client()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := c.Do(req)
	if err != nil {
		tb.Fatalf("GET %s: %v", path, err)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	return res.StatusCode, res.Header
}

// OpenPage follows a link a protocol answer hands a person to a screen of the web interface (endpoints.md R-EP-005, Q-EP-111) on the
// replica's default endpoint, as a browser would: the link must name the default endpoint's host and lie below /ui/, its route
// redirects to the reader's locale, and the page there answers 200 with an HTML document. It fails the test otherwise and returns the
// path the page answered at.
func (s *Stack) OpenPage(r *Replica, link string) string {
	tb := s.tb
	tb.Helper()
	u, err := url.Parse(link)
	if err != nil || u.Host != DefaultHost || !strings.HasPrefix(u.Path, "/ui/") {
		tb.Fatalf("the link %q is no page of the web interface on %s", link, DefaultHost)
	}
	status, hdr := s.getOnce(r, u.RequestURI(), "")
	at := hdr.Get("Location")
	if status != http.StatusFound || !strings.HasPrefix(at, "/ui/en/") {
		tb.Fatalf("GET %s: %d to %q, want 302 to the page below /ui/en/", u.RequestURI(), status, at)
	}
	if status, hdr := s.getOnce(r, at, ""); status != http.StatusOK || !strings.HasPrefix(hdr.Get("Content-Type"), "text/html") {
		tb.Fatalf("GET %s: %d %s, want the web interface's page", at, status, hdr.Get("Content-Type"))
	}
	return at
}
