package hexstub

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
)

// TestTheStubAnswersAsHexPm: the key lists load from the root keys, and the package verifies through them and through the RSA key, with a
// freshness; names and versions list what the repository holds; a tarball, a documentation, a tarball served in another's place, a dropped
// release and a failing repository; every fault breaks one check. In process, tarballs of a few hundred bytes.
func TestTheStubAnswersAsHexPm(t *testing.T) {
	s, now, lim := New(), time.Now(), registry.DefaultLimits()
	one := hextest.Spec{Name: "acme_tiny", Version: "0.1.0"}
	s.Add("main", Release{Spec: one, Docs: []byte("docs")}, Release{Spec: hextest.Spec{Name: "acme_tiny", Version: "0.2.0"}, Serve: []byte("other")})
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://"+Host+"/main/"+path, nil))
		return w
	}
	root, err := registry.RootKeysOf([]byte(s.Keys.RootKeysPEM()))
	if err != nil {
		t.Fatal(err)
	}
	pub, err := registry.ParseRSAPublicKey(get("public_key").Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	load := func() (*registry.KeyLists, error) {
		return registry.LoadKeyLists(registry.KeyListFiles{Intermediate: get("keys/intermediate").Body.Bytes(), Signing: get("keys/signing").Body.Bytes()}, root, now)
	}
	lists, err := load()
	if err != nil {
		t.Fatal(err)
	}
	// verified is the package's payload, read through both kinds of key and with its freshness.
	verified := func() (*registry.Package, error) {
		w := get("packages/acme_tiny")
		payload, err := lists.Open(w.Body.Bytes(), registry.ResourcePackage, lim, now)
		if err != nil {
			return nil, err
		}
		if _, err := registry.OpenRSA(w.Body.Bytes(), pub, lim); err != nil {
			return nil, err
		}
		if _, err := lists.CheckFreshness(w.Header().Get(registry.FreshnessHeader), registry.PayloadHash(payload), now); err != nil {
			return nil, err
		}
		return registry.DecodePackage(payload, lim)
	}
	if pkg, err := verified(); err != nil || pkg.Name != "acme_tiny" || pkg.Repository != "hexpm" || len(pkg.Releases) != 2 {
		t.Errorf("the package: %+v, %v", pkg, err)
	}
	for _, f := range []Fault{FaultSignature, FaultResource, FaultNoFreshness, FaultExpiredFreshness, FaultOtherFreshness} {
		s.Fault("main", f)
		if _, err := verified(); err == nil {
			t.Errorf("the fault %d breaks no check", f)
		}
	}
	s.Fault("main", FaultName)
	if pkg, err := verified(); err != nil || pkg.Name == "acme_tiny" {
		t.Errorf("the file of another package: %+v, %v", pkg, err)
	}
	s.Fault("main", FaultRepository)
	if pkg, err := verified(); err != nil || pkg.Repository == "hexpm" {
		t.Errorf("the file of another repository: %+v, %v", pkg, err)
	}
	s.Fault("main", FaultKeyList)
	if _, err := load(); err == nil {
		t.Error("the key lists of other root keys load")
	}
	s.Fault("main", FaultNone)
	for path, resource := range map[string]registry.Resource{"names": registry.ResourceNames, "versions": registry.ResourceVersions} {
		if _, err := lists.Open(get(path).Body.Bytes(), resource, lim, now); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
	for path, want := range map[string][]byte{
		"tarballs/acme_tiny-0.1.0.tar": hextest.Build(one), "tarballs/acme_tiny-0.2.0.tar": []byte("other"), "docs/acme_tiny-0.1.0.tar.gz": []byte("docs"),
	} {
		if w := get(path); w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), want) || w.Header().Get("Content-Length") != strconv.Itoa(len(want)) {
			t.Errorf("%s: %d, %d bytes, Content-Length %q", path, w.Code, w.Body.Len(), w.Header().Get("Content-Length"))
		}
	}
	s.Drop("main", "acme_tiny", "0.1.0")
	for _, path := range []string{"tarballs/acme_tiny-0.1.0.tar", "docs/acme_tiny-0.2.0.tar.gz", "packages/absent", "keys/other", "x"} {
		if w := get(path); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", path, w.Code)
		}
	}
	s.Fail("main", http.StatusBadGateway)
	if w := get("names"); w.Code != http.StatusBadGateway {
		t.Errorf("a failing repository: %d", w.Code)
	}
	if c := s.Counts(); c.OfKind(KindTarball, "") != 3 || c.OfKind(KindKeys, "") != 5 {
		t.Errorf("the counts %+v", c.Entries)
	}
}

// TestR_HEX_027_TheE2EStubServesItsPackageAndItsControl: NewE2E serves its package on any host name without a publication time, verified
// through the root keys its control API hands out; the control API refuses a call without the token, replaces the release's Package and
// tarball under the same version and puts the first back; the stub of the integration tests has no control API. In process, tarballs of a
// few hundred bytes.
func TestR_HEX_027_TheE2EStubServesItsPackageAndItsControl(t *testing.T) {
	const token = "control-token"
	s, now, lim := NewE2E(token), time.Now(), registry.DefaultLimits()
	do := func(method, path, auth string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "https://hexstub.ns.svc"+path, nil)
		if auth != "" {
			r.Header.Set("Authorization", "Bearer "+auth)
		}
		s.ServeHTTP(w, r)
		return w
	}
	if w := do(http.MethodGet, "/-/stub/root-keys", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("the control API without the token: %d", w.Code)
	}
	root, err := registry.RootKeysOf(do(http.MethodGet, "/-/stub/root-keys", token).Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	get := func(p string) []byte { return do(http.MethodGet, "/"+E2ERepo+"/"+p, "").Body.Bytes() }
	lists, err := registry.LoadKeyLists(registry.KeyListFiles{Intermediate: get("keys/intermediate"), Signing: get("keys/signing")}, root, now)
	if err != nil {
		t.Fatal(err)
	}
	// served is the release the package lists, verified, and whether the tarball is the bytes of the spec.
	served := func(spec hextest.Spec) {
		t.Helper()
		payload, err := lists.Open(get("packages/"+E2EPackage), registry.ResourcePackage, lim, now)
		if err != nil {
			t.Fatal(err)
		}
		pkg, err := registry.DecodePackage(payload, lim)
		if err != nil {
			t.Fatal(err)
		}
		want := hextest.ReleaseOf(hextest.Build(spec), Published())
		if len(pkg.Releases) != 1 || pkg.Releases[0].Version != E2EVersion || pkg.Releases[0].PublishedAt != nil ||
			!bytes.Equal(pkg.Releases[0].OuterChecksum, want.OuterChecksum) {
			t.Errorf("the package lists %+v, want %s %s with the spec's checksum and no publication time", pkg.Releases, E2EPackage, E2EVersion)
		}
		if !bytes.Equal(get("tarballs/"+E2EPackage+"-"+E2EVersion+".tar"), hextest.Build(spec)) {
			t.Errorf("the tarball is not the spec's (%s)", spec.Note)
		}
	}
	served(E2ESpec())
	if w := do(http.MethodPost, "/-/stub/replace", token); w.Code != http.StatusNoContent {
		t.Fatalf("replace: %d", w.Code)
	}
	served(E2EReplaced())
	if w := do(http.MethodPost, "/-/stub/reset", token); w.Code != http.StatusNoContent {
		t.Fatalf("reset: %d", w.Code)
	}
	served(E2ESpec())
	w := httptest.NewRecorder()
	New().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://"+Host+"/-/stub/root-keys", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("the control API of New: %d, want 404", w.Code)
	}
}
