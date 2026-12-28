package ollamastub

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// LoopbackHosts are the names a certificate needs for a stub of the default configuration on a loopback address, and the address.
var LoopbackHosts = []string{RegistryLoopbackHost, DefaultR2Host, DefaultAuthHost, DefaultHubHost, DefaultHFCoHost, DefaultCDNHost, "localhost", "127.0.0.1"}

// Running is a stub listening on a TLS socket.
type Running struct {
	// URL is the registry's base address, "https://host:port"; URL + "/" is the upstream URL of a remote repository of the registry.
	URL string
	// HubURL is the Hub's, the upstream URL of a remote of the preset huggingface-gguf's shape; HFCoURL, R2URL, AuthURL and CDNURL
	// are the other hosts'.
	HubURL, HFCoURL, R2URL, AuthURL, CDNURL string
	// Host is the registry's "host:port".
	Host string
	// Addr is the listener's address.
	Addr string

	srv   *http.Server
	hosts []string
}

// Start serves the stub over TLS on addr ("127.0.0.1:0" picks a port); the configuration must carry a certificate. On a loopback address
// the registry is ollama.localhost on the listener's port and the other hosts are the names of Config; the names are not resolvable, so
// a client connects through DialContext or DialOverride.
func (s *Server) Start(addr string, cfg *tls.Config) (*Running, error) {
	if cfg == nil || (len(cfg.Certificates) == 0 && cfg.GetCertificate == nil) {
		return nil, errors.New("ollamastub: a TLS certificate is required, the stub does not serve plain HTTP")
	}
	cfg = cfg.Clone()
	cfg.MinVersion = max(cfg.MinVersion, tls.VersionTLS12)
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", addr)
	if err != nil {
		return nil, err
	}
	srv := &http.Server{Handler: s, TLSConfig: cfg, ReadHeaderTimeout: 10 * time.Second, ErrorLog: slog.NewLogLogger(s.cfg.Logger.Handler(), slog.LevelWarn)}
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	if ip := net.ParseIP(host); (ip != nil && (ip.IsLoopback() || ip.IsUnspecified())) || host == "localhost" {
		host = RegistryLoopbackHost
	}
	run := &Running{Addr: ln.Addr().String(), srv: srv, Host: net.JoinHostPort(host, port)}
	url := func(h string) string { return "https://" + net.JoinHostPort(h, port) }
	run.URL = url(host)
	run.HubURL, run.HFCoURL, run.R2URL, run.AuthURL, run.CDNURL = url(s.cfg.HubHost), url(s.cfg.HFCoHost), url(s.cfg.R2Host), url(s.cfg.AuthHost), url(s.cfg.CDNHost)
	for _, h := range []string{host, s.cfg.HubHost, s.cfg.HFCoHost, s.cfg.R2Host, s.cfg.AuthHost, s.cfg.CDNHost} {
		run.hosts = append(run.hosts, net.JoinHostPort(strings.ToLower(h), port))
	}
	return run, nil
}

// DialOverride maps the "host:port" of each of the stub's hosts to the listener's address: the map of quader's seam
// app.Options.DialOverride, so a remote whose URL is the registry or the Hub connects to the stub with the TLS name, the Host header and
// every host rule of the URL.
func (r *Running) DialOverride() map[string]string {
	out := make(map[string]string, len(r.hosts))
	for _, h := range r.hosts {
		out[h] = r.Addr
	}
	return out
}

// DialContext dials like net.Dialer, except that an address of DialOverride connects to the listener.
func (r *Running) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if to, ok := r.DialOverride()[strings.ToLower(addr)]; ok {
		addr = to
	}
	var d net.Dialer
	return d.DialContext(ctx, network, addr)
}

// Close stops the listener and drops open connections.
func (r *Running) Close() error { return r.srv.Close() }

// Proxy is the stub's CONNECT proxy listening on a plain TCP socket: the HTTPS_PROXY of an Ollama server that reads quader at an
// address that is not public (formats/ollama.md R-OLL-019, Q-OLL-15).
type Proxy struct {
	// URL is the proxy's address, "http://host:port", the value of HTTPS_PROXY.
	URL string
	// Addr is the listener's address.
	Addr string

	srv   *http.Server
	mu    sync.Mutex
	conns map[net.Conn]bool
}

// StartProxy serves the CONNECT proxy on addr ("127.0.0.1:0" picks a port). It tunnels to any host and port, dialled by
// Config.ProxyDial, and answers every other method 405; each CONNECT is counted as KindConnect with its target as the host.
func (s *Server) StartProxy(addr string) (*Proxy, error) {
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", addr)
	if err != nil {
		return nil, err
	}
	p := &Proxy{Addr: ln.Addr().String(), URL: "http://" + ln.Addr().String(), conns: map[net.Conn]bool{}}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.serveConnect(p, w, r) })
	p.srv = &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, ErrorLog: slog.NewLogLogger(s.cfg.Logger.Handler(), slog.LevelWarn)}
	go func() { _ = p.srv.Serve(ln) }()
	return p, nil
}

// Close stops the proxy and cuts its open tunnels.
func (p *Proxy) Close() error {
	err := p.srv.Close()
	p.mu.Lock()
	defer p.mu.Unlock()
	for c := range p.conns {
		_ = c.Close()
	}
	return err
}

func (p *Proxy) track(c net.Conn, open bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if open {
		p.conns[c] = true
	} else {
		delete(p.conns, c)
	}
}

// nopWriter is the writer the counter wraps for a CONNECT: the answer goes to the hijacked connection, and the status is noted on it.
type nopWriter struct{ h http.Header }

func (n nopWriter) Header() http.Header       { return n.h }
func (nopWriter) Write(b []byte) (int, error) { return len(b), nil }
func (nopWriter) WriteHeader(int)             {}
func (s *Server) dialProxy(addr string) (net.Conn, error) {
	if s.cfg.ProxyDial != nil {
		return s.cfg.ProxyDial("tcp", addr)
	}
	d := net.Dialer{Timeout: 10 * time.Second}
	return d.Dial("tcp", addr)
}

func (s *Server) serveConnect(p *Proxy, w http.ResponseWriter, r *http.Request) {
	cw, done := s.counter.Record(nopWriter{h: http.Header{}}, r, KindConnect)
	defer done()
	s.cfg.Logger.Info("connect", "method", r.Method, "target", r.Host)
	if r.Method != http.MethodConnect {
		cw.WriteHeader(http.StatusMethodNotAllowed)
		w.Header().Set("Allow", http.MethodConnect)
		http.Error(w, "the test proxy answers CONNECT only", http.StatusMethodNotAllowed)
		return
	}
	upstream, err := s.dialProxy(r.Host)
	if err != nil {
		cw.WriteHeader(http.StatusBadGateway)
		http.Error(w, "the test proxy could not reach "+r.Host+": "+err.Error(), http.StatusBadGateway)
		return
	}
	client, buf, err := http.NewResponseController(w).Hijack()
	if err != nil {
		_ = upstream.Close()
		cw.WriteHeader(http.StatusInternalServerError)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	cw.WriteHeader(http.StatusOK)
	p.track(client, true)
	p.track(upstream, true)
	defer func() {
		_ = client.Close()
		_ = upstream.Close()
		p.track(client, false)
		p.track(upstream, false)
	}()
	if _, err := client.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\n")); err != nil {
		return
	}
	ended := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(upstream, buf); ended <- struct{}{} }()
	go func() { _, _ = io.Copy(client, upstream); ended <- struct{}{} }()
	<-ended
}
