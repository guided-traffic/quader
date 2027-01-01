//go:build integration

// Package cranlocal tests what only the integration stack shows of the local class of the CRAN format (formats/cran.md): the routes
// through the dispatcher, the upload by PUT and through /files/ with Basic and Bearer credentials and the challenge (R-CRAN-002,
// R-CRAN-006), the refusals in their one line of text (R-CRAN-007), the rows PostgreSQL holds of a source package and of each kind of
// binary (R-CRAN-010, R-CRAN-011), a version uploaded once per directory under its canonical form and one spelling per name (R-CRAN-003,
// R-CRAN-012), and the reads R makes of a local: the indexes, Meta/archive.rds and Archive/ rendered from the rows on every replica for
// the caller's view (R-CRAN-005, R-CRAN-008, R-CRAN-009). The grammar, the placement's sentences, the reader and the renderer's bytes
// against R's are the unit tests' and the kit's. Packages of 300 to 700 bytes built in the test.
package cranlocal

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	repo    = "cran-local"
	public  = "cran-public"
	base    = "/api/cran/" + project + "/" + repo + "/"
	files   = "/files/" + project + "/" + repo + "/"
	// bound is the private repository's upload bound: above every package of the test, below a declared length it refuses.
	bound = 64 << 10
)

// env is one installation with a private local CRAN repository whose uploads are bounded and a public one, and a login provider for a
// browser's session: alice may read, deploy, delete and manage both, carol may only read the private one, dave only its packages whose names
// begin with acme, and may deploy to the public one, which enforces package ownership.
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	alice, carol, dave string
	// alicePerson is alice, whose browser the screen's upload signs in (R-CRAN-013).
	alicePerson testenv.Person
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "cranlocal", SignIn: true, Env: []string{
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off", "QUADER_MALWARE_ENABLED=false",
	}})
	e := &env{t: t, st: st}
	alice, carol, dave := st.User("alice"), st.User("carol"), st.User("dave")
	st.Repository(repo, "local", "cran", `{"storage": {"maxUploadSize": 65536}}`)
	st.Repository(public, "local", "cran", `{"local": {"packageOwnership": "enforce"}}`)
	st.Exec("UPDATE project SET visibility = 'public' WHERE key = $1", project)
	st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = $1", public)
	st.Policy("cran-maintainers", []string{"read", "deploy", "delete", "manage"}, []string{repo, public}, alice)
	st.Policy("cran-readers", []string{"read"}, []string{repo}, carol)
	st.Policy("cran-publishers", []string{"read", "deploy"}, []string{public}, dave)
	st.Policy("cran-acme-readers", []string{"read"}, []string{repo}, dave)
	st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern)
		SELECT id, 'package', 'include', 'acme*' FROM authz_policy WHERE name = 'cran-acme-readers'`)
	e.alicePerson = alice
	e.alice, e.carol, e.dave = st.Token(alice, scope.Scope{Inherit: true}), st.Token(carol, scope.Default()), st.Token(dave, scope.Default())
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})
	return e
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t, c.st = t, e.st.For(t)
	return &c
}

// send sends a request to the replica with Basic credentials as R, renv, remotes and pak send them from a netrc file, any user name and
// the token as the password, or with the token as a Bearer token as install.packages(headers = …) sends it ("" for none). A positive
// length declares a Content-Length the body does not have, with Expect: 100-continue as curl sends it.
func (e *env) send(method, path, token string, bearer bool, body []byte, length int64) testenv.Answer {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	if length > 0 {
		rd = io.LimitReader(zeros{}, length)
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
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("anyone:"+token)))
	}
	tr := &http.Transport{DisableKeepAlives: true, ExpectContinueTimeout: 5 * time.Second}
	if length > 0 {
		req.ContentLength = length
		req.Header.Set("Expect", "100-continue")
	}
	if strings.HasPrefix(origin, "https:") {
		tr.TLSClientConfig = testenv.TLSConfig(e.t)
	}
	defer tr.CloseIdleConnections()
	res, err := (&http.Client{Timeout: 10 * time.Second, Transport: tr}).Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// put uploads a package file to a path below the private repository, as `curl --netrc -T` does.
func (e *env) put(token, p string, body []byte) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodPut, base+p, token, false, body, 0)
}

// get reads a path below the private repository with Basic credentials.
func (e *env) get(token, p string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, base+p, token, false, nil, 0)
}

// uploaded checks a success: 201 with the sentence that names the version and its path (R-CRAN-010).
func uploaded(t *testing.T, a testenv.Answer, sentence string) {
	t.Helper()
	if a.Status != http.StatusCreated || strings.TrimSpace(string(a.Body)) != sentence {
		t.Fatalf("got %d %q, want 201 %q", a.Status, a.Body, sentence)
	}
}

// refused checks a refusal as curl --fail-with-body prints it: the status and one line "<code>: <sentence>" of text that holds want
// (R-CRAN-007).
func refused(t *testing.T, a testenv.Answer, status int, code, want string) {
	t.Helper()
	body := string(a.Body)
	switch {
	case a.Status != status:
		t.Fatalf("got %d %s, want %d %s", a.Status, body, status, code)
	case a.Header.Get("Content-Type") != "text/plain; charset=utf-8" || strings.ContainsAny(body, "\r\n"):
		t.Fatalf("the refusal is no line of text: %s %q", a.Header.Get("Content-Type"), body)
	case !strings.HasPrefix(body, code+": ") || !strings.Contains(body, want):
		t.Fatalf("got %q, want the code %s and %q", body, code, want)
	}
}

// count counts the private repository's rows of cran_files that match where.
func (e *env) count(where string, args ...any) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM cran_files c JOIN repositories r ON r.id = c.repo_id WHERE r.key = $1 AND `+where,
		append([]any{repo}, args...)...)
}
