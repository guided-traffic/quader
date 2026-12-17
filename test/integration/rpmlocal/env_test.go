//go:build integration

// Package rpmlocal tests what only the integration stack shows of the local class of the rpm format (formats/rpm.md): the upload by
// PUT through the authentication stage and the grants with its 401 (R-RPM-024), the row the data port writes in PostgreSQL with its
// root's change mark (R-RPM-009, R-RPM-010), the refusal of a deploy through /files/, the delete, the restore from the trash can and
// the purge (R-RPM-013), and the key files the custody of the repository's signing keys serves (R-RPM-007). The layout, the reader and the
// refusals that need no database are the unit tests' and the kit's. Packages of a few hundred bytes built in the test.
package rpmlocal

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
	repo    = "rpm-local"
	base    = "/api/rpm/" + project + "/" + repo + "/"
	files   = "/files/" + project + "/" + repo + "/"
	keys    = "/api/v1/projects/" + project + "/repositories/" + repo + "/signing-keys"
)

// env is one installation with a private local RPM repository of depth 2 and three people: alice may read, deploy and delete, carol may
// only read, ops administers the instance, its keys and the trash can.
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	tokA, tokC, admin string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "rpmlocal", Env: []string{"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off"}})
	e := &env{t: t, st: st}
	alice, carol, ops := st.User("alice"), st.User("carol"), st.User("ops")
	st.Repository(repo, "local", "rpm", `{"rpm":{"depth":2}}`)
	st.Policy("rpm-writers", []string{"read", "deploy", "delete"}, []string{repo}, alice)
	st.Policy("rpm-readers", []string{"read"}, []string{repo}, carol)
	st.Bind("admin", ops)
	e.tokA, e.tokC = st.Token(alice, scope.Default()), st.Token(carol, scope.Default())
	e.admin = st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})
	return e
}

// send sends a request to the replica with Basic credentials as dnf sends a repository's username and password, any user name and the
// token as the password ("" for none).
func (e *env) send(method, path, token string, body []byte) testenv.Answer {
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
	if token != "" {
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("ci:"+token)))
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

// put uploads a package to a path below the repository, as `curl -T` does.
func (e *env) put(token, p string, body []byte) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodPut, base+p, token, body)
}

// get reads a path below the repository.
func (e *env) get(token, p string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, base+p, token, nil)
}

// status checks an answer's status, and for a refusal of the format the code its one line of text starts with (R-RPM-014).
func status(t *testing.T, a testenv.Answer, want int, code string) {
	t.Helper()
	if a.Status != want {
		t.Fatalf("got %d %s, want %d %s", a.Status, a.Body, want, code)
	}
	if code != "" && (!strings.HasPrefix(string(a.Body), code+": ") || !strings.HasPrefix(a.Header.Get("Content-Type"), "text/plain")) {
		t.Fatalf("got %d %q (%s), want the line of %s", a.Status, a.Body, a.Header.Get("Content-Type"), code)
	}
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// rows counts the repository's rows of rpm_packages that match where.
func (e *env) rows(where string, args ...any) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM rpm_packages a JOIN repositories r ON r.id = a.repo_id WHERE r.key = $1 AND `+where,
		append([]any{repo}, args...)...)
}

// changeSeq is the change mark of one of the repository's roots, 0 for a root without a row.
func (e *env) changeSeq(root string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT coalesce(max(o.change_seq), 0) FROM rpm_roots o JOIN repositories r ON r.id = o.repo_id WHERE r.key = $1
		AND o.root = $2`, repo, root)
}

// versions counts hello's versions that are not in the trash can.
func (e *env) versions() int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = $1 AND p.name = 'hello' AND pv.trashed_at IS NULL`, repo)
}

// operation is the repository's latest operation in the trash can.
func (e *env) operation() string {
	e.t.Helper()
	return e.st.Text(`SELECT t.id::text FROM trash_operations t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1
		ORDER BY t.trashed_at DESC LIMIT 1`, repo)
}

// primaryKey gives the repository its first signing key. The stack seeds the repository by SQL, so the creation hook that generates
// the key did not run: a generated next key is promoted, which a repository without a primary allows (R-REPO-080).
func (e *env) primaryKey() {
	e.t.Helper()
	if a, cut := e.st.DoSetup(e.r, http.MethodPost, keys, e.admin, map[string]any{"generate": true}); !testenv.SetupDone(e.t, a, cut, "signing_key_state") {
		e.t.Fatalf("create the first key: %d %s", a.Status, a.Body)
	}
	if a, cut := e.st.DoSetup(e.r, http.MethodPost, keys+"/promote", e.admin, nil); !testenv.SetupDone(e.t, a, cut, "signing_key_state") {
		e.t.Fatalf("promote the first key: %d %s", a.Status, a.Body)
	}
}
