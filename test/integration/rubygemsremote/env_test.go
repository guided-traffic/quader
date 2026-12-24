//go:build integration

// Package rubygemsremote tests the remote class of the RubyGems format against the integration stack and the counting test upstream of
// test/rubygemsstub (formats/rubygems.md R-GEMS-015 to R-GEMS-017): a source on the host rubygems.org read from its index host, an info
// file read twice with one request, versions refreshed by its tail and fetched whole after the upstream rewrote it, served to a client by
// a Range, a .gem fetched once and held to its line's checksum, the version's dependencies and Ruby written by a .gem's fill and named on
// its page (R-GEMS-025), a .gem at its content address and one under the gem's own spelling of its platform, a store's 403 read as an absence and remembered, an upstream's 500, a version the upstream drops kept in info, a
// delivery rule, and of R-GEMS-018 the search API, a mirror pass, the shadowing check of a
// local's first push and the connection test (catalogue_test.go). The readers of a document, the held lines' order, the host map and the
// refusal's shapes, the hint, the search's pin and paging and the mirror's plan are the unit tests' and the kit's
// (internal/formats/rubygems). The stub runs in the test process on TLS as
// rubygems.org and index.rubygems.org; the replica reaches them through app.Options.DialOverride, and the egress rules admit the loopback
// address the stub listens on, as an operator would. Gems of a few kilobytes built in the test, a versions file of a few hundred bytes.
//
// What these tests do not prove, and who does: that gem and Bundler install through a remote, which is package GEMS-11's e2e set.
package rubygemsremote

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
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/rubygemsstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const project = testenv.DefaultProject

// tenv is one installation with one replica, the stub and an administrator's token.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *rubygemsstub.Server
	run   *rubygemsstub.Running
	r     *testenv.Replica
	admin string
}

// at is the tenv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *tenv) at(t *testing.T) *tenv {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// newEnv starts the stub and a stack; the repositories are written into the database by repo before start.
func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("rubygemsremote", rubygemsstub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: rubygemsstub.New()}
	if e.run, err = e.stub.Start("127.0.0.1:0", ss.ServerConfig()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "rubygemsremote", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
	}})
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	return e
}

// repo writes a remote of the stub as the preset names rubygems.org: the source URL on the files host, the index host an extra host
// without the credential.
func (e *tenv) repo(key string) {
	e.t.Helper()
	remote := map[string]any{
		"url": e.run.URL(), "authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 600,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
		"extraHosts":   []any{map[string]any{"pattern": rubygemsstub.IndexHost, "sendCredentials": false}},
	}
	doc, err := json.Marshal(map[string]any{"remote": remote})
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "rubygems", string(doc))
}

// start starts the replica of the role all once the repositories are written.
func (e *tenv) start() {
	e.t.Helper()
	e.r = e.st.Start(e.t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: e.run.DialOverride()})
}

// get is a client's GET of a path below a repository's URL, as the administrator, with the headers of hdr in pairs.
func (e *tenv) get(repo, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/rubygems/"+project+"/"+repo+"/"+p, e.admin, nil, hdr...)
}

// requests counts the stub's requests of a kind for paths that end in suffix.
func (e *tenv) requests(kind, suffix string) int {
	return e.stub.Counts().Sum(func(en stubkit.Entry) bool { return en.Kind == kind && strings.HasSuffix(en.Path, suffix) })
}

// answered counts the stub's answers of a status to requests of a kind.
func (e *tenv) answered(kind string, status int) int {
	n := 0
	for _, en := range e.stub.Counts().Entries {
		if en.Kind == kind {
			n += en.Statuses[strconv.Itoa(status)]
		}
	}
	return n
}

// repoID is the database id of a repository of the default project.
func (e *tenv) repoID(key string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, key)
}

// items is the number of live items of a repository at a path.
func (e *tenv) items(repo, p string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2 AND i.trashed_at IS NULL`, repo, p)
}

// expire makes the stored documents of a repository stale, so that the next request refreshes them.
func (e *tenv) expire(repo string) {
	e.t.Helper()
	e.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 hour', validated_at = now() - interval '2 hours'
	             WHERE repo_id = $1 AND kind = 'metadata'`, e.repoID(repo))
}

// version is a version of the stub with its .gem, a gem of one file of a few kilobytes.
func version(name, v string) rubygemsstub.Version {
	return rubygemsstub.Version{Version: v, Body: gemtest.Gem(gemtest.Spec{Name: name, Version: v})}
}

// gemPath is a version's .gem below the repository.
func gemPath(name, v string) string { return "gems/" + name + "-" + v + ".gem" }

// status checks an answer's status.
func status(t *testing.T, a testenv.Answer, want int, what string) {
	t.Helper()
	if a.Status != want {
		t.Fatalf("%s: %d %.300s, want %d", what, a.Status, a.Body, want)
	}
}
