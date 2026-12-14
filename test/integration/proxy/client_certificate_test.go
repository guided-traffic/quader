//go:build integration

package proxy

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/clientcerts"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_034_ARemotePresentsItsClientCertificateAndSendsItsHeaders: an upstream that requires a client certificate of its CA
// answers the remote that names the stored certificate, which the replica's snapshot gives the handshake, and records the remote's
// custom header; a remote without the certificate is refused in the handshake (upstream_tls_failed); the certificate a remote names
// is not deleted (409 certificate_in_use). Integration tier, the area's stack, one in-process TLS upstream; about 3 s, nearly all of it the replica's start, bytes of data.
func TestR_REPO_034_ARemotePresentsItsClientCertificateAndSendsItsHeaders(t *testing.T) {
	e := newEnv(t)
	pool, bundle := testenv.ClientPKI(t, "quader-it-client")
	up := proxytest.NewUpstreamTLS(t, func(c *tls.Config) {
		c.ClientAuth, c.ClientCAs = tls.RequireAndVerifyClientCert, pool
	})
	e.ups = append(e.ups, up)
	up.Set("/pkg/a", proxytest.Route{Type: "application/json", Body: []byte("{}")})
	up.Set("/pkg/b", proxytest.Route{Type: "application/json", Body: []byte("{}")})
	r, store := e.certificateReplica(t, bundle, "127.0.0.1")
	ctx := context.Background()
	admin := audit.Actor{Kind: "user", Name: "admin"}

	mtls := e.remote("mtls", up, func(s *repository.RemoteSettings) {
		name := "partner"
		s.ClientCertificate = &name
		s.Headers = []repository.Header{{Name: "X-Tenant", Value: "team-a"}}
	})
	plain := e.remote("no-certificate", up)

	t.Run("R-REPO-034 R-REPO-036 the remote presents its certificate and sends its header", func(t *testing.T) {
		if s := r.metadata(mtls, "pkg/a"); s.status != 200 {
			t.Fatalf("%d %s", s.status, s.body)
		}
		seen := up.Seen()
		last := seen[len(seen)-1]
		if last.ClientCertificate != "CN=quader-it-client" || last.Header.Get("X-Tenant") != "team-a" {
			t.Fatalf("the upstream saw the certificate %q and X-Tenant %q", last.ClientCertificate, last.Header.Get("X-Tenant"))
		}
	})
	t.Run("R-REPO-034 a remote without the certificate is refused in the handshake", func(t *testing.T) {
		before := len(up.Seen())
		s := r.metadata(plain, "pkg/b")
		if s.status == 200 || !strings.Contains(string(s.body), errs.CodeUpstreamTLSFailed) || len(up.Seen()) != before {
			t.Fatalf("%d %s", s.status, s.body)
		}
	})
	t.Run("R-REPO-034 the certificate a remote names is not deleted", func(t *testing.T) {
		err := store.Delete(ctx, admin, "partner")
		var pe *errs.Error
		if !errors.As(err, &pe) || pe.Code != errs.CodeCertificateInUse {
			t.Fatalf("got %v", err)
		}
		list, err := store.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 1 || !slices.Equal(list[0].Repositories, []string{"it/mtls"}) || list[0].Subject != "CN=quader-it-client" {
			t.Fatalf("list %+v", list)
		}
	})
}

// certificateReplica starts a replica whose factory takes client certificates from the replica's snapshot, and stores bundle as the
// certificate "partner" for hosts, waiting until the snapshot holds it.
func (e *env) certificateReplica(t *testing.T, bundle string, hosts ...string) (*replica, *clientcerts.Store) {
	t.Helper()
	ring := newBearer(t).ring
	var store *clientcerts.Store
	var snap *clientcerts.Snapshot
	r := e.newReplica("a", replicaOpts{outbound: func(r *replica, f *outbound.Factory) {
		store = clientcerts.New(clientcerts.Options{DB: r.db, Ring: ring, Changes: r.changes})
		snap = clientcerts.NewSnapshot(clientcerts.SnapshotOptions{DB: r.db, Ring: ring, Caches: r.caches, Log: quiet})
		if err := snap.Start(context.Background()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = snap.Stop(context.Background()) })
		f.UseCertificates(snap)
	}})
	ctx := context.Background()
	err := r.db.InTx(ctx, func(tx meta.Tx) error {
		_, err := store.CreateTx(ctx, tx, audit.Actor{Kind: "user", Name: "admin"},
			clientcerts.Input{Name: "partner", PEM: observability.Secret(bundle), Hosts: hosts})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := snap.Certificate("partner"); err == nil {
			return r, store
		}
		if time.Now().After(deadline) {
			t.Fatal("the snapshot did not follow the change area")
		}
	}
}

