//go:build integration

// Package composerlocal tests what only the integration stack shows of the local class of the Composer format (formats/composer.md):
// packages.json and the routes through the dispatcher (R-COMPOSER-002), a package's two documents rendered from PostgreSQL's rows with
// gzip, Last-Modified and 304 (R-COMPOSER-005), the dist of an uploaded version and its archive (R-COMPOSER-006), the two credentials
// Composer sends and the public repository (R-COMPOSER-007), an error's body as Composer prints it (R-COMPOSER-008), the upload by PUT
// and through /files/ with its refusals (R-COMPOSER-009) and a version uploaded once (R-COMPOSER-011). The readers, the renderer, the
// date rule and every status's body are the unit tests' and the kit's. Archives of a few hundred bytes built in the test.
package composerlocal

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
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	repo    = "composer-local"
	public  = "composer-public"
	base    = "/api/composer/" + project + "/" + repo + "/"
	files   = "/files/" + project + "/" + repo + "/"
)

// cred is how a request carries a token: as Composer's http-basic sends it (any user name, the token as password), or as its bearer.
type cred int

const (
	basic cred = iota
	bearer
)

// env is one installation with a private and a public local Composer repository and two people: alice may read and deploy, carol may
// only read.
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	tokA, tokC string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "composerlocal", Env: []string{"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off"}})
	e := &env{t: t, st: st}
	alice, carol := st.User("alice"), st.User("carol")
	st.Repository(repo, "local", "composer", "")
	st.Repository(public, "local", "composer", "")
	st.Exec("UPDATE project SET visibility = 'public' WHERE key = $1", project)
	st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = $1", public)
	st.Policy("composer-writers", []string{"read", "deploy"}, []string{repo, public}, alice)
	st.Policy("composer-readers", []string{"read"}, []string{repo, public}, carol)
	e.tokA, e.tokC = st.Token(alice, scope.Default()), st.Token(carol, scope.Default())
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})
	return e
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// send sends a request to the replica with the token in the form c ("" for none) and the headers of hdr in pairs. A request that sets
// no Accept-Encoding takes the answer as sent: the client neither asks for nor undoes a compression.
func (e *env) send(method, path, token string, c cred, body []byte, hdr ...string) testenv.Answer {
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
	case c == bearer:
		req.Header.Set("Authorization", "Bearer "+token)
	default:
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("composer-user:"+token)))
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	tr := &http.Transport{DisableCompression: true}
	if strings.HasPrefix(origin, "https:") {
		tr.TLSClientConfig = testenv.TLSConfig(e.t)
	}
	hc := &http.Client{Timeout: 10 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := hc.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

// get reads a path below the private repository with the token as Composer's http-basic sends it.
func (e *env) get(token, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, base+p, token, basic, nil, hdr...)
}

// put uploads an archive to a path below the private repository with the token as Bearer, as curl --upload-file in a pipeline sends it.
func (e *env) put(token, p string, body []byte) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodPut, base+p, token, bearer, body)
}

// status checks an answer's status, and for a refusal the code of Composer's error body (formats/composer.md R-COMPOSER-008).
func status(t *testing.T, a testenv.Answer, want int, code string) {
	t.Helper()
	if a.Status != want {
		t.Fatalf("got %d %s, want %d %s", a.Status, a.Body, want, code)
	}
	if code == "" {
		return
	}
	var p struct{ Error, Code string }
	if err := json.Unmarshal(a.Body, &p); err != nil || p.Code != code || p.Error == "" || a.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %s (%s), want Composer's error body with %s", a.Status, a.Body, a.Header.Get("Content-Type"), code)
	}
}
