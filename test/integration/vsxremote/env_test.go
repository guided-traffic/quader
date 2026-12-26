//go:build integration

// Package vsxremote tests the remote class of the VS Code extension format against the integration stack and the counting upstream of
// test/vsxstub (formats/vsx.md R-VSX-006, R-VSX-011 to R-VSX-016): a .vsix fetched once after its version's page, its .sha256, its
// .sigzip and its key, through the redirect to the content host; a .vsix whose .sha256, signature or identity does not hold refused and
// not stored; a version the upstream dropped that stays served; the rows of a fill; a Bearer token, none, and the public level; the
// gallery as code-server asks it; Open VSX's REST API as Theia and ovsx ask it, and a remote whose upstream is a repository of this
// installation (R-VSX-010). The reading of the pages, every check of a fill and the routes' table are the unit tests' and the kit's
// (internal/formats/vsx). The stub runs in the test process on TLS as open-vsx.localhost and content.vsx.localhost; the replica reaches
// it through app.Options.DialOverride, and the egress rules admit the loopback address it listens on, as an operator would. The replica
// reaches its own base URL, quader.test, through a forwarder in the test process the same way, as another installation. Extensions of one script, each file a
// few hundred bytes, built in the test.
package vsxremote

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
	"github.com/guided-traffic/quader/test/vsxstub"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// remote is the repository over the stub's registry hub, public the one over the same registry at the public level, chain the one
	// whose upstream is public, read through the installation's base URL as another installation reads it.
	remote = "vsx-remote"
	public = "vsx-public"
	chain  = "vsx-chain"
	// fresh is a remote over the stub's registry hub whose minimum release age is 0 (R-VSX-022).
	fresh = "vsx-fresh"
	// pinned is a remote over the stub's registry hub whose one upstream key is env.second (R-VSX-015).
	pinned = "vsx-pinned"
	// published is the timestamp of every version, as Open VSX writes it.
	published = "2026-12-01T10:00:00.250250Z"
)

// env is one installation with one replica, the stub and a token that may read the remote.
type env struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *vsxstub.Server
	r     *testenv.Replica
	alice string
	// lead may manage the remote's delivery rules (R-CUR-006).
	lead string
	// admin is an administrator's token, for the management API's catalogue and connection test (catalogue_test.go).
	admin string
	// run is the running stub, whose registries' URLs a seed names.
	run *vsxstub.Running
	// key signs the stub's versions; second is another key, the one the remote pinned trusts.
	key, second vsxtest.Key
	// self is the address of the replica's default endpoint, which the forwarder passes to.
	self *atomic.Value
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t, c.st = t, e.st.For(t)
	return &c
}

// options shape an env: what its stack's environment adds, the role and the environment of its replica, and what is written to the
// database before the replica starts, so its first snapshot holds it.
type options struct {
	stackEnv, replicaEnv []string
	// role is the replica's role; empty is all.
	role string
	seed func(e *env)
}

// newEnv starts the stub, the stack and its replica.
func newEnv(t *testing.T) *env { return newEnvWith(t, options{}) }

func newEnvWith(t *testing.T, o options) *env {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("vsxremote", vsxstub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, stub: vsxstub.New(), key: vsxtest.NewKey(5), second: vsxtest.NewKey(9), self: &atomic.Value{}}
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "vsxremote", Env: append([]string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off", "QUADER_MALWARE_ENABLED=false",
	}, o.stackEnv...)})
	e.repo(remote, run.URL("hub"))
	e.repo(public, run.URL("hub"))
	e.repo(chain, "http://"+testenv.DefaultHost+"/api/vsx/"+project+"/"+public+"/")
	e.repo(fresh, run.URL("hub"), map[string]any{"minimumReleaseAge": 0})
	e.repo(pinned, run.URL("hub"), map[string]any{"upstreamKeys": string(e.second.PEM())})
	e.st.Exec("UPDATE project SET visibility = 'public' WHERE key = $1", project)
	e.st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = $1", public)
	alice := e.st.User("alice")
	e.st.Policy("vsx-remote-readers", []string{"read"}, []string{remote, chain, fresh, pinned}, alice)
	e.alice = e.st.Token(alice, scope.Scope{Inherit: true})
	lead := e.st.User("lead")
	e.st.Policy("vsx-remote-managers", []string{"read", "manage"}, []string{remote}, lead)
	e.lead = e.st.Token(lead, scope.Scope{Inherit: true})
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.run = run
	dial := run.DialOverride()
	dial[testenv.DefaultHost+":80"] = e.forwarder(t)
	if o.seed != nil {
		o.seed(e)
	}
	role := o.role
	if role == "" {
		role = "all"
	}
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: role + "-1", Role: role, DialOverride: dial, Env: o.replicaEnv})
	e.self.Store(e.r.Addr("default"))
	return e
}

