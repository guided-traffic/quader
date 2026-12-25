//go:build e2e

package e2e

// The harness of the M1 tests (E1.1 to E1.14, files e1_*_test.go): an HTTP client for the management API and
// the raw transfer through the edge, the bootstrap of an administrator the way a fresh installation does it
// (docs/developer/identity.md "Bootstrap commands"), the browser login against the test IdP, port-forwards
// for the checks that need a client address of their own, and the Valkey outage of deploy/dev.

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/e2e/ctlretry"
	"github.com/guided-traffic/quader/test/e2e/rotationwait"
)

// ── profile ──────────────────────────────────────────────────────────────────

var (
	profileMu sync.Mutex
	// startProfile is the profile the cluster is in when the suite starts: the one QUADER_E2E_PROFILE names (the QUADER_PROFILE of
	// make dev-up), else default. A leg whose tests all run in the scatter profile brings its cluster up in it and does not switch.
	startProfile   = cmp.Or(os.Getenv("QUADER_E2E_PROFILE"), "default")
	currentProfile = startProfile // what the suite last switched the cluster to
	// mirrorPoolOn is whether the release carries the worker pool of the mirror tests (mirrorPoolValues): every up.sh run installs the
	// release from the profile and its environment alone, so it is on exactly when the last run was given the pool.
	mirrorPoolOn bool
)

// recordProfile notes what an up.sh run with the profile and the environment left the cluster in.
func recordProfile(profile string, env []string) {
	profileMu.Lock()
	defer profileMu.Unlock()
	currentProfile = profile
	mirrorPoolOn = slices.ContainsFunc(env, func(e string) bool { return strings.Contains(e, mirrorPoolValues) })
}

// runUp runs deploy/dev/up.sh with the profile; the cluster name and the ports come from the environment, as
// make dev-up got them.
func runUp(profile string, env ...string) error {
	dev := os.Getenv("QUADER_E2E_DEV_DIR")
	if dev == "" {
		return fmt.Errorf("QUADER_E2E_DEV_DIR is not set; run the suite through deploy/dev/e2e.sh")
	}
	cmd := exec.Command(filepath.Join(dev, "up.sh"))
	cmd.Dir = cfg.repo
	cmd.Env = append(append(os.Environ(), "QUADER_PROFILE="+profile), env...)
	out, err := cmd.CombinedOutput()
	_ = os.WriteFile(filepath.Join(cfg.out, "profile-"+profile+".log"), out, 0o644)
	if err != nil {
		return fmt.Errorf("up.sh with QUADER_PROFILE=%s: %w\n%s", profile, err, tail(string(out), 2000))
	}
	recordProfile(profile, env)
	return nil
}

func switchProfile(t testing.TB, profile string) {
	t.Helper()
	if err := runUp(profile); err != nil {
		t.Fatal(err)
	}
}

var (
	scatterOnce sync.Once
	scatterErr  error
)

// scatterProfile is the profile useScatter switches to: scatter, or the profile named by QUADER_E2E_SCATTER_PROFILE (the sets of the
// drain test of E5.9 name `drain`: the scatter profile with garbage collection without a grace period).
func scatterProfile() string {
	if p := os.Getenv("QUADER_E2E_SCATTER_PROFILE"); p != "" {
		return p
	}
	return "scatter"
}

// useScatter puts the cluster into the scatter profile (three api and three packages replicas, every request to another
// one) for the tests of E1.8 to E1.14 and waits for the six replicas; a cluster already in it (startProfile) is not installed
// again. It runs once per process; TestMain returns the cluster to the profile it started in at the end
// (QUADER_E2E_SCATTER_RETURN=0 keeps it).
func useScatter(t testing.TB) {
	t.Helper()
	scatterOnce.Do(func() {
		profileMu.Lock()
		in := currentProfile == scatterProfile() && !mirrorPoolOn
		profileMu.Unlock()
		if !in {
			if err := runUp(scatterProfile()); err != nil {
				scatterErr = err
				return
			}
		}
		deadline := time.Now().Add(4 * time.Minute)
		for time.Now().Before(deadline) {
			if len(readyAPIPods(t)) == 3 && len(livePods(t, selAPI)) == 3 && len(readyPackagesPods(t)) == 3 && len(livePods(t, selPackages)) == 3 {
				return
			}
			time.Sleep(2 * time.Second)
		}
		scatterErr = fmt.Errorf("three ready api and three ready packages pods did not appear in the scatter profile")
	})
	if scatterErr != nil {
		t.Fatal(scatterErr)
	}
}

// restoreProfile is TestMain's last step.
func restoreProfile() {
	profileMu.Lock()
	cur, pool := currentProfile, mirrorPoolOn
	profileMu.Unlock()
	// QUADER_E2E_BASTION_KEEP=1 leaves the Bastions installed, and with them the profile their main installation needs
	if (cur != startProfile || pool) && os.Getenv("QUADER_E2E_SCATTER_RETURN") != "0" && (cur != "bastion" || !keepBastions()) {
		if err := runUp(startProfile); err != nil {
			fmt.Fprintln(os.Stderr, "e2e: returning to the profile "+startProfile+":", err)
		}
	}
}

// ── clients ──────────────────────────────────────────────────────────────────

var (
	caPoolOnce sync.Once
	caPoolVal  *x509.CertPool
)

func caPool(t testing.TB) *x509.CertPool {
	t.Helper()
	caPoolOnce.Do(func() {
		pem, err := os.ReadFile(cfg.caFile)
		if err != nil {
			return
		}
		caPoolVal = x509.NewCertPool()
		caPoolVal.AppendCertsFromPEM(pem)
	})
	if caPoolVal == nil {
		t.Fatalf("QUADER_E2E_CA_FILE %q is not readable: the M1 tests need the dev CA", cfg.caFile)
	}
	return caPoolVal
}

func edgePort(t testing.TB) string {
	t.Helper()
	u, err := url.Parse(cfg.edgeURL)
	if err != nil || u.Port() == "" {
		t.Fatalf("QUADER_E2E_EDGE_URL %q has no port", cfg.edgeURL)
	}
	return u.Port()
}

// route says where a connection to a name goes: the edge's published port for every name the edge serves
// (localhost, packages.quader.localhost), the port-forward for the test IdP's Service name, and the table's
// entry for a name that a test pinned (a single pod, a forward).
type route struct {
	mu   sync.Mutex
	pins map[string]string
	rr   []string
	next int
}

func (r *route) dial(t testing.TB) func(ctx context.Context, network, addr string) (net.Conn, error) {
	var d net.Dialer
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, _ := net.SplitHostPort(addr)
		r.mu.Lock()
		target, ok := r.pins[host]
		if !ok && len(r.rr) > 0 && !strings.HasPrefix(host, "quader-keycloak.") {
			target = r.rr[r.next%len(r.rr)]
			r.next++
			ok = true
		}
		r.mu.Unlock()
		switch {
		case ok:
			addr = target
		case strings.HasPrefix(host, "quader-keycloak."):
			addr = keycloakAddr(t)
		default:
			addr = net.JoinHostPort("127.0.0.1", edgePort(t))
		}
		return dialForward(ctx, &d, network, addr)
	}
}

// api is an HTTP client of the edge. It sends a new connection per request, so the scatter profile's round robin
// shows in X-Quader-Replica. Credentials: Bearer token, or the session cookie of its jar with the CSRF header.
type api struct {
	t     testing.TB
	c     *http.Client
	rt    *route
	base  string // https://localhost:<edge port>, the default endpoint
	token string
	csrf  string
	// minEpoch, when set, is sent as Quader-Authz-Min-Epoch on every request that names no value itself (R-AUTHZ-032): the
	// client sees the grant changes its suite made, on whichever replica answers.
	minEpoch string
	// writes guards the write class of the token (withWriteBudget); nil guards nothing
	writes *writeBudget
	// paced makes the client wait out the write class of its token (withPacedWrites): a 429 of the class `write` of R-API-016
	// (its RateLimit-Policy names it) for a request whose body can be sent again is sent again after its Retry-After, a few times.
	// Every other 429 is returned. Never set on a client whose test asserts the write class's 429.
	paced bool
}

// withPacedWrites returns a copy of the client that waits out the write class of its token instead of meeting its 429: an
// environment's setup sends its writes as fast as the host runs, and on an idle host of many cores the setup of the set vuln
// sent more than the burst of the write class (R-API-016: 50, then 10 a second) and met a 429 that no test was about
// (`create service account e2e-nuget: 429 rate_limited`, 2026-11-20). adminAPI's client is paced: the shared administrator
// token's write class is the whole set's, and no test asserts its 429 (the tests of the class use tokens of their own, E1.8).
func (a *api) withPacedWrites() *api {
	b := *a
	b.paced = true
	return &b
}

