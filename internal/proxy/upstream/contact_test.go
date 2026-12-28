package upstream

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_11280_TheContactGoesOnlyToTheRegistryThatAsks: a remote on the host of a preset whose provider asks for a contact names the
// installation's to that host and to the preset's catalogue host over https, and to nobody else: not to an extra host, not to a
// redirect's target, not over plain http, not from a remote on another host or of another format. A remote's own User-Agent stays; a
// changed address is the next request's; without one the header is what it always was. Unit tier, one loopback stub for every host,
// milliseconds.
func TestR_REPO_11280_TheContactGoesOnlyToTheRegistryThatAsks(t *testing.T) {
	const (
		registry, search, archives, target = "registry.example.com", "search.example.com", "archives.example.com", "cdn.example.com"
		plain                              = "quader/dev"
		named                              = "quader/dev (mailto=ops@example.test)"
	)
	var mu sync.Mutex
	var seen []string
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Host+" "+r.Header.Get("User-Agent"))
		mu.Unlock()
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "https://"+target+"/file", http.StatusFound)
		}
	})
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	clear := httptest.NewServer(handler)
	t.Cleanup(clear.Close)
	dial := map[string]string{}
	for _, h := range []string{registry, search, archives, target, "other.example.com"} {
		dial[h+":443"], dial[h+":80"] = srv.Listener.Addr().String(), clear.Listener.Addr().String()
	}
	facts := func(id catalog.ID, asks bool) catalog.Entry {
		return catalog.Entry{Facts: catalog.Facts{
			ID: id, Classes: []catalog.Class{catalog.Remote}, Layout: string(id), ProtocolBasePath: "/api/" + string(id) + "/{project}/{key}/",
			PatternSubject: catalog.SubjectPath,
			UpstreamPresets: []catalog.UpstreamPreset{{
				ID: string(id), DisplayName: "Registry", URL: "https://" + registry + "/", Default: true, AsksContact: asks,
				ExtraHosts: []catalog.PresetHost{{Pattern: archives}}, CatalogueHosts: []catalog.PresetHost{{Pattern: search}},
			}},
		}}
	}
	var address atomic.Value
	address.Store("ops@example.test")
	f := newFixture(t, fixtureOpts{
		factory: factoryWith(t, dial, srv), entries: []catalog.Entry{facts("asksfmt", true), facts("silentfmt", false)},
		contact: func() string { return address.Load().(string) },
	})
	id := int64(100)
	remote := func(t *testing.T, format, url string, headers ...repository.Header) *Client {
		t.Helper()
		id++
		s := settings(url, repository.AuthNone)
		s.ExtraHosts, s.Headers = []repository.ExtraHost{{Pattern: archives}}, headers
		r := repo(id, "remote", 1)
		r.Format = format
		cl, err := f.clients.For(t.Context(), r, s)
		if err != nil {
			t.Fatal(err)
		}
		return cl
	}
	asked := func(t *testing.T, cl *Client, urls ...string) []string {
		t.Helper()
		mu.Lock()
		seen = nil
		mu.Unlock()
		for _, u := range urls {
			mustGet(t, cl, u)
		}
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(seen)
	}
	const origin = "https://" + registry + "/"
	for name, c := range map[string]struct {
		format, url string
		headers     []repository.Header
		ask, want   []string
	}{
		"the registry and its catalogue host": {
			format: "asksfmt", url: origin, ask: []string{origin + "p.json", "https://" + search + "/q"},
			want: []string{registry + " " + named, search + " " + named},
		},
		"another path on the registry's host": {
			format: "asksfmt", url: origin + "mirror/", ask: []string{origin + "mirror/p.json"}, want: []string{registry + " " + named},
		},
		"an extra host and a redirect's target": {
			format: "asksfmt", url: origin, ask: []string{"https://" + archives + "/a.zip", origin + "redirect"},
			want: []string{archives + " " + plain, registry + " " + named, target + " " + plain},
		},
		"plain http": {
			format: "asksfmt", url: "http://" + registry + "/", ask: []string{"http://" + registry + "/p.json", "http://" + search + "/q"},
			want: []string{registry + " " + plain, search + " " + plain},
		},
		"the catalogue host over plain http": {
			format: "asksfmt", url: origin, ask: []string{"http://" + search + "/q"}, want: []string{search + " " + plain},
		},
		"the remote's own User-Agent, where custom headers go": {
			format: "asksfmt", url: origin, headers: []repository.Header{{Name: "User-Agent", Value: "acme-build"}},
			ask:  []string{origin + "redirect", "https://" + search + "/q"},
			want: []string{registry + " acme-build", target + " " + plain, search + " " + named},
		},
		"a remote on another host": {
			format: "asksfmt", url: "https://other.example.com/", ask: []string{"https://other.example.com/p.json"},
			want: []string{"other.example.com " + plain},
		},
		"a format whose preset does not ask": {
			format: "silentfmt", url: origin, ask: []string{origin + "p.json"}, want: []string{registry + " " + plain},
		},
	} {
		t.Run("R-REPO-11280 "+name, func(t *testing.T) {
			if got := asked(t, remote(t, c.format, c.url, c.headers...), c.ask...); !slices.Equal(got, c.want) {
				t.Errorf("sent %q, want %q", got, c.want)
			}
		})
	}
	t.Run("R-REPO-11280 the upstream test and the exchange of a format send it too", func(t *testing.T) {
		cl, err := f.clients.ephemeral("unsaved", "asksfmt", settings(origin, repository.AuthNone), nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer cl.Close()
		got := asked(t, cl, origin+"p.json")
		mu.Lock()
		seen = nil
		mu.Unlock()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, origin+"exchange", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := cl.ExchangeHTTP().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		mu.Lock()
		got = append(got, seen...)
		mu.Unlock()
		if want := []string{registry + " " + named, registry + " " + named}; !slices.Equal(got, want) {
			t.Errorf("sent %q, want %q", got, want)
		}
	})
	t.Run("R-REPO-11280 a changed address is the next request's, and none is the header without one", func(t *testing.T) {
		cl := remote(t, "asksfmt", origin)
		got := asked(t, cl, origin)
		address.Store("registry@example.test")
		got = append(got, asked(t, cl, origin)...)
		address.Store("")
		got = append(got, asked(t, cl, origin)...)
		if want := []string{registry + " " + named, registry + " quader/dev (mailto=registry@example.test)", registry + " " + plain}; !slices.Equal(got, want) {
			t.Errorf("sent %q, want %q", got, want)
		}
	})
}
