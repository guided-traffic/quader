//go:build integration

// Package condaremote tests the remote class of the conda format against the integration stack and the counting test upstream of
// test/condastub (formats/conda.md R-CONDA-012 to R-CONDA-015): the shard index fetched once per freshness period and served with its
// bases "", a shard fetched once from its shards base and held to its hash and to its name, the classic index fetched once as .zst and
// served in both forms, a channel without a .zst or without shards, a file fetched once from its base and held to its record, a file no
// record names stored and marked, the link scripts of a cached package (R-CONDA-11570), terms.json, another upstream address, which drops the indexes (R-REPO-048), the
// purge of a restore, and a remote's indexes under its delivery rules. The codecs, the gate's decisions, the
// catalogue, the probe and the kit's delivery checks are the unit tests' and the kit's (internal/formats/conda). The stub runs in the test
// process on TLS as conda.localhost and cdn.conda.localhost; the replica reaches them through app.Options.DialOverride, and the egress
// rules admit the loopback address the stub listens on, as an operator would. Packages of 600 to 900 bytes.
//
// What these tests do not prove, and who does: that conda, mamba and pixi install through a remote, which is the e2e set conda's
// (R-CONDA-025, package CONDA-13).
package condaremote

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
	"github.com/guided-traffic/quader/test/condastub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const project = testenv.DefaultProject

// tenv is one installation with one replica, the stub and an administrator's token.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *condastub.Server
	run   *condastub.Running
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

// newEnv starts the stub and a stack; the remotes are written into the database by repo before start.
func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("condaremote", condastub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: condastub.New()}
	if e.run, err = e.stub.Start("127.0.0.1:0", ss.ServerConfig()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "condaremote", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_AUDIT_RECORD_DOWNLOADS=true",
		"QUADER_STORAGE_STATS_FLUSH_INTERVAL=1s",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
	}})
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	return e
}

// repo writes a remote of a channel of the stub whose CDN host is an extra host; doc holds further members of the repository's document.
func (e *tenv) repo(key, channel string, doc map[string]any) {
	e.t.Helper()
	remote := map[string]any{
		"url": e.run.URL(channel), "extraHosts": []any{map[string]any{"pattern": condastub.CDNHost, "sendCredentials": false}},
		"authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 1200, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 600,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}
	full := map[string]any{"remote": remote}
	for k, v := range doc {
		full[k] = v
	}
	b, err := json.Marshal(full)
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "conda", string(b))
}

// start starts the replica of the role all once the repositories are written.
func (e *tenv) start() {
	e.t.Helper()
	e.r = e.st.Start(e.t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: e.run.DialOverride()})
}

// get is a client's GET of a path below a repository's URL, as the administrator.
func (e *tenv) get(repo, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/conda/"+project+"/"+repo+"/"+p, e.admin, nil, hdr...)
}

// requests counts the stub's GETs of a kind for paths that end in suffix.
func (e *tenv) requests(kind, suffix string) int {
	return e.stub.Counts().Sum(func(en stubkit.Entry) bool {
		return en.Kind == kind && en.Method == http.MethodGet && strings.HasSuffix(en.Path, suffix)
	})
}

// repoID is the database id of a repository of the default project.
func (e *tenv) repoID(key string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, key)
}

// stored is the number of live items of a repository at a path.
func (e *tenv) stored(repo, p string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NULL`, e.repoID(repo), p)
}

// expire makes the stored documents of a repository stale, so that the next request revalidates them.
func (e *tenv) expire(repo string) {
	e.t.Helper()
	e.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 hour', validated_at = now() - interval '2 hours'
	             WHERE repo_id = $1 AND kind = 'metadata'`, e.repoID(repo))
}

// snippet is the start of a body for a failure's message.
func snippet(b []byte) string {
	if len(b) > 300 {
		return string(b[:300]) + "…"
	}
	return string(b)
}
