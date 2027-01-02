//go:build integration

package debremote

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/test/debstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// fullStore is the stack's object store behind a proxy that answers every write as a full one does while full is set; reads go through.
type fullStore struct {
	srv  *httptest.Server
	full atomic.Bool
}

func newFullStore(t *testing.T) *fullStore {
	t.Helper()
	target, err := url.Parse(testenv.S3Config(t).Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := os.ReadFile(testenv.CAFile(t))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(ca)
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
	t.Cleanup(tr.CloseIdleConnections)
	pass := &httputil.ReverseProxy{Transport: tr, Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
		r.Out.Host = r.In.Host // the signature covers it
	}}
	s := &fullStore{}
	s.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.full.Load() && (r.Method == http.MethodPut || r.Method == http.MethodPost) {
			w.WriteHeader(http.StatusInsufficientStorage)
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><Error><Code>XMinioStorageFull</Code><Message>full</Message></Error>`))
			return
		}
		pass.ServeHTTP(w, r)
	}))
	t.Cleanup(s.srv.Close)
	return s
}

// env is the environment of a replica of the stack that reaches its object store through s.
func (s *fullStore) env(t *testing.T, st *testenv.Stack) []string {
	t.Helper()
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.srv.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	conns := testenv.ConnectionsJSONAt(t, t.TempDir(), st.ObjectPrefix(), s.srv.URL)
	return []string{"QUADER_STORAGE_CONNECTIONS=" + strings.Replace(conns, testenv.CAFile(t), ca, 1)}
}

// TestR_DEB_019_R_DEB_021_AChangedReleaseAndIndexOnAFullStoreAnswerTheStoredOnes: while the object store is full, the upstream's new
// InRelease and its new index are not stored, and no record describes them. The stored InRelease, which a key of the remote verified, and
// the index it lists keep answering, and the new ones answer once the store takes them. In process against the stub, documents of a few
// KB.
func TestR_DEB_019_R_DEB_021_AChangedReleaseAndIndexOnAFullStoreAnswerTheStoredOnes(t *testing.T) {
	store := newFullStore(t)
	e := newEnvWith(t, envOptions{store: store})
	if err := e.stub.SetMode(debstub.Mode{NoByHash: true}); err != nil {
		t.Fatal(err)
	}
	paths := []string{suitePath + packages + ".gz", suitePath + "InRelease"} // the index first: its request renews no release
	stored := map[string]string{}
	for i := len(paths) - 1; i >= 0; i-- {
		a := e.get(rKeyed, paths[i])
		if a.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", paths[i], a.Status, a.Body)
		}
		stored[paths[i]] = sum(a.Body)
	}
	if _, err := e.stub.NewGeneration("stable"); err != nil {
		t.Fatal(err)
	}
	e.stub.Reset()
	e.expire(rKeyed)
	store.full.Store(true)
	for _, p := range paths {
		if a := e.get(rKeyed, p); a.Status != http.StatusOK || sum(a.Body) != stored[p] {
			t.Errorf("%s on a full store: %d %.300s, want the stored copy", p, a.Status, a.Body)
		}
		if n := e.requests(debstub.ArchiveBase + "/" + p); n == 0 {
			t.Errorf("%s: the upstream was not asked, so nothing was refused", p)
		}
	}
	store.full.Store(false)
	for i := len(paths) - 1; i >= 0; i-- {
		if a := e.get(rKeyed, paths[i]); a.Status != http.StatusOK || sum(a.Body) == stored[paths[i]] {
			t.Errorf("%s once the store takes writes: %d, want the new one", paths[i], a.Status)
		}
	}
}
