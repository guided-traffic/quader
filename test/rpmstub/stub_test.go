package rpmstub

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// get asks the server for a path with the bearer token (none for ""); it returns the status and the body.
func get(t *testing.T, method, url, token string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, nil) //nolint:noctx // a test of a local server
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, b
}

// TestTheE2EStubServesItsPackageAndItsControl: the e2e stub serves its one root, signed with the key a, and the remote package's bytes;
// its control API refuses a request without the token, hands out the key a, turns the signature off and resets the counters.
func TestTheE2EStubServesItsPackageAndItsControl(t *testing.T) {
	const token = "control-token"
	s, err := NewE2E(token)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	top := srv.URL + "/" + E2ERoot

	for _, p := range []string{"/repodata/repomd.xml", "/repodata/repomd.xml.asc"} {
		if code, _ := get(t, http.MethodGet, top+p, ""); code != http.StatusOK {
			t.Fatalf("%s: %d", p, code)
		}
	}
	code, b := get(t, http.MethodGet, top+"/Packages/"+E2EFile(E2ERemote), "")
	if code != http.StatusOK || !bytes.Equal(b, E2EPackage(E2ERemote)) || len(b) == 0 {
		t.Fatalf("the remote package: %d, %d bytes", code, len(b))
	}
	if n := s.Counts().OfKind(KindPackage, http.MethodGet); n != 1 {
		t.Fatalf("%d package GETs counted, want 1", n)
	}

	if code, _ := get(t, http.MethodGet, srv.URL+"/-/stub/counts", ""); code != http.StatusUnauthorized {
		t.Fatalf("the control API without the token: %d", code)
	}
	if code, b := get(t, http.MethodGet, srv.URL+"/-/stub/key?name=a", token); code != http.StatusOK || string(b) != s.KeyArmored("a") {
		t.Fatalf("the key a: %d", code)
	}
	if code, _ := get(t, http.MethodPost, srv.URL+"/-/stub/sign?key=", token); code != http.StatusNoContent {
		t.Fatalf("sign with none: %d", code)
	}
	if code, _ := get(t, http.MethodGet, top+"/repodata/repomd.xml.asc", ""); code != http.StatusNotFound {
		t.Fatalf("repomd.xml.asc of an unsigned root: %d", code)
	}
	if code, _ := get(t, http.MethodPost, srv.URL+"/-/stub/reset", token); code != http.StatusNoContent || s.Counts().OfKind(KindPackage, http.MethodGet) != 0 {
		t.Fatalf("reset: %d", code)
	}
}

// TestTheIntegrationStubHasNoControl: the stub of the integration tests answers 404 below /-/stub/.
func TestTheIntegrationStubHasNoControl(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	if code, _ := get(t, http.MethodGet, srv.URL+"/-/stub/counts", "x"); code != http.StatusNotFound {
		t.Fatalf("the control API of New: %d", code)
	}
}
