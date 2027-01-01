package upstream

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
	"github.com/guided-traffic/quader/test/npmstub"
)

// seen is what a test upstream recorded.
type seen struct {
	mu   sync.Mutex
	reqs []seenRequest
}

type seenRequest struct {
	host, path, auth string
}

func (s *seen) add(r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqs = append(s.reqs, seenRequest{host: r.Host, path: r.URL.Path, auth: r.Header.Get("Authorization")})
}

func (s *seen) all() []seenRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]seenRequest(nil), s.reqs...)
}

func (s *seen) last(t *testing.T) seenRequest {
	t.Helper()
	all := s.all()
	if len(all) == 0 {
		t.Fatal("the upstream got no request")
	}
	return all[len(all)-1]
}

// stubRegistry is a TLS upstream that answers the probe resource of the npmlike
// format and records every request.
func stubRegistry(t *testing.T) (*httptest.Server, *seen) {
	t.Helper()
	got := &seen{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.add(r)
		switch r.URL.Path {
		case "/-/ping", "/":
			_, _ = io.WriteString(w, "{}")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

// factoryTrusting returns an outbound factory that trusts the certificates of
// the servers and allows loopback, as the integration environment does.
func factoryTrusting(t *testing.T, servers ...*httptest.Server) *outbound.Factory {
	t.Helper()
	return factoryWith(t, nil, servers...)
}

// factoryWith is factoryTrusting whose dialer connects the given host:port names to listeners (outbound.WithDialOverride).
func factoryWith(t *testing.T, dial map[string]string, servers ...*httptest.Server) *outbound.Factory {
	t.Helper()
	cfg := config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true, MinVersion: "1.2"}}
	for _, k := range config.MustDescribe().Keys {
		if k.Path == "proxy.outbound.address_policy.deny_cidrs" {
			if err := json.Unmarshal([]byte(k.Default), &cfg.AddressPolicy.DenyCIDRs); err != nil {
				t.Fatal(err)
			}
		}
	}
	cfg.AddressPolicy.AllowCIDRs = []string{"127.0.0.0/8", "::1/128"}
	dir := t.TempDir()
	for i, srv := range servers {
		p := filepath.Join(dir, "ca"+strconv.Itoa(i)+".pem")
		b := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		cfg.TLS.CAFiles = append(cfg.TLS.CAFiles, p)
	}
	if dial != nil {
		return outbound.New(cfg, outbound.WithDialOverride(dial))
	}
	return outbound.New(cfg)
}

func keyRing(t *testing.T, active string, ids ...string) *secrets.KeyRing {
	t.Helper()
	var files []string
	for _, id := range ids {
		p := filepath.Join(t.TempDir(), id+".key")
		key := make([]byte, 32)
		for i := range key {
			key[i] = byte(len(id)*7 + i)
		}
		if err := os.WriteFile(p, []byte(base64.StdEncoding.EncodeToString(key)), 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, p)
	}
	r, err := secrets.Load(config.Secrets{EncryptionKeyFiles: files, ActiveKeyID: active})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// store is the stored secrets of the test repositories with their stored versions.
type store struct {
	mu       sync.Mutex
	rows     map[int64][]repository.StoredSecret
	versions map[int64]int64 // a repository without an entry is stored in version 1; 0 is a repository that is not stored
	n        atomic.Int64
	answered func() // runs once an answer is read and before the build goes on with it; nil runs nothing
}

func (s *store) Secrets(_ context.Context, id int64) (int64, []repository.StoredSecret, error) {
	s.n.Add(1)
	version, rows, err := s.read(id)
	if s.answered != nil {
		s.answered()
	}
	return version, rows, err
}

func (s *store) read(id int64) (int64, []repository.StoredSecret, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.versions[id]
	switch {
	case !ok:
		v = 1
	case v == 0:
		return 0, nil, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "The repository is not stored.")
	}
	return v, append([]repository.StoredSecret(nil), s.rows[id]...), nil
}

// at stores the repository in a version, 0 for a repository that is not stored.
func (s *store) at(id, version int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.versions == nil {
		s.versions = map[int64]int64{}
	}
	s.versions[id] = version
}

func (s *store) set(id int64, rows ...repository.StoredSecret) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rows == nil {
		s.rows = map[int64][]repository.StoredSecret{}
	}
	s.rows[id] = rows
}

func testCatalog() *catalog.Registry {
	r := catalog.NewRegistry()
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "npmlike", Classes: []catalog.Class{catalog.Local, catalog.Remote}, Layout: "npmlike", ProtocolBasePath: "/api/npmlike/{project}/{key}/",
		PatternSubject: catalog.SubjectPath, ProbePath: "-/ping",
	}})
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "handshakefmt", Classes: []catalog.Class{catalog.Remote}, Layout: "handshakefmt", ProtocolBasePath: catalog.RegistryRootBasePath,
		RegistryRoot: true, PatternSubject: catalog.SubjectPath, ProbePath: "v2/", ProbeChallengeReachable: true,
	}})
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "basicfmt", Classes: []catalog.Class{catalog.Remote}, Layout: "basicfmt", ProtocolBasePath: "/api/basicfmt/{project}/{key}/",
		PatternSubject: catalog.SubjectPath, ProbePath: "v2/",
	}})
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "indexfmt", Classes: []catalog.Class{catalog.Remote}, Layout: "indexfmt", ProtocolBasePath: "/api/indexfmt/{project}/{key}/",
		PatternSubject: catalog.SubjectPath,
	}})
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "hintfmt", Classes: []catalog.Class{catalog.Remote}, Layout: "hintfmt", ProtocolBasePath: "/api/hintfmt/{project}/{key}/",
		PatternSubject: catalog.SubjectPath,
	}, Hint: hintOfPages, ProbeFacts: factsOfAPI})
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "signedfmt", Classes: []catalog.Class{catalog.Remote}, Layout: "signedfmt", ProtocolBasePath: "/api/signedfmt/{project}/{key}/",
		PatternSubject: catalog.SubjectPath,
	}, Verify: verifyByKey, VerifyBodyBytes: signedBodyBytes})
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "detachedfmt", Classes: []catalog.Class{catalog.Remote}, Layout: "detachedfmt", ProtocolBasePath: "/api/detachedfmt/{project}/{key}/",
		PatternSubject: catalog.SubjectPath, ProbePath: "file",
	}, Verify: verifyDetached, VerifyBodyBytes: maxProbeBody, VerifySignatureSuffix: ".sig"})
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "keyfilefmt", Classes: []catalog.Class{catalog.Remote}, Layout: "keyfilefmt", ProtocolBasePath: "/api/keyfilefmt/{project}/{key}/",
		PatternSubject: catalog.SubjectPath, ProbePath: "file",
	}, Verify: verifyKeyFile, VerifyBodyBytes: maxProbeBody, VerifySignatureSuffix: ".sig", VerifyKeySuffix: ".key", VerifyWantsKey: wantsKeyFile})
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "rootfmt", Classes: []catalog.Class{catalog.Remote}, Layout: "rootfmt", ProtocolBasePath: "/api/rootfmt/{project}/{key}/",
		PatternSubject: catalog.SubjectPath, ProbeSignedFile: "InRelease",
	}, SettingsProbePath: fileOfSettings, Verify: verifyRoot, VerifyBodyBytes: signedBodyBytes, VerifySignatureSuffix: ".sig"})
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "hintregistryfmt", Classes: []catalog.Class{catalog.Remote}, Layout: "hintregistryfmt",
		ProtocolBasePath: "/api/hintregistryfmt/{project}/{key}/", PatternSubject: catalog.SubjectPath, ProbePath: "v2/", ProbeChallengeReachable: true,
	}, Hint: hintOfPages})
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "stagedfmt", Classes: []catalog.Class{catalog.Remote}, Layout: "stagedfmt", ProtocolBasePath: "/api/stagedfmt/{project}/{key}/",
		PatternSubject: catalog.SubjectPath, ProbePath: "index.gz", ProbeFallbackPath: "index",
	}, Stages: []string{"count", "fetch"}, StageBodyBytes: stagedBodyBytes, Stage: stagedStage})
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "presetfmt", Classes: []catalog.Class{catalog.Remote}, Layout: "presetfmt", ProtocolBasePath: "/api/presetfmt/{project}/{key}/",
		PatternSubject: catalog.SubjectPath, ProbePath: "v2/",
		UpstreamPresets: []catalog.UpstreamPreset{
			{ID: "library", DisplayName: "Library", URL: "https://" + presetHost + "/", Default: true, ProbePath: presetProbePath},
		},
	}})
	return r
}

