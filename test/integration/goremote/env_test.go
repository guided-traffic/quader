//go:build integration

// Package goremote tests what only the integration stack shows of the remote class of the Go format (formats/go.md R-GO-010, R-GO-011)
// against the counting test upstream of test/gostub: a list asked once per freshness period, a zip fetched once and then served with no
// request, one that the proxy redirects to its storage host, a .mod fetched alone that gives its version a row, an absence remembered for
// the negative period, a 410 that is an absence and a 500 that is none, the .info of a query kept per replica, a delivery rule that holds a
// version back, a zip with a folder entry that is refused instead of stored, a restore's purge of the cache, and of R-GO-013 a mirror pass
// (catalogue_test.go); the shadowing check of a local's first publish is govirtual's. The parse, the fill's rows, the catalogue, the probe and the delivery checks of every document are the unit tests' and the kit's (internal/formats/go). The
// stub runs in the test process on TLS as proxy.go.localhost and storage.go.localhost; the replica reaches them through app.Options.DialOverride, and the egress rules admit the
// loopback address the stub listens on, as an operator would. Modules of one file, zips of about 200 bytes.
//
// What these tests do not prove, and who does: that the go command fetches through a remote, which is the e2e set go's (R-GO-017).
package goremote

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
	"github.com/guided-traffic/quader/test/gostub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const project = testenv.DefaultProject

// tenv is one installation with one replica, the stub and an administrator's token.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *gostub.Server
	run   *gostub.Running
	r     *testenv.Replica
	admin string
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

// newEnv starts the stub over its corpus and a stack; the remotes are written into the database by repo before start.
func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("goremote", gostub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: gostub.New()}
	e.stub.Set(gostub.Corpus()...)
	if e.run, err = e.stub.Start("127.0.0.1:0", ss.ServerConfig()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "goremote", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}})
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	return e
}

// repo writes a remote of the stub with the format's periods of 600 s (Q-GO-10).
func (e *tenv) repo(key string) { e.t.Helper(); e.repoWith(key, nil) }

// repoWith writes a remote of the stub whose document edit changes: its remote section and the document beside it.
func (e *tenv) repoWith(key string, edit func(remote, doc map[string]any)) {
	e.t.Helper()
	remote := map[string]any{
		"url": e.run.URL(), "extraHosts": []any{}, "authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 600,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}
	d := map[string]any{"remote": remote}
	if edit != nil {
		edit(remote, d)
	}
	doc, err := json.Marshal(d)
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "go", string(doc))
}

// start starts the replica of the role all once the repositories are written.
func (e *tenv) start() {
	e.t.Helper()
	e.r = e.st.Start(e.t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: e.run.DialOverride()})
}

// get is a client's GET of a path below a repository's URL, as the administrator.
func (e *tenv) get(repo, p string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/go/"+project+"/"+repo+"/"+p, e.admin, nil)
}

// requests counts the stub's requests of a kind for paths that end in suffix.
func (e *tenv) requests(kind, suffix string) int {
	return e.stub.Counts().Sum(func(en stubkit.Entry) bool { return en.Kind == kind && strings.HasSuffix(en.Path, suffix) })
}

// versions are the live versions a repository holds of a module, by their version rows, oldest first.
func (e *tenv) versions(repo, module string) string {
	e.t.Helper()
	return e.st.Text(`SELECT coalesce(string_agg(pv.version, ' ' ORDER BY pv.version), '') FROM package_versions pv
		JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = $1 AND p.name = $2 AND pv.trashed_at IS NULL`, repo, module)
}
