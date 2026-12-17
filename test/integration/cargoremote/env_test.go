//go:build integration

// Package cargoremote tests the remote class of the Cargo format against the integration stack and the counting test upstream of
// test/cargostub (formats/cargo.md R-CARGO-015 to R-CARGO-017): config.json and an index file fetched once per freshness period, a .crate
// fetched once from the address the upstream's dl names on a second host and checked against its line's cksum, an unknown crate's 404
// remembered, an upstream failure answered 502, a version the upstream drops kept as a held line, a yank upstream recorded, a delivery
// rule's held-back version left out, the search passed through once, an upstream with auth-required read with the remote's token,
// checksumPolicy ignore refused, an unreadable line left out alone, the deletion of a crate with "_" marked, a mirror pass, the shadowing
// check over the other spelling (catalogue_test.go), and the purge of a restore (R-BAK-008). The dl expansion, the reading of an index file, the held lines
// of the data port, the catalogue and the probe are the unit tests' and the kit's (internal/formats/cargo). The stub runs in the test
// process on TLS as index.crates.localhost, static.crates.localhost and crates.localhost; the replica reaches them through
// app.Options.DialOverride, and the egress rules admit the loopback address the stub listens on, as an operator would. Crates of two
// files and about 300 bytes, built in the test.
//
// What these tests do not prove, and who does: that cargo builds through a remote, which is the e2e set cargo's.
package cargoremote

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
	"github.com/guided-traffic/quader/test/cargostub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// tokenRef names the token of the remote of a registry with auth-required: a file of the folder localhost.
	tokenRef = "localhost/cargo-token"
)

// tenv is one installation with one replica, the stub and an administrator's token.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *cargostub.Server
	run   *cargostub.Running
	r     *testenv.Replica
	admin string
	token string
}

// at is the tenv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *tenv) at(t *testing.T) *tenv {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// newEnv starts the stub and a stack; the remotes are written into the database by repo before start.
func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("cargoremote", cargostub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: cargostub.New()}
	if e.run, err = e.stub.Start("127.0.0.1:0", ss.ServerConfig()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.run.Close() })
	// A fake registry token, assembled at run time.
	e.token = strings.Join([]string{"cargo", "remote", "token"}, "-")
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "cargoremote", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
		testenv.SecretsDir(t, map[string]string{tokenRef: e.token}),
	}})
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	return e
}

// repo writes a remote of a registry of the stub whose files' and search's hosts are extra hosts, with the credential when the remote
// has an account.
func (e *tenv) repo(key, reg string, opts ...func(remote map[string]any)) {
	e.t.Helper()
	remote := map[string]any{
		"url": e.run.URL(reg), "authMode": "none", "username": "", "password": nil,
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
	for _, o := range opts {
		o(remote)
	}
	send := remote["authMode"] != "none"
	remote["extraHosts"] = []any{
		map[string]any{"pattern": cargostub.DLHost, "sendCredentials": send},
		map[string]any{"pattern": cargostub.APIHost, "sendCredentials": send},
	}
	doc, err := json.Marshal(map[string]any{"remote": remote})
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "cargo", string(doc))
	if send {
		e.st.Exec(`INSERT INTO repository_secrets (repo_id, field, secret_ref) SELECT id, '/remote/password', $2::text::jsonb FROM repositories WHERE key = $1`,
			key, `{"file":"`+tokenRef+`"}`)
	}
}

// withToken gives a remote the registry's token as its bearer credential, the file tokenRef.
func withToken(remote map[string]any) {
	remote["authMode"] = "bearer"
	remote["password"] = map[string]any{"secretRef": map[string]any{"file": tokenRef}}
}

// start starts the replica of the role all once the repositories are written.
func (e *tenv) start() {
	e.t.Helper()
	e.r = e.st.Start(e.t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: e.run.DialOverride()})
}

// get is a client's GET of a path below a repository's URL, as the administrator.
func (e *tenv) get(repo, p string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/cargo/"+project+"/"+repo+"/"+p, e.admin, nil)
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

// expire makes the stored documents of a repository stale, so that the next request fetches them again.
func (e *tenv) expire(repo string) {
	e.t.Helper()
	e.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 hour', validated_at = now() - interval '2 hours'
	             WHERE repo_id = $1 AND kind = 'metadata'`, e.repoID(repo))
}

// lines reads an answer as an index file: each version with its yanked flag.
func lines(t *testing.T, a testenv.Answer) map[string]bool {
	t.Helper()
	if a.Status != http.StatusOK {
		t.Fatalf("the index file: %d %.300s", a.Status, a.Body)
	}
	out := map[string]bool{}
	for l := range strings.Lines(string(a.Body)) {
		var line struct {
			Vers   string `json:"vers"`
			Yanked bool   `json:"yanked"`
		}
		if err := json.Unmarshal([]byte(l), &line); err != nil {
			t.Fatalf("a line of the index file: %v: %q", err, l)
		}
		out[line.Vers] = line.Yanked
	}
	return out
}