type fixture struct {
	t       *testing.T
	clients *Clients
	store   *store
	ring    *secrets.KeyRing
	caches  *cache.Registry
	dir     string
}

type fixtureOpts struct {
	servers []*httptest.Server
	// factory replaces the factory that trusts the servers (a test that reaches a server under another name).
	factory    *outbound.Factory
	proxy      config.Proxy
	interfaces func() ([]netip.Addr, error)
	now        func() time.Time
	// accounts and log are Options.Accounts and Options.Log.
	accounts repository.ConfiguredAccounts
	log      *slog.Logger
	// entries are registered in the test catalog beside its own formats: a real format's entry, whose test a case runs whole.
	entries []catalog.Entry
	// contact is Options.Contact.
	contact func() string
}

func newFixture(t *testing.T, o fixtureOpts) *fixture {
	t.Helper()
	f := &fixture{t: t, store: &store{}, ring: keyRing(t, "2026-10", "2026-10"), dir: t.TempDir()}
	var err error
	f.caches, err = cache.NewRegistry(nil, prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	if o.proxy.MaxRedirects == 0 {
		o.proxy.MaxRedirects = 5
	}
	factory := o.factory
	if factory == nil {
		factory = factoryTrusting(t, o.servers...)
	}
	cat := testCatalog()
	for _, e := range o.entries {
		cat.Register(e)
	}
	f.clients, err = New(Options{
		Factory: factory, Store: f.store, Ring: f.ring, Caches: f.caches, Catalog: cat,
		Proxy: o.proxy, SecretsDir: f.dir, SafetyTTL: time.Minute, Interfaces: o.interfaces, Now: o.now,
		Accounts: o.accounts, Log: o.log, Contact: o.contact,
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// writeSecretFile writes name (<domain>/<file>) under secrets_dir.
func (f *fixture) writeSecretFile(name, content string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(f.dir, name)), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dir, name), []byte(content), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// seal stores a sealed password row for the repository.
func (f *fixture) seal(id int64, value string) {
	f.t.Helper()
	sealed, err := repository.SealSecret(f.ring, id, "/remote/password", observability.Secret(value))
	if err != nil {
		f.t.Fatal(err)
	}
	f.store.set(id, repository.StoredSecret{Field: "/remote/password", Sealed: sealed})
}

func settings(rawURL, mode string) repository.RemoteSettings {
	s := repository.RemoteSettings{
		URL: rawURL, ExtraHosts: []repository.ExtraHost{}, AuthMode: mode, Headers: []repository.Header{},
		OutboundProxy: repository.OutboundProxy{Mode: repository.ProxyDefault}, ConnectTimeoutMs: 5000, ReadTimeoutMs: 5000,
		CacheFillAction: repository.FillRead, Availability: repository.Availability{Mode: repository.AvailabilityOnline},
	}
	if mode != repository.AuthNone {
		s.Password = &repository.SecretField{Set: true}
	}
	return s
}

func repo(id int64, key string, version int64) repository.Repository {
	return repository.Repository{ID: strconv.FormatInt(id, 10), Name: qr(key), Class: repository.Remote, Format: "npmlike", Version: version}
}

func get(t *testing.T, c *Client, rawURL string) (*http.Response, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	return c.HTTP().Do(req)
}

// getErr sends a GET and returns only the error, closing any response.
func getErr(t *testing.T, c *Client, rawURL string) error {
	t.Helper()
	resp, err := get(t, c, rawURL)
	if err == nil {
		_ = resp.Body.Close()
	}
	return err
}

func mustGet(t *testing.T, c *Client, rawURL string) {
	t.Helper()
	resp, err := get(t, c, rawURL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
}

func TestCredentials(t *testing.T) {
	srv, got := stubRegistry(t)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})

	t.Run("R-REPO-033 basic sends Authorization: Basic with the username and the unsealed password on every request", func(t *testing.T) {
		f.seal(11, "p4ss")
		s := settings(srv.URL+"/", repository.AuthBasic)
		s.Username = "ci-bot"
		cl, err := f.clients.For(t.Context(), repo(11, "npm-partner", 1), s)
		if err != nil {
			t.Fatal(err)
		}
		mustGet(t, cl, srv.URL+"/-/ping")
		mustGet(t, cl, srv.URL+"/left-pad")
		want := "Basic " + base64.StdEncoding.EncodeToString([]byte("ci-bot:p4ss"))
		for _, r := range got.all() {
			if r.auth != want {
				t.Errorf("request %s carried %q, want %q", r.path, r.auth, want)
			}
		}
		if len(got.all()) < 2 {
			t.Fatalf("requests = %+v", got.all())
		}
	})

	t.Run("R-REPO-033 bearer sends Authorization: Bearer with the token and ignores the username", func(t *testing.T) {
		f.seal(12, "tok-123")
		s := settings(srv.URL+"/", repository.AuthBearer)
		s.Username = "ignored"
		cl, err := f.clients.For(t.Context(), repo(12, "npm-bearer", 1), s)
		if err != nil {
			t.Fatal(err)
		}
		mustGet(t, cl, srv.URL+"/-/ping")
		if r := got.last(t); r.auth != "Bearer tok-123" {
			t.Fatalf("Authorization = %q", r.auth)
		}
	})

	t.Run("R-REPO-033 none sends no credentials", func(t *testing.T) {
		cl, err := f.clients.For(t.Context(), repo(13, "npm-public", 1), settings(srv.URL+"/", repository.AuthNone))
		if err != nil {
			t.Fatal(err)
		}
		mustGet(t, cl, srv.URL+"/-/ping")
		if r := got.last(t); r.auth != "" {
			t.Fatalf("Authorization = %q", r.auth)
		}
	})

	t.Run("R-REPO-033 a request never carries an Authorization header of its maker", func(t *testing.T) {
		cl, err := f.clients.For(t.Context(), repo(14, "npm-public2", 1), settings(srv.URL+"/", repository.AuthNone))
		if err != nil {
			t.Fatal(err)
		}
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/-/ping", nil)
		req.Header.Set("Authorization", "Bearer from-the-caller")
		resp, err := cl.HTTP().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if r := got.last(t); r.auth != "" {
			t.Fatalf("the caller's Authorization reached the upstream: %q", r.auth)
		}
	})
}

func TestSecretRefs(t *testing.T) {
	srv, got := stubRegistry(t)
	now := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	var clock atomic.Int64
	clock.Store(now.UnixNano())
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}, now: func() time.Time { return time.Unix(0, clock.Load()) }})
	advance := func(d time.Duration) { clock.Add(int64(d)) }
	ref := func(r repository.SecretRef) {
		f.store.set(21, repository.StoredSecret{Field: "/remote/password", Ref: &r})
	}
	s := settings(srv.URL+"/", repository.AuthBearer)

	t.Run("R-REPO-033 a file reference is read under secrets_dir and a trailing line break is dropped", func(t *testing.T) {
		f.writeSecretFile("127.0.0.1/npm-token", "file-token\n")
		ref(repository.SecretRef{File: "127.0.0.1/npm-token"})
		cl, err := f.clients.For(t.Context(), repo(21, "npm-ref", 1), s)
		if err != nil {
			t.Fatal(err)
		}
		mustGet(t, cl, srv.URL+"/-/ping")
		if r := got.last(t); r.auth != "Bearer file-token" {
			t.Fatalf("Authorization = %q", r.auth)
		}
	})

	t.Run("R-REPO-033 a changed file takes effect within the refresh interval, without a new client", func(t *testing.T) {
		cl, err := f.clients.For(t.Context(), repo(21, "npm-ref", 1), s)
		if err != nil {
			t.Fatal(err)
		}
		f.writeSecretFile("127.0.0.1/npm-token", "rotated-token\n")
		mustGet(t, cl, srv.URL+"/-/ping")
		if r := got.last(t); r.auth != "Bearer file-token" {
			t.Fatalf("the file was read again before the interval: %q", r.auth)
		}
		advance(RefreshInterval + time.Second)
		mustGet(t, cl, srv.URL+"/-/ping")
		if r := got.last(t); r.auth != "Bearer rotated-token" {
			t.Fatalf("Authorization = %q", r.auth)
		}
		if again, _ := f.clients.For(t.Context(), repo(21, "npm-ref", 1), s); again != cl {
			t.Fatal("a rotated file built a new client")
		}
	})

	t.Run("R-REPO-033 a file that vanishes fails the request with upstream_secret_unavailable and sends nothing", func(t *testing.T) {
		cl, err := f.clients.For(t.Context(), repo(21, "npm-ref", 1), s)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(f.dir, "127.0.0.1/npm-token")); err != nil {
			t.Fatal(err)
		}
		advance(RefreshInterval + time.Second)
		before := len(got.all())
		err = getErr(t, cl, srv.URL+"/-/ping")
		e, ok := errs.As(err)
		if !ok || e.Code != errs.CodeUpstreamSecretUnavailable || e.Status() != 502 {
			t.Fatalf("err = %v", err)
		}
		if len(got.all()) != before {
			t.Fatal("a request went out without its credential")
		}
		if strings.Contains(e.Detail, f.dir) || strings.Contains(e.Detail, "npm-token") {
			t.Fatalf("the detail names the file: %s", e.Detail)
		}
		f.writeSecretFile("127.0.0.1/npm-token", "back\n")
		advance(RetryInterval + time.Second)
		mustGet(t, cl, srv.URL+"/-/ping")
		if r := got.last(t); r.auth != "Bearer back" {
			t.Fatalf("Authorization = %q", r.auth)
		}
	})

	t.Run("R-REPO-033 a file name that leaves secrets_dir is refused even in a stored row", func(t *testing.T) {
		outside := filepath.Join(filepath.Dir(f.dir), "outside-secret")
		if err := os.WriteFile(outside, []byte("nope"), 0o600); err != nil {
			t.Fatal(err)
		}
		for i, name := range []string{"../outside-secret", "127.0.0.1/../outside-secret", filepath.Join(f.dir, "127.0.0.1/npm-token"), "npm-token", "127.0.0.1/a/b"} {
			ref(repository.SecretRef{File: name})
			f.store.at(21, int64(10+i))
			_, err := f.clients.For(t.Context(), repo(21, "npm-path", int64(10+i)), s)
			if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamSecretUnavailable {
				t.Errorf("%q: err = %v", name, err)
			}
		}
	})
}

