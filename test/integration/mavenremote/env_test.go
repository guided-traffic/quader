//go:build integration

// Package mavenremote tests what only the integration stack shows of the remote class of the Maven format (formats/maven.md R-MVN-014)
// against the counting test upstream of test/mavenstub: a file fetched once with its `.sha1` and then served with no request and with
// Quader's checksum file, a document revalidated with the upstream's ETag once its period ends, an absence remembered for the negative
// period, a file whose `.sha1` it does not match refused and not stored, a main JAR whose first byte reaches its client while the upstream
// still sends it (Q-MVN-63), a snapshot upstream's base-version name answered by the build
// its document names, an sbt plugin's legacy names fetched by a remote and a virtual and refused by a local (R-MVN-029), a restore's purge of the cache and the rows, and of R-MVN-015 a mirror pass and the shadowing check of a local's
// first deploy (catalogue_test.go). The parse, the fill's rows, the rendering of a document, the
// catalogue, the probe and the delivery checks are the unit tests' and the kit's (internal/formats/maven). The stub runs in the test
// process on TLS as repo.maven.localhost; the replica reaches it through app.Options.DialOverride, and the egress rules admit the loopback
// address the stub listens on, as an operator would. POMs, JARs and documents of a few hundred bytes, one JAR of 160 KiB.
//
// What these tests do not prove, and who does: that Maven and Gradle resolve through a remote, which is the e2e set maven's (R-MVN-026).
package mavenremote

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
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/mavenstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const project = testenv.DefaultProject

// tenv is one installation with one replica, the stub and an administrator's token.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *mavenstub.Server
	run   *mavenstub.Running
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

// newEnv starts the stub and a stack; the remotes are written into the database by repo before start.
func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("mavenremote", mavenstub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: mavenstub.New()}
	if e.run, err = e.stub.Start("127.0.0.1:0", ss.ServerConfig()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "mavenremote", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}})
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	return e
}

// repo writes a remote of the stub whose documents are fresh for ttl seconds and whose absences for 300 s (Q-MVN-15), with the format's
// settings of maven, none for the defaults.
func (e *tenv) repo(key string, ttl int, maven ...map[string]any) {
	e.t.Helper()
	remote := map[string]any{
		"url": e.run.URL(), "extraHosts": []any{}, "authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": ttl, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 300,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}
	cfg := map[string]any{"remote": remote}
	for _, m := range maven {
		cfg["maven"] = m
	}
	doc, err := json.Marshal(cfg)
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "maven", string(doc))
}

// start starts the replica of the role all once the repositories are written.
func (e *tenv) start() {
	e.t.Helper()
	e.r = e.st.Start(e.t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: e.run.DialOverride()})
}

// get is a client's GET of a path below a repository's URL, as the administrator.
func (e *tenv) get(repo, p string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/maven/"+project+"/"+repo+"/"+p, e.admin, nil)
}

// requests counts the stub's requests for a path that it answered with status (0: any).
func (e *tenv) requests(p string, status int) int {
	n := 0
	for _, en := range e.stub.Counts().Entries {
		switch {
		case en.Path != "/"+p:
		case status == 0:
			n += en.Count
		default:
			n += en.Statuses[strconv.Itoa(status)]
		}
	}
	return n
}

// versions are the live versions a repository holds of an artifact, by their version rows, in text order.
func (e *tenv) versions(repo, pkg string) string {
	e.t.Helper()
	return e.st.Text(`SELECT coalesce(string_agg(pv.version, ' ' ORDER BY pv.version), '') FROM package_versions pv
		JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = $1 AND p.name = $2 AND pv.trashed_at IS NULL`, repo, pkg)
}

// files are the paths of a repository's live rows of maven_files, in text order.
func (e *tenv) files(repo string) string {
	e.t.Helper()
	return e.st.Text(`SELECT coalesce(string_agg(f.path, ' ' ORDER BY f.path), '') FROM maven_files f JOIN repositories r ON r.id = f.repo_id
		WHERE r.key = $1 AND f.removed_at IS NULL`, repo)
}

// has reports whether the text holds every word.
func has(text string, words ...string) bool {
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}
