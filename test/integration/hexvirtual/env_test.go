//go:build integration

// Package hexvirtual tests what only the integration stack shows of the virtual class of the Hex format (formats/hex.md R-HEX-019,
// R-HEX-020): a virtual repository over a local member, its deploy target, and a remote member of the counting upstream test/hexstub, with
// a signing key of its own. Each release from its member and the tarball with the checksum the package names, a claimed name kept from the
// remote, a member and a name the caller may not read, a remote that cannot be reached, and a publish, a deploy by path, a documentation,
// a retirement and a revert through the virtual. The choice over fakes, the member rules and the refusals without a deploy target are the
// unit tests' (internal/formats/hex/virtual_test.go). Tarballs of one module, about 5 KB, built in the test.
package hexvirtual

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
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
	// own is the local member and the deploy target, hub the remote member over the stub's repository main, all the virtual repository.
	own = "hex-own"
	hub = "hex-hub"
	all = "hex-all"
)

// env is one installation with one replica and the stub. ops administers it; dev reads every repository and deploys to and deletes from
// own; carol reads hub and all and not own; dave reads the package acme_core of every repository and no other.
type env struct {
	t                     *testing.T
	st                    *testenv.Stack
	stub                  *hexstub.Server
	r                     *testenv.Replica
	ops, dev, carol, dave string
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t, c.st = t, e.st.For(t)
	return &c
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("hexvirtual", hexstub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, stub: hexstub.New()}
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "hexvirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off", "QUADER_MALWARE_ENABLED=false",
	}})
	st := e.st
	// The local member claims no name by itself, so that acme_core is merged from both members; it claims acme_tiny by hand (R-REPO-023).
	st.Repository(own, "local", "hex", `{"local":{"autoClaim":false}}`)
	st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, 'acme_tiny', 'manual', 'members'
		FROM repositories WHERE key = $1`, own)
	st.Repository(hub, "remote", "hex", e.remoteConfig(run.URL("main")))
	st.Repository(all, "virtual", "hex", "")
	for i, m := range []string{hub, own} {
		st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, m, i)
	}
	st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, own)
	ops, dev, carol, dave := st.User("ops"), st.User("dev"), st.User("carol"), st.User("dave")
	st.Bind("admin", ops)
	st.Policy("hex-developers", []string{"read"}, []string{own, hub, all}, dev)
	st.Policy("hex-deployers", []string{"deploy", "delete"}, []string{own}, dev)
	st.Policy("hex-readers", []string{"read"}, []string{hub, all}, carol)
	st.Policy("hex-core", []string{"read"}, []string{own, hub, all}, dave)
	st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern) SELECT id, 'package', 'include', 'acme_core'
		FROM authz_policy WHERE name = 'hex-core'`)
	e.ops = st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.dev, e.carol, e.dave = st.Token(dev, scope.Default()), st.Token(carol, scope.Default()), st.Token(dave, scope.Default())
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: run.DialOverride()})
	e.primaryKey(own)
	e.primaryKey(all)
	return e
}

// remoteConfig is a remote of the stub that verifies its files with the stub's root keys and serves no document past its period.
func (e *env) remoteConfig(url string) string {
	e.t.Helper()
	doc, err := json.Marshal(map[string]any{
		"hex": map[string]any{"upstreamRootKeys": e.stub.Keys.RootKeysPEM()},
		"remote": map[string]any{
			"url": url, "extraHosts": []any{}, "authMode": "none", "username": "", "password": nil,
			"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
			"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read",
			"cache": map[string]any{
				"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 600,
				"maxStaleSeconds": 1, "unusedRetentionHours": 0,
			},
			"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
			"availability": map[string]any{"mode": "online", "failureThreshold": 100, "circuitOpenSeconds": 30},
			"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
		},
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return string(doc)
}

// primaryKey gives a repository its first signing key: the stack seeds the repository by SQL, so the creation hook that generates the key
// did not run (R-REPO-080).
func (e *env) primaryKey(key string) {
	e.t.Helper()
	keys := "/api/v1/projects/" + project + "/repositories/" + key + "/signing-keys"
	if a, cut := e.st.DoSetup(e.r, http.MethodPost, keys, e.ops, map[string]any{"generate": true}); !testenv.SetupDone(e.t, a, cut, "signing_key_state") {
		e.t.Fatalf("create the first key of %s: %d %s", key, a.Status, a.Body)
	}
	if a, cut := e.st.DoSetup(e.r, http.MethodPost, keys+"/promote", e.ops, nil); !testenv.SetupDone(e.t, a, cut, "signing_key_state") {
		e.t.Fatalf("promote the first key of %s: %d %s", key, a.Status, a.Body)
	}
}

// do sends a request for a path below a repository's URL with a token.
func (e *env) do(method, key, p, token string, body []byte) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, method, "/api/hex/"+project+"/"+key+"/"+p, token, body, "Content-Type", "application/octet-stream")
}

func (e *env) get(key, p, token string) testenv.Answer {
	e.t.Helper()
	return e.do(http.MethodGet, key, p, token, nil)
}

// payload reads a registry file of the virtual repository and verifies it with the virtual repository's public_key.
func (e *env) payload(file, token string) []byte {
	e.t.Helper()
	k := e.get(all, "public_key", token)
	pub, err := registry.ParseRSAPublicKey(k.Body)
	if err != nil {
		e.t.Fatalf("public_key: %d, %v", k.Status, err)
	}
	a := e.get(all, file, token)
	if a.Status != http.StatusOK {
		e.t.Fatalf("%s: %d %.400s", file, a.Status, a.Body)
	}
	b, err := registry.OpenRSA(a.Body, pub, registry.DefaultLimits())
	if err != nil {
		e.t.Fatalf("%s does not verify with the virtual repository's key: %v", file, err)
	}
	return b
}

// pkg reads packages/<name> of the virtual repository, its releases by version.
func (e *env) pkg(name, token string) map[string]registry.Release {
	e.t.Helper()
	p, err := registry.DecodePackage(e.payload("packages/"+name, token), registry.DefaultLimits())
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[string]registry.Release{}
	for _, r := range p.Releases {
		out[r.Version] = r
	}
	return out
}

// listed reads names and versions of the virtual repository and returns the versions by package; the two must name the same packages.
func (e *env) listed(token string) map[string][]string {
	e.t.Helper()
	ns, err := registry.DecodeNames(e.payload("names", token), registry.DefaultLimits())
	if err != nil {
		e.t.Fatal(err)
	}
	vs, err := registry.DecodeVersions(e.payload("versions", token), registry.DefaultLimits())
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[string][]string{}
	for _, p := range vs.Packages {
		out[p.Name] = p.Versions
	}
	for _, p := range ns.Packages {
		if out[p.Name] == nil {
			e.t.Errorf("names lists %s and versions does not", p.Name)
		}
	}
	if len(ns.Packages) != len(out) {
		e.t.Errorf("names lists %d packages, versions %d", len(ns.Packages), len(out))
	}
	return out
}

// from is the key of the member that served an answer.
func from(a testenv.Answer) string {
	return strings.TrimPrefix(a.Header.Get("Quader-Resolved-From"), project+"/")
}

// spec is a release with one module; the note makes the bytes of two repositories differ.
func spec(name, version, note string) hextest.Spec {
	return hextest.Spec{Name: name, Version: version, Note: note}
}

func tarball(name, version string) string { return "tarballs/" + name + "-" + version + ".tar" }

// asked is how often the stub was asked for a path of its repository.
func (e *env) asked(p string) int { return e.stub.Counts().Requests(http.MethodGet, "/main/"+p) }
