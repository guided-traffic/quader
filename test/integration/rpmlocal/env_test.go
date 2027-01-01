//go:build integration

// Package rpmlocal tests what only the integration stack shows of the local class of the rpm format (formats/rpm.md): the upload by
// PUT through the authentication stage and the grants with its 401 (R-RPM-024), the row the data port writes in PostgreSQL with its
// root's change mark (R-RPM-009, R-RPM-010), the refusal of a deploy through /files/, the delete, the restore from the trash can and
// the purge (R-RPM-013), the key files the custody of the repository's signing keys serves (R-RPM-007), and the index build that lists
// the packages and the attached documents of a root in its signed metadata, its retention and the change of the folder depth (R-RPM-002,
// R-RPM-005, R-RPM-006, R-RPM-008, R-RPM-011, R-RPM-012), and a root's metadata on an endpoint with exposure rules (R-RPM-029). The layout, the reader and the refusals that need no database are the unit
// tests' and the kit's. Packages of a few hundred bytes built in the test.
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

// env is one installation with a private local RPM repository of depth 2 and four people: alice may read, deploy and delete, carol may
// only read, nina may read the package hello alone (a package include), ops administers the instance, its keys and the trash can.
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	tokA, tokC, tokN, admin string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	// The index builds start a second after a change and the workers look for due jobs every 200 ms, so a test waits about a second for
	// a generation. Fifty uploads in parallel into one root are fifty first publishes that each hold the repository's claims version, the
	// root's change_seq and the waiting build from their pre-commit step to their commit, so the last of them waits for the others' commits:
	// the database's retry budget and the lock and statement timeouts are the configuration's 30 s, not the stack's 3 s, as Debian's
	// fifty uploads take them (deblocal, TestR_DEB_010_FiftyParallelUploadsThroughThreeReplicas).
	st := testenv.NewStack(t, testenv.StackOptions{Name: "rpmlocal", Env: []string{
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off", "QUADER_RPM_INDEX_DELAY=1s", "QUADER_JOBS_POLL_INTERVAL=200ms",
		"QUADER_DATABASE_RETRY_MAX_ELAPSED=30s", "QUADER_DATABASE_SESSION_LOCK_TIMEOUT=30s", "QUADER_DATABASE_REQUEST_STATEMENT_TIMEOUT=30s",
	}})
	e := &env{t: t, st: st}
	alice, carol, ops := st.User("alice"), st.User("carol"), st.User("ops")
	st.Repository(repo, "local", "rpm", `{"rpm":{"depth":2}}`)
	st.Policy("rpm-writers", []string{"read", "deploy", "delete"}, []string{repo}, alice)
	st.Policy("rpm-readers", []string{"read"}, []string{repo}, carol)
	nina := st.User("nina")
	st.Policy("rpm-hello", []string{"read"}, []string{repo}, nina)
	st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern) SELECT id, 'package', 'include', 'hello'
		FROM authz_policy WHERE name = 'rpm-hello'`)
	st.Bind("admin", ops)
	e.tokA, e.tokC, e.tokN = st.Token(alice, scope.Default()), st.Token(carol, scope.Default()), st.Token(nina, scope.Default())
	e.admin = st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all", Endpoints: customersEndpoint})
	return e
}

// The endpoint with exposure rules of R-RPM-029: customers, with a listener and a host of its own, which accepts the tokens bound to it
// (R-EP-010).
const (
	customersHost     = "rpm.acme.test"
	customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages","files","api"]}}`
)

// customers reads a path below the repository through the endpoint customers, as dnf with the token as the password, with the headers
// of kv.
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
	res, err := (&http.Client{}).Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

// send sends a request to the replica with Basic credentials as dnf sends a repository's username and password, any user name and the
// token as the password ("" for none). The client gives up nothing by itself: no requirement bounds how long an answer takes, and the
// last of fifty uploads in parallel waits for the commits of the forty-nine before it, which a starved host stretches past any bound
// chosen here. What ends a request that cannot succeed is the replica's own database budget of newEnv.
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
	c := &http.Client{}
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
