package stubkit

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestCounterCountsRequestsAndTheirStatus: a request is counted by method, host, path, query and scheme, its status when it is set,
// and a request that ended without an answer under 0.
func TestCounterCountsRequestsAndTheirStatus(t *testing.T) {
	var c Counter
	serve := func(target, auth string, answer func(http.ResponseWriter)) {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
		r.Host = "Registry.localhost:8443"
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		w, done := c.Record(httptest.NewRecorder(), r, "doc")
		answer(w)
		done()
	}
	serve("/a", "Bearer x", func(w http.ResponseWriter) { w.WriteHeader(http.StatusNotFound) })
	serve("/a", "Bearer y", func(w http.ResponseWriter) { _, _ = w.Write([]byte("ok")) })
	serve("/a?q=1", "", func(http.ResponseWriter) {})
	got := c.Snapshot()
	if got.Total() != 3 || got.Requests(http.MethodGet, "/a") != 3 || got.OfKind("doc", http.MethodGet) != 3 {
		t.Fatalf("counts: %+v", got)
	}
	if got.WithAuth("registry.localhost", "Bearer") != 2 || got.WithAuth("registry.localhost", "") != 1 || got.OnHost("REGISTRY.localhost") != 3 {
		t.Fatalf("hosts and schemes: %+v", got)
	}
	statuses := map[string]int{}
	for _, e := range got.Entries {
		for k, v := range e.Statuses {
			statuses[k] += v
		}
	}
	if statuses["404"] != 1 || statuses["200"] != 1 || statuses["0"] != 1 {
		t.Errorf("statuses: %v", statuses)
	}
	c.Reset()
	if c.Snapshot().Total() != 0 {
		t.Error("the reset left requests")
	}
}

// TestNewSelfSignedCertifiesItsHosts: the certificate carries the names and addresses, and a client of the CA trusts it.
func TestNewSelfSignedCertifiesItsHosts(t *testing.T) {
	ss, err := NewSelfSigned("stub", "registry.localhost", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	srv.TLS = ss.ServerConfig()
	srv.StartTLS()
	defer srv.Close()
	c := &http.Client{Transport: &http.Transport{TLSClientConfig: ss.ClientConfig()}}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status %d", resp.StatusCode)
	}
}
