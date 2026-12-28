//go:build integration

package repository

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/listq"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The remote repository settings against PostgreSQL: the canonical document, the
// sealed secrets, the upstream clients built from the stored rows and the upstream
// test (R-REPO-024, R-REPO-033, R-REPO-038). The format is a test format that
// proposes what the npm format proposes, because the npm format is not built yet.

func remoteTestCatalog() *catalog.Registry {
	ttl, neg := 7200, 1800
	r := catalog.NewRegistry()
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "npmlike", Classes: []catalog.Class{catalog.Local, catalog.Remote}, Layout: "npmlike", ProtocolBasePath: "/api/npmlike/{project}/{key}/",
		PatternSubject: catalog.SubjectPath, PackageNames: true,
		UpstreamPresets: []catalog.UpstreamPreset{{
			ID: "public", DisplayName: "Public", URL: "https://registry.example.org/", Default: true,
			ExtraHosts: []catalog.PresetHost{{Pattern: "*.cdn.example.org"}},
		}},
		DefaultMetadataTTLSeconds: &ttl, DefaultNotFoundTTLSeconds: &neg, ProbePath: "-/ping",
	}, Names: pkgNames{}})
	// A format without package names, served at /files/, whose test may try a file below the URL (Q-REPO-546), and the npm format,
	// whose test may not.
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "fileslike", Classes: []catalog.Class{catalog.Local, catalog.Remote}, Layout: "fileslike", ProtocolBasePath: catalog.FilesBasePath,
		PatternSubject: catalog.SubjectPath,
	}})
	if npm, ok := catalog.Default().Lookup("npm"); ok {
		r.Register(npm)
	}
	return r
}

// stubUpstream is a TLS registry that answers the probe resource and records the
// credentials it saw.
type stubUpstream struct {
	srv *httptest.Server
	mu  sync.Mutex
	got []string // Authorization header of each request
}

func newStubUpstream(t *testing.T) *stubUpstream {
	t.Helper()
	s := &stubUpstream{}
	s.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.got = append(s.got, r.Header.Get("Authorization"))
		s.mu.Unlock()
		_, _ = io.WriteString(w, "{}")
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *stubUpstream) auths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.got...)
}

func (s *stubUpstream) last(t *testing.T) string {
	t.Helper()
	a := s.auths()
	if len(a) == 0 {
		t.Fatal("the upstream got no request")
	}
	return a[len(a)-1]
}

// remoteReplica is a replica whose repository service seals secrets and probes
// upstreams, like the composition root wires it.
type remoteReplica struct {
	*replica
	svc     *repository.Service // shadows the replica's service: it knows the test format and seals secrets
	clients *upstream.Clients
	ring    *secrets.KeyRing
	dir     string
}

func writeKeyring(t *testing.T, active string, ids ...string) *secrets.KeyRing {
	t.Helper()
	var files []string
	for _, id := range ids {
		p := filepath.Join(t.TempDir(), id+".key")
		key := make([]byte, 32)
		for i := range key {
			key[i] = byte(i) + id[i%len(id)]
		}
		if err := os.WriteFile(p, []byte(base64.StdEncoding.EncodeToString(key)), 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, p)
	}
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: files, ActiveKeyID: active})
	if err != nil {
		t.Fatal(err)
	}
	return ring
}