func TestSealedSecrets(t *testing.T) {
	srv, got := stubRegistry(t)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	s := settings(srv.URL+"/", repository.AuthBearer)

	t.Run("R-REPO-033 a sealed value copied to the row of another repository fails with upstream_secret_unavailable", func(t *testing.T) {
		f.seal(31, "partner-token")
		_, rows, _ := f.store.Secrets(t.Context(), 31)
		f.store.set(32, rows...) // the value of repository 31, in the row of repository 32
		_, err := f.clients.For(t.Context(), repo(32, "npm-other", 1), s)
		e, ok := errs.As(err)
		if !ok || e.Code != errs.CodeUpstreamSecretUnavailable || e.Status() != 502 {
			t.Fatalf("err = %v", err)
		}
		// The original keeps working: other repositories are unaffected.
		cl, err := f.clients.For(t.Context(), repo(31, "npm-partner", 1), s)
		if err != nil {
			t.Fatal(err)
		}
		mustGet(t, cl, srv.URL+"/-/ping")
		if r := got.last(t); r.auth != "Bearer partner-token" {
			t.Fatalf("Authorization = %q", r.auth)
		}
	})

	t.Run("R-REPO-033 a sealed value moved to another field does not open", func(t *testing.T) {
		sealed, err := repository.SealSecret(f.ring, 33, "/remote/password", "x")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := repository.OpenSecret(f.ring, 33, "/remote/headers/X-Api-Key", sealed); err == nil {
			t.Fatal("opened under another field")
		}
	})

	t.Run("R-REPO-033 a missing row, an unknown key and a damaged value are upstream_secret_unavailable", func(t *testing.T) {
		f.store.set(34)
		f.store.set(35, repository.StoredSecret{Field: "/remote/password", Sealed: "v1:retired-key:AAAA"})
		f.store.set(36, repository.StoredSecret{Field: "/remote/password", Sealed: "not sealed"})
		for id := int64(34); id <= 36; id++ {
			_, err := f.clients.For(t.Context(), repo(id, "npm-broken-"+strconv.FormatInt(id, 10), 1), s)
			if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamSecretUnavailable {
				t.Errorf("id %d: err = %v", id, err)
			}
		}
	})

	t.Run("R-REPO-033 the refusal is remembered briefly: a flood of requests costs one read", func(t *testing.T) {
		f.store.set(37)
		before := f.store.n.Load()
		for range 20 {
			_, _ = f.clients.For(t.Context(), repo(37, "npm-flood", 1), s)
		}
		if n := f.store.n.Load() - before; n != 1 {
			t.Fatalf("reads = %d", n)
		}
	})

	t.Run("R-REPO-033 a rotation keeps the old key opening old values and a re-sealed value under the new key", func(t *testing.T) {
		old := keyRing(t, "k1", "k1")
		sealed, err := repository.SealSecret(old, 41, "/remote/password", "tok")
		if err != nil {
			t.Fatal(err)
		}
		rotated := keyRing(t, "k2", "k1", "k2")
		v, err := repository.OpenSecret(rotated, 41, "/remote/password", sealed)
		if err != nil || v.Reveal() != "tok" {
			t.Fatalf("the old value does not open under the rotated ring: %v", err)
		}
		again, changed, err := rotated.Reseal(repository.RepositorySecrets, secrets.Row("41", "/remote/password"), sealed)
		if err != nil || !changed {
			t.Fatalf("reseal: %v %v", changed, err)
		}
		if id, _ := secrets.KeyIDOf(again); id != "k2" {
			t.Fatalf("resealed under %q", id)
		}
	})
}

