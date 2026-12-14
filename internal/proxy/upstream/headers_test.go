package upstream

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_036_CustomHeadersGoWhereTheCredentialGoes: a remote's custom headers, a fixed value and a sensitive one opened from its
// sealed row, are sent on every request to the upstream, also with authMode none; a redirect to another origin carries none of
// them; a sensitive header whose row is missing fails the client with upstream_secret_unavailable instead of sending without it.
func TestR_REPO_036_CustomHeadersGoWhereTheCredentialGoes(t *testing.T) {
	type got struct{ path, tenant, key string }
	var mu sync.Mutex
	var seenAt []got
	record := func(r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		seenAt = append(seenAt, got{r.URL.Path, r.Header.Get("X-Tenant"), r.Header.Get("X-Api-Key")})
	}
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { record(r) }))
	t.Cleanup(other.Close)
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, other.URL+"/tarball", http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, "{}")
	}))
	t.Cleanup(origin.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{origin, other}})
	field := repository.HeaderField("X-Api-Key")
	sealed, err := repository.SealSecret(f.ring, 61, field, observability.Secret("k-123"))
	if err != nil {
		t.Fatal(err)
	}
	f.store.set(61, repository.StoredSecret{Field: field, Sealed: sealed})
	s := settings(origin.URL+"/", repository.AuthNone)
	s.Headers = []repository.Header{
		{Name: "X-Tenant", Value: "team-a"},
		{Name: "X-Api-Key", Sensitive: true, Secret: &repository.SecretField{Set: true}},
	}
	cl, err := f.clients.For(t.Context(), repo(61, "npm-headers", 1), s)
	if err != nil {
		t.Fatal(err)
	}
	mustGet(t, cl, origin.URL+"/-/ping")
	mustGet(t, cl, origin.URL+"/redirect")
	mu.Lock()
	want := []got{{"/-/ping", "team-a", "k-123"}, {"/redirect", "team-a", "k-123"}, {"/tarball", "", ""}}
	if len(seenAt) != len(want) {
		t.Fatalf("requests %+v", seenAt)
	}
	for i := range want {
		if seenAt[i] != want[i] {
			t.Errorf("request %d: %+v, want %+v", i, seenAt[i], want[i])
		}
	}
	mu.Unlock()

	f.store.set(62)
	if _, err := f.clients.For(t.Context(), repo(62, "npm-headers-lost", 1), s); err == nil {
		t.Fatal("a sensitive header without its row built a client")
	} else if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamSecretUnavailable {
		t.Fatalf("err = %v", err)
	}
}
