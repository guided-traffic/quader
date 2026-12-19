package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// listingAdapter asks the upstream for the path as it is and names the page at page, read at the hosts hosts: a page whose body says
// "listed" serves the name, one that says "none" does not, anything else is undetermined.
type listingAdapter struct {
	Adapter
	page  *url.URL
	hosts []string
}

func (listingAdapter) DiscoveryDocument() (string, string, bool) { return "", "", false }

func (listingAdapter) UpstreamRequest(ctx context.Context, b UpstreamBase, path, _ string) (*http.Request, error) {
	return http.NewRequestWithContext(ctx, http.MethodGet, b.URL.String()+path, nil)
}

func (a listingAdapter) ShadowList(context.Context, string) (ListPage, bool) {
	return ListPage{URL: a.page, Accept: "text/html", MaxBody: 64, Hosts: a.hosts}, a.page != nil
}

func (listingAdapter) ReadShadowList(_ string, status int, body []byte) ProbeOutcome {
	switch {
	case status == http.StatusNotFound || (status == http.StatusOK && string(body) == "none"):
		return NotServed
	case status == http.StatusOK && string(body) == "listed":
		return Served
	}
	return Undetermined
}

// probeWorld is a remote whose registry answers the package document with docStatus and records the credential it receives, beside a
// site that answers the list page with pageStatus and pageBody and records each request with its credential.
type probeWorld struct {
	e        *Engine
	rem      Remote
	registry *httptest.Server
	site     *httptest.Server

	mu                    sync.Mutex
	docStatus, pageStatus int
	pageBody              string
	regAuth, siteAuth     []string
}

func newProbeWorld(t *testing.T) *probeWorld {
	t.Helper()
	w := &probeWorld{}
	w.registry = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.regAuth = append(w.regAuth, r.Header.Get("Authorization"))
		rw.WriteHeader(w.docStatus)
	}))
	t.Cleanup(w.registry.Close)
	w.site = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.siteAuth = append(w.siteAuth, r.Header.Get("Authorization"))
		rw.WriteHeader(w.pageStatus)
		_, _ = rw.Write([]byte(w.pageBody))
	}))
	t.Cleanup(w.site.Close)
	s := repository.RemoteSettings{
		Cache: repository.RemoteCache{StoreArtifacts: true},
		URL:   w.registry.URL + "/", ExtraHosts: []repository.ExtraHost{}, AuthMode: repository.AuthBasic, Username: "team",
		Headers: []repository.Header{}, OutboundProxy: repository.OutboundProxy{Mode: repository.ProxyDirect},
		ConnectTimeoutMs: 10000, ReadTimeoutMs: 15000, CacheFillAction: repository.FillRead,
		Availability: repository.Availability{Mode: repository.AvailabilityOnline},
		Limits:       repository.RemoteLimits{MaxConcurrentFetches: 8},
	}
	pcfg := hsProxyConfig(t)
	cfg := config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true, MinVersion: "1.2"}}
	cfg.AddressPolicy.AllowCIDRs = []string{"127.0.0.0/8", "::1/128"}
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	clients, err := upstream.New(upstream.Options{Factory: outbound.New(cfg), Caches: reg, Proxy: pcfg, SafetyTTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	pw := observability.Secret("s3cret")
	cl, err := clients.Ephemeral("models", s, &pw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cl.Close)
	w.e, err = newEngine(Options{
		Runner: nothingStored{}, Items: noItems{}, Caches: reg, Clients: staticClients{cl}, Config: pcfg, Now: time.Now,
		Metrics: prometheus.NewRegistry(), Audit: &hsRecorder{},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.e.cancel)
	w.rem = Remote{
		Repo:     repository.Repository{ID: "9", Name: qname.Repo{Project: "it", Key: "models"}, Class: repository.Remote, Version: 1},
		Settings: s, id: 9,
	}
	return w
}

// TestR_REPO_048_AProbeReadsTheListPageOnlyWhereTheDocumentIsNotServed: where the format names a page that lists a name's versions
// (ADR-758, formats/ollama.md Q-OLL-69), the probe reads it only after the package document answered not served: a document served asks
// no page; a listed name is served, a 404 and a page without the name are not, a 500, a page past its bound and a page on a host the
// remote may not reach are undetermined, the last without a request. The page's host is a mirror host: it never receives the remote's
// credential, which the registry does. Unit tier, two loopback listeners, bodies of at most 65 bytes; about 0.1 s.
func TestR_REPO_048_AProbeReadsTheListPageOnlyWhereTheDocumentIsNotServed(t *testing.T) {
	w := newProbeWorld(t)
	site, _ := url.Parse(w.site.URL + "/library/glm-5.4/tags")
	elsewhere, _ := url.Parse(strings.Replace(w.site.URL, "127.0.0.1", "localhost", 1) + "/library/glm-5.4/tags")
	for _, c := range []struct {
		name                  string
		docStatus, pageStatus int
		pageBody              string
		page                  *url.URL
		want                  ProbeOutcome
		pageAsked             int
	}{
		{"a served document asks no page", http.StatusOK, http.StatusOK, "listed", site, Served, 0},
		{"a page that lists the name serves it", http.StatusNotFound, http.StatusOK, "listed", site, Served, 1},
		{"a page that lists no tag of the name does not", http.StatusNotFound, http.StatusOK, "none", site, NotServed, 1},
		{"a page that answers 404 does not", http.StatusNotFound, http.StatusNotFound, "", site, NotServed, 1},
		{"a page that answers 500 is undetermined", http.StatusNotFound, http.StatusInternalServerError, "", site, Undetermined, 1},
		{"a page past its bound is undetermined", http.StatusNotFound, http.StatusOK, strings.Repeat("x", 65), site, Undetermined, 1},
		{"a page on another host is undetermined and not asked", http.StatusNotFound, http.StatusOK, "listed", elsewhere, Undetermined, 0},
		{"no page leaves the document's answer", http.StatusNotFound, http.StatusOK, "listed", nil, NotServed, 0},
	} {
		t.Run("R-REPO-048 "+c.name, func(t *testing.T) {
			w.mu.Lock()
			w.docStatus, w.pageStatus, w.pageBody, w.regAuth, w.siteAuth = c.docStatus, c.pageStatus, c.pageBody, nil, nil
			w.mu.Unlock()
			a := listingAdapter{page: c.page, hosts: []string{"127.0.0.1"}}
			res, err := w.e.Probe(t.Context(), w.rem, "library/glm-5.4/_tags", a)
			if err != nil || res.Outcome != c.want {
				t.Fatalf("Probe = %+v, %v; want %v", res, err, c.want)
			}
			w.mu.Lock()
			defer w.mu.Unlock()
			if len(w.regAuth) != 1 || !strings.HasPrefix(w.regAuth[0], "Basic ") {
				t.Errorf("the registry was asked %d times with %q; want once with the credential", len(w.regAuth), w.regAuth)
			}
			if len(w.siteAuth) != c.pageAsked {
				t.Errorf("the page was asked %d times, want %d", len(w.siteAuth), c.pageAsked)
			}
			for _, h := range w.siteAuth {
				if h != "" {
					t.Errorf("the page's host received the credential %q", h)
				}
			}
		})
	}
}
