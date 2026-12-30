//go:build integration

// Package huggingfaceremote tests the remote class of the Hugging Face format against the integration stack and the counting test
// upstream of test/hfstub (formats/huggingface.md R-HF-001, R-HF-004 to R-HF-011): the format in the formats list, a branch that moves
// and a model the upstream drops, a listing of three upstream pages, a file fetched by its commit through the upstream's redirects, a
// file with one wrong byte, the Xet signals the stub sends, the remote's token and the CDN that never receives it, the Hub's refusals
// as two clients' recorded request sequences meet them, a file of 49 GB, and a cleanup rule that keeps the commit main names. The
// grammars, the documents' shapes, the headers of a HEAD, the error table and the bounds are the unit tests' and the kit's
// (internal/formats/huggingface). The stub runs in the test
// process on TLS as hub.localhost and cdn.localhost; the replicas reach both through app.Options.DialOverride, and the egress rules
// admit the loopback address the stub listens on, as an operator would.
//
// What these tests do not prove, and who does: that hf and llama.cpp download through a remote, which is the e2e set huggingface.
package huggingfaceremote

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/hfstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const project = testenv.DefaultProject

// scratchRepos is how many anonymous repositories newEnv makes for the cases that need an empty cache.
const scratchRepos = 6

const (
	// rToken reads the stub with its account's token, a file of the folder localhost (Q-REPO-493).
	rToken   = "hf-token"
	tokenRef = "localhost/hub-token"
)

// tenv is one installation with the repositories above, a stub and an administrator's token.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *hfstub.Server
	run   *hfstub.Running
	dial  map[string]string
	admin string
	// used counts the scratch repositories handed out; every view shares it.
	used *atomic.Int64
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

// newEnv starts a stub and a stack whose repositories hf-1 to hf-6 read the stub anonymously and hf-token with the stub's token; the
// members of override replace those of every repository's remote section.
func newEnv(t *testing.T, override map[string]any, env ...string) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("huggingfaceremote", hfstub.LoopbackHosts...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, used: new(atomic.Int64)}
	if e.stub, err = hfstub.New(hfstub.Config{}); err != nil {
		t.Fatal(err)
	}
	if e.run, err = e.stub.Start("127.0.0.1:0", ss.ServerConfig()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.run.Close() })
	e.dial = e.run.DialOverride()

	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "huggingfaceremote", Env: append([]string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		testenv.SecretsDir(t, map[string]string{tokenRef: hfstub.DefaultToken}),
	}, env...)})

	for i := 1; i <= scratchRepos; i++ {
		e.repo("hf-"+strconv.Itoa(i), override)
	}
	tok := map[string]any{"authMode": "bearer", "password": map[string]any{"secretRef": map[string]any{"file": tokenRef}}}
	for k, v := range override {
		tok[k] = v
	}
	e.repo(rToken, tok)
	e.st.Exec(`INSERT INTO repository_secrets (repo_id, field, secret_ref) SELECT id, '/remote/password', $2::text::jsonb FROM repositories WHERE key = $1`,
		rToken, `{"file":"`+tokenRef+`"}`)

	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	return e
}

// repo creates a remote repository of the format with the values a new one of the Hugging Face preset holds (the metadata period of
// 600 s, the artifact limit of 50 GB of Q-HF-11, the checksum policy verify-if-available), whose upstream is the stub's Hub; the CDN is
// no extra host and receives no credential.
func (e *tenv) repo(key string, override map[string]any) {
	e.t.Helper()
	remote := map[string]any{
		"url": e.run.URL + "/", "extraHosts": []any{},
		"authMode": "none", "username": "", "password": nil, "clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false,
		"outboundProxy": map[string]any{"mode": "direct"}, "connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil,
		"cacheFillAction": "read", "downloadOnProbe": false,
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 300,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": false, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": 50_000_000_000, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}
	for k, v := range override {
		remote[k] = v
	}
	doc, err := json.Marshal(map[string]any{"remote": remote})
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "huggingface", string(doc))
}

