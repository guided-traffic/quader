//go:build integration

// Package condalocal tests what only the integration stack shows of the local class of the conda format (formats/conda.md): the routes
// through the dispatcher, the publish by PUT and through /files/ with Basic and Bearer credentials and the grants (R-CONDA-008,
// R-CONDA-020), a file published once (R-CONDA-009), the indexes rendered from PostgreSQL's rows at once after a commit, a name's old
// shard served by its hash after the name changed, the caller's filter (R-CONDA-010), and the delete and the restore from the trash can
// (R-CONDA-011), a copy and a move of a version into another channel (R-CONDA-001), a version's view, runtime and dependencies read from PostgreSQL's rows (R-CONDA-023),
// and the link scripts a job reads (R-CONDA-11570). The readers, the codecs and
// the rules that need no database are the unit tests' and the kit's. Packages of 600 to 900 bytes built in the test.
package condalocal

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/conda"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	repo    = "conda-local"
	// release is the channel a version of repo is copied and moved into.
	release = "conda-release"
	base    = "/api/conda/" + project + "/" + repo + "/"
	files   = "/files/" + project + "/" + repo + "/"
)

// env is one installation with two private local Conda repositories and four people: alice may read, deploy and delete in both, carol may
// only read the first, dave may read its packages acme-* alone, ops administers the instance and restores from the trash can.
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	tokA, tokC, tokD, admin string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvWithin(t, conda.DefaultBounds())
}

// newEnvWithin is newEnv with lowered bounds of what the format holds of an index.
func newEnvWithin(t *testing.T, b conda.Bounds) *env {
	t.Helper()
	f, _ := formats.Lookup(string(conda.ID))
	f.(*conda.Format).SetBounds(b)
	t.Cleanup(func() { f.(*conda.Format).SetBounds(conda.DefaultBounds()) }) // after the replica stopped: its cleanup is a later one
	st := testenv.NewStack(t, testenv.StackOptions{Name: "condalocal", Env: []string{"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off"}})
	e := &env{t: t, st: st}
	alice, carol, dave, ops := st.User("alice"), st.User("carol"), st.User("dave"), st.User("ops")
	st.Repository(repo, "local", "conda", "")
	st.Repository(release, "local", "conda", "")
	st.Policy("conda-writers", []string{"read", "deploy", "delete"}, []string{repo, release}, alice)
	st.Policy("conda-readers", []string{"read"}, []string{repo}, carol)
	st.Policy("conda-acme-readers", []string{"read"}, []string{repo}, dave)
	st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern)
		SELECT id, 'package', 'include', 'acme-*' FROM authz_policy WHERE name = 'conda-acme-readers'`)
	st.Bind("admin", ops)
	e.tokA, e.tokC, e.tokD = st.Token(alice, scope.Default()), st.Token(carol, scope.Default()), st.Token(dave, scope.Default())
	e.admin = st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})
	return e
}

// send sends a request to the replica with Basic credentials as conda's .netrc sends them, any user name and the token as the password,
// or with the token as a Bearer token as pixi sends it ("" for none).
func (e *env) send(method, path, token string, bearer bool, body []byte, hdr ...string) testenv.Answer {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	origin := e.st.Origin(e.r.Addr("default"))
	req, err := http.NewRequestWithContext(context.Background(), method, origin+path, rd)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = testenv.DefaultHost
	switch {
	case token == "":
	case bearer:
		req.Header.Set("Authorization", "Bearer "+token)
	default:
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("ci:"+token)))
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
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

// put uploads a package file to a path of the layout, as `curl -T` does.
func (e *env) put(token, p string, body []byte) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodPut, base+p, token, false, body)
}

// get reads a path below the repository with Basic credentials.
func (e *env) get(token, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, base+p, token, false, nil, hdr...)
}

// status checks an answer's status, and for a refusal the code of its problem details (formats/conda.md R-CONDA-002).
func status(t *testing.T, a testenv.Answer, want int, code string) {
	t.Helper()
	if a.Status != want {
		t.Fatalf("got %d %s, want %d %s", a.Status, a.Body, want, code)
	}
	if code == "" {
		return
	}
	var p struct{ Code string }
	if err := json.Unmarshal(a.Body, &p); err != nil || p.Code != code || !strings.HasPrefix(a.Header.Get("Content-Type"), "application/problem+json") {
		t.Fatalf("got %d %s (%s), want the problem %s", a.Status, a.Body, a.Header.Get("Content-Type"), code)
	}
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// records counts the repository's rows of conda_records that match where.
func (e *env) records(where string, args ...any) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM conda_records c JOIN repositories r ON r.id = c.repo_id WHERE r.key = $1 AND `+where,
		append([]any{repo}, args...)...)
}

// operation is the repository's latest operation in the trash can.
func (e *env) operation() string {
	e.t.Helper()
	return e.st.Text(`SELECT t.id::text FROM trash_operations t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1
		ORDER BY t.trashed_at DESC LIMIT 1`, repo)
}
