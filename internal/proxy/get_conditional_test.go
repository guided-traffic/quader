package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_CUR_008_ADiscoveryRequestCarriesTheValidatorsOfAKeptDocument: a discovery request with validators (the catalogue's revalidation of
// a document it keeps, remote-curation.md Q-CUR-296) sends If-None-Match and If-Modified-Since, and the upstream's 304 is a result with
// no body for the caller to judge; a request without them sends neither and answers the document with its ETag. One loopback listener, a
// few bytes; about 0.1 s.
func TestR_CUR_008_ADiscoveryRequestCarriesTheValidatorsOfAKeptDocument(t *testing.T) {
	const etag, modified = `"6b25ba06-6ae222"`, "Fri, 18 Dec 2026 22:56:06 GMT"
	var (
		mu   sync.Mutex
		seen [][2]string
	)
	origin := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, [2]string{r.Header.Get("If-None-Match"), r.Header.Get("If-Modified-Since")})
		mu.Unlock()
		rw.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			rw.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = rw.Write([]byte("apiVersion: v1\nentries: {}\n"))
	}))
	t.Cleanup(origin.Close)

	s := repository.RemoteSettings{
		Cache: repository.RemoteCache{StoreArtifacts: true},
		URL:   origin.URL + "/", ExtraHosts: []repository.ExtraHost{}, AuthMode: repository.AuthNone,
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
	cl, err := clients.Ephemeral("charts", s, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cl.Close)
	e, err := newEngine(Options{
		Runner: noRunner{}, Items: noItems{}, Caches: reg, Clients: staticClients{cl}, Config: pcfg, Now: time.Now,
		Metrics: prometheus.NewRegistry(), Audit: &hsRecorder{},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.cancel)
	rem := Remote{
		Repo:     repository.Repository{ID: "9", Name: qname.Repo{Project: "it", Key: "charts"}, Class: repository.Remote, Version: 1},
		Settings: s, id: 9,
	}
	target, _ := url.Parse(origin.URL + "/index.yaml")
	res, err := e.Get(context.Background(), Get{Remote: rem, URL: target})
	if err != nil || res.Status != http.StatusOK || res.Header.Get("ETag") != etag || len(res.Body) == 0 {
		t.Fatalf("the unconditional read: %+v, %v; want 200 with the document and its ETag", res, err)
	}
	res, err = e.Get(context.Background(), Get{Remote: rem, URL: target, IfNoneMatch: etag, IfModifiedSince: modified})
	if err != nil || res.Status != http.StatusNotModified || len(res.Body) != 0 {
		t.Fatalf("the conditional read: %+v, %v; want 304 without a body", res, err)
	}
	// A caller that asks only whether the upstream serves the document gets no body, whatever its size.
	res, err = e.Get(context.Background(), Get{Remote: rem, URL: target, Max: 1, StatusOnly: true})
	if err != nil || res.Status != http.StatusOK || len(res.Body) != 0 {
		t.Fatalf("the read of the status alone: %+v, %v; want 200 without the document", res, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 3 || seen[0] != [2]string{} || seen[1] != [2]string{etag, modified} {
		t.Fatalf("the upstream saw the validators %q; want none, then both", seen)
	}
}