func TestHopPolicy(t *testing.T) {
	other, atOther := stubRegistry(t)
	origin, atOrigin := func() (*httptest.Server, *seen) {
		got := &seen{}
		s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got.add(r)
			if r.URL.Path == "/redirect" {
				http.Redirect(w, r, other.URL+"/tarball", http.StatusFound)
				return
			}
			_, _ = io.WriteString(w, "{}")
		}))
		t.Cleanup(s.Close)
		return s, got
	}()
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{origin, other}})
	f.seal(51, "tok")

	build := func(s repository.RemoteSettings, version int64) *Client {
		f.store.at(51, version)
		cl, err := f.clients.For(t.Context(), repo(51, "npm-redirect", version), s)
		if err != nil {
			t.Fatal(err)
		}
		return cl
	}

	t.Run("R-REPO-039 R-REPO-033 a redirect to another origin carries no credential", func(t *testing.T) {
		cl := build(settings(origin.URL+"/", repository.AuthBearer), 1)
		mustGet(t, cl, origin.URL+"/redirect")
		if r := atOrigin.last(t); r.auth != "Bearer tok" {
			t.Fatalf("the origin got %q", r.auth)
		}
		if r := atOther.last(t); r.path != "/tarball" || r.auth != "" {
			t.Fatalf("the other origin got %+v", r)
		}
	})

	t.Run("R-REPO-039 forwardAuthOnRedirect sends the credential along the chain", func(t *testing.T) {
		s := settings(origin.URL+"/", repository.AuthBearer)
		s.ForwardAuthOnRedirect = true
		cl := build(s, 2)
		mustGet(t, cl, origin.URL+"/redirect")
		if r := atOther.last(t); r.auth != "Bearer tok" {
			t.Fatalf("the other origin got %q", r.auth)
		}
	})

	t.Run("R-REPO-033 an extraHosts entry with sendCredentials receives it on the redirect", func(t *testing.T) {
		u, _ := url.Parse(other.URL)
		s := settings(origin.URL+"/", repository.AuthBearer)
		s.ExtraHosts = []repository.ExtraHost{{Pattern: u.Hostname(), SendCredentials: true}}
		cl := build(s, 3)
		mustGet(t, cl, origin.URL+"/redirect")
		if r := atOther.last(t); r.auth != "Bearer tok" {
			t.Fatalf("the extra host got %q", r.auth)
		}
	})

	t.Run("R-REPO-033 an extraHosts entry without sendCredentials does not", func(t *testing.T) {
		u, _ := url.Parse(other.URL)
		s := settings(origin.URL+"/", repository.AuthBearer)
		s.ExtraHosts = []repository.ExtraHost{{Pattern: u.Hostname()}}
		cl := build(s, 4)
		mustGet(t, cl, origin.URL+"/redirect")
		if r := atOther.last(t); r.auth != "" {
			t.Fatalf("the extra host got %q", r.auth)
		}
	})
}

// The folder of a reference binds its value at every hop the header is built for: the upstream, an extra host with
// sendCredentials (a row written around the API's check), a redirect with forwardAuthOnRedirect (Q-REPO-493).
func TestR_REPO_033_ReferenceBoundToItsDomain(t *testing.T) {
	other, atOther := stubRegistry(t)
	origin, atOrigin := func() (*httptest.Server, *seen) {
		got := &seen{}
		s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got.add(r)
			if r.URL.Path == "/redirect" {
				http.Redirect(w, r, other.URL+"/tarball", http.StatusFound)
				return
			}
			_, _ = io.WriteString(w, "{}")
		}))
		t.Cleanup(s.Close)
		return s, got
	}()
	// example.com is a name of httptest's certificate; the dialer connects it to the origin's listener.
	f := newFixture(t, fixtureOpts{factory: factoryWith(t, map[string]string{"example.com:443": origin.Listener.Addr().String()}, origin, other)})
	f.writeSecretFile("example.com/token", "partner-value\n")
	f.store.set(71, repository.StoredSecret{Field: "/remote/password", Ref: &repository.SecretRef{File: "example.com/token"}})
	build := func(s repository.RemoteSettings, version int64) *Client {
		f.store.at(71, version)
		cl, err := f.clients.For(t.Context(), repo(71, "npm-bound", version), s)
		if err != nil {
			t.Fatal(err)
		}
		return cl
	}
	refused := func(t *testing.T, err error, host string) {
		t.Helper()
		e, ok := errs.As(err)
		if !ok || e.Code != errs.CodeUpstreamSecretUnavailable || e.Status() != 502 || !strings.Contains(e.Detail, host) {
			t.Fatalf("err = %v", err)
		}
		if strings.Contains(e.Detail, "example.com/token") || strings.Contains(e.Detail, "partner-value") {
			t.Fatalf("the detail names the reference or the value: %s", e.Detail)
		}
	}

	t.Run("the upstream inside the domain receives the value, a redirect elsewhere goes without it", func(t *testing.T) {
		cl := build(settings("https://example.com/", repository.AuthBearer), 1)
		mustGet(t, cl, "https://example.com/redirect")
		if r := atOrigin.last(t); r.auth != "Bearer partner-value" {
			t.Fatalf("the origin got %q", r.auth)
		}
		if r := atOther.last(t); r.path != "/tarball" || r.auth != "" {
			t.Fatalf("the redirect target got %+v", r)
		}
	})

	t.Run("a redirect with forwardAuthOnRedirect to a host outside the domain is not sent", func(t *testing.T) {
		s := settings("https://example.com/", repository.AuthBearer)
		s.ForwardAuthOnRedirect = true
		cl := build(s, 2)
		before := len(atOther.all())
		refused(t, getErr(t, cl, "https://example.com/redirect"), "127.0.0.1")
		if len(atOther.all()) != before {
			t.Fatal("the redirect target was asked")
		}
	})

	t.Run("an extra host with sendCredentials outside the domain is not sent", func(t *testing.T) {
		s := settings("https://example.com/", repository.AuthBearer)
		s.ExtraHosts = []repository.ExtraHost{{Pattern: "127.0.0.1", SendCredentials: true}}
		cl := build(s, 3)
		before := len(atOther.all())
		refused(t, getErr(t, cl, other.URL+"/tarball"), "127.0.0.1")
		if len(atOther.all()) != before {
			t.Fatal("the extra host was asked")
		}
		if cl.CredentialHost(&url.URL{Scheme: "https", Host: "127.0.0.1"}) {
			t.Fatal("CredentialHost admits a host outside the binding")
		}
	})

	t.Run("an upstream that only looks like the domain is not sent", func(t *testing.T) {
		cl := build(settings("https://evilexample.com/", repository.AuthBearer), 4)
		refused(t, getErr(t, cl, "https://evilexample.com/-/ping"), "evilexample.com")
	})
}

