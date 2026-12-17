//go:build integration

// Package cargolocal tests what only the integration stack shows of the local class of the Cargo format (formats/cargo.md): the routes
// through the dispatcher, config.json of a private and a public repository, the three credentials Cargo, curl and a pipeline send
// (R-CARGO-009), the publish and its refusals (R-CARGO-010), a version published once and the name's spelling (R-CARGO-004,
// R-CARGO-011), the index file read from PostgreSQL's rows at once after a commit and revalidated with 304 (R-CARGO-006), yank and unyank
// (R-CARGO-012), search, owners and /me (R-CARGO-014), the delete, the restore, the copy and the move of a version (R-CARGO-013), an
// endpoint with exposure rules (R-CARGO-025), the view's reads of PostgreSQL and the dependents (R-CARGO-023, R-CARGO-024). The
// readers, the codecs and the rules that need no database are the unit tests' and the kit's. Publish bodies of 600 to 900 bytes built
// in the test.
package cargolocal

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
	repo    = "cargo-local"
	public  = "cargo-public"
	release = "cargo-release"
	base    = "/api/cargo/" + project + "/" + repo + "/"

	// customers is an endpoint with exposure rules (R-CARGO-025, R-EP-018), with a listener and a host of its own, which accepts the
	// tokens bound to it (R-EP-010).
	customersHost     = "cargo.acme.test"
	customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages"]}}`
)

// cred is how a request carries a token: as Cargo sends it (the token alone), as Bearer, or as Basic with any user name.
type cred int

const (
	bare cred = iota
	bearer
	basic
)

// env is one installation with a private, a public and a second private local Cargo repository (the target of a copy) and four people:
// alice may read, deploy and delete, carol may only read, dave may read the crates acme_* alone, ops administers the instance and
// restores from the trash can. The replica serves the endpoint customers beside the default one.
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	tokA, tokC, tokD, admin string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "cargolocal", Env: []string{"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off"}})
	e := &env{t: t, st: st}
	alice, carol, dave, ops := st.User("alice"), st.User("carol"), st.User("dave"), st.User("ops")
	st.Repository(repo, "local", "cargo", "")
	st.Repository(public, "local", "cargo", "")
	st.Repository(release, "local", "cargo", "")
	st.Exec("UPDATE project SET visibility = 'public' WHERE key = $1", project)
	st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = $1", public)
	st.Policy("cargo-writers", []string{"read", "deploy", "delete"}, []string{repo, public, release}, alice)
	st.Policy("cargo-readers", []string{"read"}, []string{repo, public, release}, carol)
	st.Policy("cargo-acme-readers", []string{"read"}, []string{repo}, dave)
	st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern)
		SELECT id, 'package', 'include', 'acme_*' FROM authz_policy WHERE name = 'cargo-acme-readers'`)
	st.Bind("admin", ops)
	e.tokA, e.tokC, e.tokD = st.Token(alice, scope.Default()), st.Token(carol, scope.Default()), st.Token(dave, scope.Default())
	e.admin = st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all", Endpoints: customersEndpoint})
	return e
}

// send sends a request to the replica with the token in the form c ("" for none).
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
	case c == bare:
		req.Header.Set("Authorization", token)
	case c == bearer:
		req.Header.Set("Authorization", "Bearer "+token)
	default:
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("ci:"+token)))
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	hc := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if strings.HasPrefix(origin, "https:") {
		hc.Transport = &http.Transport{TLSClientConfig: testenv.TLSConfig(e.t)}
	}
	res, err := hc.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

// get reads a path below the private repository with the token as Cargo sends it.
func (e *env) get(token, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, base+p, token, bare, nil, hdr...)
}

// publish sends `cargo publish`'s body to the private repository.
func (e *env) publish(token string, body []byte) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodPut, base+"api/v1/crates/new", token, bare, body)
}

// status checks an answer's status, and for a refusal the code of Cargo's error list (formats/cargo.md R-CARGO-008).
func status(t *testing.T, a testenv.Answer, want int, code string) {
	t.Helper()
	if a.Status != want {
		t.Fatalf("got %d %s, want %d %s", a.Status, a.Body, want, code)
	}
	if code == "" {
		return
	}
	var p struct {
		Errors []struct{ Status, Code, Detail string }
	}
	if err := json.Unmarshal(a.Body, &p); err != nil || len(p.Errors) != 1 || p.Errors[0].Code != code || p.Errors[0].Detail == "" ||
		a.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %s (%s), want Cargo's error list with %s", a.Status, a.Body, a.Header.Get("Content-Type"), code)
	}
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// customers sends a GET to the endpoint customers with the token as the password of a Basic header and the headers of hdr in pairs.
func (e *env) customers(token, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+e.r.Addr("customers")+p, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = customersHost
	req.SetBasicAuth("quader", token)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}