func (e *env) newRemoteReplica(name string, ring *secrets.KeyRing, trusted ...*httptest.Server) *remoteReplica {
	t := e.t
	t.Helper()
	rep := e.newReplica(name, replicaOpts{})
	cat := remoteTestCatalog()
	out := config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true, MinVersion: "1.2"}}
	for _, k := range config.MustDescribe().Keys {
		if k.Path == "proxy.outbound.address_policy.deny_cidrs" {
			if err := json.Unmarshal([]byte(k.Default), &out.AddressPolicy.DenyCIDRs); err != nil {
				t.Fatal(err)
			}
		}
	}
	out.AddressPolicy.AllowCIDRs = []string{"127.0.0.0/8", "::1/128"}
	dir := t.TempDir()
	for i, srv := range trusted {
		p := filepath.Join(dir, fmt.Sprintf("ca%d.pem", i))
		if err := os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600); err != nil {
			t.Fatal(err)
		}
		out.TLS.CAFiles = append(out.TLS.CAFiles, p)
	}
	clients, err := upstream.New(upstream.Options{
		Factory: outbound.New(out), Store: repository.NewSecretStore(rep.db), Ring: ring, Caches: rep.caches, Catalog: cat,
		Proxy: config.Proxy{MaxRedirects: 5}, SecretsDir: dir, SafetyTTL: time.Minute, Log: quiet,
	})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := repository.NewService(repository.Options{
		Runner: rep.db, Catalog: cat, Recorder: rep.rec, Notifier: rep.changes, Log: quiet,
		Remote: repository.RemoteDeps{Ring: ring, Prober: clients},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &remoteReplica{replica: rep, svc: svc, clients: clients, ring: ring, dir: dir}
}

// create writes a remote repository of the test format.
func (r *remoteReplica) create(t *testing.T, key, remote string) repository.Stored {
	t.Helper()
	st, err := r.svc.Create(context.Background(), caller, "it", []byte(fmt.Sprintf(`{"key":%q,"class":"remote","format":"npmlike","remote":%s}`, key, remote)))
	if err != nil {
		t.Fatalf("create %s: %v", key, err)
	}
	return st
}

func (r *remoteReplica) repoID(t *testing.T, e *env, key string) int64 {
	t.Helper()
	return e.scalar(`SELECT id FROM repositories WHERE key = $1`, key)
}

// test runs the upstream test of a saved repository on the replica and answers its stages (R-REPO-024, R-UI-288).
func (r *remoteReplica) test(t *testing.T, key string) outbound.TestResult {
	t.Helper()
	return ran(t)(r.svc.UpstreamTest(context.Background(), qr(key), ""))
}

// ran runs an upstream test the service accepted.
func ran(t *testing.T) func(repository.UpstreamTestRun, error) outbound.TestResult {
	return func(run repository.UpstreamTestRun, err error) outbound.TestResult {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return run(context.Background(), nil)
	}
}

// failure names the failed stage of a test and its reason, "" for a test that passed.
func failure(res outbound.TestResult) string {
	for _, s := range res.Stages {
		if s.State == outbound.StageFailed {
			return s.Name + " " + s.Reason
		}
	}
	return ""
}

// factOf is the value of a stage's fact, "" without one.
func factOf(res outbound.TestResult, stage, name string) string {
	for _, s := range res.Stages {
		for _, f := range s.Facts {
			if s.Name == stage && f.Name == name {
				return f.Value
			}
		}
	}
	return ""
}

func fieldCodes(t *testing.T, err error) map[string]string {
	t.Helper()
	e, ok := errs.As(err)
	if !ok {
		t.Fatalf("not an *errs.Error: %v", err)
	}
	out := map[string]string{}
	for _, f := range e.Fields {
		out[f.Pointer] = f.Rule()
	}
	return out
}

func TestRemoteSettings(t *testing.T) {
	e := newEnv(t)
	stub := newStubUpstream(t)
	r := e.newRemoteReplica("remote", writeKeyring(t, "2026-10", "2026-10"), stub.srv)
	ctx := context.Background()

	t.Run("R-REPO-024 a remote created with only url reads back every member with its default", func(t *testing.T) {
		e := e.at(t)
		st := r.create(t, "npm-defaults", `{"url":"https://registry.example.com"}`)
		got, err := r.svc.Get(ctx, qr("npm-defaults"))
		if err != nil {
			t.Fatal(err)
		}
		var remote map[string]any
		if err := json.Unmarshal(got.Document.Remote, &remote); err != nil {
			t.Fatal(err)
		}
		want := `{"url":"https://registry.example.com/","extraHosts":[],"authMode":"none","username":"","password":null,"clientCertificate":null,` +
			`"headers":[],"forwardAuthOnRedirect":false,"outboundProxy":{"mode":"default"},"connectTimeoutMs":10000,"readTimeoutMs":15000,` +
			`"sourceNetwork":null,"cacheFillAction":"read","cache":{"storeArtifacts":true,"metadataTtlSeconds":7200,"metadataRefreshTimeoutSeconds":60,` +
			`"notFoundTtlSeconds":1800,"maxStaleSeconds":0,"unusedRetentionHours":0},"integrity":{"checksumPolicy":"verify-if-available",` +
			`"blockUnexpectedContentTypes":true,"allowedContentTypes":[]},"availability":{"mode":"online","failureThreshold":5,"circuitOpenSeconds":300},` +
			`"limits":{"maxArtifactBytes":null,"maxMetadataBytes":null,"maxConcurrentFetches":64,"maxUpstreamRequestsPerMinute":null},` +
			`"mode":"pullThrough","mirror":{"paused":false,"intervalSeconds":3600,"fullPassIntervalSeconds":604800,"discovery":"auto",` +
			`"concurrency":4,"maxVersionsPerPackage":0,"includePrereleases":true,"maxBytes":null,"include":[]},"downloadOnProbe":true,` +
			`"delivery":{"mode":"allExceptBlocked","examineOnRequest":true,"examinedRetentionDays":30},` +
			`"syncs":{"intervalSeconds":3600,"paused":false,"maxBytes":null},"privateAddresses":null,"sources":null}`
		if string(got.Document.Remote) != want {
			t.Fatalf("remote =\n%s\nwant\n%s", got.Document.Remote, want)
		}
		if st.Repository.Version != 1 || len(st.Warnings) != 0 {
			t.Fatalf("version = %d, warnings = %+v", st.Repository.Version, st.Warnings)
		}
		if e.scalar(`SELECT count(*) FROM repository_secrets WHERE repo_id = $1`, r.repoID(t, e, "npm-defaults")) != 0 {
			t.Fatal("a repository without a secret has a secret row")
		}
	})

	t.Run("R-REPO-024 the snapshot of another replica parses the settings", func(t *testing.T) {
		e := e.at(t)
		b := e.newRemoteReplica("remote-b", r.ring, stub.srv)
		repo, err := b.reader.ByName(ctx, qr("npm-defaults"))
		if err != nil {
			t.Fatal(err)
		}
		s, ok := repo.Remote()
		if !ok || s.URL != "https://registry.example.com/" || s.Cache.MetadataTTLSeconds != 7200 || s.Limits.MaxConcurrentFetches != 64 {
			t.Fatalf("settings = %+v (%v)", s, ok)
		}
	})

	t.Run("R-REPO-024 an omitted url takes the upstream and the extra hosts of the format", func(t *testing.T) {
		st := r.create(t, "npm-format-default", `{}`)
		repo, err := r.reader.ByName(ctx, st.Repository.Name)
		if err != nil {
			t.Fatal(err)
		}
		s, _ := repo.Remote()
		if s.URL != "https://registry.example.org/" || len(s.ExtraHosts) != 1 || s.ExtraHosts[0].Pattern != "*.cdn.example.org" {
			t.Fatalf("settings = %+v", s)
		}
	})

	t.Run("R-REPO-024 R-REPO-008 a value outside its range answers 422 out_of_range and writes nothing", func(t *testing.T) {
		e := e.at(t)
		before := e.scalar(`SELECT count(*) FROM repositories`)
		_, err := r.svc.Create(ctx, caller, "it", []byte(`{"key":"npm-bad","class":"remote","format":"npmlike","remote":{"url":"https://r.example/","connectTimeoutMs":50}}`))
		wantCode(t, err, 422, errs.CodeValidation)
		if got := fieldCodes(t, err); got["/remote/connectTimeoutMs"] != "out_of_range" {
			t.Fatalf("fields = %v", got)
		}
		_, err = r.svc.Patch(ctx, caller, qr("npm-defaults"), repository.MatchAny(), mergePatch(`{"remote":{"cache":{"metadataTtlSeconds":99999999}}}`))
		wantCode(t, err, 422, errs.CodeValidation)
		if e.scalar(`SELECT count(*) FROM repositories`) != before {
			t.Fatal("a refused create wrote a row")
		}
	})

	t.Run("R-REPO-008 R-REPO-024 the warnings of a save are returned and do not block it", func(t *testing.T) {
		st := r.create(t, "npm-warn", `{"url":"http://registry.internal.example:8080/","sourceNetwork":"10.99.0.11/32"}`)
		got := map[string]string{}
		for _, w := range st.Warnings {
			got[w.Code] = w.Pointer
		}
		if got["plain_http_upstream"] != "/remote/url" || got["source_network_single_address"] != "/remote/sourceNetwork" {
			t.Fatalf("warnings = %+v", st.Warnings)
		}
		// An update that keeps the settings reports them again: they describe the document.
		st, err := r.svc.Patch(ctx, caller, qr("npm-warn"), repository.MatchAny(), mergePatch(`{"description":"x"}`))
		if err != nil || len(st.Warnings) != 2 {
			t.Fatalf("warnings = %+v, %v", st.Warnings, err)
		}
	})

	t.Run("R-REPO-008 R-REPO-024 a url with user info answers 422 with the reason url_no_userinfo", func(t *testing.T) {
		_, err := r.svc.Create(ctx, caller, "it", []byte(`{"key":"npm-userinfo","class":"remote","format":"npmlike","remote":{"url":"https://user:pw@registry.example.com/"}}`))
		wantCode(t, err, 422, errs.CodeValidation)
		if got := fieldCodes(t, err); got["/remote/url"] != errs.ReasonURLNoUserinfo.String() {
			t.Fatalf("fields = %v", got)
		}
	})

	t.Run("R-REPO-008 a misspelt member of the remote section answers 400 malformed_request", func(t *testing.T) {
		_, err := r.svc.Create(ctx, caller, "it", []byte(`{"key":"npm-typo","class":"remote","format":"npmlike","remote":{"url":"https://r.example/","connectTimeout":5}}`))
		wantCode(t, err, 400, errs.CodeInvalid)
	})

	t.Run("R-REPO-037 a remote names an outbound proxy that exists, and only one", func(t *testing.T) {
		e := e.at(t)
		named := `{"key":"npm-named","class":"remote","format":"npmlike","remote":{"url":"https://r.example/","outboundProxy":{"mode":"named","name":"corp"}}}`
		_, err := r.svc.Create(ctx, caller, "it", []byte(named))
		wantCode(t, err, 422, errs.CodeValidation)
		if got := fieldCodes(t, err); got["/remote/outboundProxy/name"] != errs.ReasonUnknown.String() {
			t.Fatalf("fields = %v", got)
		}
		e.exec(`INSERT INTO outbound_proxies (name, proxy_url) VALUES ('corp', 'http://egress.corp.example:3128')`)
		if _, err := r.svc.Create(ctx, caller, "it", []byte(named)); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("R-REPO-034 R-REPO-036 a remote names a client certificate that exists and seals a sensitive header", func(t *testing.T) {
		e := e.at(t)
		doc := `{"key":"npm-mtls","class":"remote","format":"npmlike","remote":{"url":"https://r.example/","clientCertificate":"partner",` +
			`"headers":[{"name":"X-Tenant","value":"team-a"},{"name":"X-Api-Key","value":{"value":"k-` + "123" + `"},"sensitive":true}]}}`
		_, err := r.svc.Create(ctx, caller, "it", []byte(doc))
		wantCode(t, err, 422, errs.CodeValidation)
		if got := fieldCodes(t, err); got["/remote/clientCertificate"] != errs.ReasonUnknown.String() {
			t.Fatalf("fields = %v", got)
		}
		e.exec(`INSERT INTO client_certificates (name, certificate_pem, private_key, subject, issuer, not_before, not_after, sha256_fingerprint, hosts)
		        VALUES ('partner', 'x', 'v1:k:x', 'CN=a', 'CN=b', now(), now() + interval '1 day', repeat('a', 64), '{*.partner.example,r.example}')`)
		if _, err := r.svc.Create(ctx, caller, "it", []byte(doc)); err != nil {
			t.Fatal(err)
		}
		got, err := r.svc.Get(ctx, qr("npm-mtls"))
		if err != nil {
			t.Fatal(err)
		}
		if s := string(got.Document.Remote); !strings.Contains(s, `"clientCertificate":"partner"`) ||
			!strings.Contains(s, `{"name":"X-Api-Key","value":{"set":true},"sensitive":true}`) || strings.Contains(s, "k-123") {
			t.Fatalf("remote = %s", s)
		}
		if n := e.scalar(`SELECT count(*) FROM repository_secrets s JOIN repositories r ON r.id = s.repo_id
		                   WHERE r.key = 'npm-mtls' AND s.field = '/remote/headers/x-api-key/value' AND s.sealed LIKE 'v1:%'`); n != 1 {
			t.Fatalf("sealed header rows = %d", n)
		}
	})

	t.Run("R-REPO-034 an upstream host outside the certificate's hosts is refused at save and in the unsaved test", func(t *testing.T) {
		outside := `{"url":"https://registry.other.example/","clientCertificate":"partner"}`
		_, err := r.svc.Create(ctx, caller, "it", []byte(`{"key":"npm-elsewhere","class":"remote","format":"npmlike","remote":`+outside+`}`))
		wantCode(t, err, 422, errs.CodeCertificateHostRefused)
		if got := fieldCodes(t, err); got["/remote/clientCertificate"] != errs.ReasonCertificateHost.String() {
			t.Fatalf("fields = %v", got)
		}
		_, err = r.svc.UpstreamTestUnsaved(ctx, caller, []byte(`{"format":"npmlike","remote":`+outside+`}`))
		wantCode(t, err, 422, errs.CodeCertificateHostRefused)
		// A host the wildcard matches is saved; moving it to a host outside afterwards is refused as the creation is.
		inside := `{"key":"npm-wild","class":"remote","format":"npmlike","remote":{"url":"https://registry.partner.example/","clientCertificate":"partner"}}`
		if _, err := r.svc.Create(ctx, caller, "it", []byte(inside)); err != nil {
			t.Fatal(err)
		}
		_, err = r.svc.Patch(ctx, caller, qr("npm-wild"), repository.MatchAny(), mergePatch(`{"remote":{"url":"https://registry.other.example/"}}`))
		wantCode(t, err, 422, errs.CodeCertificateHostRefused)
	})
}

func TestRemoteSecrets(t *testing.T) {
	e := newEnv(t)
	stub := newStubUpstream(t)
	ring := writeKeyring(t, "2026-10", "2026-10")
	r := e.newRemoteReplica("secrets", ring, stub.srv)
	ctx := context.Background()
	const token = "npm_s3cr3t-partner-token-0123456789"

	t.Run("R-REPO-033 the read shows {\"set\": true} and the value is nowhere in the database", func(t *testing.T) {
		e := e.at(t)
		r.create(t, "npm-partner", fmt.Sprintf(`{"url":%q,"authMode":"bearer","password":{"value":%q}}`, stub.srv.URL, token))
		got, err := r.svc.Get(ctx, qr("npm-partner"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(got.Document.Remote), `"password":{"set":true}`) || strings.Contains(string(got.Document.Remote), token) {
			t.Fatalf("remote = %s", got.Document.Remote)
		}
		id := r.repoID(t, e, "npm-partner")
		var sealed string
		if err := e.admin.QueryRow(ctx, `SELECT sealed FROM repository_secrets WHERE repo_id = $1 AND field = '/remote/password' AND secret_ref IS NULL`, id).Scan(&sealed); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(sealed, "v1:2026-10:") || strings.Contains(sealed, token) {
			t.Fatalf("sealed = %q", sealed)
		}

		// What pg_dump would write: every row of every table of the schema, as text.
		rows, err := e.admin.Query(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema = 'quader' AND table_type = 'BASE TABLE'`)
		if err != nil {
			t.Fatal(err)
		}
		var tables []string
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				t.Fatal(err)
			}
			tables = append(tables, n)
		}
		rows.Close()
		for _, tbl := range tables {
			var dump string
			if err := e.admin.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce(string_agg(x::text, E'\n'), '') FROM quader.%q x`, tbl)).Scan(&dump); err != nil {
				t.Fatalf("dump %s: %v", tbl, err)
			}
			if strings.Contains(dump, token) || strings.Contains(dump, base64.StdEncoding.EncodeToString([]byte(token))) {
				t.Fatalf("the table %s holds the plaintext of the token", tbl)
			}
		}
		for _, ev := range r.rec.events {
			if b, _ := json.Marshal(ev); strings.Contains(string(b), token) {
				t.Fatalf("the audit event %s holds the plaintext: %s", ev.Type, b)
			}
		}
	})

	t.Run("R-REPO-033 a bearer token arrives at the upstream on every request, built from the stored row", func(t *testing.T) {
		repo, err := r.reader.ByName(ctx, qr("npm-partner"))
		if err != nil {
			t.Fatal(err)
		}
		s, _ := repo.Remote()
		cl, err := r.clients.For(ctx, repo, s)
		if err != nil {
			t.Fatal(err)
		}
		for range 3 {
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, stub.srv.URL+"/-/ping", nil)
			resp, err := cl.HTTP().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if got := stub.last(t); got != "Bearer "+token {
				t.Fatalf("Authorization = %q", got)
			}
		}
	})

	t.Run("R-REPO-033 basic sends Authorization: Basic and no Bearer header", func(t *testing.T) {
		r.create(t, "npm-basic", fmt.Sprintf(`{"url":%q,"authMode":"basic","username":"ci","password":{"value":"hunter2"}}`, stub.srv.URL))
		if res := r.test(t, "npm-basic"); !res.Passed || factOf(res, upstream.StageCredential, "credential") != "basic" {
			t.Fatalf("result = %+v", res)
		}
		if got, want := stub.last(t), "Basic "+base64.StdEncoding.EncodeToString([]byte("ci:hunter2")); got != want {
			t.Fatalf("Authorization = %q, want %q", got, want)
		}
	})

	t.Run("R-REPO-033 a document that was read can be sent back: the secret is kept, not blanked or leaked", func(t *testing.T) {
		got, _ := r.svc.Get(ctx, qr("npm-partner"))
		body, err := json.Marshal(got.Document)
		if err != nil {
			t.Fatal(err)
		}
		st, err := r.svc.Replace(ctx, caller, qr("npm-partner"), repository.MatchVersion(got.Repository.Version), body)
		if err != nil {
			t.Fatal(err)
		}
		if st.Repository.Version != got.Repository.Version {
			t.Fatalf("sending back what was read moved the version to %d", st.Repository.Version)
		}
		if res := r.test(t, "npm-partner"); !res.Passed || stub.last(t) != "Bearer "+token {
			t.Fatalf("the secret did not survive: %q %+v", stub.last(t), res)
		}
	})

	t.Run("R-REPO-033 a patch of another setting keeps the secret", func(t *testing.T) {
		if _, err := r.svc.Patch(ctx, caller, qr("npm-partner"), repository.MatchAny(), mergePatch(`{"remote":{"connectTimeoutMs":4000}}`)); err != nil {
			t.Fatal(err)
		}
		if res := r.test(t, "npm-partner"); !res.Passed || stub.last(t) != "Bearer "+token {
			t.Fatalf("%+v %q", res, stub.last(t))
		}
	})

	t.Run("R-REPO-033 a new value replaces the old one on the next request, and moves the version", func(t *testing.T) {
		e := e.at(t)
		before, _ := r.svc.Get(ctx, qr("npm-partner"))
		n := r.rec.count()
		st, err := r.svc.Patch(ctx, caller, qr("npm-partner"), repository.MatchAny(), mergePatch(`{"remote":{"password":{"value":"rotated-token"}}}`))
		if err != nil {
			t.Fatal(err)
		}
		if st.Repository.Version != before.Repository.Version+1 {
			t.Fatalf("version %d -> %d", before.Repository.Version, st.Repository.Version)
		}
		evs := r.rec.since(n)
		if got := evs[0]; got.Type != repository.EventUpdated || !strings.Contains(string(got.Details), `"remote"`) || strings.Contains(string(got.Details), "rotated-token") {
			t.Fatalf("event = %s %s", got.Type, got.Details)
		}
		if res := r.test(t, "npm-partner"); !res.Passed || stub.last(t) != "Bearer rotated-token" {
			t.Fatalf("%+v %q", res, stub.last(t))
		}
		// R-REPO-061: the entry names the credential's field and the time of its row, never the value; the same value again is no rotation.
		entry, parts := narrowedOf(t, evs)
		var part struct {
			Values      map[string]json.RawMessage
			Credentials map[string]time.Time
		}
		if err := json.Unmarshal(entry["settingsTightened"], &part); err != nil || !slices.Equal(parts, []string{"settingsTightened"}) {
			t.Fatalf("parts %v, %v", parts, err)
		}
		written := e.scalar(`SELECT (extract(epoch FROM updated_at) * 1000000)::bigint FROM repository_secrets WHERE repo_id = $1`, r.repoID(t, e, "npm-partner"))
		if len(part.Credentials) != 1 || part.Credentials["/remote/password"].UnixMicro() != written || len(part.Values) != 0 {
			t.Errorf("the part %+v, want the time of the password's row alone", part)
		}
		if strings.Contains(string(entry["settingsTightened"]), "rotated-token") {
			t.Error("the entry carries the credential")
		}
		n = r.rec.count()
		if _, err := r.svc.Patch(ctx, caller, qr("npm-partner"), repository.MatchAny(), mergePatch(`{"remote":{"password":{"value":"rotated-token"}}}`)); err != nil {
			t.Fatal(err)
		}
		if _, parts := narrowedOf(t, r.rec.since(n)); parts != nil {
			t.Errorf("the same value sent again is journaled: %v", parts)
		}
	})

	t.Run("R-REPO-033 the new value reaches another replica with the new version", func(t *testing.T) {
		e := e.at(t)
		b := e.newRemoteReplica("secrets-b", ring, stub.srv)
		if res := b.test(t, "npm-partner"); !res.Passed || stub.last(t) != "Bearer rotated-token" {
			t.Fatalf("%+v %q", res, stub.last(t))
		}
		if _, err := r.svc.Patch(ctx, caller, qr("npm-partner"), repository.MatchAny(), mergePatch(`{"remote":{"password":{"value":"rotated-again"}}}`)); err != nil {
			t.Fatal(err)
		}
		if res := b.test(t, "npm-partner"); !res.Passed || stub.last(t) != "Bearer rotated-again" {
			t.Fatalf("%+v %q", res, stub.last(t))
		}
	})

	t.Run("R-REPO-033 a copied sealed value fails the other repository with 502 upstream_secret_unavailable", func(t *testing.T) {
		e := e.at(t)
		r.create(t, "npm-other", fmt.Sprintf(`{"url":%q,"authMode":"bearer","password":{"value":"other-token"}}`, stub.srv.URL))
		partnerID, otherID := r.repoID(t, e, "npm-partner"), r.repoID(t, e, "npm-other")
		e.exec(`UPDATE repository_secrets SET sealed = (SELECT sealed FROM repository_secrets WHERE repo_id = $1 AND field = '/remote/password')
		         WHERE repo_id = $2 AND field = '/remote/password'`, partnerID, otherID)
		repo, err := r.reader.ByName(ctx, qr("npm-other"))
		if err != nil {
			t.Fatal(err)
		}
		s, _ := repo.Remote()
		_, err = r.clients.For(ctx, repo, s)
		ee := wantCode(t, err, 502, errs.CodeUpstreamSecretUnavailable)
		if strings.Contains(ee.Detail, "rotated") || strings.Contains(ee.Detail, "other-token") {
			t.Fatalf("detail = %q", ee.Detail)
		}
		if res := r.test(t, "npm-other"); failure(res) != "address upstream_secret_unavailable" {
			t.Fatalf("test result = %+v", res)
		}
		// The other repository is unaffected.
		if res := r.test(t, "npm-partner"); !res.Passed {
			t.Fatalf("%+v", res)
		}
	})

	t.Run("R-REPO-033 a reference outside a domain folder is refused with the reason secret, one to a domain the upstream is not in with credential_host", func(t *testing.T) {
		for ref, want := range map[string]errs.Reason{
			`{"file":"../db-password"}`: errs.ReasonSecret, `{"file":"/etc/quader/database-password"}`: errs.ReasonSecret,
			`{"file":"partner-token"}`: errs.ReasonSecret, `{"file":"partner.example/token"}`: errs.ReasonCredentialHost,
		} {
			_, err := r.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(`{"key":"npm-ref","class":"remote","format":"npmlike","remote":{"url":%q,"authMode":"bearer","password":{"secretRef":%s}}}`, stub.srv.URL, ref)))
			wantCode(t, err, 422, errs.CodeValidation)
			if got := fieldCodes(t, err); got["/remote/password/secretRef"] != want.String() {
				t.Fatalf("%s: fields = %v", ref, got)
			}
		}
		// A variable is no reference: the document does not read.
		_, err := r.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(`{"key":"npm-ref","class":"remote","format":"npmlike","remote":{"url":%q,"authMode":"bearer","password":{"secretRef":{"env":"QUADER_DATABASE_PASSWORD"}}}}`, stub.srv.URL)))
		if e, ok := errs.As(err); !ok || e.Status() != 400 {
			t.Fatalf("err = %v", err)
		}
		// The unsaved test applies the same binding before anything is read or sent.
		_, err = r.svc.UpstreamTestUnsaved(ctx, caller, []byte(fmt.Sprintf(`{"format":"npmlike","remote":{"url":%q,"authMode":"bearer","password":{"secretRef":{"file":"partner.example/token"}}}}`, stub.srv.URL)))
		wantCode(t, err, 422, errs.CodeValidation)
	})

	t.Run("R-REPO-033 a file reference is stored as the reference and read from its domain folder by the replica that uses it", func(t *testing.T) {
		e := e.at(t)
		if err := os.MkdirAll(filepath.Join(r.dir, "127.0.0.1"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(r.dir, "127.0.0.1", "partner-token"), []byte("file-token\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		st := r.create(t, "npm-file", fmt.Sprintf(`{"url":%q,"authMode":"bearer","password":{"secretRef":{"file":"127.0.0.1/partner-token"}}}`, stub.srv.URL))
		if !strings.Contains(string(st.Document.Remote), `"password":{"secretRef":{"file":"127.0.0.1/partner-token"}}`) {
			t.Fatalf("remote = %s", st.Document.Remote)
		}
		if e.scalar(`SELECT count(*) FROM repository_secrets WHERE repo_id = $1 AND sealed IS NULL AND secret_ref = '{"file":"127.0.0.1/partner-token"}'::jsonb`, r.repoID(t, e, "npm-file")) != 1 {
			t.Fatal("the reference is not stored")
		}
		if res := r.test(t, "npm-file"); !res.Passed || stub.last(t) != "Bearer file-token" {
			t.Fatalf("%+v %q", res, stub.last(t))
		}
	})

	t.Run("R-REPO-033 the marker of a value that does not exist is 422 with the reason no_stored_value", func(t *testing.T) {
		e := e.at(t)
		_, err := r.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(`{"key":"npm-marker","class":"remote","format":"npmlike","remote":{"url":%q,"authMode":"bearer","password":{"set":true}}}`, stub.srv.URL)))
		wantCode(t, err, 422, errs.CodeValidation)
		if got := fieldCodes(t, err); got["/remote/password"] != errs.ReasonNoStoredValue.String() {
			t.Fatalf("fields = %v", got)
		}
		if e.scalar(`SELECT count(*) FROM repositories WHERE key = 'npm-marker'`) != 0 {
			t.Fatal("a refused create left the repository behind")
		}
	})

	t.Run("R-REPO-033 removing the password removes its row", func(t *testing.T) {
		e := e.at(t)
		id := r.repoID(t, e, "npm-basic")
		if _, err := r.svc.Patch(ctx, caller, qr("npm-basic"), repository.MatchAny(), mergePatch(`{"remote":{"authMode":"none","password":null}}`)); err != nil {
			t.Fatal(err)
		}
		if e.scalar(`SELECT count(*) FROM repository_secrets WHERE repo_id = $1`, id) != 0 {
			t.Fatal("the row stayed")
		}
		if res := r.test(t, "npm-basic"); !res.Passed || stub.last(t) != "" {
			t.Fatalf("%+v %q", res, stub.last(t))
		}
	})

	t.Run("R-REPO-033 a failed update leaves the old secret", func(t *testing.T) {
		_, err := r.svc.Patch(ctx, caller, qr("npm-partner"), repository.MatchAny(), mergePatch(`{"remote":{"password":{"value":"never-stored"},"connectTimeoutMs":1}}`))
		wantCode(t, err, 422, errs.CodeValidation)
		if res := r.test(t, "npm-partner"); !res.Passed || stub.last(t) != "Bearer rotated-again" {
			t.Fatalf("%+v %q", res, stub.last(t))
		}
	})

	t.Run("R-REPO-033 a rotation reseals the rows under the new key and the repositories keep working", func(t *testing.T) {
		e := e.at(t)
		st, err := ring.StatusWithCounts(ctx, listq.SealedCounter{DB: r.db.Main()})
		if err != nil {
			t.Fatal(err)
		}
		var n int64
		for _, k := range st.Keys {
			if k.KeyID == "2026-10" && k.SealedValues != nil {
				n = *k.SealedValues
			}
		}
		if n != 2 { // npm-partner and npm-other
			t.Fatalf("status = %+v", st)
		}
		// Step 2 of the rotation: the new key is active, the old one still opens.
		rotated := writeKeyring(t, "2027-04", "2026-10", "2027-04")
		res, err := repository.ResealSecrets(ctx, r.db, rotated, 1)
		if err != nil {
			t.Fatal(err)
		}
		// npm-other holds the value of npm-partner (copied above): it does not open, so it
		// is reported and left alone, and the walk goes on.
		if res.Resealed != 1 || res.Failed != 1 || res.Current != 0 {
			t.Fatalf("reseal = %+v", res)
		}
		if e.scalar(`SELECT count(*) FROM repository_secrets WHERE sealed LIKE 'v1:2027-04:%'`) != 1 {
			t.Fatal("the value is not under the active key")
		}
		again, err := repository.ResealSecrets(ctx, r.db, rotated, 100)
		if err != nil || again.Resealed != 0 || again.Current != 1 {
			t.Fatalf("a second run is not idempotent: %+v %v", again, err)
		}
		// Step 4: the old key leaves the ring; a replica with only the new key serves it.
		onlyNew := e.newRemoteReplica("secrets-c", writeKeyring(t, "2027-04", "2027-04"), stub.srv)
		if res := onlyNew.test(t, "npm-partner"); !res.Passed || stub.last(t) != "Bearer rotated-again" {
			t.Fatalf("%+v %q", res, stub.last(t))
		}
		// A later rotation, and a batch whose transaction is repeated (a deadlock, a serialization failure) is walked
		// once: the cursor and the counts of the rolled-back attempt do not survive it.
		next := writeKeyring(t, "2027-10", "2027-04", "2027-10")
		retried, err := repository.ResealSecrets(ctx, repeatingRunner{r.db}, next, 1)
		if err != nil {
			t.Fatal(err)
		}
		if retried.Resealed != 1 || retried.Failed != 1 || retried.Current != 0 {
			t.Fatalf("a repeated transaction changed the walk: %+v", retried)
		}
		if e.scalar(`SELECT count(*) FROM repository_secrets WHERE sealed LIKE 'v1:2027-10:%'`) != 1 {
			t.Fatal("the value is not under the newest key")
		}
	})
}