func TestAllowed(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	s := settings("https://registry.example.org/", repository.AuthNone)
	s.ExtraHosts = []repository.ExtraHost{{Pattern: "*.cdn.example.org"}, {Pattern: "tarballs.example.net", SendCredentials: true}}
	cl, err := f.clients.For(t.Context(), repo(61, "npm-hosts", 1), s)
	if err != nil {
		t.Fatal(err)
	}
	for raw, want := range map[string]bool{
		"https://registry.example.org/left-pad/-/left-pad-1.0.0.tgz": true,
		"https://REGISTRY.example.org:443/x":                         true,
		"https://registry.example.org:8443/x":                        false,
		"https://eu.cdn.example.org/x":                               true,
		"https://cdn.example.org/x":                                  false,
		"https://tarballs.example.net/x":                             true,
		"https://evil.example.com/x":                                 false,
		"https://registry.example.org.evil.example.com/x":            false,
		"https://169.254.169.254/latest":                             false,
	} {
		u, _ := url.Parse(raw)
		err := cl.Allowed(u)
		if want != (err == nil) {
			t.Errorf("R-REPO-043 Allowed(%s) = %v, want allowed %v", raw, err, want)
			continue
		}
		if !want {
			if e, ok := errs.As(err); !ok || e.Code != errs.CodeForeignHostDenied || e.Status() != 502 {
				t.Errorf("Allowed(%s) = %v", raw, err)
			}
		}
	}

	t.Run("R-CUR-011 a refusal names the address the upstream named, without its query, user information or fragment", func(t *testing.T) {
		for raw, want := range map[string]string{
			"https://user:pw@replicate.registry.example.com/left-pad/-/left-pad-1.0.0.tgz?X-Amz-Signature=secret#f": "https://replicate.registry.example.com/left-pad/-/left-pad-1.0.0.tgz",
			"http://registry.example.org:8080/x?token=secret":                                                       "http://registry.example.org:8080/x",
		} {
			u, _ := url.Parse(raw)
			var target *RefusedTarget
			if err := cl.Allowed(u); !errors.As(err, &target) || target.Address != want {
				t.Errorf("Allowed(%s) = %v with the target %+v, want %s", raw, err, target, want)
			}
		}
	})
	t.Run("R-REPO-039 R-REPO-043 an https upstream's document cannot send a fetch to http, on its own host or an extra one", func(t *testing.T) {
		for _, raw := range []string{"http://registry.example.org/x", "http://registry.example.org:443/x", "http://tarballs.example.net/x", "http://eu.cdn.example.org/x"} {
			u, _ := url.Parse(raw)
			if e, ok := errs.As(cl.Allowed(u)); !ok || e.Code != errs.CodeInsecureRedirect || e.Status() != 502 {
				t.Errorf("Allowed(%s) = %v", raw, e)
			}
		}
	})
	t.Run("R-REPO-043 an http upstream's document may move to https on the same host", func(t *testing.T) {
		plain, err := f.clients.For(t.Context(), repo(62, "npm-plain", 1), settings("http://registry.example.org/", repository.AuthNone))
		if err != nil {
			t.Fatal(err)
		}
		for _, raw := range []string{"http://registry.example.org/x", "https://registry.example.org/x"} {
			u, _ := url.Parse(raw)
			if err := plain.Allowed(u); err != nil {
				t.Errorf("Allowed(%s) = %v", raw, err)
			}
		}
	})
}

func TestClientCache(t *testing.T) {
	srv, _ := stubRegistry(t)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	s := settings(srv.URL+"/", repository.AuthNone)

	t.Run("R-REPO-049 the client is kept per repository and configuration version", func(t *testing.T) {
		a, err := f.clients.For(t.Context(), repo(71, "npm-cache", 1), s)
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := f.clients.For(t.Context(), repo(71, "npm-cache", 1), s); b != a {
			t.Fatal("the same version built a second client")
		}
		f.store.at(71, 2)
		c, _ := f.clients.For(t.Context(), repo(71, "npm-cache", 2), s)
		if c == a {
			t.Fatal("a new config_version reused the old client")
		}
		if d, _ := f.clients.For(t.Context(), repo(72, "npm-cache2", 1), s); d == a {
			t.Fatal("two repositories share a client")
		}
	})

	t.Run("R-REPO-049 a repo_config change of the repository evicts its clients, not the others", func(t *testing.T) {
		a, _ := f.clients.For(t.Context(), repo(71, "npm-cache", 2), s)
		other, _ := f.clients.For(t.Context(), repo(72, "npm-cache2", 1), s)
		f.caches.ApplyChange("repo_config", 1, json.RawMessage(`{"id":"71","key":"npm-cache","op":"updated","version":3}`))
		f.clients.mu.Lock()
		_, kept := f.clients.latest[71]
		f.clients.mu.Unlock()
		if kept {
			t.Fatal("the replaced client of the repository is still referenced")
		}
		if b, _ := f.clients.For(t.Context(), repo(71, "npm-cache", 2), s); b == a {
			t.Fatal("the change did not evict the client")
		}
		if o, _ := f.clients.For(t.Context(), repo(72, "npm-cache2", 1), s); o != other {
			t.Fatal("a change of another repository evicted this client")
		}
		f.caches.ApplyChange("repo_config", 1, json.RawMessage(`not json`))
		if o, _ := f.clients.For(t.Context(), repo(72, "npm-cache2", 1), s); o == other {
			t.Fatal("an unreadable payload did not flush the cache")
		}
	})

	t.Run("R-ARCH-018 a client of the current version outlives the second application of its change", func(t *testing.T) {
		// A replica applies a change at once and again with the change-log poll: the client built
		// between the two applications is of the version the change produced (Q-NUGET-94).
		change := json.RawMessage(`{"id":"81","key":"npm-twice","op":"updated","version":3}`)
		f.store.at(81, 2)
		old, _ := f.clients.For(t.Context(), repo(81, "npm-twice", 2), s)
		counted := countClose(old)
		f.caches.ApplyChange("repo_config", 1, change)
		if counted.closed() != 1 {
			t.Fatalf("the client of version 2 was closed %d times by the change that made version 3, want 1", counted.closed())
		}
		f.store.at(81, 3)
		cur, _ := f.clients.For(t.Context(), repo(81, "npm-twice", 3), s)
		current := countClose(cur)
		f.caches.ApplyChange("repo_config", 2, change)
		if got, _ := f.clients.For(t.Context(), repo(81, "npm-twice", 3), s); got != cur {
			t.Fatal("the second application of the change evicted the client of the version it produced")
		}
		if current.closed() != 0 {
			t.Fatalf("the second application closed the current client's connections %d times", current.closed())
		}
		if f.latestOf(81) != cur {
			t.Fatal("the current client is not the repository's newest any more")
		}
	})

	t.Run("R-ARCH-018 a change drops the clients of older versions and retires them", func(t *testing.T) {
		old, _ := f.clients.For(t.Context(), repo(82, "npm-older", 1), s)
		counted := countClose(old)
		f.caches.ApplyChange("repo_config", 1, json.RawMessage(`{"id":"82","key":"npm-older","op":"updated","version":2}`))
		if counted.closed() != 1 || f.latestOf(82) != nil {
			t.Fatalf("closed %d times, newest %v: the older client is still in use", counted.closed(), f.latestOf(82))
		}
		if got, _ := f.clients.For(t.Context(), repo(82, "npm-older", 1), s); got == old {
			t.Fatal("the client of the older version stayed in the cache")
		}
	})

	t.Run("R-ARCH-018 a deletion drops every client of the repository, the others stay", func(t *testing.T) {
		f.store.at(83, 4)
		cur, _ := f.clients.For(t.Context(), repo(83, "npm-gone", 4), s)
		counted := countClose(cur)
		other, _ := f.clients.For(t.Context(), repo(84, "npm-stays", 1), s)
		f.caches.ApplyChange("repo_config", 1, json.RawMessage(`{"id":"83","key":"npm-gone","op":"`+repository.ChangeOpDeleting+`","version":4}`))
		if got, _ := f.clients.For(t.Context(), repo(83, "npm-gone", 4), s); got == cur {
			t.Fatal("the mark for deletion left the client of its own version in the cache")
		}
		if counted.closed() != 1 {
			t.Fatalf("the deleted repository's client was closed %d times, want 1", counted.closed())
		}
		again, _ := f.clients.For(t.Context(), repo(83, "npm-gone", 4), s)
		f.caches.ApplyChange("repo_config", 2, json.RawMessage(`{"id":"83","key":"npm-gone","op":"`+repository.ChangeOpDeleted+`","version":4}`))
		if got, _ := f.clients.For(t.Context(), repo(83, "npm-gone", 4), s); got == again {
			t.Fatal("the removal of the row left the client of its own version in the cache")
		}
		if o, _ := f.clients.For(t.Context(), repo(84, "npm-stays", 1), s); o != other {
			t.Fatal("a deletion of another repository evicted this client")
		}
	})

	t.Run("R-ARCH-018 a payload without a version is unreadable and flushes the cache", func(t *testing.T) {
		f.store.at(85, 5)
		cur, _ := f.clients.For(t.Context(), repo(85, "npm-nover", 5), s)
		other, _ := f.clients.For(t.Context(), repo(87, "npm-beside", 1), s)
		f.caches.ApplyChange("repo_config", 1, json.RawMessage(`{"id":"85","key":"npm-nover","op":"updated"}`))
		if got, _ := f.clients.For(t.Context(), repo(85, "npm-nover", 5), s); got == cur {
			t.Fatal("the client survived a payload that does not say which version it made")
		}
		if got, _ := f.clients.For(t.Context(), repo(87, "npm-beside", 1), s); got == other {
			t.Fatal("another repository's client survived a payload that does not read")
		}
	})

	t.Run("R-ARCH-018 an unreadable payload flushes the cache and retires every client", func(t *testing.T) {
		a, _ := f.clients.For(t.Context(), repo(86, "npm-flush", 1), s)
		counted := countClose(a)
		f.caches.ApplyChange("repo_config", 1, json.RawMessage(`[`))
		if counted.closed() != 1 {
			t.Fatalf("closed %d times, want 1", counted.closed())
		}
		if b, _ := f.clients.For(t.Context(), repo(86, "npm-flush", 1), s); b == a {
			t.Fatal("the flush kept the client")
		}
	})

	t.Run("R-REPO-049 the cache is registered under its name in the area repo_config", func(t *testing.T) {
		found := false
		for _, st := range f.caches.Stats() {
			if st.Name == CacheClients {
				found = true
			}
		}
		if !found {
			t.Fatalf("stats = %+v", f.caches.Stats())
		}
	})
}

