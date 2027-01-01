//go:build integration

// Package mavenlocal tests what only the integration stack shows of the local class of the Maven format (formats/maven.md): the deploy
// by one PUT per file as Maven and Gradle send it, through the authentication stage and the grants (R-MVN-006, R-MVN-018), properties
// as matrix parameters on Maven's address and a deploy through /files/ (R-STOR-009, Q-MVN-51, Q-MVN-52), a file stored
// once (Q-MVN-6), a path outside the layout refused (Q-MVN-3), a file's checksum files through the platform's sidecars before and after
// their file (R-MVN-012), the documents computed from the rows of two snapshot builds with their checksum files (R-MVN-008, R-MVN-010),
// a removal through /files/ with its cascade and its tombstone (R-MVN-011, R-MVN-013), the rows and the page of a version's facts over
// the store's SQL (R-MVN-021, R-MVN-023), the sweep of superseded snapshot builds where a repository turns it on (R-MVN-009), and sbt 1's
// base-version publishes stamped as builds by two principals and at once (R-MVN-028), and the locks of a removal for good beside a deploy
// of the same version (R-STOR-018). The layout, the POM check, the documents' bytes,
// the policy and the restore are the unit tests' and the kit's. Files of a few dozen bytes to about 1 KiB are built in the test.
package mavenlocal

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
	"github.com/guided-traffic/quader/internal/config"
	mavendata "github.com/guided-traffic/quader/internal/formatdata/maven"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	repo    = "maven-local"
	// swept is a local repository that turned the sweep of superseded snapshot builds on, with a window of one day (R-MVN-009).
	swept = "maven-swept"
	base  = "/api/maven/" + project + "/" + repo + "/"
	files = "/files/" + project + "/" + repo + "/"
)

// env is one installation with three private local Maven repositories, the second with the sweep on, the third a copy's target
// (promoted), and four people: alice and bob may read, deploy, delete and annotate, carol may only read, ops administers the installation
// and writes the exposure rules of the endpoint customers (customersEndpoint).
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	tokA, tokB, tokC, tokAdmin string
	// tokOne is a user's who may read org.acme:service alone.
	tokOne string
	// db and store are a connection of the test's own and the data port over it, for the sweeper the test runs under its own clock.
	db    *postgres.DB
	store *mavendata.Store
	// counted is what the test's sweeper reported to its counter of removed builds.
	counted int
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	if e == nil {
		return nil
	}
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "mavenlocal"})
	e := &env{t: t, st: st}
	alice, bob, carol, ops := st.User("alice"), st.User("bob"), st.User("carol"), st.User("ops")
	st.Repository(repo, "local", "maven", "")
	st.Repository(swept, "local", "maven", `{"maven":{"snapshotBuildSweep":true,"snapshotBuildRetentionDays":1}}`)
	st.Repository(promoted, "local", "maven", "")
	st.Policy("maven-writers", []string{"read", "deploy", "delete", "annotate"}, []string{repo, swept, promoted}, alice, bob)
	st.Policy("maven-readers", []string{"read"}, []string{repo, swept, promoted}, carol)
	one := st.User("one")
	st.Policy("maven-one", []string{"read"}, []string{repo}, one)
	st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern) SELECT id, 'package', 'include', 'org.acme:service'
		FROM authz_policy WHERE name = 'maven-one'`)
	e.tokOne = st.Token(one, scope.Default())
	st.Bind("admin", ops)
	e.tokA, e.tokB, e.tokC = st.Token(alice, scope.Default()), st.Token(bob, scope.Default()), st.Token(carol, scope.Default())
	e.tokAdmin = st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all", Endpoints: customersEndpoint})
	loaded, err := config.Load(config.Options{Environ: st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	e.db, err = postgres.Open(context.Background(), loaded.Config.Database, "mavenlocal", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.db.Close)
	if e.store, err = mavendata.New(mavendata.Options{DB: e.db}); err != nil {
		t.Fatal(err)
	}
	return e
}

// send sends a request to the replica with Basic credentials as Maven's settings.xml sends them, any user name and the token as the
// password ("" for none), and the request headers of kv, name and value in turn.
func (e *env) send(method, path, token string, body []byte, kv ...string) testenv.Answer {
	e.t.Helper()
	a, err := e.try(method, path, token, body, kv...)
	if err != nil {
		e.t.Fatal(err)
	}
	return a
}

// try is send for a goroutine other than the test's: it answers the error instead of failing the test.
func (e *env) try(method, path, token string, body []byte, kv ...string) (testenv.Answer, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	origin := e.st.Origin(e.r.Addr("default"))
	req, err := http.NewRequestWithContext(context.Background(), method, origin+path, rd)
	if err != nil {
		return testenv.Answer{}, err
	}
	req.Host = testenv.DefaultHost
	if token != "" {
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("deployer:"+token)))
	}
	for i := 0; i+1 < len(kv); i += 2 {
		req.Header.Set(kv[i], kv[i+1])
	}
	c := &http.Client{Timeout: 10 * time.Second}
	if strings.HasPrefix(origin, "https:") {
		c.Transport = &http.Transport{TLSClientConfig: testenv.TLSConfig(e.t)}
	}
	res, err := c.Do(req)
	if err != nil {
		return testenv.Answer{}, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}, err
}

// put deploys body at a path of the layout, as Maven's HTTP transport does.
func (e *env) put(token, p string, body []byte) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodPut, base+p, token, body)
}

// get reads a path below the repository.
func (e *env) get(token, p string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, base+p, token, nil)
}

// status checks an answer's status, and for a refusal its one line of text/plain that starts with code (formats/maven.md Q-MVN-22).
func status(t *testing.T, a testenv.Answer, want int, code string) {
	t.Helper()
	body := string(a.Body)
	if a.Status != want {
		t.Fatalf("got %d %q, want %d %s", a.Status, body, want, code)
	}
	if code != "" && (!strings.HasPrefix(a.Header.Get("Content-Type"), "text/plain") || strings.Contains(body, "\n") || !strings.HasPrefix(body, code+": ")) {
		t.Fatalf("got %d %q (%s), want one line that starts with %s", a.Status, body, a.Header.Get("Content-Type"), code)
	}
}

// pom is the POM of org.acme:lib at version v, a few hundred bytes.
func pom(v string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <modelVersion>4.0.0</modelVersion>
  <groupId>org.acme</groupId>
  <artifactId>lib</artifactId>
  <version>` + v + `</version>
</project>
`)
}
