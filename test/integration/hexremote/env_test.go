//go:build integration

// Package hexremote tests the remote class of the Hex format against the integration stack and the counting upstream of test/hexstub
// (formats/hex.md R-HEX-016, R-HEX-017): a package read once per period and signed with the remote's own key, each check of the upstream's
// file that fails refused and nothing stored, a release the upstream dropped that stays, a release it replaced whose held tarball goes, a
// tarball held to its release, a HEAD that downloads its release, an upstream with one public key, a change of the keys that drops what
// was checked with the old ones, the replay of a removed key after a restore, and the connection test, the search and a mirror's pass over the upstream's signed
// names (R-HEX-018, catalogue_test.go). The rules of the checks, the rows' reading and every bound are the unit
// tests' and the kit's (internal/formats/hex). The stub runs in the test process on TLS as hex.localhost; the replica reaches it through
// app.Options.DialOverride, and the egress rules admit the loopback address it listens on, as an operator would. Tarballs of one module,
// about 5 KB, built in the test.
package hexremote

import (
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/errs"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/test/hexstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	repos   = "/api/v1/projects/" + project + "/repositories"
	// remote is the repository over the stub's repository main, broken the one over the repository whose files fail their checks, keyed
	// the one over it that holds the upstream's one public key.
	remote = "hex-remote"
	broken = "hex-broken"
	keyed  = "hex-keyed"
)

// env is one installation with one replica, the stub, an administrator, who creates the remotes, and alice, who may read them.
type env struct {
	t            *testing.T
	st           *testenv.Stack
	stub         *hexstub.Server
	run          *hexstub.Running
	r            *testenv.Replica
	alice, admin string
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t, c.st = t, e.st.For(t)
	return &c
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("hexremote", hexstub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, stub: hexstub.New()}
	if e.run, err = e.stub.Start("127.0.0.1:0", ss.ServerConfig()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "hexremote", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off", "QUADER_MALWARE_ENABLED=false",
	}})
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	alice := e.st.User("alice")
	e.st.Member(project, alice, "reader")
	e.alice = e.st.Token(alice, scope.Default())
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all", DialOverride: e.run.DialOverride()})
	keys := e.stub.Keys
	e.create(remote, "main", map[string]any{"upstreamRootKeys": keys.RootKeysPEM()})
	e.create(broken, "broken", map[string]any{"upstreamRootKeys": keys.RootKeysPEM()})
	e.create(keyed, "broken", map[string]any{"upstreamPublicKey": keys.PublicKeyPEM()})
	return e
}

// create creates a remote over a repository of the stub through the management API, which gives it its signing key (R-REPO-080); more are
// further members of its remote section.
func (e *env) create(key, upstream string, hex map[string]any, more ...map[string]any) {
	e.t.Helper()
	remote := map[string]any{"url": e.run.URL(upstream), "outboundProxy": map[string]any{"mode": "direct"}}
	for _, m := range more {
		maps.Copy(remote, m)
	}
	a, cut := e.st.DoSetup(e.r, http.MethodPost, repos, e.admin, map[string]any{
		"key": key, "class": "remote", "format": "hex", "hex": hex, "remote": remote,
	})
	if !testenv.SetupDone(e.t, a, cut, errs.CodeAlreadyExists) {
		e.t.Fatalf("create %s: %d %s", key, a.Status, a.Body)
	}
}

// do sends a request of alice's for a path below a remote's URL.
func (e *env) do(method, key, p string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, method, "/api/hex/"+project+"/"+key+"/"+p, e.alice, nil)
}

func (e *env) get(key, p string) testenv.Answer {
	e.t.Helper()
	return e.do(http.MethodGet, key, p)
}

// payload reads a registry file of a remote and verifies it with the remote's public_key.
func (e *env) payload(key, file string) []byte {
	e.t.Helper()
	k := e.get(key, "public_key")
	pub, err := registry.ParseRSAPublicKey(k.Body)
	if err != nil {
		e.t.Fatalf("public_key of %s: %d, %v", key, k.Status, err)
	}
	a := e.get(key, file)
	if a.Status != http.StatusOK {
		e.t.Fatalf("%s of %s: %d %.400s", file, key, a.Status, a.Body)
	}
	b, err := registry.OpenRSA(a.Body, pub, registry.DefaultLimits())
	if err != nil {
		e.t.Fatalf("%s does not verify: %v", file, err)
	}
	return b
}

// pkg reads packages/<name> of a remote.
func (e *env) pkg(key, name string) *registry.Package {
	e.t.Helper()
	p, err := registry.DecodePackage(e.payload(key, "packages/"+name), registry.DefaultLimits())
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

// versions are the versions a Package lists, in its order.
func versions(p *registry.Package) []string {
	out := make([]string, len(p.Releases))
	for i, r := range p.Releases {
		out[i] = r.Version
	}
	return out
}

// release is a release of the stub with one module.
func release(name, version string) hexstub.Release {
	return hexstub.Release{Spec: hextest.Spec{Name: name, Version: version}}
}

// tarball is the path of a release's tarball.
func tarball(name, version string) string { return "tarballs/" + name + "-" + version + ".tar" }

// asked is how often the stub was asked for a path of one of its repositories.
func (e *env) asked(repo, p string) int {
	return e.stub.Counts().Requests(http.MethodGet, "/"+repo+"/"+p)
}

// repoID is the database id of a repository.
func (e *env) repoID(key string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, key)
}

// count is the number of a repository's rows in a table.
func (e *env) count(table, key string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM `+table+` WHERE repo_id = $1`, e.repoID(key))
}

// items is the number of live items of a repository at a stored path.
func (e *env) items(key, p string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NULL`, e.repoID(key), p)
}

// expire ends the period of every registry file a remote stored.
func (e *env) expire(key string) {
	e.t.Helper()
	e.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 hour', validated_at = now() - interval '2 hours'
	             WHERE repo_id = $1 AND kind <> 'artifact'`, e.repoID(key))
}
