package apkstub

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

func rsaOf(t *testing.T, text string) *rsa.PublicKey {
	t.Helper()
	b, _ := pem.Decode([]byte(text))
	k, err := x509.ParsePKIXPublicKey(b.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return k.(*rsa.PublicKey)
}

// TestTheStubSignsItsIndexesAndCountsItsRequests: the stub's v2 index verifies with the key it signs with and not with the other,
// lists the main directory's two packages, and every request is counted by kind.
func TestTheStubSignsItsIndexesAndCountsItsRequests(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	resp, err := http.Get(srv.URL + "/" + LatestDir + "/APKINDEX.tar.gz") //nolint:noctx // a test of a local server
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	ix, err := apkindex.Read(bytes.NewReader(s.File(MainDir+"/APKINDEX.tar.gz")), untrusted.DefaultLimits())
	if err != nil || len(ix.Packages) != 2 {
		t.Fatalf("the main index: %v", err)
	}
	if _, err := ix.Verify([]*rsa.PublicKey{rsaOf(t, s.KeyPEM("b"))}); err == nil {
		t.Fatal("the index verifies with the key b")
	}
	if _, err := ix.Verify([]*rsa.PublicKey{rsaOf(t, s.KeyPEM("a"))}); err != nil {
		t.Fatalf("the index does not verify with the key a: %v", err)
	}
	if n := s.Counts().OfKind(KindIndex, http.MethodGet); n != 1 || resp.StatusCode != http.StatusOK {
		t.Fatalf("%d index requests, status %d", n, resp.StatusCode)
	}
}

// TestTheStubsOpenWrtFeedIsSignedWithItsECDSAKey: the feed's packages.adb lists the v3 package handed in and the hashed one, and verifies
// with the key e and not with a.
func TestTheStubsOpenWrtFeedIsSignedWithItsECDSAKey(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	v3, err := os.ReadFile("../../internal/formats/apk/adb/testdata/464xlat-13.apk")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.OpenWrt(v3); err != nil {
		t.Fatal(err)
	}
	ix, err := adb.ReadIndex(bytes.NewReader(s.File(OpenWrtIndex)), untrusted.DefaultLimits())
	if err != nil || len(ix.Packages) != 2 || s.File(OpenWrtSignature) == nil || !bytes.Equal(s.File(OpenWrtDir+"/464xlat-13.apk"), v3) {
		t.Fatalf("the feed: %v", err)
	}
	keyOf := func(name string) crypto.PublicKey {
		b, _ := pem.Decode([]byte(s.KeyPEM(name)))
		k, err := x509.ParsePKIXPublicKey(b.Bytes)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	if _, err := ix.Verify([]crypto.PublicKey{keyOf("a")}); err == nil {
		t.Fatal("the feed verifies with the key a")
	}
	if _, err := ix.Verify([]crypto.PublicKey{keyOf("e")}); err != nil {
		t.Fatalf("the feed does not verify with the key e: %v", err)
	}
}

// TestTheStubServesAlpinesTreeForAnotherArchitecture: NewFor("aarch64") serves the main directory under aarch64, its index lists the
// packages for aarch64 and the package files are there; nothing stands under x86_64.
func TestTheStubServesAlpinesTreeForAnotherArchitecture(t *testing.T) {
	s, err := NewFor("aarch64")
	if err != nil {
		t.Fatal(err)
	}
	ix, err := apkindex.Read(bytes.NewReader(s.File("v3.25/main/aarch64/APKINDEX.tar.gz")), untrusted.DefaultLimits())
	if err != nil || len(ix.Packages) != 2 || ix.Packages[0].Arch != "aarch64" {
		t.Fatalf("the main index for aarch64: %v %+v", err, ix)
	}
	if s.File("v3.25/main/aarch64/libfoo-1.0-r0.apk") == nil || s.File("latest-stable/main/aarch64/Packages.adb") == nil || s.File(MainDir+"/APKINDEX.tar.gz") != nil {
		t.Fatal("the tree is not the one of aarch64 alone")
	}
}
