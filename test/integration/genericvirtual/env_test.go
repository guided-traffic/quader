//go:build integration

// Package genericvirtual tests the virtual class of the generic format against the integration stack and a counting stub upstream
// (formats/generic.md R-GENERIC-010, R-GENERIC-027 to R-GENERIC-030, storage.md R-STOR-016): one virtual repository over a generic local
// member, an npm local member and a generic remote member; a file served by the member that has it, a member decided by its own format
// and grants, a write landing in the deploy target, a folder merged over the members, a checksum file from the member that serves its
// file, the item information of the serving member, a folder asked without its slash, and a HEAD of a moving name. The stub runs in the
// test process on TLS as files.localhost; the replica reaches it through app.Options.DialOverride, and the egress rules admit the
// loopback address it listens on, as an operator would.
//
// What these tests do not prove, and who does: the walk's tiers and the member descriptors with fakes (internal/virtual,
// internal/formathost); a tombstoned npm version and an npm remote member whose upstream is never asked (internal/formathost,
// internal/virtual: the member's ServeCheck and the upstream tier per member format); the merged folder's pages, cursor and unlisted
// members (internal/files); that curl downloads through a virtual repository, which is the e2e set generic.
package genericvirtual

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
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
	project   = testenv.DefaultProject
	filesHost = "files.localhost"
	resolved  = "Quader-Resolved-From"
)

// answer is what the stub sends for one path: a status, a redirect's target, a type and a body.
type answer struct {
	status   int
	location string
	ctype    string
	body     []byte
}

// stub is the upstream of generic-remote: files.localhost serves the remote's folder /releases/; a path it has no answer for answers
// 404. Every request is counted.
type stub struct {
	mu      sync.Mutex
	answers map[string]answer // by escaped path: "/releases/x"
	counts  stubkit.Counter
	port    string
}

func (s *stub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w, done := s.counts.Record(w, r, "")
	defer done()
	s.mu.Lock()
	a, ok := s.answers[r.URL.EscapedPath()]
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	if a.location != "" {
		w.Header().Set("Location", a.location)
		w.WriteHeader(a.status)
		return
	}
	w.Header().Set("Content-Type", a.ctype)
	w.Header().Set("Content-Length", strconv.Itoa(len(a.body)))
	w.WriteHeader(a.status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(a.body)
	}
}

// file sets a file of the remote's folder: 200 with the bytes.
func (s *stub) file(p string, body []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers["/releases/"+p] = answer{status: http.StatusOK, ctype: "application/octet-stream", body: body}
}

// moved makes a name of the remote's folder redirect to another path of it: a name that moves (R-GENERIC-021).
func (s *stub) moved(name, target string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers["/releases/"+name] = answer{status: http.StatusFound, location: "https://" + net.JoinHostPort(filesHost, s.port) + "/releases/" + target}
}

// requests counts the requests for a path of the remote's folder, of every method.
func (s *stub) requests(p string) int {
	snap := s.counts.Snapshot()
	return snap.Requests(http.MethodGet, "/releases/"+p) + snap.Requests(http.MethodHead, "/releases/"+p)
}

// tenv is one installation with one replica, the stub, an administrator's token and carol's: carol reads and deploys through
// generic-all, reads generic-local, reads only @acme/* of npm-local and nothing of generic-remote.
type tenv struct {
	t            *testing.T
	st           *testenv.Stack
	stub         *stub
	r            *testenv.Replica
	admin, carol string
}

// at is the tenv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *tenv) at(t *testing.T) *tenv {
	if e == nil {
		return nil
	}
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// The repositories: three members of three kinds, generic-all over them with the deploy target generic-local, generic-rev, the
// members' order reversed and no deploy target, and generic-follow over generic-local and generic-now.
const (
	gLocal  = "generic-local"
	nLocal  = "npm-local"
	gRemote = "generic-remote"
	gAll    = "generic-all"
	gRev    = "generic-rev"
	gNow    = "generic-now" // generic-remote without a metadata period
	gFollow = "generic-follow"
)

func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("genericvirtual", filesHost, "127.0.0.1")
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
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "genericvirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}})
	ops, carol := e.st.User("ops"), e.st.User("carol")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.carol = e.st.Token(carol, scope.Default())

	e.st.Repository(gLocal, "local", "generic", `{}`)
	// npm-local claims nothing by itself: an npm virtual repository over it and a remote would be warned of (R-REPO-023).
	e.st.Repository(nLocal, "local", "npm", `{"local":{"autoClaim":false}}`)
	e.remote(gRemote, 3600)
	e.remote(gNow, 0)
	dial := map[string]string{net.JoinHostPort(filesHost, port): net.JoinHostPort("127.0.0.1", port)}
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: dial, Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}})

	e.create(gAll, []string{gLocal, nLocal, gRemote}, gLocal)
	e.create(gRev, []string{gRemote, gLocal}, "")
	e.create(gFollow, []string{gLocal, gNow}, "")
	e.st.Policy("carol-virtual", []string{"read", "deploy"}, []string{gAll, gRev}, carol)
	e.st.Policy("carol-local", []string{"read"}, []string{gLocal}, carol)
	e.api(http.MethodPost, "/api/v1/permission-policies", e.admin, map[string]any{
		"name": "carol-acme", "description": "carol reads the scope @acme of npm-local",
		"resources": map[string]any{
			"repositories": []string{project + "/" + nLocal},
			"packages":     map[string]any{"include": []string{"@acme/*"}, "exclude": []string{}},
		},
		"entries": []any{map[string]any{"principal": "user:carol", "actions": []string{"read"}}},
	}, http.StatusCreated)
	return e
}

