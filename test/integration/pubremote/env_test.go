//go:build integration

// Package pubremote tests the remote class of the pub format against the integration stack and the counting test upstream of
// test/pubstub (formats/pub.md R-PUB-014 to R-PUB-017): a listing asked with the API's Accept and fetched once per freshness period, the
// served listing on Quader's addresses without the upstream's advisories' time, an archive fetched once from the address its listing
// names on the stub's second host, a version the listing does not name refused without a request, an archive that differs from its
// archive_sha256 refused and not stored, an archive without one stored and marked unchecked, an unknown package's 404 remembered, a
// version the upstream drops kept listed and marked, a stale listing revalidated with one conditional request answered 304, the purge
// of a restore (R-BAK-008), and the catalogue's cases (catalogue_test.go): the search, a mirror pass, the shadowing check, the
// connection test and the row of an archive Quader does not read. The reading of a listing, the rewrite, the gate's checksum, the hint
// and the catalogue's answers are the unit tests' and the kit's (internal/formats/pub). The stub runs in the test process on TLS as
// repo.pub.localhost, archives.pub.localhost and foreign.pub.localhost; the replica reaches them through app.Options.DialOverride, and
// the egress rules admit the loopback address the stub listens on, as an operator would. Archives of about a kilobyte built in the
// test, listings below two kilobytes.
//
// What these tests do not prove, and who does: that dart pub get resolves through a remote, which is the e2e set pub (test/e2e/pub_test.go).
package pubremote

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
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/pubstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const project = testenv.DefaultProject

// tenv is one installation with one replica, the stub and an administrator's token.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *pubstub.Server
	run   *pubstub.Running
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
	ss, err := stubkit.NewSelfSigned("pubremote", pubstub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: pubstub.New()}
	if e.run, err = e.stub.Start("127.0.0.1:0", ss.ServerConfig()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "pubremote", Env: []string{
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

// repo writes a remote of a registry of the stub whose archives' host is an extra host, with the format's periods.
func (e *tenv) repo(key, reg string) {
	e.t.Helper()
	remote := map[string]any{
		"url": e.run.URL(reg), "authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 120, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 600,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
		"extraHosts":   []any{map[string]any{"pattern": pubstub.ArchiveHost, "sendCredentials": false}},
	}
	doc, err := json.Marshal(map[string]any{"remote": remote})
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "pub", string(doc))
}

// start starts the replica of the role all once the repositories are written.
func (e *tenv) start() {
	e.t.Helper()
	e.r = e.st.Start(e.t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: e.run.DialOverride()})
}

// get is dart pub's GET of a path below a repository's URL, as the administrator, with the API's Accept and the headers of hdr in pairs.
func (e *tenv) get(repo, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/pub/"+project+"/"+repo+"/"+p, e.admin, nil, append([]string{"Accept", pubstub.MediaAPI}, hdr...)...)
}

// requests counts the stub's requests of a kind for paths that end in suffix.
func (e *tenv) requests(kind, suffix string) int {
	return e.stub.Counts().Sum(func(en stubkit.Entry) bool { return en.Kind == kind && strings.HasSuffix(en.Path, suffix) })
}

// repoID is the database id of a repository of the default project.
func (e *tenv) repoID(key string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, key)
}

// count is the number of a table's rows of a repository.
func (e *tenv) count(table, repo string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM `+table+` WHERE repo_id = $1`, e.repoID(repo))
}

// items is the number of live items of a repository at a path.
func (e *tenv) items(repo, p string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2 AND i.trashed_at IS NULL`, repo, p)
}

// property is the number of an item's properties of a key.
func (e *tenv) property(repo, p, key string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM item_properties ip JOIN items i ON i.id = ip.item_id JOIN repositories r ON r.id = i.repo_id
	                     WHERE r.key = $1 AND i.path = $2 AND ip.key = $3`, repo, p, key)
}

// expire makes the stored listings of a repository stale, so that the next request revalidates them.
func (e *tenv) expire(repo string) {
	e.t.Helper()
	e.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 hour', validated_at = now() - interval '2 hours'
	             WHERE repo_id = $1 AND kind = 'metadata'`, e.repoID(repo))
}

// version is a version of the stub with its archive, a pubspec.yaml, a README and a library of about a kilobyte.
func version(name, v string) pubstub.Version {
	s := pubtest.Spec{Name: name, Version: v}
	return pubstub.Version{Version: v, Body: pubtest.Archive(s), Pubspec: json.RawMessage(pubtest.JSON(s))}
}

// listing is a listing as dart pub reads it.
type listing struct {
	Name              string   `json:"name"`
	AdvisoriesUpdated *string  `json:"advisoriesUpdated"`
	Latest            listed   `json:"latest"`
	Versions          []listed `json:"versions"`
}

type listed struct {
	Version       string  `json:"version"`
	Retracted     bool    `json:"retracted"`
	ArchiveURL    string  `json:"archive_url"`
	ArchiveSHA256 *string `json:"archive_sha256"`
}

// read reads an answer as a package's listing.
func read(t *testing.T, a testenv.Answer, name string) listing {
	t.Helper()
	var l listing
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &l) != nil || l.Name != name {
		t.Fatalf("the listing of %s: %d %.300s", name, a.Status, a.Body)
	}
	return l
}

// version is the object of a version in a listing.
func (l listing) version(v string) (listed, bool) {
	for _, e := range l.Versions {
		if e.Version == v {
			return e, true
		}
	}
	return listed{}, false
}