// TestR_REPO_034_ACertificateGoesOnlyToItsHostsAndOnConnectionsOfItsOwn: a remote whose certificate names *.example.com presents it to
// its upstream registry.example.com and withholds it from 127.0.0.1, a redirect target that forwardAuthOnRedirect would otherwise give
// it (Q-REPO-593); a mirror's discovery request to replicate.example.com, an extraHosts entry with sendCredentials that a client
// request reached with the certificate through a redirect, goes on another connection without it (Q-REPO-594, H-3589's end). The
// upstream asks for a certificate and takes none as well, and records each request's connection and certificate. Integration tier, the
// area's stack, one in-process TLS upstream under three names; about 3 s, nearly all of it the replica's start, bytes of data.
func TestR_REPO_034_ACertificateGoesOnlyToItsHostsAndOnConnectionsOfItsOwn(t *testing.T) {
	e := newEnv(t)
	pool, bundle := testenv.ClientPKI(t, "quader-it-client")
	up := proxytest.NewUpstreamTLS(t, func(c *tls.Config) {
		c.ClientAuth, c.ClientCAs = tls.VerifyClientCertIfGiven, pool
	})
	registry, replicate := up.As("registry.example.com"), up.As("replicate.example.com")
	e.ups = append(e.ups, up)
	type hit struct{ conn, cert string }
	var mu sync.Mutex
	hits := map[string]hit{}
	record := func(w http.ResponseWriter, r *http.Request) {
		cert := ""
		if len(r.TLS.PeerCertificates) > 0 {
			cert = r.TLS.PeerCertificates[0].Subject.String()
		}
		mu.Lock()
		hits[r.Host+r.URL.Path] = hit{conn: r.RemoteAddr, cert: cert}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{}")
	}
	redirect := func(to string) proxytest.Route {
		return proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, to, http.StatusFound) }}
	}
	for _, p := range []string{"/pkg/in", "/blob/out", "/blob/r", "/discovery"} {
		up.Set(p, proxytest.Route{Handler: record})
	}
	up.Set("/pkg/out", redirect(up.URL+"/blob/out"))
	up.Set("/pkg/r", redirect(replicate+"/blob/r"))
	r, _ := e.certificateReplica(t, bundle, "*.example.com")
	rem := e.remote("mtls-hosts", up, func(s *repository.RemoteSettings) {
		name := "partner"
		s.URL, s.ClientCertificate, s.ForwardAuthOnRedirect = registry+"/", &name, true
		s.ExtraHosts = []repository.ExtraHost{{Pattern: "replicate.example.com", SendCredentials: true}}
	})
	_, port, _ := net.SplitHostPort(up.Listener.Addr().String())
	at := func(key string) hit {
		mu.Lock()
		defer mu.Unlock()
		h, ok := hits[key]
		if !ok {
			t.Fatalf("the upstream saw no request for %s: %v", key, hits)
		}
		return h
	}

	t.Run("R-REPO-034 presented to a host among its hosts, withheld from a redirect target outside them", func(t *testing.T) {
		for _, p := range []string{"pkg/in", "pkg/out"} {
			if s := r.metadata(rem, p); s.status != 200 {
				t.Fatalf("%s: %d %s", p, s.status, s.body)
			}
		}
		if h := at("registry.example.com:" + port + "/pkg/in"); h.cert != "CN=quader-it-client" {
			t.Fatalf("registry.example.com saw the certificate %q", h.cert)
		}
		if h := at("127.0.0.1:" + port + "/blob/out"); h.cert != "" {
			t.Fatalf("127.0.0.1 saw the certificate %q", h.cert)
		}
	})
	t.Run("R-REPO-034 a discovery request goes on a connection of its own, without the certificate", func(t *testing.T) {
		if s := r.metadata(rem, "pkg/r"); s.status != 200 {
			t.Fatalf("%d %s", s.status, s.body)
		}
		u, err := url.Parse(replicate + "/discovery")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.engine.Get(context.Background(), proxy.Get{Remote: rem, URL: u, Max: 1024, MirrorHosts: []string{"replicate.example.com"}}); err != nil {
			t.Fatal(err)
		}
		client, discovery := at("replicate.example.com:"+port+"/blob/r"), at("replicate.example.com:"+port+"/discovery")
		if client.cert != "CN=quader-it-client" || discovery.cert != "" || client.conn == discovery.conn {
			t.Fatalf("the client request %+v, the discovery request %+v: want the certificate on the first only, on two connections", client, discovery)
		}
	})
}