// remote creates a generic remote whose upstream is the stub's folder /releases/, with a metadata period in seconds.
func (e *tenv) remote(key string, period int) {
	e.t.Helper()
	doc, err := json.Marshal(map[string]any{"remote": map[string]any{
		"url": "https://" + net.JoinHostPort(filesHost, e.stub.port) + "/releases/", "extraHosts": []any{}, "authMode": "none",
		"username": "", "password": nil, "clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false,
		"outboundProxy": map[string]any{"mode": "direct"}, "connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil,
		"cacheFillAction": "read", "downloadOnProbe": true,
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": period, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 1800,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}})
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "generic", string(doc))
}

// create creates a generic virtual repository through the management API, which validates its members (Q-REPO-543), and fails the
// test on any warning: a virtual repository of the /files/ protocol is never warned of dependency confusion (Q-GENERIC-33).
func (e *tenv) create(key string, members []string, target string) {
	e.t.Helper()
	v := map[string]any{"members": members}
	if target != "" {
		v["deployTarget"] = target
	}
	a := e.api(http.MethodPost, "/api/v1/projects/"+project+"/repositories", e.admin,
		map[string]any{"key": key, "class": "virtual", "format": "generic", "virtual": v}, http.StatusCreated)
	var created struct {
		Warnings []struct{ Code string } `json:"warnings"`
	}
	if err := json.Unmarshal(a.Body, &created); err != nil {
		e.t.Fatal(err)
	}
	if len(created.Warnings) != 0 {
		e.t.Fatalf("the creation of %s warned of %+v, want no warning", key, created.Warnings)
	}
}

// api is a request of the management API that must answer want.
func (e *tenv) api(method, path, token string, body any, want int) testenv.Answer {
	e.t.Helper()
	a := e.st.Do(e.r, method, path, token, body)
	if a.Status != want {
		e.t.Fatalf("%s %s: %d %s, want %d", method, path, a.Status, a.Body, want)
	}
	return a
}

// do is a client's request for an escaped path of a repository at /files/.
func (e *tenv) do(token, method, repo, p string, body any, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, method, "/files/"+project+"/"+repo+"/"+p, token, body, hdr...)
}

// put stores a file in a repository as the administrator.
func (e *tenv) put(repo, p string, body []byte) {
	e.t.Helper()
	if a := e.do(e.admin, http.MethodPut, repo, p, body); a.Status != http.StatusCreated {
		e.t.Fatalf("PUT %s/%s: %d %s", repo, p, a.Status, a.Body)
	}
}

// stored counts the live files of a repository at a path.
func (e *tenv) stored(repo, p string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id JOIN project pr ON pr.id = r.project_id
		WHERE pr.key = $1 AND r.key = $2 AND i.path = $3 AND i.kind = 'file' AND i.trashed_at IS NULL`, project, repo, p)
}

// noFollow sends a GET as the administrator and returns the status and the Location of the answer, without following a redirect.
func (e *tenv) noFollow(path string) (int, string) {
	e.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, e.st.Origin(e.r.Addr("default"))+path, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = testenv.DefaultHost
	req.Header.Set("Authorization", "Bearer "+e.admin)
	c := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode, res.Header.Get("Location")
}

// servedFrom fails the test unless the answer is 200 with the bytes and names the member in Quader-Resolved-From.
func servedFrom(t *testing.T, what string, a testenv.Answer, member string, want []byte) {
	t.Helper()
	if a.Status != http.StatusOK || !bytes.Equal(a.Body, want) || a.Header.Get(resolved) != member {
		t.Fatalf("%s: %d from %q, %q; want 200 from %q, %q", what, a.Status, a.Header.Get(resolved), snippet(a.Body), member, snippet(want))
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

// tarball is an npm package tarball of a few hundred bytes: package/package.json and a README.
func tarball(t *testing.T, name, version string) []byte {
	t.Helper()
	pj, _ := json.Marshal(map[string]string{"name": name, "version": version})
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, f := range []struct{ name, body string }{{"package.json", string(pj)}, {"README.md", "# " + name + "\n"}} {
		if err := tw.WriteHeader(&tar.Header{Name: "package/" + f.name, Mode: 0o644, Size: int64(len(f.body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(f.body))
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
