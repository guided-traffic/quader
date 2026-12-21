package hexstub

import (
	"bytes"
	"net/http"
	"net/http/httptest"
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
		if w := get(path); w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), want) {
			t.Errorf("%s: %d, %d bytes", path, w.Code, w.Body.Len())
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
