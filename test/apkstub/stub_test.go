package apkstub

import (
	"bytes"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"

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
