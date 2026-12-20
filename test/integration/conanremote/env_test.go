//go:build integration

// Package conanremote tests the remote class of the Conan format against the integration stack and the counting upstream of
// test/conanstub (formats/conan.md R-CONAN-017 to R-CONAN-020): an answer fetched once per freshness period and rendered anew, a 404
// remembered, a file fetched once after its revision's manifest, a file that is not its revision's or not the one its answer states
// refused and not stored, a file below metadata/ read again after the period, the upstream's 401, a revision the upstream dropped that
// stays listed and served and its version's mark, the search with its period and its fallback, a copy into a local repository, which
// fetches what the remote lacks (Q-CONAN-57), the purge of a restore (R-BAK-008), a mirror pass and the shadowing check of a first upload
// (catalogue_test.go). The reading and the rendering of the answers, every mismatch, the archive past the bounds, the hint, the search and
// the lookup are the unit tests' and the kit's (internal/formats/conan). The stub runs in the test process on TLS as
// center.conan.localhost; the replica reaches it through app.Options.DialOverride, and the egress rules admit the loopback address it
// listens on, as an operator would. Recipes of one header and binaries of one file, each file below a kilobyte, built in the test.
package conanremote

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
	"github.com/guided-traffic/quader/test/conanstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// remote is the repository over the stub's registry hub, denied the one over a registry that answers 401, promoted the local one the
	// copies go to.
	remote   = "conan-remote"
	denied   = "conan-denied"
	promoted = "conan-promoted"
)

// env is one installation with one replica, the stub and a token that may read both remotes, fill them and deploy to the local repository.
type env struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *conanstub.Server
	r     *testenv.Replica
	alice string
	// uploader may upload to the local of the shadowing check (catalogue_test.go).
	uploader string
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t, c.st = t, e.st.For(t)
	return &c
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("conanremote", conanstub.Host, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, stub: conanstub.New()}
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "conanremote", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off", "QUADER_MALWARE_ENABLED=false",
	}})
	e.repo(remote, run.URL("hub"))
	e.repo(denied, run.URL("denied"))
	e.st.Repository(promoted, "local", "conan", "")
	e.uploader = catalogueRepos(e, run.URL(catalogue))
	alice := e.st.User("alice")
	e.st.Policy("conan-remote-readers", []string{"read"}, []string{remote, denied}, alice)
	e.st.Policy("conan-promoters", []string{"read", "deploy"}, []string{promoted}, alice)
	e.alice = e.st.Token(alice, scope.Scope{Inherit: true})
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: run.DialOverride()})
	return e
}

// repo writes a remote over an upstream with the format's periods.
func (e *env) repo(key, url string) {
	e.t.Helper()
	doc, err := json.Marshal(map[string]any{"remote": map[string]any{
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
		"extraHosts":   []any{},
	}})
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "conan", string(doc))
}

// get is conan's GET of a path below a repository's URL.
func (e *env) get(repo, p string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/conan/"+project+"/"+repo+"/"+p, e.alice, nil)
}

// want checks an answer's status and body.
func (e *env) want(repo, p string, status int, body string) {
	e.t.Helper()
	if a := e.get(repo, p); a.Status != status || string(a.Body) != body {
		e.t.Errorf("%s: %d %.400s\nwant %d %.400s", p, a.Status, a.Body, status, body)
	}
}

// refused checks a refusal as conan prints it: the status and one line that begins with the code.
func (e *env) refused(repo, p string, status int, code string) {
	e.t.Helper()
	if a := e.get(repo, p); a.Status != status || !strings.HasPrefix(string(a.Body), code+": ") || strings.Contains(string(a.Body), conanstub.Host) {
		e.t.Errorf("%s: %d %.400s, want %d %s without the upstream's address", p, a.Status, a.Body, status, code)
	}
}

// asked is the number of requests the stub had for a path below the registry hub.
func (e *env) asked(p string) int { return e.stub.Counts().Requests(http.MethodGet, "/hub/"+p) }

// repoID is the database id of a repository.
func (e *env) repoID(key string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, key)
}

// items is the number of live items of the remote at a stored path.
func (e *env) items(p string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NULL`, e.repoID(remote), p)
}

// count is the number of a table's rows of the remote.
func (e *env) count(table string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM `+table+` WHERE repo_id = $1`, e.repoID(remote))
}

// expire ends the period of every stored answer of the remote, the queries' among them.
func (e *env) expire() {
	e.t.Helper()
	e.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 hour', validated_at = now() - interval '2 hours'
	             WHERE repo_id = $1 AND kind <> 'artifact'`, e.repoID(remote))
}
