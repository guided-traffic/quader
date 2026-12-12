package registry_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/registry"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
)

// R-OCI-050, R-OCI-003 "Realm": the realm of the challenge is on the authority the request arrived on, host and port: the default
// endpoint's base URL with a port of its own (the dev installation's localhost:<port>), a further endpoint's host and a host bound to a
// repository (the dev installation's oci-mirror.quader.localhost:<port>). Model Runner from v1.2.11 accepts a realm on a private address
// or on localhost only on the registry's own authority (H-3140), so this is what lets it sign in to a Quader inside a network.
func TestR_OCI_050_TheRealmIsOnTheAuthorityTheRequestArrivedOn(t *testing.T) {
	s := config.Server{
		Listen: ":8080", OpsListen: ":8081", BaseURL: "https://localhost:8443", MaxInFlight: 16, ReplicaHeader: "authenticated",
		Endpoints: map[string]config.Endpoint{
			"customers": {
				Listen: ":9443", BaseURL: "https://packages.example.com:9443", Hosts: []string{"models.example.org"},
				HostRoots: map[string]string{"models.example.org": "ai/docker-hub"},
			},
		},
	}
	for _, tc := range []struct{ endpoint, host string }{
		{"default", "localhost:8443"},
		{"customers", "packages.example.com:9443"},
		{"customers", "models.example.org:9443"},
	} {
		h := chainOf(t, s, tc.endpoint)
		r := httptest.NewRequest(http.MethodGet, "/api/npm/ai/models/fixture", nil)
		r.Host, r.RemoteAddr = tc.host, "192.0.2.9:4000"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		challenge := w.Header().Get("WWW-Authenticate")
		_, rest, _ := strings.Cut(challenge, `realm="https://`)
		authority, _, _ := strings.Cut(rest, "/")
		if w.Code != http.StatusUnauthorized || authority != tc.host || !strings.Contains(challenge, `service="`+tc.host+`"`) {
			t.Errorf("%s, Host %s: %d %q", tc.endpoint, tc.host, w.Code, challenge)
		}
	}
}

// chainOf is the request chain of one endpoint of s around the version check, as an anonymous caller without a registry token reaches
// it: its challenge names the realm of the request's base URL.
func chainOf(t *testing.T, s config.Server, name string) http.Handler {
	t.Helper()
	var e *httpserver.Endpoint
	for _, r := range s.ResolveEndpoints() {
		if r.Name == name {
			var err error
			if e, err = httpserver.NewEndpoint(r, s.AdditionalBaseURLs); err != nil {
				t.Fatal(err)
			}
		}
	}
	if e == nil {
		t.Fatalf("no endpoint %s", name)
	}
	version := registry.NewVersion(registry.VersionOptions{WriteError: writeError})
	rt := httpserver.NewEndpointRouter(e)
	// A route of the surface packages that every endpoint serves: the router keeps /v2 for the registry's enforcement point, and the
	// realm depends on the host alone.
	rt.HandleFunc("GET /api/npm/{projectKey}/{repoKey}/{rest...}", func(w http.ResponseWriter, r *http.Request) {
		version.ServeHTTP(w, r.WithContext(caller.WithPrincipal(r.Context(), caller.AnonymousPrincipal())))
	})
	res, err := httpserver.NewResolver(e.TrustedProxies(), e.BaseURL(), nil, httpserver.ForEndpoint(e))
	if err != nil {
		t.Fatal(err)
	}
	return httpserver.Chain{Router: rt, Endpoint: e, Resolver: res, MaxInFlight: e.MaxInFlight(), ReplicaHeader: e.ReplicaHeader(), Replica: "pod-1"}.Handler()
}