// repeatingRunner runs every transaction twice, the first attempt rolled back after it ran to
// its end, as the runner does after a serialization failure.
type repeatingRunner struct{ r meta.Runner }

func (p repeatingRunner) InTx(ctx context.Context, fn func(meta.Tx) error) error {
	rolledBack := errors.New("rolled back")
	if err := p.r.InTx(ctx, func(tx meta.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		return rolledBack
	}); !errors.Is(err, rolledBack) {
		return err
	}
	return p.r.InTx(ctx, fn)
}

func TestUpstreamChangeHook(t *testing.T) {
	e := newEnv(t)
	stub := newStubUpstream(t)
	r := e.newRemoteReplica("hook", writeKeyring(t, "2026-10", "2026-10"), stub.srv)
	ctx := context.Background()
	var calls []string
	var failNext bool
	r.svc.Bind(repository.RemoteDeps{Ring: r.ring, OnUpstreamChanged: func(_ context.Context, _ meta.Tx, _ repository.Caller, repo repository.Repository, change repository.UpstreamChange) error {
		if change.Evidence {
			t.Errorf("an npm remote has no setting its documents are checked with, and the hook was told of one")
		}
		calls = append(calls, repo.Name.Key)
		if failNext {
			return errors.New("invalidation store unavailable")
		}
		return nil
	}})
	// No credential at first: the moves of the url, the hosts and the redirect rule below would need it again (Q-REPO-503).
	r.create(t, "npm-hook", fmt.Sprintf(`{"url":%q}`, stub.srv.URL))
	if len(calls) != 0 {
		t.Fatalf("a create called the hook: %v", calls)
	}
	patch := func(p string) {
		t.Helper()
		if _, err := r.svc.Patch(ctx, caller, qr("npm-hook"), repository.MatchAny(), mergePatch(p)); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name, patch string
		want        int
	}{
		{"a description", `{"description":"x"}`, 0},
		{"a timeout", `{"remote":{"connectTimeoutMs":4000}}`, 0},
		{"the cache periods", `{"remote":{"cache":{"metadataTtlSeconds":10}}}`, 0},
		{"the redirect rule", `{"remote":{"forwardAuthOnRedirect":true}}`, 0},
		{"the url", `{"remote":{"url":"https://other.example.com/"}}`, 1},
		{"the extra hosts", `{"remote":{"extraHosts":[{"pattern":"cdn.example.com"}]}}`, 1},
		{"the user name", `{"remote":{"username":"bot"}}`, 1},
		{"the auth mode", `{"remote":{"authMode":"basic"}}`, 1},
		{"the password", `{"remote":{"password":{"value":"t2"}}}`, 1},
	} {
		t.Run("R-REPO-011 R-REPO-045 a change of "+c.name+" calls the invalidation hook "+fmt.Sprint(c.want)+" times", func(t *testing.T) {
			before := len(calls)
			patch(c.patch)
			if got := len(calls) - before; got != c.want {
				t.Fatalf("calls = %d", got)
			}
		})
	}
	t.Run("R-REPO-011 R-REPO-045 an update that changes nothing does not call it", func(t *testing.T) {
		got, _ := r.svc.Get(ctx, qr("npm-hook"))
		body, _ := json.Marshal(got.Document)
		before := len(calls)
		if _, err := r.svc.Replace(ctx, caller, qr("npm-hook"), repository.MatchAny(), body); err != nil {
			t.Fatal(err)
		}
		if len(calls) != before {
			t.Fatal("called")
		}
	})
	t.Run("R-REPO-045 a hook that fails fails the update with it", func(t *testing.T) {
		failNext = true
		defer func() { failNext = false }()
		before, _ := r.svc.Get(ctx, qr("npm-hook"))
		_, err := r.svc.Patch(ctx, caller, qr("npm-hook"), repository.MatchAny(), mergePatch(`{"remote":{"url":"https://third.example.com/","password":{"value":"t3"}}}`))
		if err == nil || !strings.Contains(err.Error(), "invalidation store unavailable") {
			t.Fatalf("the update answered %v, want the hook's failure", err)
		}
		after, _ := r.svc.Get(ctx, qr("npm-hook"))
		if after.Repository.Version != before.Repository.Version {
			t.Fatal("the update was not rolled back")
		}
	})
}