// closeCounter counts the idle-connection drops of one client's transport.
type closeCounter struct {
	http.RoundTripper
	n atomic.Int32
}

func (c *closeCounter) CloseIdleConnections() { c.n.Add(1) }
func (c *closeCounter) closed() int           { return int(c.n.Load()) }

// countClose puts a counter in front of the transport of cl, to see when its pool is retired.
func countClose(cl *Client) *closeCounter {
	cc := &closeCounter{RoundTripper: cl.http.Transport}
	cl.http.Transport = cc
	return cc
}

// latestOf is the newest client recorded for a repository, nil when none is.
func (f *fixture) latestOf(id int64) *Client {
	f.clients.mu.Lock()
	defer f.clients.mu.Unlock()
	return f.clients.latest[id].cl
}

func TestSourceNetwork(t *testing.T) {
	srv, _ := stubRegistry(t)
	s := settings(srv.URL+"/", repository.AuthNone)
	p := netip.MustParsePrefix("10.99.0.0/24")
	s.SourceNetwork = &p

	t.Run("R-REPO-024 without an interface address inside the prefix the request fails with source_network_unavailable", func(t *testing.T) {
		f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}, interfaces: func() ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("10.1.2.3"), netip.MustParseAddr("127.0.0.1")}, nil
		}})
		cl, err := f.clients.For(t.Context(), repo(81, "npm-src", 1), s)
		if err != nil {
			t.Fatal(err)
		}
		err = getErr(t, cl, srv.URL+"/-/ping")
		if !errors.Is(err, outbound.ErrSourceNetworkUnavailable) || Classify(err) != CodeSourceNetwork {
			t.Fatalf("err = %v (%s)", err, Classify(err))
		}
		res := f.clients.TestSaved(t.Context(), repo(81, "npm-src", 1), s, "", nil)
		if f := failedAt(res); res.Passed || f.Reason != outbound.ReasonSourceNetwork {
			t.Fatalf("failed at %+v", f)
		}
	})

	t.Run("R-REPO-024 with an address inside the prefix the connection is bound to it and the test reports it", func(t *testing.T) {
		// The loopback alias is the one local address every host has: the prefix is a
		// /8 around it, so the bind works without a secondary interface (D-17).
		lo := netip.MustParsePrefix("127.0.0.0/8")
		s := s
		s.SourceNetwork = &lo
		f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}, interfaces: func() ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("10.1.2.3"), netip.MustParseAddr("127.0.0.1")}, nil
		}})
		res := f.clients.TestSaved(t.Context(), repo(82, "npm-src2", 1), s, "", nil)
		wantPassed(t, res)
		if a := stageOf(t, res, "address"); factOf(a, "sourceAddress") != "127.0.0.1" || factOf(a, "sourceNetwork") != "127.0.0.0/8" {
			t.Fatalf("address %+v", a)
		}
	})
}