// fresh returns an anonymous repository of the installation that nothing has been fetched through.
func (e *tenv) fresh() string {
	e.t.Helper()
	n := e.used.Add(1)
	if n > scratchRepos {
		e.t.Fatal("no scratch repository left")
	}
	return "hf-" + strconv.FormatInt(n, 10)
}

// start starts a replica of the role all.
func (e *tenv) start(env ...string) *testenv.Replica {
	e.t.Helper()
	return e.st.Start(e.t, testenv.ReplicaOptions{
		Name: "all-" + strconv.Itoa(len(e.st.Replicas())+1), Role: "all", DialOverride: e.dial, Env: env,
	})
}

// base is the repository URL, a client's HF_ENDPOINT.
func base(repo string) string { return "/api/huggingface/" + project + "/" + repo + "/" }

// do is a client's request for a path below the repository URL, as the administrator; hdr are pairs of header name and value.
func (e *tenv) do(r *testenv.Replica, method, repo, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(r, method, base(repo)+p, e.admin, nil, hdr...)
}

func (e *tenv) get(r *testenv.Replica, repo, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.do(r, http.MethodGet, repo, p, hdr...)
}

// streamed is a GET whose body may be cut: the bytes that arrived and the read's error.
type streamed struct {
	status int
	header http.Header
	body   []byte
	err    error
}

func (e *tenv) stream(r *testenv.Replica, repo, p string) streamed {
	e.t.Helper()
	return e.streamThen(r, repo, p, 0, func() {})
}

// streamThen is stream, and runs then once the client has the first n bytes of the body, or the read of them has failed.
func (e *tenv) streamThen(r *testenv.Replica, repo, p string, n int, then func()) streamed {
	e.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, e.st.Origin(r.Addr("default"))+base(repo)+p, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = testenv.DefaultHost
	req.Header.Set("Authorization", "Bearer "+e.admin)
	res, err := testenv.Client.Do(req)
	if err != nil {
		return streamed{err: err}
	}
	defer res.Body.Close()
	first := make([]byte, n)
	n, err = io.ReadFull(res.Body, first)
	then()
	got := streamed{status: res.StatusCode, header: res.Header, body: first[:n], err: err}
	if err == nil {
		var rest []byte
		rest, got.err = io.ReadAll(res.Body)
		got.body = append(got.body, rest...)
	}
	return got
}

// stored counts the live files of a repository below a model's commit.
func (e *tenv) stored(repo, model, commit string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id JOIN project p ON p.id = r.project_id
		WHERE p.key = $1 AND r.key = $2 AND i.kind = 'file' AND i.trashed_at IS NULL AND i.path LIKE $3`,
		project, repo, "models/"+model+"/"+commit+"/%")
}

// commit is the commit a revision of a stub model names now.
func (e *tenv) commit(model, rev string) hfstub.Commit {
	e.t.Helper()
	c, err := e.stub.Commit(model, rev)
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

// file is a file of a commit of the stub.
func file(c hfstub.Commit, p string) hfstub.File {
	for _, f := range c.Files {
		if f.Path == p {
			return f
		}
	}
	return hfstub.File{}
}

// errorCode is the Hub's X-Error-Code of an answer.
func errorCode(a testenv.Answer) string { return a.Header.Get("X-Error-Code") }

// hubError is the message of the Hub's {"error"} body, "" for another body.
func hubError(body []byte) string {
	var b struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &b) != nil {
		return ""
	}
	return b.Error
}

// xetSignals lists the Xet signals of an answer (R-HF-008): an X-Xet-* header, a Link of rel xet-auth or xet-reconstruction-info, a
// member xetHash in the body.
func xetSignals(h http.Header, body []byte) []string {
	var out []string
	for k := range h {
		if strings.HasPrefix(strings.ToLower(k), "x-xet-") {
			out = append(out, k)
		}
	}
	for _, l := range h.Values("Link") {
		if strings.Contains(l, "xet-") {
			out = append(out, "Link: "+l)
		}
	}
	if strings.Contains(string(body), `"xetHash"`) {
		out = append(out, "xetHash in the body")
	}
	return out
}
