package proxy

import (
	"context"
	"encoding/json"
	"io"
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

// bodyExchanger is a format's exchange of the stored credential at a single-sign-on realm on the upstream's own origin: the
// credential travels in the form body of a POST, as the Ansible hub's refresh-token grant does (hub.go, ExchangeRequest).
type bodyExchanger struct{ realm string }

func (x bodyExchanger) ExchangeRequest(ctx context.Context, _ UpstreamBase, credential string) (*http.Request, string, bool, error) {
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {credential}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, x.realm, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, "", false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req, "body-exchange", true, nil
}

func (bodyExchanger) ReadExchange(_ context.Context, _ int, body []byte) (string, time.Duration, error) {
	var a struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &a); err != nil {
		return "", 0, err
	}
	return "Bearer " + a.AccessToken, time.Minute, nil
}

// TestR_REPO_033_ARealmRequestWithTheCredentialInItsBodyFollowsNoRedirect: the realm request of a credential exchange carries the
// stored refresh token in its form body, which no hop policy can strip and net/http sends again on a 307 or 308. The engine checks that
// the realm may receive the credential and marks the request outbound.WithCredentialInBody, so it follows no redirect: a realm on the
// origin that answers 307 to another host ("localhost", neither the origin 127.0.0.1:<port> nor an extraHosts entry) fails the
// exchange, the other host is never asked, and the upstream is not called without a token. Tier: unit, two loopback listeners, a few
// hundred bytes; about 0.1 s.
func TestR_REPO_033_ARealmRequestWithTheCredentialInItsBodyFollowsNoRedirect(t *testing.T) {
	const credential = "stored-refresh-token-s3cret"
	var (
		mu       sync.Mutex
		atOther  []string
		atOrigin []string
	)
	other := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		atOther = append(atOther, r.Method+" "+r.URL.Path+" "+string(b))
		mu.Unlock()
		_ = json.NewEncoder(rw).Encode(map[string]any{"access_token": "issued-elsewhere"})
	}))
	t.Cleanup(other.Close)
	otherURL := strings.Replace(other.URL, "127.0.0.1", "localhost", 1)
	origin := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		mu.Lock()
		atOrigin = append(atOrigin, r.Method+" "+r.URL.Path)
		mu.Unlock()
		if r.URL.Path == "/sso/token" {
			http.Redirect(rw, r, otherURL+"/collect", http.StatusTemporaryRedirect)
			return
		}
		_, _ = rw.Write([]byte("ok"))
	}))
	t.Cleanup(origin.Close)

	s := repository.RemoteSettings{
		Cache: repository.RemoteCache{StoreArtifacts: true},
		URL:   origin.URL + "/", ExtraHosts: []repository.ExtraHost{}, AuthMode: repository.AuthBearer,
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
	pw := observability.Secret(credential)
	cl, err := clients.Ephemeral("hub", s, &pw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cl.Close)
	realm, _ := url.Parse(origin.URL + "/sso/token")
	if !cl.CredentialHost(realm) {
		t.Fatal("the realm on the upstream's origin is no credential host; the test's premise is wrong")
	}
	if u, _ := url.Parse(otherURL); cl.CredentialHost(u) {
		t.Fatal("the redirect target is a credential host; the test's premise is wrong")
	}
	e, err := newEngine(Options{
		Runner: noRunner{}, Items: noItems{}, Caches: reg, Clients: staticClients{cl}, Config: pcfg, Now: time.Now,
		Metrics: prometheus.NewRegistry(), Audit: &hsRecorder{},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.cancel)
	rem := Remote{
		Repo:     repository.Repository{ID: "9", Name: qname.Repo{Project: "it", Key: "hub"}, Class: repository.Remote, Version: 1},
		Settings: s, id: 9,
	}
	target, _ := url.Parse(origin.URL + "/api/")
	if _, err := e.Get(context.Background(), Get{Remote: rem, URL: target, Exchange: bodyExchanger{realm: realm.String()}}); err == nil {
		t.Fatal("the exchange whose realm redirected succeeded")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(atOther) != 0 {
		t.Fatalf("the redirect target was asked: %v", atOther)
	}
	if len(atOrigin) != 1 || atOrigin[0] != "POST /sso/token" {
		t.Fatalf("the origin saw %v; want the realm request once and no upstream request without a token", atOrigin)
	}
}
