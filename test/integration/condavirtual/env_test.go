//go:build integration

// Package condavirtual tests what only the integration stack shows of the virtual class of the conda format (formats/conda.md R-CONDA-017,
// R-CONDA-019): a virtual repository over a local member and a remote member of the counting test upstream test/condastub. A name both
// members hold taken from the local member alone, a noarch build of the local member keeping the remote's platform builds of the name
// out, a name the local member claims served by no member, a shard and a file from the member the name is chosen from, the classic index
// merged by the same choice, an upload through the virtual repository landing in its deploy target, and the shadowing check of a first
// publish of a name the remote serves (R-REPO-048, R-CONDA-016). The choice over the members' parts and the claims it asks are the unit
// tests' (internal/formats/conda). The stub runs in the test process on TLS; the replica reaches it through app.Options.DialOverride.
// Packages of 600 to 900 bytes built in the test.
//
// What these tests do not prove, and who does: that conda, mamba and pixi install through a virtual repository, which is the e2e set
// conda's (R-CONDA-025, package CONDA-13).
package condavirtual

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/test/condastub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// local and remote are the members, in this order; all is the virtual repository over both with local as its deploy target.
	local   = "conda-local"
	remote  = "conda-remote"
	all     = "conda-all"
	channel = "main"
	// claimed is the name the local member claims by hand and does not hold.
	claimed = "acme-claimed"
	// beside is a prefix the local member claims by hand: the remote's acme-other stands beside it and is served.
	beside = "acme-other-*"
)

// narrowNames are the names narrow may read in the members.
var narrowNames = []string{"acme-hello", "acme-other"}

// tenv is one installation with one replica, the stub, an administrator's token and dave's, who reads every repository and may deploy
// to the local member and the virtual repository and holds no manage; narrow's, who reads the virtual repository and of its members only
// the names acme-hello and acme-other (R-AUTHZ-005); and loner's, who reads the virtual repository and the local member and nothing of the
// remote member.
type tenv struct {
	t    *testing.T
	st   *testenv.Stack
	stub *condastub.Server
	// url is the address of a channel of the stub.
	url    func(channel string) string
	r      *testenv.Replica
	admin  string
	dave   string
	narrow string
	loner  string
}

// at is the tenv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *tenv) at(t *testing.T) *tenv {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// newEnv makes the installation. Its one replica starts after the members joined and after seed wrote what else the test needs (a
// delivery rule, a further virtual repository), and reads them in its first snapshot; the local member holds nothing yet: the test publishes through the virtual
// repository.
func newEnv(t *testing.T, seed ...func(e *tenv)) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("condavirtual", condastub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: condastub.New()}
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	e.url = run.URL
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "condavirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
		"QUADER_CACHE_READING_BYTES=0", // the shadowing check reads the stored indexes, not what the replica kept of them
	}})
	e.st.Repository(local, "local", "conda", "")
	for _, pattern := range []string{claimed, beside} {
		e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, $2, 'manual', 'members' FROM repositories WHERE key = $1`,
			local, pattern)
	}
	e.st.Repository(remote, "remote", "conda", remoteConfig(t, run.URL(channel)))
	e.virtual(all, local, remote)
	ops, dave := e.st.User("ops"), e.st.User("dave")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.st.Policy("conda-readers", []string{"read"}, []string{local, remote, all}, dave)
	e.st.Policy("conda-deployers", []string{"read", "deploy"}, []string{local, all}, dave)
	e.dave = e.st.Token(dave, scope.Default())
	narrow, loner := e.st.User("narrow"), e.st.User("loner")
	e.st.Policy("conda-virtual-readers", []string{"read"}, []string{all}, narrow)
	e.st.Policy("conda-narrow", []string{"read"}, []string{local, remote}, narrow)
	for _, name := range narrowNames {
		e.st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern)
			SELECT id, 'package', 'include', $1 FROM authz_policy WHERE name = 'conda-narrow'`, name)
	}
	e.st.Policy("conda-local-readers", []string{"read"}, []string{all, local}, loner)
	e.narrow, e.loner = e.st.Token(narrow, scope.Default()), e.st.Token(loner, scope.Default())
	for _, f := range seed {
		f(e)
	}
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: run.DialOverride()})
	return e
}