// otherInstallation is the loop mark of the installation the forwarder makes a request come from (hopmark, R-REPO-025).
const otherInstallation = "1.1 quader-0123456789abcdef"

// forwarder passes what the replica sends to its own base URL to the replica's default endpoint, whose address is known once it runs:
// the address the replica dials for quader.test. It stands for another installation in between: a request arrives with that
// installation's loop mark in place of this one's, as a remote of another installation sends it, so that a remote of this installation
// is read as that one reads it. Without it the request is a loop (upstream_loop), as a remote over a remote of one installation is.
func (e *env) forwarder(t *testing.T) string {
	t.Helper()
	fwd := httptest.NewServer(&httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		addr, _ := e.self.Load().(string)
		r.SetURL(&url.URL{Scheme: "http", Host: addr})
		r.Out.Host = r.In.Host
		r.Out.Header.Set("Via", otherInstallation)
	}})
	t.Cleanup(fwd.Close)
	return fwd.Listener.Addr().String()
}

// repo writes a remote over an upstream with the format's periods; the content host is its one further host, as the preset's, which
// receives no credential. vsx is the format's settings member, none for its defaults.
func (e *env) repo(key, url string, vsx ...map[string]any) {
	e.t.Helper()
	hosts := []any{map[string]any{"pattern": vsxstub.ContentHost, "sendCredentials": false}}
	settings := map[string]any{"remote": map[string]any{
		"url": url, "authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 300, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 300,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 100, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
		"extraHosts":   hosts,
	}}
	for _, v := range vsx {
		settings["vsx"] = v
	}
	doc, err := json.Marshal(settings)
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "vsx", string(doc))
}

// get is a client's GET of a path below a repository's URL with a token, "" for none.
func (e *env) get(repo, p, token string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/vsx/"+project+"/"+repo+"/"+p, token, nil)
}

// refused checks a refusal in Open VSX's shape with the platform's code, without the upstream's address.
func (e *env) refused(a testenv.Answer, what string, status int, code string) {
	e.t.Helper()
	var body struct{ Error, Code string }
	if a.Status != status || json.Unmarshal(a.Body, &body) != nil || body.Code != code || body.Error == "" ||
		a.Header.Get("Content-Type") != "application/json" || strings.Contains(string(a.Body), vsxstub.Host) {
		e.t.Errorf("%s: %d %.400s, want %d with the code %s and without the upstream's address", what, a.Status, a.Body, status, code)
	}
}

// asked is the number of requests the stub had for a path below the registry hub, on either host.
func (e *env) asked(p string) int {
	c := e.stub.Counts()
	return c.Sum(func(x stubkit.Entry) bool { return x.Method == http.MethodGet && x.Path == "/hub/"+p })
}

// repoID is the database id of a repository.
func (e *env) repoID(key string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, key)
}

// items is the number of live items of a repository at a stored path.
func (e *env) items(repo, p string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NULL`, e.repoID(repo), p)
}

// expire ends the period of every stored answer of a repository but its files.
func (e *env) expire(repo string) {
	e.t.Helper()
	e.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 hour', validated_at = now() - interval '2 hours'
	             WHERE repo_id = $1 AND kind <> 'artifact'`, e.repoID(repo))
}