func TestR_REPO_024_ABearerChallengeOfAHandshakeFormatIsReachable(t *testing.T) {
	var asked []string
	challenge := `Bearer realm="https://auth.example.com/token",service="registry"`
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		switch r.URL.Path {
		case "/v2/":
			w.Header().Set("Www-Authenticate", challenge)
			w.WriteHeader(http.StatusUnauthorized)
		case "/basic/v2/":
			w.Header().Set("Www-Authenticate", `Basic realm="registry"`)
			w.WriteHeader(http.StatusUnauthorized)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	handshake := func(id int64, key, format string) repository.Repository {
		r := repo(id, key, 1)
		r.Format = format
		return r
	}

	res := f.clients.TestSaved(t.Context(), handshake(101, "reg", "handshakefmt"), settings(srv.URL+"/", repository.AuthNone), "", nil)
	if h := stageOf(t, res, "http"); h.State != outbound.StagePassed || factOf(h, "status") != "401 Unauthorized" {
		t.Fatalf("a Bearer challenge: %+v", h)
	}
	// The challenge names a token service the repository does not list (R-REPO-064): the test says so and asks it nothing.
	c := wantFailure(t, res, "credential", ReasonTokenServiceNotAllowed)
	if !strings.Contains(c.Detail, "auth.example.com") || factOf(c, "tokenService") != "auth.example.com" || factOf(c, "tokenServiceAllowed") != "no" ||
		factOf(c, "realm") != "https://auth.example.com/token" {
		t.Fatalf("a token service on a foreign host: %+v", c)
	}
	// With a stored bearer token there is no handshake: the same answer says the registry refused the token.
	f.seal(104, "tok-static")
	res = f.clients.TestSaved(t.Context(), handshake(104, "static", "handshakefmt"), settings(srv.URL+"/", repository.AuthBearer), "", nil)
	if c := wantFailure(t, res, "credential", ReasonCredentialRefused); factOf(c, "tokenService") != "" || factOf(c, "credential") != repository.AuthBearer {
		t.Fatalf("a refused static token: %+v", c)
	}
	// A format without the fact reads a Basic or Bearer 401 as a refusal.
	res = f.clients.TestSaved(t.Context(), handshake(102, "basic", "basicfmt"), settings(srv.URL+"/basic/", repository.AuthNone), "", nil)
	wantFailure(t, res, "credential", ReasonLoginRequired)
	if len(asked) != 3 || asked[0] != "/v2/" || asked[1] != "/v2/" || asked[2] != "/basic/v2/" {
		t.Errorf("the probe asked %v", asked)
	}
}

// The probe resource of the registry-root format is at the root of the host: the path of the URL is a namespace prefix of image names, and
// probing below it asked a path no registry answers, which read as an authenticated 404 (Q-REPO-281).
func TestR_REPO_024_TheProbeOfTheRegistryRootFormatIsAtTheRootOfTheHost(t *testing.T) {
	var asked []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		if r.URL.Path == "/v2/" {
			w.Header().Set("Www-Authenticate", `Bearer realm="https://auth.example.com/token"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	r := repo(111, "reg", 1)
	r.Format = "handshakefmt"
	res := f.clients.TestSaved(t.Context(), r, settings(srv.URL+"/acme/team/", repository.AuthNone), "", nil)
	if h := stageOf(t, res, "http"); factOf(h, "request") != "GET "+srv.URL+"/v2/" || factOf(h, "status") != "401 Unauthorized" {
		t.Fatalf("http %+v", h)
	}
	if len(asked) != 1 || asked[0] != "/v2/" {
		t.Errorf("the probe asked %v, want /v2/ at the root", asked)
	}
	u, _ := url.Parse("https://ghcr.io/org/")
	if got := probeURL(u, "v2/", true).String(); got != "https://ghcr.io/v2/" {
		t.Errorf("probeURL = %s", got)
	}
}

func TestUpstreamTest(t *testing.T) {
	srv, got := stubRegistry(t)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})

	t.Run("R-REPO-024 R-UI-288 the test of a reachable upstream shows the status, the certificate and the credential carried", func(t *testing.T) {
		res := f.clients.TestSaved(t.Context(), repo(91, "npm-up", 1), settings(srv.URL+"/", repository.AuthNone), "", nil)
		wantPassed(t, res)
		if tl := stageOf(t, res, "tls"); factOf(tl, "names") == "" || factOf(tl, "notAfter") < time.Now().UTC().Format(time.DateOnly) {
			t.Fatalf("tls = %+v", tl)
		}
		if a := stageOf(t, res, "address"); factOf(a, "sourceAddress") != "" || factOf(a, "proxy") != "none" {
			t.Fatalf("address = %+v", a)
		}
		if r := got.last(t); r.path != "/-/ping" {
			t.Fatalf("the probe requested %q: the format's probe path is not used", r.path)
		}
		h, c := stageOf(t, res, "http"), stageOf(t, res, "credential")
		if factOf(h, "request") != "GET "+srv.URL+"/-/ping" || factOf(h, "status") != "200 OK" || factOf(c, "credential") != repository.AuthNone {
			t.Fatalf("http %+v, credential %+v", h, c)
		}
	})

	t.Run("R-REPO-024 a format without a probe path probes the URL itself", func(t *testing.T) {
		s := settings(srv.URL+"/", repository.AuthNone)
		rep := repo(92, "idx-up", 1)
		rep.Format = "indexfmt"
		res := f.clients.TestSaved(t.Context(), rep, s, "", nil)
		wantPassed(t, res)
		if fm := stageOf(t, res, "format"); factOf(fm, "probePath") != "none" {
			t.Fatalf("format %+v", fm)
		}
		if r := got.last(t); r.path != "/" {
			t.Fatalf("the probe requested %q", r.path)
		}
	})

	t.Run("R-REPO-024 the probe resource is below the path of the URL", func(t *testing.T) {
		for in, want := range map[string]string{
			"https://r.example/":    "https://r.example/-/ping",
			"https://r.example/npm": "https://r.example/npm/-/ping",
		} {
			u, _ := url.Parse(in)
			if got := probeURL(u, "-/ping", false).String(); got != want {
				t.Errorf("probeURL(%s) = %s, want %s", in, got, want)
			}
		}
	})

	t.Run("R-REPO-033 the test reports 401 as a refused credential, with the credential the fetches use", func(t *testing.T) {
		locked := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer good" {
				http.Error(w, "no", http.StatusUnauthorized)
				return
			}
			_, _ = io.WriteString(w, "{}")
		}))
		t.Cleanup(locked.Close)
		f := newFixture(t, fixtureOpts{servers: []*httptest.Server{locked}})
		f.seal(93, "bad")
		s := settings(locked.URL+"/", repository.AuthBearer)
		res := f.clients.TestSaved(t.Context(), repo(93, "npm-locked", 1), s, "", nil)
		wantFailure(t, res, "credential", ReasonCredentialRefused)
		f.seal(93, "good")
		f.store.at(93, 2)
		res = f.clients.TestSaved(t.Context(), repo(93, "npm-locked", 2), s, "", nil)
		wantPassed(t, res)
		if c := stageOf(t, res, "credential"); factOf(c, "credential") != repository.AuthBearer {
			t.Fatalf("credential %+v", c)
		}
	})

	t.Run("R-REPO-024 an unknown host reaches nothing and fails the stage DNS", func(t *testing.T) {
		res := f.clients.TestSaved(t.Context(), repo(94, "npm-nx", 1), settings("https://registry.does-not-exist.invalid/", repository.AuthNone), "", nil)
		if d := failedAt(res); res.Passed || d.Name != "dns" {
			t.Fatalf("failed at %+v", d)
		}
	})

	t.Run("R-REPO-038 http://169.254.169.254/ is egress_denied and nothing connects", func(t *testing.T) {
		res := f.clients.TestSaved(t.Context(), repo(95, "npm-imds", 1), settings("http://169.254.169.254/latest/", repository.AuthNone), "", nil)
		if a := wantFailure(t, res, "address", outbound.ReasonEgressDenied); !strings.Contains(a.Detail, "169.254.169.254") {
			t.Fatalf("address %+v", a)
		}
	})

	t.Run("R-REPO-038 loopback is denied by the default policy", func(t *testing.T) {
		cfg := config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true, MinVersion: "1.2"}}
		for _, k := range config.MustDescribe().Keys {
			if k.Path == "proxy.outbound.address_policy.deny_cidrs" {
				_ = json.Unmarshal([]byte(k.Default), &cfg.AddressPolicy.DenyCIDRs)
			}
		}
		reg, _ := cache.NewRegistry(nil, prometheus.NewRegistry())
		c, err := New(Options{Factory: outbound.New(cfg), Store: &store{}, Ring: f.ring, Caches: reg, Catalog: testCatalog(), SafetyTTL: time.Minute})
		if err != nil {
			t.Fatal(err)
		}
		res := c.TestSaved(t.Context(), repo(96, "npm-lo", 1), settings(srv.URL+"/", repository.AuthNone), "", nil)
		wantFailure(t, res, "address", outbound.ReasonEgressDenied)
	})

	t.Run("R-REPO-035 an untrusted certificate fails the stage TLS", func(t *testing.T) {
		ca, err := npmstub.NewSelfSigned("127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		stranger := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		stranger.TLS = ca.ServerConfig() // a CA that proxy.outbound.tls does not trust
		stranger.StartTLS()
		t.Cleanup(stranger.Close)
		res := f.clients.TestSaved(t.Context(), repo(97, "npm-tls", 1), settings(stranger.URL+"/", repository.AuthNone), "", nil)
		wantFailure(t, res, "tls", outbound.ReasonUnknownAuthority)
	})

	t.Run("R-REPO-024 a refused connection and a timeout are named", func(t *testing.T) {
		dead := httptest.NewUnstartedServer(nil)
		addr := dead.Listener.Addr().String()
		_ = dead.Listener.Close()
		res := f.clients.TestSaved(t.Context(), repo(98, "npm-dead", 1), settings("https://"+addr+"/", repository.AuthNone), "", nil)
		wantFailure(t, res, "tcp", outbound.ReasonConnectionRefused)
		slow := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(3 * time.Second) }))
		t.Cleanup(slow.Close)
		f2 := newFixture(t, fixtureOpts{servers: []*httptest.Server{slow}})
		s := settings(slow.URL+"/", repository.AuthNone)
		s.ReadTimeoutMs = 1000
		res = f2.clients.TestSaved(t.Context(), repo(99, "npm-slow", 1), s, "", nil)
		wantFailure(t, res, "http", outbound.ReasonTimeout)
	})

	t.Run("R-REPO-029 the test touches no circuit state: it has no store for it", func(t *testing.T) {
		// The clients hold no circuit and no database handle besides the secret reader;
		// the engine counts failures from its own fetches, never from a test.
		res := f.clients.TestSaved(t.Context(), repo(100, "npm-down", 1), settings("https://registry.does-not-exist.invalid/", repository.AuthNone), "", nil)
		if res.Passed {
			t.Fatal("expected a failure to count")
		}
	})

	t.Run("R-REPO-030 R-REPO-031 an offline repository and the global switch send nothing", func(t *testing.T) {
		before := len(got.all())
		s := settings(srv.URL+"/", repository.AuthNone)
		s.Availability.Mode = repository.AvailabilityOffline
		res := f.clients.TestSaved(t.Context(), repo(101, "npm-off", 1), s, "", nil)
		if a := wantFailure(t, res, "address", ReasonOffline); factOf(a, "url") != srv.URL+"/" || stageOf(t, res, "dns").State != outbound.StageNotReached {
			t.Fatalf("offline: %+v", res.Stages)
		}
		g := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}, proxy: config.Proxy{GlobalOffline: true}})
		res = g.clients.TestSaved(t.Context(), repo(102, "npm-global", 1), settings(srv.URL+"/", repository.AuthNone), "", nil)
		if wantFailure(t, res, "address", ReasonOffline); len(got.all()) != before {
			t.Fatalf("global: %d requests", len(got.all())-before)
		}
	})

	t.Run("R-REPO-033 an unsaved test uses the inline secret once and stores nothing", func(t *testing.T) {
		pw := observability.Secret("inline-token")
		s := settings(srv.URL+"/", repository.AuthBearer)
		before := f.store.n.Load()
		res := f.clients.TestUnsaved(t.Context(), repository.UnsavedProbe{Format: "npmlike", Settings: s, Password: &pw}, nil)
		wantPassed(t, res)
		if r := got.last(t); r.auth != "Bearer inline-token" {
			t.Fatalf("Authorization = %q", r.auth)
		}
		if f.store.n.Load() != before {
			t.Fatal("the unsaved test read the secrets table")
		}
		if b, _ := json.Marshal(res); strings.Contains(string(b), "inline-token") {
			t.Fatalf("the result carries the secret: %s", b)
		}
	})

	t.Run("R-REPO-033 an unsaved test resolves a reference like a saved one", func(t *testing.T) {
		f.writeSecretFile("127.0.0.1/probe-token", "from-file\n")
		s := settings(srv.URL+"/", repository.AuthBearer)
		s.Password = &repository.SecretField{Ref: &repository.SecretRef{File: "127.0.0.1/probe-token"}}
		res := f.clients.TestUnsaved(t.Context(), repository.UnsavedProbe{Format: "npmlike", Settings: s}, nil)
		wantPassed(t, res)
		if r := got.last(t); r.auth != "Bearer from-file" {
			t.Fatalf("Authorization = %q", r.auth)
		}
		s.Password = &repository.SecretField{Ref: &repository.SecretRef{File: "127.0.0.1/missing"}}
		res = f.clients.TestUnsaved(t.Context(), repository.UnsavedProbe{Format: "npmlike", Settings: s}, nil)
		wantFailure(t, res, "address", ReasonSecretUnavailable)
	})
}

// dialTimeout is the system's error of a dial whose time ran out: a dialer with a deadline already past fails at once, with no
// packet sent.
func dialTimeout(t *testing.T) error {
	t.Helper()
	_, err := (&net.Dialer{Timeout: time.Nanosecond}).Dial("tcp", "192.0.2.1:443")
	if err == nil {
		t.Fatal("a dial of 1 ns connected")
	}
	return err
}

func TestClassify(t *testing.T) {
	cases := map[string]error{
		"egress_denied":               &outbound.EgressDeniedError{Addr: netip.MustParseAddr("127.0.0.1"), Rule: "127.0.0.0/8"},
		"source_network_unavailable":  outbound.ErrSourceNetworkUnavailable,
		"too_many_redirects":          outbound.ErrTooManyRedirects,
		"insecure_redirect":           outbound.ErrInsecureRedirect,
		"upstream_secret_unavailable": secretUnavailable("npm-x", errors.New("boom")),
		"timeout":                     context.DeadlineExceeded,
		"request_failed":              io.ErrUnexpectedEOF,
		"connect_timeout":             dialTimeout(t),
		// R-REPO-034: the upstream refused the handshake with an alert, such as a client certificate it does not accept.
		"upstream_tls_failed": &net.OpError{Op: "remote error", Err: errors.New("tls: bad certificate")},
	}
	// R-REPO-029 (Q-REPO-499): a dial to the outbound proxy that timed out is a connect timeout too; a dial error that is no timeout
	// is not.
	if got := Classify(&net.OpError{Op: "proxyconnect", Net: "tcp", Err: dialTimeout(t)}); got != CodeConnectTimeout {
		t.Errorf("a proxy's dial: %q", got)
	}
	if got := Classify(&net.OpError{Op: "dial", Net: "tcp", Err: io.ErrUnexpectedEOF}); got != CodeRequestFailed {
		t.Errorf("a dial that is no timeout: %q", got)
	}
	for want, err := range cases {
		t.Run("R-REPO-038 "+want, func(t *testing.T) {
			if got := Classify(&url.Error{Op: "Get", URL: "https://x/", Err: err}); got != want {
				t.Fatalf("Classify = %q", got)
			}
		})
	}
	if Classify(nil) != "" {
		t.Fatal("a nil error has a code")
	}
}

// R-NPM-038: the advisory request of an npm audit waits for a provider that answers later than the repository's
// readTimeoutMs; its context (npm.audit.timeout) bounds it, as the exchange client's header timeout does not.
func TestExchangeClientIsBoundByTheCallersContext(t *testing.T) {
	slow := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(1500 * time.Millisecond):
			_, _ = io.WriteString(w, "{}")
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(slow.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{slow}})
	s := settings(slow.URL, repository.AuthNone)
	s.ReadTimeoutMs = 1000
	cl, err := f.clients.For(t.Context(), repo(61, "npm-slow", 1), s)
	if err != nil {
		t.Fatal(err)
	}
	if err := getErr(t, cl, slow.URL+"/answer"); err == nil || !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("the fetch client answered %v, want its response-header timeout of readTimeoutMs", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, slow.URL+"/answer", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := cl.ExchangeHTTP().Do(req)
	if err != nil {
		t.Fatalf("the exchange client gave up before its context did: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
}