func TestUpstreamTestAgainstThePrivateUpstream(t *testing.T) {
	e := newEnv(t)
	stub := newStubUpstream(t)
	r := e.newRemoteReplica("probe", writeKeyring(t, "2026-10", "2026-10"), stub.srv)
	ctx := context.Background()
	circuit := func() int64 { return e.scalar(`SELECT count(*) FROM remote_upstream_state`) }
	upstreamEpoch := func() int64 { return e.scalar(`SELECT epoch FROM cluster_epoch WHERE area = 'upstream_state'`) }

	t.Run("R-REPO-024 a reachable upstream is reachable, with its certificate", func(t *testing.T) {
		r.create(t, "npm-up", fmt.Sprintf(`{"url":%q}`, stub.srv.URL))
		res := r.test(t, "npm-up")
		if !res.Passed || factOf(res, upstream.StageHTTP, "status") != "200 OK" || factOf(res, outbound.StageTLS, "names") == "" {
			t.Fatalf("result = %+v", res)
		}
	})

	t.Run("R-REPO-024 an unknown host is unreachable with a DNS error and leaves the circuit alone", func(t *testing.T) {
		r.create(t, "npm-nx", `{"url":"https://registry.does-not-exist.invalid/"}`)
		beforeRows, beforeEpoch := circuit(), upstreamEpoch()
		for range 10 { // more than availability.failureThreshold
			if res := r.test(t, "npm-nx"); !strings.HasPrefix(failure(res), "dns ") {
				t.Fatalf("result = %+v", res)
			}
		}
		if circuit() != beforeRows || upstreamEpoch() != beforeEpoch {
			t.Fatal("the upstream test touched the circuit state")
		}
	})

	t.Run("R-REPO-038 R-REPO-024 http://169.254.169.254/ is saved and the test reports egress_denied", func(t *testing.T) {
		r.create(t, "npm-imds", `{"url":"http://169.254.169.254/latest/"}`)
		if res := r.test(t, "npm-imds"); failure(res) != "address "+outbound.ReasonEgressDenied {
			t.Fatalf("result = %+v", res)
		}
		if circuit() != 0 {
			t.Fatal("an egress refusal reached the circuit")
		}
	})

	t.Run("R-REPO-024 the test of an unsaved section validates, probes and stores nothing", func(t *testing.T) {
		e := e.at(t)
		before := e.scalar(`SELECT count(*) FROM repositories`)
		res := ran(t)(r.svc.UpstreamTestUnsaved(ctx, caller, []byte(fmt.Sprintf(`{"format":"npmlike","remote":{"url":%q,"authMode":"bearer","password":{"value":"probe-only"}}}`, stub.srv.URL))))
		if !res.Passed || stub.last(t) != "Bearer probe-only" {
			t.Fatalf("%+v %q", res, stub.last(t))
		}
		if e.scalar(`SELECT count(*) FROM repositories`) != before || e.scalar(`SELECT count(*) FROM repository_secrets WHERE sealed IS NOT NULL AND repo_id NOT IN (SELECT id FROM repositories)`) != 0 {
			t.Fatal("the unsaved test stored something")
		}
		_, err := r.svc.UpstreamTestUnsaved(ctx, caller, []byte(`{"format":"npmlike","remote":{"readTimeoutMs":1}}`))
		wantCode(t, err, 422, errs.CodeValidation)
	})

	t.Run("R-REPO-024 the test of a local repository or a missing one is refused", func(t *testing.T) {
		if _, err := r.svc.Create(ctx, caller, "it", []byte(`{"key":"npm-local","class":"local","format":"npmlike"}`)); err != nil {
			t.Fatal(err)
		}
		_, err := r.svc.UpstreamTest(ctx, qr("npm-local"), "")
		wantCode(t, err, 422, errs.CodeNotApplicable)
		_, err = r.svc.UpstreamTest(ctx, qr("nope"), "")
		wantCode(t, err, 404, errs.CodeRepositoryNotFound)
	})

	t.Run("R-REPO-030 an offline repository is not contacted by the test", func(t *testing.T) {
		r.create(t, "npm-off", fmt.Sprintf(`{"url":%q,"availability":{"mode":"offline"}}`, stub.srv.URL))
		before := len(stub.auths())
		if res := r.test(t, "npm-off"); failure(res) != "address "+upstream.ReasonOffline || len(stub.auths()) != before {
			t.Fatalf("%+v (%d requests)", res, len(stub.auths())-before)
		}
	})
}
