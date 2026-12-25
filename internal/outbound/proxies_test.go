package outbound

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/observability"
)

// fakeProxies is a ProxySource over a map the test changes between requests.
type fakeProxies struct {
	mu       sync.Mutex
	byName   map[string]Proxy
	defaults map[string]string
}

func (f *fakeProxies) Named(name string) (Proxy, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.byName[name]
	return p, ok
}

func (f *fakeProxies) Default(scope string) (Proxy, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.defaults[scope]
	if !ok {
		return Proxy{}, false
	}
	p, ok := f.byName[n]
	return p, ok
}

func (f *fakeProxies) setDefault(scope, name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name == "" {
		delete(f.defaults, scope)
		return
	}
	f.defaults[scope] = name
}

// proxyStub is an HTTP proxy: it answers a request for an absolute http URL itself with its name, and tunnels a CONNECT to the
// target. It counts both and keeps the Proxy-Authorization it was sent.
type proxyStub struct {
	srv     *httptest.Server
	name    string
	plain   atomic.Int32
	tunnels atomic.Int32
	mu      sync.Mutex
	auth    []string
	certs   int // the client certificates its own handshakes received (newTLSProxyStub)
}

func newProxyStub(t *testing.T, name string) *proxyStub { return startProxyStub(t, name, nil) }

// newTLSProxyStub is a proxyStub reached over TLS with the configuration cfg.
func newTLSProxyStub(t *testing.T, name string, cfg *tls.Config) *proxyStub {
	return startProxyStub(t, name, cfg)
}

func startProxyStub(t *testing.T, name string, cfg *tls.Config) *proxyStub {
	t.Helper()
	p := &proxyStub{name: name}
	p.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.auth = append(p.auth, r.Header.Get("Proxy-Authorization"))
		if r.TLS != nil {
			p.certs += len(r.TLS.PeerCertificates)
		}
		p.mu.Unlock()
		if r.Method != http.MethodConnect {
			p.plain.Add(1)
			_, _ = io.WriteString(w, name)
			return
		}
		p.tunnels.Add(1)
		up, err := net.Dial("tcp", r.Host)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		hj, _ := w.(http.Hijacker)
		down, rw, err := hj.Hijack()
		if err != nil {
			_ = up.Close()
			return
		}
		_, _ = io.WriteString(down, "HTTP/1.1 200 Connection established\r\n\r\n")
		go func() { _, _ = io.Copy(up, bufio.NewReader(rw)); _ = up.Close() }()
		_, _ = io.Copy(down, up)
		_ = down.Close()
	}))
	if cfg != nil {
		p.srv.TLS = cfg
		p.srv.StartTLS()
	} else {
		p.srv.Start()
	}
	t.Cleanup(p.srv.Close)
	return p
}

func (p *proxyStub) proxy(t *testing.T, bypass ...string) Proxy {
	t.Helper()
	u, err := url.Parse(p.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return Proxy{Name: p.name, URL: u, Bypass: bypass}
}

// body reads the answer of a GET, which a proxy stub fills with its name.
func body(t *testing.T, c *http.Client, u string) (string, error) {
	t.Helper()
	resp, err := get(t, c, u)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

func TestR_REPO_037_TheProxyIsChosenPerRequestByModeAndPurpose(t *testing.T) {
	corp, sys, partner := newProxyStub(t, "corp"), newProxyStub(t, "sys"), newProxyStub(t, "partner")
	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "direct") }))
	defer direct.Close()
	src := &fakeProxies{
		byName:   map[string]Proxy{"corp": corp.proxy(t), "sys": sys.proxy(t), "partner": partner.proxy(t)},
		defaults: map[string]string{ScopeRepositories: "corp", ScopeSystem: "sys"},
	}
	f := New(allowLoopback())
	f.UseProxies(src)
	remote := f.Client(PurposeRemote)

	for _, c := range []struct {
		name   string
		client *http.Client
		want   string
	}{
		{"a remote in mode default takes the default of repositories", remote, "corp"},
		{"a remote in mode named takes that proxy", f.Client(PurposeRemote, WithNamedProxy("partner")), "partner"},
		{"a remote in mode direct takes none", f.Client(PurposeRemote, WithDirect()), "direct"},
		{"every other purpose takes the default of system", f.Client(PurposeJWKS), "sys"},
		{"the vulnerability sync's purpose takes the default of system", f.Client("vuln_source"), "sys"},
		{"the object store takes neither default", f.Client(PurposeObjectStore), "direct"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := body(t, c.client, direct.URL)
			if err != nil || got != c.want {
				t.Errorf("went through %q (%v), want %q", got, err, c.want)
			}
		})
	}

	t.Run("a changed default reaches a client built before, on its next request", func(t *testing.T) {
		src.setDefault(ScopeRepositories, "partner")
		if got, err := body(t, remote, direct.URL); err != nil || got != "partner" {
			t.Errorf("went through %q (%v), want partner", got, err)
		}
		src.setDefault(ScopeRepositories, "")
		if got, err := body(t, remote, direct.URL); err != nil || got != "direct" {
			t.Errorf("without a default and proxy_from_environment off: went through %q (%v), want direct", got, err)
		}
		src.setDefault(ScopeRepositories, "corp")
	})

	t.Run("a name the source does not hold fails the request, never sends it without the proxy", func(t *testing.T) {
		err := getErr(t, f.Client(PurposeRemote, WithNamedProxy("gone")), direct.URL)
		if !errors.Is(err, ErrUnknownProxy) {
			t.Errorf("err = %v, want ErrUnknownProxy", err)
		}
	})

	t.Run("a factory without a source names no proxy and sends the remote's request directly", func(t *testing.T) {
		if got, err := body(t, New(allowLoopback()).Client(PurposeRemote), direct.URL); err != nil || got != "direct" {
			t.Errorf("went through %q (%v)", got, err)
		}
	})

	t.Run("the note names the proxy a request went through", func(t *testing.T) {
		n := &ProxyNote{}
		req, _ := http.NewRequestWithContext(WithProxyNote(t.Context(), n), http.MethodGet, direct.URL, nil)
		resp, err := remote.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if n.Name() != "corp" {
			t.Errorf("note = %q, want corp", n.Name())
		}
	})
}

