//go:build integration

package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The upstream-test operations over HTTP (R-REPO-024, R-UI-288), against a
// migrated database and a TLS test upstream, with every answer validated against
// the OpenAPI document.

// tested is the event done of an upstream test's stream, the whole result.
func tested(t *testing.T, a answer) map[string]any {
	t.Helper()
	if a.Status != 200 {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	var done map[string]any
	for _, ev := range strings.Split(string(a.Body), "\n\n") {
		if data, ok := strings.CutPrefix(ev, "event: done\ndata: "); ok {
			if err := json.Unmarshal([]byte(data), &done); err != nil {
				t.Fatal(err)
			}
		}
	}
	if done == nil {
		t.Fatalf("no event done: %s", a.Body)
	}
	return done
}

// stagesOf is a result's stages by name.
func stagesOf(done map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	list, _ := done["stages"].([]any)
	for _, s := range list {
		st, _ := s.(map[string]any)
		name, _ := st["name"].(string)
		out[name] = st
	}
	return out
}

// failedOf names a result's failed stage and its reason, "" for a test that passed.
func failedOf(done map[string]any) string {
	list, _ := done["stages"].([]any)
	for _, s := range list {
		if st, _ := s.(map[string]any); st["state"] == "failed" {
			return fmt.Sprint(st["name"], " ", st["reason"])
		}
	}
	return ""
}

type apiNotifier struct{}

func (apiNotifier) Notify(meta.Tx, string, int, any) error { return nil }

type upstreamStub struct {
	srv *httptest.Server
	mu  sync.Mutex
	got []string
}

func (u *upstreamStub) last(t *testing.T) string {
	t.Helper()
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.got) == 0 {
		t.Fatal("the upstream got no request")
	}
	return u.got[len(u.got)-1]
}

func newUpstreamStub(t *testing.T) *upstreamStub {
	t.Helper()
	u := &upstreamStub{}
	u.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.got = append(u.got, r.Header.Get("Authorization"))
		u.mu.Unlock()
		if r.URL.Path != "/-/ping" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, "{}")
	}))
	t.Cleanup(u.srv.Close)
	return u
}

func upstreamCatalog() *catalog.Registry {
	r := catalog.NewRegistry()
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "npmlike", Classes: []catalog.Class{catalog.Local, catalog.Remote}, Layout: "npmlike", ProtocolBasePath: "/api/npmlike/{project}/{key}/",
		PatternSubject: catalog.SubjectPath, ProbePath: "-/ping",
	}})
	return r
}

