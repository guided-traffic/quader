//go:build integration

// Package genericremote tests the remote class of the generic format against the integration stack and a counting stub upstream
// (formats/generic.md R-GENERIC-009, R-GENERIC-021 to R-GENERIC-025, remote-curation.md R-CUR-001): a file fetched once and served from
// the store, the address upstream without the client's query, an immutable file and a remembered 404, the type kept and an error page
// refused, a redirect within the upstream's origin kept as a name that moves, one fetch for many clients, the probe of a HEAD, the
// delivery rules of a path, what names a package refused, the checksum files, the preset of the Flutter SDK's downloads, and who is told the
// address a file was fetched from. The names, the route and the probe's hand-over are
// the unit tests' and the kit's (internal/formats/generic). The stub runs in the test process on TLS as files.localhost and
// assets.localhost; the replica reaches both through app.Options.DialOverride, and the egress rules admit the loopback address the stub
// listens on, as an operator would.
//
// What these tests do not prove, and who does: that curl, wget and PowerShell download through a remote, which is the e2e set generic.
package genericremote

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project    = testenv.DefaultProject
	filesHost  = "files.localhost"
	assetsHost = "assets.localhost"
)

// answer is what the stub sends for one path: a status, a redirect's target, a type, a body, further headers, a hold before the answer
// and another status for a HEAD.
type answer struct {
	status   int
	head     int
	location string
	ctype    string
	body     []byte
	header   http.Header
	hold     time.Duration
}

// stub is the upstream: files.localhost serves the remote's folder /releases/, assets.localhost what a redirect leads to; a path it
// has no answer for answers 404. Every request is counted.
type stub struct {
	mu      sync.Mutex
	answers map[string]answer // by host name and escaped path: "files.localhost/releases/x"
	counts  stubkit.Counter
	port    string
}

func (s *stub) set(host, escapedPath string, a answer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers[host+escapedPath] = a
}

func (s *stub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w, done := s.counts.Record(w, r, "")
	defer done()
	s.mu.Lock()
	a, ok := s.answers[stubkit.HostName(r.Host)+r.URL.EscapedPath()]
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	if a.hold > 0 {
		time.Sleep(a.hold)
	}
	if a.head != 0 && r.Method == http.MethodHead {
		w.WriteHeader(a.head)
		return
	}
	if a.location != "" {
		w.Header().Set("Location", a.location)
		w.WriteHeader(a.status)
		return
	}
	for k, v := range a.header {
		w.Header()[k] = v
	}
	w.Header().Set("Content-Type", a.ctype)
	w.Header().Set("Content-Length", strconv.Itoa(len(a.body)))
	w.WriteHeader(a.status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(a.body)
	}
}

// url is the address of a path on a host of the stub.
func (s *stub) url(host, escapedPath string) string {
	return "https://" + net.JoinHostPort(host, s.port) + escapedPath
}

// file sets a file of the remote's folder: 200 with the type and the bytes.
func (s *stub) file(p, ctype string, body []byte) {
	s.set(filesHost, "/releases/"+p, answer{status: http.StatusOK, ctype: ctype, body: body})
}

// requests counts the requests of a method for a path of the remote's folder, with any query.
func (s *stub) requests(method, p string) int {
	return s.counts.Snapshot().Requests(method, "/releases/"+p)
}

// tenv is one installation with a replica, the stub and an administrator's token.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *stub
	r     *testenv.Replica
	admin string
}

func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("genericremote", filesHost, assetsHost, storageHost, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	e := &tenv{t: t, stub: &stub{answers: map[string]answer{}, port: port}}
	srv := &http.Server{Handler: e.stub, TLSConfig: ss.ServerConfig(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	t.Cleanup(func() { _ = srv.Close() })

	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "genericremote", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}})
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	return e
}

// repo creates a generic remote whose upstream is the stub's folder /releases/; the members of override replace those of the remote
// section, and cache those of its cache; generic is the format's own section, when given.
func (e *tenv) repo(key string, cache, override map[string]any, generic ...map[string]any) {
	e.t.Helper()
	c := map[string]any{
		"storeArtifacts": true, "metadataTtlSeconds": 3600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 1800,
		"maxStaleSeconds": 0, "unusedRetentionHours": 0,
	}
	for k, v := range cache {
		c[k] = v
	}
	remote := map[string]any{
		"url": e.stub.url(filesHost, "/releases/"), "extraHosts": []any{}, "authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read", "downloadOnProbe": true,
		"cache":        c,
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}
	for k, v := range override {
		remote[k] = v
	}
	cfg := map[string]any{"remote": remote}
	for _, g := range generic {
		cfg["generic"] = g
	}
	doc, err := json.Marshal(cfg)
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "generic", string(doc))
}

// at is the environment in a subtest's view.
func (e *tenv) at(t *testing.T) *tenv {
	c := *e
	c.t, c.st = t, e.st.For(t)
	return &c
}

// start starts the replica of the role all, which also runs the jobs of the background downloads; the repositories are created first.
func (e *tenv) start() {
	e.t.Helper()
	e.r = e.st.Start(e.t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: e.dial(), Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}})
}

// dial sends the stub's host names to the loopback address it listens on, and the host of the preset flutter-sdk at its own port.
func (e *tenv) dial() map[string]string {
	dial := map[string]string{net.JoinHostPort(storageHost, "443"): net.JoinHostPort("127.0.0.1", e.stub.port)}
	for _, h := range []string{filesHost, assetsHost} {
		dial[net.JoinHostPort(h, e.stub.port)] = net.JoinHostPort("127.0.0.1", e.stub.port)
	}
	return dial
}

// do is a client's request for an escaped path of a repository, as the administrator.
func (e *tenv) do(method, repo, p string, body any) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, method, "/files/"+project+"/"+repo+"/"+p, e.admin, body)
}

func (e *tenv) get(repo, p string) testenv.Answer {
	e.t.Helper()
	return e.do(http.MethodGet, repo, p, nil)
}

// stored counts the live files of a repository at a path.
func (e *tenv) stored(repo, p string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id JOIN project pr ON pr.id = r.project_id
		WHERE pr.key = $1 AND r.key = $2 AND i.path = $3 AND i.kind = 'file' AND i.trashed_at IS NULL`, project, repo, p)
}

// served fails the test unless the answer is 200 with the bytes.
func served(t *testing.T, what string, a testenv.Answer, want []byte) {
	t.Helper()
	if a.Status != http.StatusOK || !bytes.Equal(a.Body, want) {
		t.Fatalf("%s: %d %q, want 200 %q", what, a.Status, snippet(a.Body), snippet(want))
	}
}

func snippet(b []byte) string {
	if len(b) > 200 {
		return string(b[:200]) + "…"
	}
	return string(b)
}

// bytesOf is n bytes of a file named by tag.
func bytesOf(tag string, n int) []byte {
	return []byte(strings.Repeat(tag, n/len(tag)+1)[:n])
}