func TestR_REPO_037_ABypassHostIsReachedDirectly(t *testing.T) {
	corp := newProxyStub(t, "corp")
	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "direct") }))
	defer direct.Close()
	f := New(allowLoopback())
	f.UseProxies(&fakeProxies{byName: map[string]Proxy{"corp": corp.proxy(t, "127.0.0.*")}, defaults: map[string]string{ScopeRepositories: "corp"}})
	if got, err := body(t, f.Client(PurposeRemote), direct.URL); err != nil || got != "direct" {
		t.Errorf("went through %q (%v), want direct", got, err)
	}
	if got, err := body(t, f.Client(PurposeRemote), "http://127.1.0.1:1/"); err != nil || got != "corp" {
		t.Errorf("a host outside the patterns went through %q (%v), want corp", got, err)
	}
	if !(Proxy{Bypass: []string{"*.Corp.Example"}}).Bypasses("registry.corp.example.") {
		t.Error("a pattern compares in lower case and without the root dot")
	}
}

func TestR_REPO_037_TheProxyCredentialGoesToTheProxyOnly(t *testing.T) {
	var targetSaw atomic.Value
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetSaw.Store(r.Header.Get("Proxy-Authorization") + "|" + r.Header.Get("Authorization"))
		_, _ = io.WriteString(w, "target")
	}))
	defer target.Close()
	corp := newProxyStub(t, "corp")
	p := corp.proxy(t)
	p.Username = "quader"
	p.Password = func() (observability.Secret, error) { return "s3cret", nil }
	cfg := allowLoopback()
	cfg.TLS.CAFiles = []string{writeCert(t, target)}
	f := New(cfg)
	f.UseProxies(&fakeProxies{byName: map[string]Proxy{"corp": p}, defaults: map[string]string{ScopeRepositories: "corp"}})

	got, err := body(t, f.Client(PurposeRemote), target.URL)
	if err != nil || got != "target" {
		t.Fatalf("answer %q (%v)", got, err)
	}
	if corp.tunnels.Load() != 1 {
		t.Errorf("the proxy opened %d tunnels, want 1", corp.tunnels.Load())
	}
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("quader:s3cret"))
	corp.mu.Lock()
	auth := append([]string(nil), corp.auth...)
	corp.mu.Unlock()
	if len(auth) != 1 || auth[0] != want {
		t.Errorf("the proxy was sent %q, want %q", auth, want)
	}
	if s, _ := targetSaw.Load().(string); s != "|" {
		t.Errorf("the target was sent %q, want neither Proxy-Authorization nor Authorization", s)
	}

	t.Run("a password that cannot be read fails the request before the proxy is asked", func(t *testing.T) {
		before := corp.tunnels.Load()
		p.Password = func() (observability.Secret, error) { return "", errors.New("the file is gone") }
		f.UseProxies(&fakeProxies{byName: map[string]Proxy{"corp": p}, defaults: map[string]string{ScopeRepositories: "corp"}})
		if err := getErr(t, f.Client(PurposeRemote), target.URL); err == nil {
			t.Error("the request was sent")
		}
		if corp.tunnels.Load() != before {
			t.Error("the proxy was asked")
		}
	})
}