func TestUpstreamTestOperations(t *testing.T) {
	e := newEnv(t, false)
	stub := newUpstreamStub(t)

	dir := t.TempDir()
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i * 3)
	}
	keyFile := filepath.Join(dir, "2026-10.key")
	if err := os.WriteFile(keyFile, []byte(base64.StdEncoding.EncodeToString(key)), 0o600); err != nil {
		t.Fatal(err)
	}
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{keyFile}, ActiveKeyID: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	caFile := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: stub.srv.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	out := config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true, CAFiles: []string{caFile}, MinVersion: "1.2"}}
	for _, k := range config.MustDescribe().Keys {
		if k.Path == "proxy.outbound.address_policy.deny_cidrs" {
			if err := json.Unmarshal([]byte(k.Default), &out.AddressPolicy.DenyCIDRs); err != nil {
				t.Fatal(err)
			}
		}
	}
	out.AddressPolicy.AllowCIDRs = []string{"127.0.0.0/8"}

	db := e.openDB("up")
	caches, err := cache.NewRegistry(nil, prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	cat := upstreamCatalog()
	clients, err := upstream.New(upstream.Options{
		Factory: outbound.New(out), Store: repository.NewSecretStore(db), Ring: ring, Caches: caches, Catalog: cat,
		Proxy: config.Proxy{MaxRedirects: 5}, SecretsDir: dir, SafetyTTL: time.Minute, Log: testenv.Quiet(),
	})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := repository.NewService(repository.Options{
		Runner: db, Catalog: cat, Notifier: apiNotifier{}, Recorder: audit.Nop{}, Log: testenv.Quiet(),
		Remote: repository.RemoteDeps{Ring: ring, Prober: clients},
	})
	if err != nil {
		t.Fatal(err)
	}
	n := e.serveComponent(db, v1.RepositoryServices{Service: svc})
	c := e.cluster(n)
	c.val = nil // the component server validates its answers itself
	admin := []string{"X-Test-Principal", uuidV4(), "X-Test-Caps", "repositories:write-config"}
	reader := []string{"X-Test-Principal", uuidV4(), "X-Test-Caps", "repositories:read-config,settings:read"}
	caller := repository.Caller{}
	create := func(body string) {
		t.Helper()
		if _, err := svc.Create(context.Background(), caller, "it", []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	unsaved := func(remote string) string { return fmt.Sprintf(`{"format":"npmlike","remote":%s}`, remote) }

	t.Run("R-REPO-024 R-UI-288 POST /upstream-tests streams the stages of an unsaved section and the answer matches the contract", func(t *testing.T) {
		e := e.at(t)
		a := send(t, c, "POST", "/api/v1/projects/it/upstream-tests", unsaved(fmt.Sprintf(`{"url":%q,"authMode":"bearer","password":{"value":"probe-token"}}`, stub.srv.URL)), admin...)
		done := tested(t, a)
		var names []string
		for _, s := range done["stages"].([]any) {
			names = append(names, s.(map[string]any)["name"].(string))
		}
		if done["passed"] != true || strings.Join(names, " ") != "address dns tcp tls http credential format" ||
			strings.Count(string(a.Body), "event: stage\n") != 7 || !strings.HasPrefix(string(a.Body), "event: start\n") {
			t.Fatalf("result = %s", a.Body)
		}
		if tls := stagesOf(done)["tls"]; tls["state"] != "passed" || !strings.Contains(fmt.Sprint(tls["facts"]), "names") {
			t.Fatalf("tls = %v", tls)
		}
		if f := fmt.Sprint(stagesOf(done)["credential"]["facts"]); !strings.Contains(f, "bearer") {
			t.Fatalf("credential facts = %s", f)
		}
		if got := stub.last(t); got != "Bearer probe-token" {
			t.Fatalf("Authorization = %q", got)
		}
		if strings.Contains(string(a.Body), "probe-token") {
			t.Fatalf("the answer carries the secret: %s", a.Body)
		}
		if n := e.scalar(`SELECT count(*) FROM repository_secrets`); n != 0 {
			t.Fatalf("the unsaved test stored %d secrets", n)
		}
	})

	t.Run("R-REPO-038 R-REPO-024 an upstream at the metadata address is egress_denied", func(t *testing.T) {
		a := send(t, c, "POST", "/api/v1/projects/it/upstream-tests", unsaved(`{"url":"http://169.254.169.254/latest/"}`), admin...)
		if done := tested(t, a); done["passed"] != false || failedOf(done) != "address egress_denied" {
			t.Fatalf("%s", a.Body)
		}
	})

	t.Run("R-REPO-024 an unknown host fails the stage DNS, in a 200", func(t *testing.T) {
		a := send(t, c, "POST", "/api/v1/projects/it/upstream-tests", unsaved(`{"url":"https://registry.does-not-exist.invalid/"}`), admin...)
		if !strings.HasPrefix(failedOf(tested(t, a)), "dns ") {
			t.Fatalf("%s", a.Body)
		}
	})

	t.Run("R-REPO-008 R-API-009 an invalid section answers 422 with every violation, and 400 for a misspelt member", func(t *testing.T) {
		a := send(t, c, "POST", "/api/v1/projects/it/upstream-tests", unsaved(`{"url":"https://u:p@x.example/","connectTimeoutMs":50}`), admin...)
		if a.Status != 422 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		if n := len(a.JSON(t)["errors"].([]any)); n != 2 {
			t.Fatalf("errors = %d: %s", n, a.Body)
		}
		if strings.Contains(string(a.Body), "u:p@") {
			t.Fatalf("the problem repeats the credential: %s", a.Body)
		}
		if a := send(t, c, "POST", "/api/v1/projects/it/upstream-tests", unsaved(`{"url":"https://x.example/","connectTimeout":50}`), admin...); a.Status != 400 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		if a := send(t, c, "POST", "/api/v1/projects/it/upstream-tests", `{"format":"npmlike","remote":{}}`, append(admin, "Content-Type", "text/plain")...); a.Status != 415 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})

	t.Run("R-REPO-024 both operations need repositories:write-config", func(t *testing.T) {
		for _, path := range []string{"/api/v1/projects/it/upstream-tests", "/api/v1/projects/it/repositories/npm-up/upstream-test"} {
			if a := send(t, c, "POST", path, unsaved(`{}`)); a.Status != 401 {
				t.Errorf("%s anonymous: %d", path, a.Status)
			}
			if a := send(t, c, "POST", path, unsaved(`{}`), reader...); a.Status != 403 {
				t.Errorf("%s without the capability: %d", path, a.Status)
			}
		}
	})

	t.Run("R-REPO-024 POST /repositories/{key}/upstream-test probes the saved configuration", func(t *testing.T) {
		e := e.at(t)
		create(fmt.Sprintf(`{"key":"npm-up","class":"remote","format":"npmlike","remote":{"url":%q,"authMode":"basic","username":"ci","password":{"value":"p4ss"}}}`, stub.srv.URL))
		a := send(t, c, "POST", "/api/v1/projects/it/repositories/npm-up/upstream-test", nil, admin...)
		if tested(t, a)["passed"] != true || strings.Contains(string(a.Body), "p4ss") {
			t.Fatalf("%s", a.Body)
		}
		if got, want := stub.last(t), "Basic "+base64.StdEncoding.EncodeToString([]byte("ci:p4ss")); got != want {
			t.Fatalf("Authorization = %q, want %q", got, want)
		}

		create(`{"key":"npm-nx","class":"remote","format":"npmlike","remote":{"url":"https://registry.does-not-exist.invalid/"}}`)
		a = send(t, c, "POST", "/api/v1/projects/it/repositories/npm-nx/upstream-test", nil, admin...)
		if !strings.HasPrefix(failedOf(tested(t, a)), "dns ") {
			t.Fatalf("%s", a.Body)
		}
		if n := e.scalar(`SELECT count(*) FROM remote_upstream_state`); n != 0 {
			t.Fatalf("the test wrote %d circuit rows", n)
		}
	})

	t.Run("R-REPO-033 a sealed value copied to another repository fails the stage Address with upstream_secret_unavailable", func(t *testing.T) {
		e := e.at(t)
		create(fmt.Sprintf(`{"key":"npm-copy","class":"remote","format":"npmlike","remote":{"url":%q,"authMode":"bearer","password":{"value":"other"}}}`, stub.srv.URL))
		e.exec(`UPDATE repository_secrets SET sealed = (SELECT s.sealed FROM repository_secrets s JOIN repositories r ON r.id = s.repo_id WHERE r.key = 'npm-up')
		         WHERE repo_id = (SELECT id FROM repositories WHERE key = 'npm-copy')`)
		a := send(t, c, "POST", "/api/v1/projects/it/repositories/npm-copy/upstream-test", nil, admin...)
		if failedOf(tested(t, a)) != "address upstream_secret_unavailable" {
			t.Fatalf("%s", a.Body)
		}
	})

	t.Run("R-REPO-024 a missing repository is 404 and a local one is 422", func(t *testing.T) {
		create(`{"key":"npm-local","class":"local","format":"npmlike"}`)
		if a := send(t, c, "POST", "/api/v1/projects/it/repositories/npm-local/upstream-test", nil, admin...); a.Status != 422 || a.Code(t) != "not_applicable" {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		if a := send(t, c, "POST", "/api/v1/projects/it/repositories/nope-nope/upstream-test", nil, admin...); a.Status != 404 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})
}
