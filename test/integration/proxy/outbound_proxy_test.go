//go:build integration

package proxy

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/outboundproxies"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/repository"
)

// tunnelProxy is an HTTP proxy that only tunnels: it counts the CONNECT requests it was asked and keeps their Proxy-Authorization.
type tunnelProxy struct {
	*httptest.Server
	tunnels atomic.Int64
	mu      sync.Mutex
	auth    []string
}

func newTunnelProxy(t *testing.T) *tunnelProxy {
	t.Helper()
	p := &tunnelProxy{}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "tunnels only", http.StatusMethodNotAllowed)
			return
		}
		p.tunnels.Add(1)
		p.mu.Lock()
		p.auth = append(p.auth, r.Header.Get("Proxy-Authorization"))
		p.mu.Unlock()
		target, err := net.DialTimeout("tcp", r.Host, 5*time.Second)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		hj, ok := w.(http.Hijacker)
		if !ok {
			_ = target.Close()
			return
		}
		client, rw, err := hj.Hijack()
		if err != nil {
			_ = target.Close()
			return
		}
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = rw.Flush()
		go func() { _, _ = io.Copy(target, rw); _ = target.Close() }()
		_, _ = io.Copy(client, target)
		_ = client.Close()
	}))
	t.Cleanup(p.Close)
	return p
}

func (p *tunnelProxy) lastAuth() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.auth) == 0 {
		return ""
	}
	return p.auth[len(p.auth)-1]
}

// TestR_REPO_037_ARemoteReachesItsUpstreamThroughTheNamedProxy: the outbound factory of a replica asks the snapshot of the table
// outbound_proxies per request; a remote in default mode goes through the default of the scope repositories with the proxy's
// credential, a remote in named mode through the proxy it names, and a change of the default reaches the replica through the change
// area without a new client; a proxy a remote names is not deleted (409 proxy_in_use) and a scope has one default (409
// proxy_default_taken). Integration tier, the area's stack, two in-process tunnelling proxies; about 2 s, bytes of data.
func TestR_REPO_037_ARemoteReachesItsUpstreamThroughTheNamedProxy(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	for _, p := range []string{"/pkg/a", "/pkg/b", "/pkg/c", "/pkg/d"} {
		up.Set(p, proxytest.Route{Type: "application/json", Body: []byte("{}")})
	}
	corp, partner := newTunnelProxy(t), newTunnelProxy(t)
	ring := newBearer(t).ring
	var store *outboundproxies.Store
	var snap *outboundproxies.Snapshot
	r := e.newReplica("a", replicaOpts{outbound: func(r *replica, f *outbound.Factory) {
		store = outboundproxies.New(outboundproxies.Options{DB: r.db, Ring: ring, Changes: r.changes, Log: quiet})
		snap = outboundproxies.NewSnapshot(outboundproxies.SnapshotOptions{DB: r.db, Ring: ring, Caches: r.caches, Log: quiet})
		if err := snap.Start(context.Background()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = snap.Stop(context.Background()) })
		f.UseProxies(snap)
	}})
	ctx := context.Background()
	admin := audit.Actor{Kind: "user", Name: "admin"}
	// The password is assembled at run time: no literal in the source looks like a credential.
	password := observability.Secret("proxy-" + "pw-" + randHex(3))
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("quader:"+password.Reveal()))
	corpDef, err := store.Create(ctx, admin, outboundproxies.Input{
		Name: "corp", URL: corp.URL, Username: "quader", Password: &outboundproxies.SecretInput{Value: &password},
		Defaults: []string{outbound.ScopeRepositories},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, admin, outboundproxies.Input{Name: "partner", URL: partner.URL}); err != nil {
		t.Fatal(err)
	}
	// await waits until the replica's snapshot shows what the change area announced.
	await := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("the snapshot did not follow: %s", what)
			}
		}
	}
	await("both proxies", func() bool {
		_, ok := snap.Named("partner")
		_, d := snap.Default(outbound.ScopeRepositories)
		return ok && d
	})

	def := e.remote("via-default", up)
	named := e.remote("via-named", up, func(s *repository.RemoteSettings) {
		name := "partner"
		s.OutboundProxy = repository.OutboundProxy{Mode: repository.ProxyNamed, Name: &name}
	})

	t.Run("R-REPO-037 a remote in default mode goes through the default of its scope, with the proxy's credential", func(t *testing.T) {
		if s := r.metadata(def, "pkg/a"); s.status != 200 {
			t.Fatalf("%d %s", s.status, s.body)
		}
		if corp.tunnels.Load() != 1 || partner.tunnels.Load() != 0 || corp.lastAuth() != wantAuth {
			t.Fatalf("corp %d tunnels (credential right: %v), partner %d", corp.tunnels.Load(), corp.lastAuth() == wantAuth, partner.tunnels.Load())
		}
		for _, s := range up.Seen() {
			if s.Authorization != "" {
				t.Fatal("the upstream saw an Authorization header")
			}
		}
	})
	t.Run("R-REPO-037 a remote in named mode goes through the proxy it names", func(t *testing.T) {
		if s := r.metadata(named, "pkg/b"); s.status != 200 {
			t.Fatalf("%d %s", s.status, s.body)
		}
		if partner.tunnels.Load() != 1 || partner.lastAuth() != "" || corp.tunnels.Load() != 1 {
			t.Fatalf("partner %d, corp %d", partner.tunnels.Load(), corp.tunnels.Load())
		}
	})
	t.Run("R-REPO-037 a scope has one default", func(t *testing.T) {
		_, err := store.Create(ctx, admin, outboundproxies.Input{Name: "spare", URL: partner.URL, Defaults: []string{outbound.ScopeRepositories}})
		if e := (*errs.Error)(nil); !errors.As(err, &e) || e.Code != errs.CodeProxyDefaultTaken {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("R-REPO-037 a proxy a remote names is not deleted", func(t *testing.T) {
		p, err := store.Get(ctx, "partner")
		if err != nil {
			t.Fatal(err)
		}
		err = store.Delete(ctx, admin, "partner", p.Revision)
		if e := (*errs.Error)(nil); !errors.As(err, &e) || e.Code != errs.CodeProxyInUse {
			t.Fatalf("got %v", err)
		}
		if len(p.Repositories) != 1 || p.Repositories[0] != "it/via-named" {
			t.Fatalf("repositories %v", p.Repositories)
		}
	})
	t.Run("R-REPO-037 a changed default reaches the replica's existing client", func(t *testing.T) {
		none := []string{}
		if _, err := store.Update(ctx, admin, "corp", corpDef.Revision, outboundproxies.Patch{Defaults: &none}); err != nil {
			t.Fatal(err)
		}
		await("no default", func() bool { _, d := snap.Default(outbound.ScopeRepositories); return !d })
		if s := r.metadata(def, "pkg/c"); s.status != 200 {
			t.Fatalf("%d %s", s.status, s.body)
		}
		if corp.tunnels.Load() != 1 || up.Count("GET", "/pkg/c") != 1 {
			t.Fatalf("corp %d tunnels, upstream %d", corp.tunnels.Load(), up.Count("GET", "/pkg/c"))
		}
	})
}