// writeBudget is the guard of a test that spends the write class of its token (R-API-016, Q-AUTH-188). It counts the
// writes the client sends and fails the one that would exceed the class's budget q, which it reads from the member
// "write" of the RateLimit-Policy field of the answers (the smallest q seen: with Valkey stopped a replica names its
// share). It counts every write of the token, not those of one window of w seconds: a test that stays within one
// window's budget meets no 429 of the class at any pace, while one that spreads more writes over several windows
// depends on a pace sized right for every one of them.
type writeBudget struct {
	mu     sync.Mutex
	sent   int
	limit  int    // q of the class; 0 until an answer named it
	window string // w of the class, for the message
}

// take counts one write and refuses it when it is more than the budget admits.
func (b *writeBudget) take(method, path string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sent++
	if b.limit > 0 && b.sent > b.limit {
		return fmt.Errorf("write %d of this token (%s %s) exceeds the budget of the write class, %d per %s s (RateLimit-Policy, R-API-016): "+
			"whether a window refuses it depends on the runner's pace; give the case a token of its own (Q-AUTH-188)", b.sent, method, path, b.limit, b.window)
	}
	return nil
}

// learn reads q and w of the write class from an answer's RateLimit-Policy members (`"write";q=50;w=5`).
func (b *writeBudget) learn(h http.Header) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, v := range h.Values("RateLimit-Policy") {
		for member := range strings.SplitSeq(v, ",") {
			params := strings.Split(strings.TrimSpace(member), ";")
			if params[0] != `"write"` {
				continue
			}
			for _, p := range params[1:] {
				name, val, _ := strings.Cut(strings.TrimSpace(p), "=")
				switch name {
				case "q":
					if q, err := strconv.Atoi(val); err == nil && q > 0 && (b.limit == 0 || q < b.limit) {
						b.limit = q
					}
				case "w":
					b.window = val
				}
			}
		}
	}
}

type apiOption func(*api)

// withJar gives the client cookies, a browser.
func withJar() apiOption {
	return func(a *api) { a.c.Jar, _ = cookiejar.New(nil) }
}

// withRoute makes the client dial the way another client does, round robin position included.
func withRoute(r *route) apiOption { return func(a *api) { a.rt = r } }

// withRoundRobin sends the requests for localhost to the listed host:port addresses in turn (pod port-forwards).
func withRoundRobin(addrs ...string) apiOption {
	return func(a *api) { a.rt.rr = addrs }
}

func newAPI(t testing.TB, opts ...apiOption) *api {
	t.Helper()
	rt := &route{pins: map[string]string{}}
	a := &api{t: t, rt: rt, base: strings.TrimRight(cfg.edgeURL, "/")}
	a.c = &http.Client{
		Timeout: 3 * time.Minute,
		// A redirect is an answer under test (login, logout, an exposure 404 never is one): follow none.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		// the route is looked up per connection: an option may replace it (withRoute) and copies of the client
		// (withToken) share it, so a round robin goes on where the original stopped
		Transport: quietTLSTransport(func(ctx context.Context, network, addr string) (net.Conn, error) {
			return a.rt.dial(t)(ctx, network, addr)
		}, &tls.Config{RootCAs: caPool(t), MinVersion: tls.VersionTLS12}),
	}
	for _, o := range opts {
		o(a)
	}
	return a
}

// withToken returns a copy of the client that presents the token (no cookies). Another token is another bucket of
// the rate limits, so the copy has no write guard.
func (a *api) withToken(tok string) *api {
	b := *a
	b.token = tok
	b.csrf = ""
	b.writes = nil
	b.c = &http.Client{Timeout: a.c.Timeout, CheckRedirect: a.c.CheckRedirect, Transport: a.c.Transport}
	return &b
}

// as returns a copy of the client that fails t, the test that uses it, instead of the test it was built for.
func (a *api) as(t testing.TB) *api {
	b := *a
	b.t = t
	return &b
}

// withWriteBudget returns a copy of the client whose writes the guard of writeBudget counts; the guard fails t. Give
// it a client whose token no other client uses, or the count misses the other's writes.
func (a *api) withWriteBudget(t testing.TB) *api {
	b := *a
	b.t = t
	b.writes = &writeBudget{}
	return &b
}

type reply struct {
	Status int
	Header http.Header
	Body   []byte
	Dur    time.Duration
}

func (r reply) Replica() string { return r.Header.Get("X-Quader-Replica") }

func (r reply) String() string {
	b := r.Body
	if len(b) > 400 {
		b = b[:400]
	}
	return fmt.Sprintf("%d %s", r.Status, strings.TrimSpace(string(b)))
}

// Code is the code member of a problem+json body ("" when the body is no problem).
func (r reply) Code() string {
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(r.Body, &p)
	return p.Code
}

