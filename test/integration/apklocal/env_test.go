//go:build integration

// Package apklocal tests what only the integration stack shows of the local class of the apk format (formats/alpine.md): the upload by
// PUT through the authentication stage and the grants, the row the data port writes in PostgreSQL and the properties of the item
// (R-APK-013), a package stored once per directory (Q-APK-10), the delete, the restore from the trash can and the purge (R-APK-014), and
// a directory's indexes on an endpoint with exposure rules (R-APK-025).
// The layout, the readers and the refusals that need no database are the unit tests' and the kit's. Alpine's committed
// libjpeg-9f-r0.apk (1,268 bytes) and packages of about 575 bytes built in the test.
package apklocal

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
	repo    = "apk-local"
	base    = "/api/apk/" + project + "/" + repo + "/"
	files   = "/files/" + project + "/" + repo + "/"
)

// env is one installation with a private local apk repository and four people: alice may read, deploy and delete, carol may only read,
// nina may read the package libfoo alone (a package include), ops administers the instance and restores from the trash can.
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	tokA, tokC, tokN, admin string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvCfg(t, "", nil)
}

// newEnvCfg is newEnv with the repository's document cfg ("" for none) and seed run on the stack before the replica starts.
func newEnvCfg(t *testing.T, cfg string, seed func(*testenv.Stack)) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "apklocal", Env: []string{"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off"}})
	e := &env{t: t, st: st}
	alice, carol, ops := st.User("alice"), st.User("carol"), st.User("ops")
	st.Repository(repo, "local", "apk", cfg)
	if seed != nil {
		seed(st)
	}
	st.Policy("apk-writers", []string{"read", "deploy", "delete"}, []string{repo}, alice)
	st.Policy("apk-readers", []string{"read"}, []string{repo}, carol)
	nina := st.User("nina")
	st.Policy("apk-libfoo", []string{"read"}, []string{repo}, nina)
	st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern) SELECT id, 'package', 'include', 'libfoo'
		FROM authz_policy WHERE name = 'apk-libfoo'`)
	st.Bind("admin", ops)
	e.tokA, e.tokC, e.tokN = st.Token(alice, scope.Default()), st.Token(carol, scope.Default()), st.Token(nina, scope.Default())
	e.admin = st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all", Endpoints: customersEndpoint})
	return e
}

// The endpoint with exposure rules of R-APK-025: customers, with a listener and a host of its own, which accepts the tokens bound to it
// (R-EP-010).
const (
	customersHost     = "apk.acme.test"
	customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages"]}}`
)

// customers reads a path below the repository through the endpoint customers, as apk with the token in .netrc, with the headers of kv.
func (e *env) customers(token, p string, kv ...string) testenv.Answer {
	e.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+e.r.Addr("customers")+base+p, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = customersHost
	req.SetBasicAuth("ci", token)
	for i := 0; i+1 < len(kv); i += 2 {
		req.Header.Set(kv[i], kv[i+1])
	}
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

// send sends a request to the replica with Basic credentials as apk's .netrc sends them, any user name and the token as the password
// ("" for none).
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

// put uploads a package to a path of the layout, as `curl -T` does.
func (e *env) put(token, p string, body []byte) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodPut, base+p, token, body)
}

// get reads a path below the repository.
func (e *env) get(token, p string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, base+p, token, nil)
}

// status checks an answer's status, and for a refusal the code of its problem details (formats/alpine.md Q-APK-14).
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

// rows counts the repository's rows of apk_packages that match where.
func (e *env) rows(where string, args ...any) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM apk_packages a JOIN repositories r ON r.id = a.repo_id WHERE r.key = $1 AND `+where,
		append([]any{repo}, args...)...)
}

// versions counts libjpeg's versions that are not in the trash can.
func (e *env) versions() int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = $1 AND p.name = 'libjpeg' AND pv.trashed_at IS NULL`, repo)
}

// operation is the repository's latest operation in the trash can.
func (e *env) operation() string {
	e.t.Helper()
	return e.st.Text(`SELECT t.id::text FROM trash_operations t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1
		ORDER BY t.trashed_at DESC LIMIT 1`, repo)
}