// virtual makes the virtual repository all over the members local and remote, with local as its deploy target.
func (e *tenv) virtual(all, local, remote string) {
	e.st.Repository(all, "virtual", "conda", "")
	for i, m := range []string{local, remote} {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, m, i)
	}
	e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, local)
}

// remoteConfig is a remote of a channel of the stub whose CDN host is an extra host.
func remoteConfig(t *testing.T, url string) string {
	t.Helper()
	doc, err := json.Marshal(map[string]any{"remote": map[string]any{
		"url": url, "extraHosts": []any{map[string]any{"pattern": condastub.CDNHost, "sendCredentials": false}},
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
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}

// send is a client's request below a repository's URL with the token as Basic credentials, as conda's .netrc sends them.
func (e *tenv) send(method, repo, p, token string, body []byte) testenv.Answer {
	e.t.Helper()
	return e.do(method, repo, p, token, body, nil)
}

func (e *tenv) do(method, repo, p, token string, body []byte, header http.Header) testenv.Answer {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	origin := e.st.Origin(e.r.Addr("default"))
	req, err := http.NewRequestWithContext(context.Background(), method, origin+"/api/conda/"+project+"/"+repo+"/"+p, rd)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = testenv.DefaultHost
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("ci:"+token)))
	for k, v := range header {
		req.Header[k] = v
	}
	c := &http.Client{Timeout: 10 * time.Second}
	if strings.HasPrefix(origin, "https:") {
		c.Transport = &http.Transport{TLSClientConfig: testenv.TLSConfig(e.t)}
	}
	res, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

// sendHeader is the administrator's GET of a path below a repository with one header more.
func (e *tenv) sendHeader(repo, p, name, value string) testenv.Answer {
	e.t.Helper()
	return e.do(http.MethodGet, repo, p, e.admin, nil, http.Header{name: []string{value}})
}

// get is the administrator's GET of a path below a repository.
func (e *tenv) get(repo, p string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, repo, p, e.admin, nil)
}

// requests counts the stub's GETs of a kind for paths that end in suffix.
func (e *tenv) requests(kind, suffix string) int {
	return e.stub.Counts().Sum(func(en stubkit.Entry) bool {
		return en.Kind == kind && en.Method == http.MethodGet && strings.HasSuffix(en.Path, suffix)
	})
}

// items counts the live items of a repository at a path.
func (e *tenv) items(repo, p string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2 AND i.trashed_at IS NULL`, repo, p)
}

// shardIndex reads an answer as a shard index.
func shardIndex(t *testing.T, a testenv.Answer) repodata.ShardIndex {
	t.Helper()
	if a.Status != http.StatusOK {
		t.Fatalf("the shard index: %d %.300s", a.Status, a.Body)
	}
	ix, err := repodata.ReadShardIndex(t.Context(), a.Body, untrusted.DefaultLimits())
	if err != nil {
		t.Fatalf("the shard index does not read: %v", err)
	}
	return ix
}

// names are the names a shard index lists, sorted.
func names(ix repodata.ShardIndex) []string {
	var out []string
	for n := range ix.Shards {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

// classicFiles are the file names a classic index lists, sorted.
func classicFiles(t *testing.T, a testenv.Answer) []string {
	t.Helper()
	return slices.Sorted(maps.Keys(classicRecords(t, a)))
}

// classicRecords are the records of a classic index by file name.
func classicRecords(t *testing.T, a testenv.Answer) map[string]string {
	t.Helper()
	var doc struct {
		Packages      map[string]json.RawMessage `json:"packages"`
		PackagesConda map[string]json.RawMessage `json:"packages.conda"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &doc) != nil {
		t.Fatalf("the classic index: %d %.300s", a.Status, a.Body)
	}
	out := map[string]string{}
	for _, section := range []map[string]json.RawMessage{doc.Packages, doc.PackagesConda} {
		for f, r := range section {
			out[f] = string(r)
		}
	}
	return out
}
