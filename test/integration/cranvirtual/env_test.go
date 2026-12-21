//go:build integration

// Package cranvirtual tests what only the integration stack shows of the virtual class of the CRAN format (formats/cran.md R-CRAN-020,
// R-CRAN-021): a virtual repository over a local member, its deploy target, and a remote member of the counting test upstream
// test/cranstub. A name the local holds served from the local whole, the stub's newer version of it and a name the local claims by hand
// never asked of the stub; a name only the stub lists from the stub, with its entries below a Path; an upload through the virtual
// repository landing in the local and in the virtual's next index; Meta/archive.rds and Archive/ by the same choice; a claim set after
// the merge was kept (Q-CRAN-84); a reader who may not fill the remote shown what it stores alone; a virtual repository without a deploy target. The choice over fakes is the unit test's
// (internal/formats/cran). The stub runs in the test process on TLS as cran.localhost. Packages of 300 to 700 bytes.
//
// What these tests do not prove: that R installs through a virtual repository, which the build of CRAN-9 showed once with R 4.6.2 and the
// e2e set cran is to hold (R-CRAN-022, package CRAN-12).
package cranvirtual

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
	"github.com/guided-traffic/quader/test/cranstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// local is the deploy target, remote the member of the stub; all is the virtual repository over the two in this order, bare one over
	// local without a deploy target.
	local  = "cran-local"
	remote = "cran-remote"
	all    = "cran-all"
	bare   = "cran-bare"
	// claimed is the name the local member claims by hand and does not hold.
	claimed = "acmeclaimed"
)

// tenv is one installation with one replica, the stub and the tokens of the administrator and of reader, who reads the three
// repositories and may not fill the remote, whose cacheFillAction is deploy.
type tenv struct {
	t      *testing.T
	st     *testenv.Stack
	stub   *cranstub.Server
	r      *testenv.Replica
	admin  string
	reader string
}

// at is the tenv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *tenv) at(t *testing.T) *tenv {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// newEnv makes the installation and starts its replica; the stub serves what publish gave it.
func newEnv(t *testing.T, publish func(s *cranstub.Server)) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("cranvirtual", cranstub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: cranstub.New()}
	publish(e.stub)
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "cranvirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
		"QUADER_MALWARE_ENABLED=false",
	}})
	st := e.st
	st.Repository(local, "local", "cran", "")
	st.Repository(remote, "remote", "cran", remoteConfig(t, run.URL("cran")))
	st.Repository(all, "virtual", "cran", "")
	st.Repository(bare, "virtual", "cran", "")
	for i, m := range []string{local, remote} {
		st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, m, i)
	}
	st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
		SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, bare, local)
	st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, local)
	st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, $2, 'manual', 'members' FROM repositories WHERE key = $1`,
		local, claimed)
	ops, reader := st.User("ops"), st.User("reader")
	st.Bind("admin", ops)
	e.admin = st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	st.Policy("cran-readers", []string{"read"}, []string{all, local, remote}, reader)
	e.reader = st.Token(reader, scope.Default())
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: run.DialOverride()})
	return e
}

// remoteConfig is a remote of a root of the stub whose cache only a caller who may deploy to it fills.
func remoteConfig(t *testing.T, url string) string {
	t.Helper()
	doc, err := json.Marshal(map[string]any{"remote": map[string]any{
		"url": url, "extraHosts": []any{}, "authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "deploy",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 600,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}

// get is a GET of a path below a repository's URL with a token.
func (e *tenv) get(token, repo, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/cran/"+project+"/"+repo+"/"+p, token, nil, hdr...)
}

// put is the administrator's upload of a package file to a path below a repository, as `curl -T` sends it.
func (e *tenv) put(repo, p string, body []byte) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodPut, "/api/cran/"+project+"/"+repo+"/"+p, e.admin, body)
}

// files counts the stub's GETs of package files whose path ends in suffix.
func (e *tenv) files(suffix string) int {
	return e.stub.Counts().Sum(func(en stubkit.Entry) bool {
		return en.Kind == cranstub.KindFile && en.Method == http.MethodGet && strings.HasSuffix(en.Path, suffix)
	})
}

// snippet is the start of a body for a failure's message.
func snippet(b []byte) string {
	if len(b) > 300 {
		return string(b[:300]) + "…"
	}
	return string(b)
}
