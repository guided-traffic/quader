package terraformstub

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
var LoopbackHosts = []string{
	RegistryLoopbackHost, DefaultReleaseHost, DefaultCodeloadHost, DefaultGitHubHost, DefaultDocsHost, DefaultGitHost, "localhost", "127.0.0.1",
}

// Running is a stub listening on a TLS socket.
type Running struct {
	// URL is the base address of the registry, "https://host:port"; URL + "/" is the upstream URL of a remote repository.
	URL string
	// ReleaseURL, CodeloadURL, GitHubURL, DocsURL and GitURL are the base addresses of the other five hosts.
	ReleaseURL, CodeloadURL, GitHubURL, DocsURL, GitURL string
	// Host is the registry's "host:port": the hostname of a provider address that a remote of this stub serves through its mirror.
	Host string
	// Addr is the listener's address.
	Addr string

	srv   *http.Server
	hosts []string
}

// Start serves the stub over TLS on addr ("127.0.0.1:0" picks a port); the configuration must carry a certificate. On a loopback address
// the registry is registry.localhost on the listener's port and the other hosts are the names of Config; the names are not resolvable,
// so a client connects through DialContext or DialOverride.
func (s *Server) Start(addr string, cfg *tls.Config) (*Running, error) {
	if cfg == nil || (len(cfg.Certificates) == 0 && cfg.GetCertificate == nil) {
		return nil, errors.New("terraformstub: a TLS certificate is required, the stub does not serve plain HTTP")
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
	run.URL, run.ReleaseURL, run.CodeloadURL, run.GitHubURL = url(host), url(s.cfg.ReleaseHost), url(s.cfg.CodeloadHost), url(s.cfg.GitHubHost)
	run.DocsURL, run.GitURL = url(s.cfg.DocsHost), url(s.cfg.GitHost)
	for _, h := range []string{host, s.cfg.ReleaseHost, s.cfg.CodeloadHost, s.cfg.GitHubHost, s.cfg.DocsHost, s.cfg.GitHost} {
		run.hosts = append(run.hosts, net.JoinHostPort(strings.ToLower(h), port))
	}
	return run, nil
}

// DialOverride maps the "host:port" of each of the stub's hosts to the listener's address: the map of quader's seam
// app.Options.DialOverride, so a remote whose URL is the registry connects to the stub with the TLS name, the Host header and every
// host rule of the URL.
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
