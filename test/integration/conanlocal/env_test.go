//go:build integration

// Package conanlocal tests what only the integration stack shows of the local class of the Conan format (formats/conan.md): the routes
// through the dispatcher and the paths that are none (R-CONAN-002), the ping and the login with a personal and a CI identity's token
// while npm's legacy login is off (R-CONAN-007, R-CONAN-008), the challenge (R-CONAN-009), an upload in Conan's order into PostgreSQL's
// rows and the object store, its completion and its refusals (R-CONAN-010 to R-CONAN-014), the stored paths (R-CONAN-016), and what
// conan search, conan list, conan install and conan download read of it (R-CONAN-005, R-CONAN-006, R-CONAN-024), what conan remove
// takes, the trash can, a copy and a move (R-CONAN-015), the sweep of unfinished uploads (R-CONAN-014), a
// cleanup rule over revisions (R-CONAN-027), and the mark of a signing plugin's file (R-CONAN-029). The sentence of every
// refusal, the races of a completion, the bounds of the searches and the readers are the unit tests' and the kit's. Recipes and binaries
// of a few hundred bytes built in the test.
package conanlocal

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	repo    = "conan-local"
	public  = "conan-public"
	reads   = "conan-reads"
	removed = "conan-removed"
	release = "conan-release"
	swept   = "conan-swept"
	cleaned = "conan-cleaned"
	base    = "/api/conan/" + project + "/" + repo + "/"

	// customers is an endpoint of the replica that exposes a part of the private repository (R-CONAN-028, R-EP-018) and accepts the
	// tokens bound to it (R-EP-010).
	customersHost     = "conan.acme.test"
	customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages"]}}`
)

// env is one installation with a private and a public local Conan repository, one the test of the reads fills and two of the removals and the
// copies: alice may read, upload, overwrite, delete and manage, carol may only read, dave may read and upload, ops administers the
// installation (the trash can's restore).
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	// base is the path of the repository the helpers speak to.
	base string

	alice, carol, dave, admin string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "conanlocal", Env: []string{
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off", "QUADER_MALWARE_ENABLED=false",
		"QUADER_AUTH_CLIENTS_NPM_LEGACY_LOGIN=false", testenv.PipelineEgress, // npm's switch is npm's alone (R-AUTH-035)
	}})
	e := &env{t: t, st: st, base: base}
	alice, carol, dave, ops := st.User("alice"), st.User("carol"), st.User("dave"), st.User("ops")
	st.Bind("admin", ops)
	st.Repository(repo, "local", "conan", "")
	st.Repository(public, "local", "conan", "")
	for _, key := range []string{reads, removed, release, swept, cleaned} {
		st.Repository(key, "local", "conan", "")
	}
	st.Exec("UPDATE project SET visibility = 'public' WHERE key = $1", project)
	st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = $1", public)
	st.Policy("conan-maintainers", []string{"read", "deploy", "overwrite", "delete", "manage"}, []string{repo, public, reads, removed, release, swept, cleaned}, alice)
	st.Policy("conan-readers", []string{"read"}, []string{repo, reads, removed, release, swept, cleaned}, carol)
	st.Policy("conan-uploaders", []string{"read", "deploy"}, []string{reads}, dave)
	e.alice, e.carol = st.Token(alice, scope.Scope{Inherit: true}), st.Token(carol, scope.Default())
	e.dave = st.Token(dave, scope.Scope{Inherit: true})
	e.admin = st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all", Endpoints: customersEndpoint})
	return e
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t, c.st = t, e.st.For(t)
	return &c
}

// send sends a request to the replica as conan does: the token as Bearer, "" for none, and the headers of hdr in pairs.
func (e *env) send(method, path, token string, body []byte, hdr ...string) testenv.Answer {
	e.t.Helper()
	origin := e.st.Origin(e.r.Addr("default"))
	req, err := http.NewRequestWithContext(context.Background(), method, origin+path, bytes.NewReader(body))
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = testenv.DefaultHost
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	hc := &http.Client{Timeout: 10 * time.Second}
	if strings.HasPrefix(origin, "https:") {
		hc.Transport = &http.Transport{TLSClientConfig: testenv.TLSConfig(e.t)}
		defer hc.CloseIdleConnections()
	}
	res, err := hc.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

// get reads a path below the repository.
func (e *env) get(token, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, e.base+p, token, nil, hdr...)
}

// put uploads one file of a revision to the repository as conan does, with its SHA-1.
func (e *env) put(token string, r conantest.Revision, f conantest.File) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodPut, e.base+r.Path(f.Name), token, f.Data, "X-Checksum-Sha1", f.SHA1())
}

// upload uploads the files of a revision in Conan's order and fails the test unless each is taken.
func (e *env) upload(r conantest.Revision) {
	e.t.Helper()
	for _, f := range r.Files {
		if a := e.put(e.alice, r, f); a.Status != http.StatusCreated || len(a.Body) != 0 {
			e.t.Fatalf("upload of %s: %d %s", f.Name, a.Status, a.Body)
		}
	}
}

// refused checks a refusal as conan prints it: the status and one line "<code>: <sentence>" that holds want.
func refused(t *testing.T, a testenv.Answer, status int, code, want string) {
	t.Helper()
	body := string(a.Body)
	if a.Status != status || a.Header.Get("Content-Type") != "text/plain; charset=utf-8" || !strings.HasPrefix(body, code+": ") ||
		!strings.Contains(body, want) || strings.ContainsAny(body, "\r\n") {
		t.Fatalf("got %d %q %q, want %d %s: …%s…", a.Status, a.Header.Get("Content-Type"), body, status, code, want)
	}
}