// FieldCode is the code of the first entry of errors[]: a 422 carries the convention
// code validation_failed at the top and the resource's own code per field (R-API-009,
// Q-API-136).
func (r reply) FieldCode() string {
	var p struct {
		Errors []struct {
			Code string `json:"code"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(r.Body, &p)
	if len(p.Errors) == 0 {
		return ""
	}
	return p.Errors[0].Code
}

// FieldReason is the reason of the first field error, the rule an invalid_value breaks.
func (r reply) FieldReason() string {
	var p struct {
		Errors []struct {
			Reason string `json:"reason"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(r.Body, &p)
	if len(p.Errors) == 0 {
		return ""
	}
	return p.Errors[0].Reason
}

func (r reply) JSON(t testing.TB, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("the body is no JSON of the expected shape (%v): %s", err, r)
	}
}

// want fails the test unless the status is one of the given.
func (r reply) want(t testing.TB, what string, statuses ...int) reply {
	t.Helper()
	for _, s := range statuses {
		if r.Status == s {
			return r
		}
	}
	t.Fatalf("%s: %s, want %v", what, r, statuses)
	return r
}

func unsafeMethod(m string) bool {
	return m == http.MethodPost || m == http.MethodPut || m == http.MethodPatch || m == http.MethodDelete
}

// send performs a request; body is nil, []byte, string, io.Reader or a value that is sent as JSON. h holds
// header name and value pairs. A path starting with https:// is used as it is.
// A write of a repository's configuration that the server answers 409 shadowing_unconfirmed is sent once
// more with the answer's confirmation (R-REPO-048, Q-REPO-502): a test that sets up a virtual repository over a local repository
// holding names beside a remote one means that shadowing, as a person confirms the dialog. Nothing in the suite tests the refusal
// itself; the integration area virtual does. A first publish the shadowing check could not decide is sent again (sendDecided).
func (a *api) send(method, path string, body any, h ...string) (reply, error) {
	r, err := a.sendDecided(method, path, body, h...)
	if err != nil || r.Status != http.StatusConflict || !strings.Contains(path, "/repositories") {
		return r, err
	}
	if _, stream := body.(io.Reader); stream {
		return r, err
	}
	var p struct {
		Code         string `json:"code"`
		Confirmation string `json:"confirmation"`
	}
	if json.Unmarshal(r.Body, &p) != nil || p.Code != "shadowing_unconfirmed" || p.Confirmation == "" {
		return r, err
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	a.t.Logf("%s %s: confirming the shadowing the change makes", method, path)
	return a.sendPaced(method, path+sep+"confirmShadowing="+url.QueryEscape(p.Confirmation), body, h...)
}

// shadowRetries is how often sendDecided sends a write again: npm's fetch layer retries a 503 twice (fetch-retries 2), and the
// npm client tests publish through it.
const shadowRetries = 2

// sendDecided is sendPaced for a first publish that the server answers 503 shadow_check_unavailable (R-REPO-048): nothing was
// stored, and a later attempt is decided once the upstream answers or the replica holds a virtual repository's new members. The write
// is sent again after the answer's Retry-After, at most 10 s, twice at most, as npm retries it; a streamed body is sent once.
func (a *api) sendDecided(method, path string, body any, h ...string) (reply, error) {
	_, stream := body.(io.Reader)
	for attempt := 0; ; attempt++ {
		r, err := a.sendPaced(method, path, body, h...)
		if err != nil || stream || attempt == shadowRetries || r.Status != http.StatusServiceUnavailable || r.Code() != "shadow_check_unavailable" {
			return r, err
		}
		wait, _ := strconv.Atoi(r.Header.Get("Retry-After"))
		wait = min(max(wait, 1), 10)
		a.t.Logf("%s %s: the shadowing check could not decide (503 shadow_check_unavailable), sent again in %d s", method, path, wait)
		time.Sleep(time.Duration(wait) * time.Second)
	}
}

func (a *api) sendPaced(method, path string, body any, h ...string) (reply, error) {
	if !a.paced {
		return a.sendOnce(method, path, body, h...)
	}
	if _, stream := body.(io.Reader); stream {
		return a.sendOnce(method, path, body, h...)
	}
	for attempt := 0; ; attempt++ {
		r, err := a.sendOnce(method, path, body, h...)
		if err != nil || r.Status != http.StatusTooManyRequests || attempt == 5 || !writeClassRefusal(r.Header) {
			return r, err
		}
		wait, _ := strconv.Atoi(r.Header.Get("Retry-After"))
		time.Sleep(time.Duration(min(max(wait, 1), 10)) * time.Second)
	}
}

// writeClassRefusal says whether a 429 is the write class's of R-API-016: its RateLimit-Policy names the member "write".
func writeClassRefusal(h http.Header) bool {
	for _, v := range h.Values("RateLimit-Policy") {
		for member := range strings.SplitSeq(v, ",") {
			if strings.HasPrefix(strings.TrimSpace(member), `"write";`) {
				return true
			}
		}
	}
	return false
}

func (a *api) sendOnce(method, path string, body any, h ...string) (reply, error) {
	var rd io.Reader
	ctype := ""
	switch b := body.(type) {
	case nil:
	case []byte:
		rd = bytes.NewReader(b)
	case string:
		rd = strings.NewReader(b)
	case io.Reader:
		rd = b
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			return reply{}, err
		}
		rd, ctype = bytes.NewReader(raw), "application/json"
	}
	target := path
	if !strings.HasPrefix(path, "https://") {
		target = a.base + path
	}
	req, err := http.NewRequestWithContext(context.Background(), method, target, rd)
	if err != nil {
		return reply{}, err
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	if a.csrf != "" && unsafeMethod(method) {
		req.Header.Set("X-CSRF-Token", a.csrf)
	}
	if unsafeMethod(method) && (a.c.Jar != nil) {
		req.Header.Set("Origin", a.base)
	}
	if a.minEpoch != "" {
		req.Header.Set("Quader-Authz-Min-Epoch", a.minEpoch)
	}
	for i := 0; i+1 < len(h); i += 2 {
		if strings.EqualFold(h[i], "Host") {
			req.Host = h[i+1]
			continue
		}
		req.Header.Set(h[i], h[i+1])
	}
	if a.writes != nil && unsafeMethod(method) {
		if err := a.writes.take(method, path); err != nil {
			return reply{}, err
		}
	}
	start := time.Now()
	resp, err := a.c.Do(req)
	if err != nil {
		return reply{}, err
	}
	defer resp.Body.Close()
	if a.writes != nil {
		a.writes.learn(resp.Header)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return reply{}, err
	}
	return reply{Status: resp.StatusCode, Header: resp.Header, Body: raw, Dur: time.Since(start)}, nil
}

func (a *api) do(method, path string, body any, h ...string) reply {
	a.t.Helper()
	r, err := a.send(method, path, body, h...)
	if err != nil {
		a.t.Fatalf("%s %s: %v", method, path, err)
	}
	return r
}

func (a *api) get(path string, h ...string) reply {
	a.t.Helper()
	return a.do(http.MethodGet, path, nil, h...)
}

// getOverForward is get for a request of a setup through a client whose every connection goes to one supervised
// port-forward (apiAtPod): a transport error renews the forward and repeats the request, twice at most, each repeat
// logged (overForward). A GET is safe to repeat; an HTTP status is an answer and is returned as get returns it. A
// client of the edge or of several forwards has no one forward to renew and sends once, as get does.
func (a *api) getOverForward(path string, h ...string) reply {
	a.t.Helper()
	return a.safeOverForward(http.MethodGet, path, h...)
}

// safeOverForward is getOverForward for any request that is safe to repeat (GET, HEAD, a conditional or a Range GET): the
// checks of a refusal through one replica's forward (wantRefused) send their requests this way, so a broken forward is
// renewed and the request repeated instead of failing the test on a transport error that never reached quader.
func (a *api) safeOverForward(method, path string, h ...string) reply {
	a.t.Helper()
	if method != http.MethodGet && method != http.MethodHead {
		a.t.Fatalf("%s %s: only GET and HEAD are repeated over a forward", method, path)
	}
	f := a.forward()
	if f == nil {
		return a.do(method, path, nil, h...)
	}
	var r reply
	err := overForward(a.t, f, method+" "+path, func() error {
		var err error
		r, err = a.send(method, path, nil, h...)
		return err
	})
	if err != nil {
		a.t.Fatalf("%s %s: %v", method, path, err)
	}
	return r
}

// writeOverForward is the write counterpart of safeOverForward, for a write that is idempotent: a PATCH with a JSON merge
// patch (R-API-013) or a PUT, which set a state and leave the same state when sent twice. A transport error before a
// response renews the forward and repeats the write, twice at most, each repeat logged (overForward). The first attempt
// may have reached quader before the connection broke, so after any repeat the helper reads the resource over the forward
// and requires that it shows state (the members the write set, in the shape of a merge patch, ctlretry.StateShown): a
// repeat answered 412 because the first attempt changed the ETag is accepted when the state is shown, and the resource
// read back is returned as the answer; any other status of a repeat is left to the caller, and a 2xx whose resource does
// not show the state fails here. A write that is not idempotent (POST, DELETE, a counter, an append) is never passed:
// the method is checked, and the caller decides for its own whether a repeat is safe. A client of the edge or of several
// forwards has no one forward to renew and sends once, as `do` does. The body is sent again for each attempt, so it must
// not be a reader.
func (a *api) writeOverForward(method, path string, body any, state map[string]any, h ...string) reply {
	a.t.Helper()
	if method != http.MethodPatch && method != http.MethodPut {
		a.t.Fatalf("%s %s: only PATCH and PUT are repeated over a forward", method, path)
	}
	if _, ok := body.(io.Reader); ok {
		a.t.Fatalf("%s %s: a body that is read once cannot be sent again", method, path)
	}
	f := a.forward()
	if f == nil {
		return a.do(method, path, body, h...)
	}
	attempts := 0
	var r reply
	err := overForward(a.t, f, method+" "+path, func() error {
		attempts++
		var err error
		r, err = a.send(method, path, body, h...)
		return err
	})
	if err != nil {
		a.t.Fatalf("%s %s: %v", method, path, err)
	}
	if attempts == 1 || (r.Status/100 != 2 && r.Status != http.StatusPreconditionFailed) {
		return r
	}
	cur := a.getOverForward(path)
	if cur.Status != http.StatusOK {
		a.t.Fatalf("%s %s: repeated after a transport error and answered %s; reading the resource back: %s", method, path, r, cur)
	}
	if err := ctlretry.StateShown(cur.Body, state); err != nil {
		a.t.Fatalf("%s %s: repeated after a transport error and answered %s; the resource does not show the state the write sets (%v): %s", method, path, r, err, cur)
	}
	if r.Status == http.StatusPreconditionFailed {
		a.t.Logf("%s %s: the repeat was answered 412 because the first attempt had been applied; the state is shown, taking the resource read back as the answer", method, path)
		return cur
	}
	return r
}

// forward is the supervised forward every connection of the client goes to, or nil when the client dials the edge,
// several forwards in turn or a pinned name.
func (a *api) forward() *forward {
	a.rt.mu.Lock()
	defer a.rt.mu.Unlock()
	if len(a.rt.rr) != 1 || len(a.rt.pins) != 0 {
		return nil
	}
	return forwardAt(a.rt.rr[0])
}

// cookie returns a cookie of the jar for the default endpoint.
func (a *api) cookie(name string) string {
	if a.c.Jar == nil {
		return ""
	}
	u, _ := url.Parse(a.base)
	for _, c := range a.c.Jar.Cookies(u) {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

// syncCSRF takes the CSRF token the UI would read from its cookie.
func (a *api) syncCSRF() { a.csrf = a.cookie("__Host-qdr_csrf") }

// ── bootstrap ────────────────────────────────────────────────────────────────

// quaderAdmin runs `quader admin …` in a worker pod, as the bootstrap of a fresh installation does. stdout is
// returned; stderr (the JSON log lines of the command) is only logged on failure.
func quaderAdmin(t testing.TB, stdin string, args ...string) (string, error) {
	t.Helper()
	full := append([]string{"--context", cfg.kubeContext, "-n", cfg.namespace, "exec", "-i", "deploy/quader-worker", "--", "quader", "admin"}, args...)
	cmd := exec.Command("kubectl", full...)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("quader admin %s: %w: %s", strings.Join(args, " "), err, tail(errb.String(), 600))
	}
	return strings.TrimSpace(out.String()), nil
}

var (
	adminOnce sync.Once
	adminTok  string
	adminErr  error
)

// adminToken is the token of the service account `e2e-admin`, created with `quader admin service-account create
// --admin` and `quader admin token create` the way a fresh installation is bootstrapped. The account is kept
// between runs; every run mints a new token (24 h).
func adminToken(t testing.TB) string {
	t.Helper()
	adminOnce.Do(func() {
		if _, err := quaderAdmin(t, "", "service-account", "create", "e2e-admin", "--description", "end-to-end tests", "--admin"); err != nil && !strings.Contains(err.Error(), "exist") {
			adminErr = err
			return
		}
		// --replace: the account is kept between runs and its technical token admin-cli may hold the live secret of the run
		// before (a second set on the same cluster, a restored database), which nothing uses any more.
		adminTok, adminErr = quaderAdmin(t, `{"inherit":true,"admin":true}`, "token", "create", "--service-account", "e2e-admin", "--replace", "--ttl", "24h", "--scope-file", "/dev/stdin")
		if adminErr != nil {
			return
		}
		a := newAPI(t).withToken(adminTok)
		// The command binds the role in PostgreSQL; every replica learns of it through the change log
		// within R-AUTHZ-028's bound. /api/v1/authz/me is of the api family, so wait until the binding is
		// in force on every api replica, as an administrator who read the command's result would: the edge
		// balances per connection, so a count of answers does not show that each replica
		// answered; the replicas are told apart by X-Quader-Replica. Right after a profile switch the edge still
		// serves a terminating pod of the old rollout beside the new ones, so a count of replicas is not the test
		// (drain-load-c of 2026-11-29: three answering replicas held the binding, a fourth that had started 13 s
		// before did not yet and refused the next write): a round passes only when no answer lacked the binding and
		// every ready api pod gave one.
		replicas, _ := strconv.Atoi(strings.TrimSpace(kn(t, "get", "deployment", "quader-api", "-o", "jsonpath={.spec.replicas}")))
		deadline := time.Now().Add(15 * time.Second)
		for {
			inForce, lacking := map[string]bool{}, map[string]bool{}
			for range 4 * max(replicas, 1) {
				var me struct {
					Capabilities []string `json:"capabilities"`
				}
				r := a.get("/api/v1/authz/me")
				if r.Status == 200 && json.Unmarshal(r.Body, &me) == nil && slices.Contains(me.Capabilities, "projects:write") {
					inForce[r.Replica()] = true
				} else {
					lacking[r.Replica()] = true
				}
			}
			ready := readyAPIPods(t)
			missing := slices.DeleteFunc(slices.Clone(ready), func(p string) bool { return inForce[p] })
			if len(lacking) == 0 && len(missing) == 0 && len(inForce) >= max(replicas, 1) {
				break
			}
			if time.Now().After(deadline) {
				adminErr = fmt.Errorf("the admin binding of e2e-admin is not in force on every api replica after 15 s: held by %v, lacking on %v, no answer from the ready pods %v", sortedKeys(inForce), sortedKeys(lacking), missing)
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
		// Tokens of earlier runs would reach the account's limit of active tokens: revoke them.
		var cur struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(a.get("/api/v1/tokens/current").Body, &cur)
		var l struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		if r := a.get("/api/v1/tokens?owner=sa:e2e-admin&state=active&limit=500"); r.Status == 200 && json.Unmarshal(r.Body, &l) == nil {
			for _, it := range l.Items {
				if it.ID != cur.ID {
					a.do(http.MethodDelete, "/api/v1/tokens/"+it.ID, nil)
				}
			}
		}
	})
	if adminErr != nil {
		t.Fatalf("bootstrap administrator: %v", adminErr)
	}
	return adminTok
}

// e2eProject is the project every repository of the suite lives in (R-AUTHZ-026, Q-AUTHZ-206): the suite creates it once
// (ensureE2EProject) and addresses its repositories as /api/<format>/e2e/<key>/, /files/e2e/<key>/ and
// /api/v1/projects/e2e/repositories/<key>.
const e2eProject = "e2e"

// The address prefixes of the repositories of e2eProject; a repository key follows.
const (
	npmBase    = "/api/npm/" + e2eProject + "/"
	nugetBase  = "/api/nuget/" + e2eProject + "/"
	filesBase  = "/files/" + e2eProject + "/"
	reposBase  = "/api/v1/projects/" + e2eProject + "/repositories/"
	reposRoute = "/api/v1/projects/" + e2eProject + "/repositories"
)

// qn is the qualified name <projectKey>/<repoKey> of a repository of e2eProject: the form of policy and scope selectors, of
// the exposure rule's repository, of the findings filter and of the authorization check.
func qn(key string) string { return e2eProject + "/" + key }

// repoRef is the qualified name <projectKey>/<repoKey> of a repository reference: a bare key is a repository of e2eProject, a
// reference with a "/" (a repository of a partner project) is kept.
func repoRef(ref string) string {
	if strings.Contains(ref, "/") {
		return ref
	}
	return qn(ref)
}

// npmAddr, nugetAddr and filesAddr are the address of a repository reference without the trailing slash.
func npmAddr(ref string) string   { return "/api/npm/" + repoRef(ref) }
func nugetAddr(ref string) string { return "/api/nuget/" + repoRef(ref) }
func filesAddr(ref string) string { return "/files/" + repoRef(ref) }

// repoAPI is the management path /api/v1/projects/<projectKey>/repositories/<repoKey> of a repository reference.
func repoAPI(ref string) string {
	project, key, _ := strings.Cut(repoRef(ref), "/")
	return "/api/v1/projects/" + project + "/repositories/" + key
}

var (
	projectMu    sync.Mutex
	projectMade  bool
	projectEpoch string // Quader-Authz-Epoch of the creation of e2eProject; empty when the project existed already
)

// ensureE2EProject creates the project e2eProject unless it exists; it is idempotent over runs.
func ensureE2EProject(t testing.TB, adm *api) {
	t.Helper()
	projectMu.Lock()
	defer projectMu.Unlock()
	if projectMade {
		return
	}
	r := adm.do(http.MethodPost, "/api/v1/projects", map[string]any{"key": e2eProject, "displayName": "End-to-end tests"}).
		want(t, "create the project "+e2eProject, 201, 409)
	projectEpoch = r.Header.Get("Quader-Authz-Epoch")
	projectMade = true
}

// adminAPI is a client with the bootstrap administrator's token; the project of the suite exists when it returns, and the
// client asks every replica for a grant index at least as new as the project's creation (Quader-Authz-Min-Epoch, R-AUTHZ-032),
// so that the project's lists (R-REPO-012) do not answer 404 on a replica that has not built the index yet.
func adminAPI(t testing.TB) *api {
	t.Helper()
	a := newAPI(t).withToken(adminToken(t)).withPacedWrites()
	ensureE2EProject(t, a)
	projectMu.Lock()
	a.minEpoch = projectEpoch
	projectMu.Unlock()
	return a
}

// ensureRepo creates a repository of the key in e2eProject when it does not exist.
func ensureRepo(t testing.TB, adm *api, key string) {
	t.Helper()
	r := adm.do(http.MethodPost, reposRoute, map[string]string{"key": key, "class": "local", "format": "generic"})
	r.want(t, "create repository "+key, 201, 409)
}

// ensureSA creates a service account and returns nothing; an existing one is fine.
func ensureSA(t testing.TB, adm *api, name string) {
	t.Helper()
	adm.do(http.MethodPost, "/api/v1/service-accounts", map[string]string{"name": name, "description": "end-to-end tests"}).want(t, "create service account "+name, 201, 409)
}

// qualifyAll names the bare keys and key patterns of repository selectors in e2eProject: an instance-wide policy selects by
// <projectGlob>/<keyGlob> (R-AUTHZ-004); a selector that has a "/" or starts with "@" is kept.
func qualifyAll(repos []string) []string {
	out := make([]string, len(repos))
	for i, r := range repos {
		if strings.Contains(r, "/") || strings.HasPrefix(r, "@") {
			out[i] = r
		} else {
			out[i] = qn(r)
		}
	}
	return out
}

// ensurePolicy writes an instance-wide policy (create or replace) over repositories of e2eProject, named by their bare keys.
func ensurePolicy(t testing.TB, adm *api, name string, repos []string, entries ...[2]any) {
	t.Helper()
	var es []map[string]any
	for _, e := range entries {
		es = append(es, map[string]any{"principal": e[0], "actions": e[1]})
	}
	body := map[string]any{"name": name, "description": "end-to-end tests", "resources": map[string]any{"repositories": qualifyAll(repos)}, "entries": es}
	r := adm.do(http.MethodPost, "/api/v1/permission-policies", body)
	// A policy that names a repository changes its version when the repository's deletion finishes (R-AUTHZ-028), which a deletion job
	// does after the request that started it has answered. A 412 is the answer to a write on a version that moved since it was read
	// (R-API-012): read it again and write again, as the answer says, a few times.
	for attempt := 0; r.Status == 409 || (r.Status == 412 && attempt < 5); attempt++ {
		g := adm.get("/api/v1/permission-policies/"+name).want(t, "read policy "+name, 200)
		r = adm.do(http.MethodPut, "/api/v1/permission-policies/"+name, body, "If-Match", g.Header.Get("ETag"))
	}
	r.want(t, "write policy "+name, 200, 201)
}

type createdToken struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}

// technicalCreated is the answer of a technical token's create or new secret (R-AUTH-045): secretId is the token ID of the
// secret, the one /api/v1/tokens/{id} revokes.
type technicalCreated struct {
	SecretID string `json:"secretId"`
	Token    string `json:"token"`
}

// technicalSeq makes the names of the technical tokens a run creates unique beside the clock.
var technicalSeq struct {
	sync.Mutex
	n int
}

// technicalName is a name for a technical token no other run on the cluster has taken: e2e-<clock>-<n>.
func technicalName() string {
	technicalSeq.Lock()
	defer technicalSeq.Unlock()
	technicalSeq.n++
	return fmt.Sprintf("e2e-%x-%d", time.Now().UnixNano(), technicalSeq.n)
}

// pruneTechnical deletes the ended technical tokens of an account (base is its route), so that an account the suites use
// run after run stays below auth.tokens.max_technical_tokens_per_account, which counts ended ones until their retention.
func pruneTechnical(adm *api, base string) {
	r := adm.get(base + "/technical-tokens")
	if r.Status != http.StatusOK {
		return
	}
	var l struct {
		Items []struct {
			Name  string `json:"name"`
			State string `json:"state"`
		} `json:"items"`
	}
	if json.Unmarshal(r.Body, &l) != nil {
		return
	}
	for _, it := range l.Items {
		if it.State != "active" {
			adm.do(http.MethodDelete, base+"/technical-tokens/"+it.Name, nil)
		}
	}
}

// newSAToken mints a token of a service account through the management API: the first secret of a technical token of its own
// (R-AUTH-045). scope is the token scope document.
func newSAToken(t testing.TB, adm *api, sa string, ttl int, scope map[string]any) createdToken {
	t.Helper()
	base := "/api/v1/service-accounts/" + sa
	pruneTechnical(adm, base)
	r := adm.do(http.MethodPost, base+"/technical-tokens", map[string]any{"name": technicalName(), "description": "end-to-end test", "ttlSeconds": ttl, "scope": scope})
	r.want(t, "token of "+sa, 201)
	var c technicalCreated
	r.JSON(t, &c)
	return createdToken{ID: c.SecretID, Token: c.Token}
}

// ── secrets, pods, metrics ───────────────────────────────────────────────────

func secretValue(t testing.TB, secret, key string) string {
	t.Helper()
	out := kn(t, "get", "secret", secret, "-o", "jsonpath={.data."+strings.ReplaceAll(key, ".", "\\.")+"}")
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(out))
	if err != nil || len(raw) == 0 {
		t.Fatalf("secret %s has no field %s", secret, key)
	}
	return string(raw)
}

// readyPodsOf lists the names of the ready, not terminating pods of a selector.
func readyPodsOf(t testing.TB, selector string) []string {
	t.Helper()
	var out []string
	for _, p := range livePods(t, selector) {
		if p.Ready {
			out = append(out, p.Name)
		}
	}
	return out
}

func readyAPIPods(t testing.TB) []string      { t.Helper(); return readyPodsOf(t, selAPI) }
func readyPackagesPods(t testing.TB) []string { t.Helper(); return readyPodsOf(t, selPackages) }

// readyServingPods are the ready pods of both serving roles, the ones that open the client listener.
func readyServingPods(t testing.TB) []string { t.Helper(); return readyPodsOf(t, selServing) }

// waitServingSettled waits until a rollout of the api and packages Deployments is over for the edge as well: exactly
// the expected pods, all ready, none terminating (a terminating pod keeps serving during its drain, with the old
// configuration).
func waitServingSettled(t testing.TB) {
	t.Helper()
	for _, role := range []string{"api", "packages"} {
		sel := map[string]string{"api": selAPI, "packages": selPackages}[role]
		want, _ := strconv.Atoi(strings.TrimSpace(kn(t, "get", "deployment", "quader-"+role, "-o", "jsonpath={.spec.replicas}")))
		waitFor(t, "the "+role+" pods to settle after a rollout", 5*time.Minute, 2*time.Second, func() bool {
			ps := podsOf(t, sel)
			if len(ps) != want {
				return false
			}
			for _, p := range ps {
				if !p.Ready || p.Deleting {
					return false
				}
			}
			return true
		})
	}
	time.Sleep(3 * time.Second) // the edge learns the endpoint changes within a second or two
}

// metricsOf parses a pod's /metrics into series (name{labels}) and values.
func metricsOf(t testing.TB, podName string) map[string]float64 {
	t.Helper()
	code, body := ops(podName, "/metrics")
	if code != 200 {
		t.Fatalf("%s :8081/metrics = %d", podName, code)
	}
	m := map[string]float64{}
	for _, l := range strings.Split(body, "\n") {
		if l == "" || l[0] == '#' {
			continue
		}
		i := strings.LastIndex(l, " ")
		if i < 0 {
			continue
		}
		v, err := strconv.ParseFloat(l[i+1:], 64)
		if err == nil {
			m[l[:i]] = v
		}
	}
	return m
}

// sumSeries adds the values of the series of every api and packages pod whose text starts with prefix and holds every part.
func sumSeries(t testing.TB, prefix string, parts ...string) float64 {
	t.Helper()
	var sum float64
	for _, p := range readyServingPods(t) {
		for s, v := range metricsOf(t, p) {
			if !strings.HasPrefix(s, prefix) {
				continue
			}
			ok := true
			for _, part := range parts {
				ok = ok && strings.Contains(s, part)
			}
			if ok {
				sum += v
			}
		}
	}
	return sum
}

// ── Valkey ───────────────────────────────────────────────────────────────────

func devScript(t testing.TB, name string, args ...string) string {
	t.Helper()
	return script(t, name, args...)
}

// withValkeyStopped runs f while Valkey and the Sentinels are down (deploy/dev/valkey-stop.sh) and starts them
// again afterwards, whatever f does.
func withValkeyStopped(t *testing.T, f func()) {
	t.Helper()
	devScript(t, "valkey-stop.sh")
	defer func() { devScript(t, "valkey-start.sh") }()
	f()
}

// valkeyPrimaryCLI runs a command on the Valkey primary (deploy/dev/valkey-cli.sh).
func valkeyPrimaryCLI(t testing.TB, args ...string) string {
	t.Helper()
	return script(t, "valkey-cli.sh", args...)
}

// servingReadyDegraded checks the /readyz of every api and packages pod: 200 and, with want true, "valkey" among the degraded.
func servingReadyDegraded(t testing.TB, want bool) {
	t.Helper()
	if want {
		// the health check needs a few of its intervals to see Valkey go (health.check_interval 5 s, two failures)
		waitFor(t, "every api and packages pod to report valkey as degraded", 90*time.Second, 2*time.Second, func() bool {
			for _, p := range readyServingPods(t) {
				code, body := ops(p, "/readyz")
				if code != 200 || !strings.Contains(body, `"valkey"`) {
					return false
				}
			}
			return true
		})
	} else {
		waitFor(t, "every api and packages pod to drop valkey from the degraded checks", 90*time.Second, 2*time.Second, func() bool {
			for _, p := range readyServingPods(t) {
				if code, body := ops(p, "/readyz"); code != 200 || strings.Contains(body, `"valkey"`) {
					return false
				}
			}
			return true
		})
	}
	for _, p := range readyServingPods(t) {
		code, body := ops(p, "/readyz")
		if code != 200 {
			t.Errorf("%s /readyz = %d %s", p, code, strings.TrimSpace(body))
			continue
		}
		has := strings.Contains(body, `"valkey"`) && strings.Contains(body, "degraded")
		if has != want {
			t.Errorf("%s /readyz = %s: degraded valkey is %v, want %v", p, strings.TrimSpace(body), has, want)
		}
	}
}

// ── port-forwards ────────────────────────────────────────────────────────────

// A `kubectl port-forward` ends for good on the first connection through it that fails upstream ("lost connection to
// pod": the kubelet could not reach the port inside the pod) and when its stream to the kubelet breaks, whatever the
// cause (a pod that went away, a busy node, the API server). The tests hand its local address to clients, so a forward
// is supervised: when the kubectl process ends on its own it is started again on the same local port, the end and its
// stderr go to the artifact directory, and a client that finds the port closed meanwhile (connection refused, no byte
// of its request sent) waits for the new process instead of failing (dialForward).

var (
	fwdMu    sync.Mutex
	fwds     []*forward
	fwdAddrs = map[string]*forward{} // local address -> forward
	kcOnce   sync.Once
	kcFwd    string
)

var forwardingLine = regexp.MustCompile(`127\.0\.0\.1:(\d+) ->`)

// forwardRestartWithin is how long a client waits for a forward whose kubectl process ended to listen again.
const forwardRestartWithin = 30 * time.Second

// forward is a supervised `kubectl port-forward` to one pod or Service port.
type forward struct {
	target string
	port   int
	ns     string // the namespace of the target; empty is the namespace of the suite
	addr   string // 127.0.0.1:<local port>, fixed after the first start

	mu       sync.Mutex
	cmd      *exec.Cmd
	stopping bool
	ups      int    // processes started so far
	lastErr  string // stderr of the last process that ended on its own, or why a restart failed
}

// start launches one kubectl process on the local port ("" lets kubectl pick one) and returns the address it reports.
func (f *forward) start(local string) (string, error) {
	ns := cfg.namespace
	if f.ns != "" {
		ns = f.ns
	}
	cmd := exec.Command("kubectl", "--context", cfg.kubeContext, "-n", ns, "port-forward", "--address", "127.0.0.1", f.target, local+":"+strconv.Itoa(f.port))
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return "", err
	}
	exited, decided := make(chan struct{}), make(chan struct{})
	defer close(decided)
	lines := make(chan string, 1)
	go func() {
		buf := make([]byte, 512)
		n, _ := out.Read(buf)
		lines <- string(buf[:n])
		_, _ = io.Copy(io.Discard, out)
	}()
	go func() {
		// Wait closes the pipe; the reader above has taken the forwarding line by then or the process never printed it.
		_ = cmd.Wait()
		close(exited)
		<-decided // start has either taken the process as running or given it up
		f.ended(cmd, stderr.String())
	}()
	select {
	case l := <-lines:
		m := forwardingLine.FindStringSubmatch(l)
		if m == nil {
			_ = cmd.Process.Kill()
			<-exited
			return "", fmt.Errorf("unexpected output %q, stderr %q", l, tail(stderr.String(), 400))
		}
		f.mu.Lock()
		f.cmd = cmd
		f.ups++
		f.mu.Unlock()
		return "127.0.0.1:" + m[1], nil
	case <-exited:
		return "", fmt.Errorf("kubectl port-forward ended at start: %s", tail(stderr.String(), 400))
	case <-time.After(30 * time.Second):
		_ = cmd.Process.Kill()
		<-exited
		return "", fmt.Errorf("did not start within 30s")
	}
}

// ended runs when a kubectl process ended: an end the harness did not ask for is recorded and restarted.
func (f *forward) ended(cmd *exec.Cmd, stderr string) {
	f.mu.Lock()
	if f.cmd != cmd || f.stopping {
		f.mu.Unlock()
		return
	}
	f.lastErr = strings.TrimSpace(stderr)
	n := f.ups
	f.mu.Unlock()
	name := fmt.Sprintf("portforward-%s-%d.log", strings.NewReplacer("/", "_", ":", "_").Replace(f.target+"-"+f.addr), n)
	_ = os.WriteFile(filepath.Join(cfg.out, name), []byte(fmt.Sprintf("%s the kubectl port-forward to %s on %s ended (start %d): %s\n", time.Now().Format(time.RFC3339), f.target, f.addr, n, f.lastErr)), 0o644)
	go f.restart()
}

// restart starts the process again on the old local port until it listens or the forward is stopped.
func (f *forward) restart() {
	_, local, _ := net.SplitHostPort(f.addr)
	for {
		f.mu.Lock()
		stopping := f.stopping
		f.mu.Unlock()
		if stopping {
			return
		}
		_, err := f.start(local)
		if err == nil {
			return
		}
		f.mu.Lock()
		f.lastErr = err.Error()
		f.mu.Unlock()
		time.Sleep(500 * time.Millisecond)
	}
}

// generation counts the kubectl processes started so far.
func (f *forward) generation() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ups
}

// renew returns once a kubectl process newer than generation seen listens. A client that failed on a connection it
// had already opened may have seen the end of the process before the supervisor did, or a stream of a process that
// still runs but no longer carries (the call then ended in a reset); in that case the process is ended here and the
// supervisor starts the next one on the same port.
func (f *forward) renew(seen int) error {
	f.mu.Lock()
	cmd := f.cmd
	stale := f.ups == seen
	f.mu.Unlock()
	if stale && cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	deadline := time.Now().Add(forwardRestartWithin)
	for time.Now().Before(deadline) {
		if f.generation() > seen {
			c, err := net.DialTimeout("tcp", f.addr, time.Second)
			if err == nil {
				_ = c.Close()
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return fmt.Errorf("the kubectl port-forward to %s (%d starts) did not come back within %s: %s", f.target, f.ups, forwardRestartWithin, f.lastErr)
}

func (f *forward) stop() {
	f.mu.Lock()
	f.stopping = true
	cmd := f.cmd
	f.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

// portForward starts `kubectl port-forward <target> :<port>` and returns the supervised forward, whose addr is the
// local address.
func portForward(t testing.TB, target string, port int) *forward {
	t.Helper()
	return portForwardIn(t, "", target, port)
}

// portForwardIn is portForward to a target of another namespace (the restored installation of the backup suite).
func portForwardIn(t testing.TB, ns, target string, port int) *forward {
	t.Helper()
	f := &forward{target: target, port: port, ns: ns}
	addr, err := f.start("")
	if err != nil {
		t.Fatalf("port-forward %s: %v", target, err)
	}
	f.addr = addr
	fwdMu.Lock()
	fwds = append(fwds, f)
	fwdAddrs[addr] = f
	fwdMu.Unlock()
	return f
}

func stopForward(f *forward) {
	if f == nil {
		return
	}
	f.stop()
	fwdMu.Lock()
	delete(fwdAddrs, f.addr)
	fwdMu.Unlock()
}

// forwardAt is the supervised forward that listens on addr, or nil (the edge's published port is none).
func forwardAt(addr string) *forward {
	fwdMu.Lock()
	defer fwdMu.Unlock()
	return fwdAddrs[addr]
}

// overForward runs attempt, a request through the supervised forward f, and repeats it on a new forward when it failed
// on the transport (a reset, an end of stream, a refused connection; never an HTTP status), twice at most
// (ctlretry.Do). Each repeat is logged with the transport error and the start of the kubectl process the attempt went
// through, so a run shows how often a forward broke. Only a request that is safe to repeat, or one whose repeat the
// caller checks (publishVersion), may be passed.
func overForward(t testing.TB, f *forward, what string, attempt func() error) error {
	var gen int
	var last error
	return ctlretry.Do(2, func() error {
		gen = f.generation()
		last = attempt()
		return last
	}, func() error {
		t.Logf("%s: %v on the port-forward to %s (kubectl start %d); repeating it on a new forward", what, last, f.target, gen)
		return f.renew(gen)
	})
}

// quietTLSTransport is the transport of a harness client: one connection per request, dialed by dial, with the TLS of
// quietTLS. DialContext and TLSClientConfig stay set so that a test can wrap the dial of a clone (breakFirstConnection).
func quietTLSTransport(dial func(ctx context.Context, network, addr string) (net.Conn, error), cfg *tls.Config) *http.Transport {
	return &http.Transport{DisableKeepAlives: true, DialContext: dial, TLSClientConfig: cfg, DialTLSContext: quietTLS(dial, cfg)}
}

// quietTLS is the TLS dial of every harness client that may go through a `kubectl port-forward`: it dials with dial,
// runs the handshake with cfg (the server name is the request's host unless cfg names one) and returns a connection whose
// Close ends the TCP connection without sending the TLS close_notify alert.
//
// Why (Q-HA-303): a server that answers a request with `Connection: close` writes the answer and then closes its socket.
// A client that has read the answer sends its close_notify at once; when those bytes reach the server's socket before the
// server's close(2), Linux ends the connection with a reset instead of a FIN, because data was left unread. The kubelet's
// copy of the forwarded connection reads that reset, and kubectl ends the whole forward ("An error occurred forwarding
// … connection reset by peer", "error: lost connection to pod"), so the next request through it ends in EOF or a reset
// without reaching the pod. A busy node widens the window from a few in a hundred connections to nearly all of them. A
// bare FIN carries no data, so the server's close stays a FIN and the forward lives on. The alert ends nothing the
// client still needs: the answer was read in full before the connection is closed.
func quietTLS(dial func(ctx context.Context, network, addr string) (net.Conn, error), cfg *tls.Config) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		raw, err := dial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		c := cfg.Clone()
		if c.ServerName == "" {
			if c.ServerName, _, err = net.SplitHostPort(addr); err != nil {
				_ = raw.Close()
				return nil, err
			}
		}
		tc := tls.Client(raw, c)
		if err := tc.HandshakeContext(ctx); err != nil {
			_ = raw.Close()
			return nil, err
		}
		return quietConn{tc}, nil
	}
}

// quietConn is a TLS connection whose Close sends no close_notify (quietTLS).
type quietConn struct{ *tls.Conn }

func (c quietConn) Close() error { return c.NetConn().Close() }

// dialForward dials addr. When addr is a forward whose kubectl process has ended, a refused connection waits for the
// restarted process (nothing of the request was sent, so waiting changes no count); when the forward does not come
// back the error carries the stderr of the process that ended.
func dialForward(ctx context.Context, d *net.Dialer, network, addr string) (net.Conn, error) {
	fwdMu.Lock()
	f := fwdAddrs[addr]
	fwdMu.Unlock()
	deadline := time.Now().Add(forwardRestartWithin)
	for {
		c, err := d.DialContext(ctx, network, addr)
		if err == nil || f == nil || !errors.Is(err, syscall.ECONNREFUSED) {
			return c, err
		}
		if time.Now().After(deadline) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return nil, fmt.Errorf("%w; the kubectl port-forward to %s (%d starts) did not come back within %s: %s", err, f.target, f.ups, forwardRestartWithin, f.lastErr)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// keycloakAddr is the local address of a port-forward to the test IdP's Service (kept for the whole run).
func keycloakAddr(t testing.TB) string {
	kcOnce.Do(func() { kcFwd = portForward(t, "svc/quader-keycloak", 8443).addr })
	return kcFwd
}

func stopForwards() {
	fwdMu.Lock()
	all := fwds
	fwds, fwdAddrs = nil, map[string]*forward{}
	fwdMu.Unlock()
	for _, f := range all {
		f.stop()
	}
}

// packagesForwards opens a port-forward to the client listener of every ready packages pod and returns the local
// addresses (in pod order) and a function that closes them. A client built with withRoundRobin(addrs...) sends its
// requests to the pods in turn, bypassing the edge. The client address the replicas see is the one of the
// forward (127.0.0.1 inside the pod), a bucket of its own for the per-address limits, so the threshold tests do
// not spend the budget of the edge address (the host behind the edge), which every other test shares. The pods'
// certificate names localhost.
func packagesForwards(t testing.TB) ([]string, func()) {
	return podForwardsOf(t, selPackages, 8080)
}

// awaitTokenRefusedOnPackagesPods waits until every packages pod answers 401 to a token (a revoked one): the
// authentication stage runs before the routing, so any route of the packages family tells. A revocation reaches the
// pods within the bound of R-AUTHZ-028, and the packages pods are not the ones that /api/v1 requests through the edge reach.
func awaitTokenRefusedOnPackagesPods(t testing.TB, token string) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	for i, addr := range addrs {
		a := apiAtPod(t, addr, token)
		waitFor(t, fmt.Sprintf("packages replica %d to refuse the revoked token", i), time.Minute, 500*time.Millisecond, func() bool {
			return a.get(npmBase+"e2e-revoked/-/ping").Status == 401
		})
	}
}

// apiForwards is packagesForwards for the api pods: the management API, the sign-in and the UI.
func apiForwards(t testing.TB) ([]string, func()) { return podForwardsOf(t, selAPI, 8080) }

// apiForwardsEvery is apiForwards for a test that has to reach every replica (podForwardsEvery).
func apiForwardsEvery(t testing.TB) ([]string, func()) {
	t.Helper()
	return podForwardsEvery(t, selAPI, "quader-api", 8080)
}

// packagesForwardsEvery is packagesForwards for a test that has to reach every replica (podForwardsEvery).
func packagesForwardsEvery(t testing.TB) ([]string, func()) {
	t.Helper()
	return podForwardsEvery(t, selPackages, "quader-packages", 8080)
}

// podForwardsEvery is podForwardsOf for a test that has to reach every replica: it waits, two minutes at most, until as many pods of
// the selector are ready as the Deployment asks for and opens a forward to each. podForwardsOf takes the pods that are ready at the
// moment it lists them, and a pod can be out of that list for a while: right after Valkey came back on a busy kind node, one of the
// three api pods was out, the round robin had two forwards, and the break-glass lockout's answers came from two replicas (run
// 47448394935, 2026-12-05; one lost readiness probe was enough then, two in a row are now, R-HA-034). A test that waits for something on every
// replica would pass by such a pod unchecked instead. The bound covers a pod that a test before deleted and whose replacement still
// starts. A forward reaches its pod whatever the pod's readiness says afterwards.
func podForwardsEvery(t testing.TB, selector, deployment string, port int) ([]string, func()) {
	t.Helper()
	want, err := strconv.Atoi(strings.TrimSpace(kn(t, "get", "deployment", deployment, "-o", "jsonpath={.spec.replicas}")))
	if err != nil {
		t.Fatalf("the replicas of the Deployment %s: %v", deployment, err)
	}
	var ready []string
	waitFor(t, fmt.Sprintf("all %d pods of %s to be ready", want, deployment), 2*time.Minute, time.Second, func() bool {
		ready = readyPodsOf(t, selector)
		return len(ready) == want
	})
	return podForwards(t, selector, ready, port)
}

// podForwardsOf opens the forwards to a listener (8443 is the endpoint customers) of every ready pod of a selector.
func podForwardsOf(t testing.TB, selector string, port int) ([]string, func()) {
	t.Helper()
	return podForwards(t, selector, readyPodsOf(t, selector), port)
}

// podForwards opens the forwards to a listener of the named pods of a selector.
func podForwards(t testing.TB, selector string, pods []string, port int) ([]string, func()) {
	t.Helper()
	var addrs []string
	var fs []*forward
	for _, p := range pods {
		f := portForward(t, "pod/"+p, port)
		addrs = append(addrs, f.addr)
		fs = append(fs, f)
	}
	if len(addrs) < 2 {
		t.Fatalf("only %d ready pods for %s", len(addrs), selector)
	}
	return addrs, func() {
		for _, f := range fs {
			stopForward(f)
		}
	}
}

// ── the test IdP ─────────────────────────────────────────────────────────────

var kcForm = regexp.MustCompile(`(?s)<form[^>]*id="kc-form-login"[^>]*action="([^"]+)"`)

// browser is a client with cookies that signs in the way a browser does.
type browser struct {
	*api
}

func newBrowser(t testing.TB) *browser { return &browser{newAPI(t, withJar())} }

type loginTrace struct {
	Hops          []string
	AuthURL       *url.URL // the redirect to the IdP
	SawLoginForm  bool
	StartReply    reply // the answer of /auth/oidc/<id>/start
	CallbackReply reply // the answer of /auth/oidc/<id>/callback
	Final         reply
}

// oidcLogin walks the authorization code flow: GET start, the IdP's login form (posted with the user's
// password when it shows), the redirect to the callback, quader's redirect into the UI. A fresh browser sees
// the form; one that holds an IdP session does not.
func (b *browser) oidcLogin(user, password string) loginTrace {
	b.t.Helper()
	return b.walkLogin(b.base+"/auth/oidc/keycloak/start", user, password)
}

// walkLogin follows a flow from the URL (a start, with or without purpose=reauth) to the page it ends on.
func (b *browser) walkLogin(first, user, password string) loginTrace {
	b.t.Helper()
	var tr loginTrace
	next := first
	method, body := http.MethodGet, io.Reader(nil)
	var hdr []string
	for hop := 0; hop < 20; hop++ {
		tr.Hops = append(tr.Hops, method+" "+next)
		r, err := b.send(method, next, body, hdr...)
		if err != nil {
			b.t.Fatalf("login hop %d %s %s: %v", hop, method, next, err)
		}
		method, body, hdr = http.MethodGet, nil, nil
		cur, _ := url.Parse(next)
		if hop == 0 {
			tr.StartReply = r
		}
		if strings.Contains(next, "/auth/oidc/keycloak/callback") {
			tr.CallbackReply = r
		}
		if r.Status >= 300 && r.Status < 400 {
			loc, err := url.Parse(r.Header.Get("Location"))
			if err != nil || loc.String() == "" {
				b.t.Fatalf("login hop %d: redirect %d without a usable Location", hop, r.Status)
			}
			abs := cur.ResolveReference(loc)
			if tr.AuthURL == nil && strings.HasPrefix(abs.Host, "quader-keycloak.") {
				tr.AuthURL = abs
			}
			next = abs.String()
			continue
		}
		if m := kcForm.FindSubmatch(r.Body); m != nil {
			tr.SawLoginForm = true
			action := cur.ResolveReference(mustURL(b.t, htmlUnescape(string(m[1]))))
			form := url.Values{"username": {user}, "password": {password}, "credentialId": {""}}
			next, method, body = action.String(), http.MethodPost, strings.NewReader(form.Encode())
			hdr = []string{"Content-Type", "application/x-www-form-urlencoded"}
			continue
		}
		tr.Final = r
		b.syncCSRF()
		return tr
	}
	b.t.Fatalf("login did not finish in 20 hops: %v", tr.Hops)
	return tr
}

func mustURL(t testing.TB, s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		t.Fatalf("bad URL %q: %v", s, err)
	}
	return u
}

func htmlUnescape(s string) string {
	return strings.NewReplacer("&amp;", "&", "&#61;", "=", "&#43;", "+", "&quot;", `"`, "&#39;", "'").Replace(s)
}

// localLogin posts the break-glass credentials. On a replica that still holds the password the operator rotated away
// (503 break_glass_rotating, R-AUTH-014, Q-AUTH-610) it waits for the Retry-After and posts again, for at most
// rotationwait.MaxWait; every other answer, 503 or not, is returned as it is (Q-AUTH-194).
func (b *browser) localLogin(user, password string) reply {
	b.t.Helper()
	var r reply
	_, err := rotationwait.Wait(func() rotationwait.Answer {
		r = b.do(http.MethodPost, "/auth/local/login", map[string]string{"username": user, "password": password})
		return rotationwait.Answer{Status: r.Status, Header: r.Header, Body: r.Body}
	}, rotationwait.MaxWait, time.Sleep, b.t.Logf)
	if err != nil {
		b.t.Fatalf("%v", err)
	}
	if r.Status == 204 {
		b.syncCSRF()
	}
	return r
}

// sessionEnded checks that a session cookie is dead on every replica within auth.revocation_bound (2 s, R-API-052):
// the ending reaches the other replicas through the change log, so a request in the first moments may still be
// served from a cache that has not seen it. The loop is paced (every 401 would otherwise count against the
// failed-credential budget of R-AUTH-038) and returns when it has seen the cookie refused on every replica.
func sessionEnded(t testing.TB, cookie string) {
	t.Helper()
	stale := newAPI(t)
	start := time.Now()
	var lastOK time.Duration
	refused := map[string]bool{}
	for time.Since(start) < 4*time.Second {
		r := stale.get("/api/v1/auth/whoami", "Cookie", "__Host-qdr_session="+cookie)
		switch r.Status {
		case 200:
			lastOK = time.Since(start)
		case 401:
			refused[r.Replica()] = true
		default:
			t.Fatalf("a request with the cookie of an ended session = %s", r)
		}
		if len(refused) >= 3 && time.Since(start) > lastOK+400*time.Millisecond {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Logf("the ended session: last accepted %s after the call that ended it, refused by %v", lastOK.Round(10*time.Millisecond), sortedKeys(refused))
	if lastOK > 2*time.Second {
		t.Errorf("a replica accepted the ended session %s after it ended (auth.revocation_bound is 2 s)", lastOK)
	}
	if len(refused) != 3 {
		t.Errorf("the ended session was refused by %v, want all three replicas", sortedKeys(refused))
	}
}

// whoami is the principal of the client's credential.
func (a *api) whoami() (reply, string) {
	a.t.Helper()
	r := a.get("/api/v1/auth/whoami")
	var w struct {
		Principal struct {
			Name   string   `json:"name"`
			Kind   string   `json:"kind"`
			Groups []string `json:"groups"`
		} `json:"principal"`
	}
	_ = json.Unmarshal(r.Body, &w)
	return r, w.Principal.Name
}

// ── lists, helpers ───────────────────────────────────────────────────────────

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// burstUntilRefused sends requests with workers goroutines until one is answered 429, at most n of them and for at most within,
// and returns the replies in completion order and the elapsed time. A fixed count measured the runner: 400 reads that a starved
// runner spread over 7.5 s let a class of 50 a second and a burst of 200 refill as fast as they came, and none was refused. This
// sends until the refusal comes, so the class is shown on any runner that sends faster than it refills (R-ARCH-034, R-API-016).
func burstUntilRefused(a *api, n, workers int, within time.Duration, mk func(i int) (method, path string, body any, h []string)) ([]reply, time.Duration) {
	jobs := make(chan int)
	out := make([]reply, 0, n)
	var mu sync.Mutex
	var refused atomic.Bool
	var wg sync.WaitGroup
	start := time.Now()
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				m, p, b, h := mk(i)
				r, err := a.send(m, p, b, h...)
				if err != nil {
					r = reply{Status: 0, Header: http.Header{}, Body: []byte(err.Error())}
				}
				if r.Status == http.StatusTooManyRequests {
					refused.Store(true)
				}
				mu.Lock()
				out = append(out, r)
				mu.Unlock()
			}
		}()
	}
	for i := 0; i < n && !refused.Load() && time.Since(start) < within; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return out, time.Since(start)
}

// classBurst asserts what a burst of burstUntilRefused shows of a class of rate and burst: at most the burst plus what the window
// refilled were admitted, and a 429 came. Without a 429 it tells the class's failure (more were sent than the class admits) from
// the runner's (it never sent faster than the class refills, so no refusal was owed).
func classBurst(t testing.TB, what string, rs []reply, dur time.Duration, burst, rate int) map[int]int {
	t.Helper()
	st := countStatus(rs)
	bound := admittedBound(burst, rate, dur)
	t.Logf("%s: %d requests in %s (%.0f a second): %v", what, len(rs), dur.Round(time.Millisecond), float64(len(rs))/dur.Seconds(), st)
	if st[200] > bound {
		t.Fatalf("%s: %d admitted in %s, more than burst %d plus the decay (%d)", what, st[200], dur, burst, bound)
	}
	if st[429] == 0 {
		if len(rs) > bound {
			t.Fatalf("%s: %d sent in %s and no 429, the class admits at most %d", what, len(rs), dur, bound)
		}
		t.Fatalf("%s: %d sent in %s, %.0f a second: the runner never sent faster than the class refills (%d a second), so no 429 was owed",
			what, len(rs), dur, float64(len(rs))/dur.Seconds(), rate)
	}
	return st
}

// blast sends n requests with workers goroutines and returns the replies in completion order and the elapsed time.
func blast(a *api, n, workers int, mk func(i int) (method, path string, body any, h []string)) ([]reply, time.Duration) {
	jobs := make(chan int)
	out := make([]reply, 0, n)
	var mu sync.Mutex
	var wg sync.WaitGroup
	start := time.Now()
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				m, p, b, h := mk(i)
				r, err := a.send(m, p, b, h...)
				if err != nil {
					r = reply{Status: 0, Header: http.Header{}, Body: []byte(err.Error())}
				}
				mu.Lock()
				out = append(out, r)
				mu.Unlock()
			}
		}()
	}
	for i := 0; i < n; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return out, time.Since(start)
}

func countStatus(rs []reply) map[int]int {
	m := map[int]int{}
	for _, r := range rs {
		m[r.Status]++
	}
	return m
}

func replicaSet(rs []reply, status int) map[string]int {
	m := map[string]int{}
	for _, r := range rs {
		if r.Status == status {
			m[r.Replica()]++
		}
	}
	return m
}
