package hfstub

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"
)

// LoopbackHosts are the names a certificate needs for a stub of the default configuration on a loopback address, and the address.
var LoopbackHosts = []string{HubLoopbackHost, DefaultCDNHost, "localhost", "127.0.0.1"}

// Running is a stub listening on a TLS socket.
type Running struct {
	// URL is the Hub's base address, "https://host:port"; URL + "/" is the upstream URL of a remote repository and the value of
	// HF_ENDPOINT for a client that talks to the stub itself.
	URL string
	// CDNURL is the CDN's base address.
	CDNURL string
	// Host is the Hub's "host:port", CDNHost the CDN's.
	Host, CDNHost string
	// Addr is the listener's address.
	Addr string

	srv   *http.Server
	hosts []string
}

// Start serves the stub over TLS on addr ("127.0.0.1:0" picks a port); the configuration must carry a certificate. On a loopback address
// the Hub is hub.localhost on the listener's port and the CDN is Config.CDNHost; the names are not resolvable, so a client connects
// through DialContext or DialOverride.
func (s *Server) Start(addr string, cfg *tls.Config) (*Running, error) {
	if cfg == nil || (len(cfg.Certificates) == 0 && cfg.GetCertificate == nil) {
		return nil, errors.New("hfstub: a TLS certificate is required, the stub does not serve plain HTTP")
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
		host = HubLoopbackHost
	}
	run := &Running{Addr: ln.Addr().String(), srv: srv, Host: net.JoinHostPort(host, port), CDNHost: net.JoinHostPort(s.cfg.CDNHost, port)}
	run.URL, run.CDNURL = "https://"+run.Host, "https://"+run.CDNHost
	run.hosts = []string{strings.ToLower(run.Host), strings.ToLower(run.CDNHost)}
	return run, nil
}

// DialOverride maps the "host:port" of the Hub and of the CDN to the listener's address: the map of quader's seam
// app.Options.DialOverride, so a remote whose URL is the Hub connects to the stub with the TLS name, the Host header and every host
// rule of the URL.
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
