// Package helmstub is a counting test upstream of a Helm chart repository (formats/helm.md R-HELM-013): an index host that serves one
// `index.yaml` per directory, as a chart repository behind a web server does, and the archives and provenance files at the addresses
// the index names, relative on the index host or absolute on another host, as a repository that keeps its archives on a CDN does. Every
// request is counted by host, path and authorization scheme (test/stubkit), so a test asserts what the remote asked. It runs on TLS in
// the test process of the integration areas helmremote and helmvirtual, and as a process of its own (cmd/helmstub, the image of
// `make helm-stub-image`) in the e2e set helm (R-HELM-024), there with the host names of its Services, the charts of [Corpus] and the
// control API.
//
//	GET https://charts.localhost/<dir>/index.yaml          ─▶ the index of the directory's charts with its ETag, 304 to its If-None-Match;
//	                                                          Huge: n bytes with their length, unwritten
//	GET https://charts.localhost/<dir>/<name>-<ver>.tgz     ─▶ an archive the index names relative; Throttled: 429 with Retry-After
//	GET https://<Chart.Host>/<dir>/<name>-<ver>.tgz[.prov]  ─▶ an archive (or its .prov) the index names absolute
//	GET https://<any host>/-/stub/counts                    ─▶ the counters, with the control token (control.go); never counted
package helmstub

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/test/stubkit"
)

// The stub's host names.
const (
	IndexHost = "charts.localhost"
	// CDNHost is a second host an index may name archives on: one a remote's extraHosts list.
	CDNHost = "cdn.charts.localhost"
	// OtherHost is a third host: one a remote's extraHosts do not list.
	OtherHost = "elsewhere.localhost"
)

// LoopbackHosts are the names a certificate of the stub needs, and the loopback address.
func LoopbackHosts() []string { return []string{IndexHost, CDNHost, OtherHost, "127.0.0.1"} }

// Kinds of the counted requests.
const (
	KindIndex   = "index"
	KindArchive = "archive"
	KindProv    = "prov"
)

// Chart is one version of a chart in a directory's index.
type Chart struct {
	Name, Version string
	// Description is the entry's description; empty is "A chart of the stub".
	Description string
	Body        []byte
	// Prov is the version's provenance file, served beside the archive; nil for none.
	Prov []byte
	// Host is the host the index names the archive on, by an absolute URL; empty names it relative, on the index host.
	Host string
	// NoDigest leaves the entry's digest out.
	NoDigest bool
	// Tampered serves bytes that differ from Body in their last byte, while the index states Body's digest.
	Tampered bool
	// Unlisted serves the version's files and leaves it out of the index, as an upstream that prunes its index and keeps its files.
	Unlisted bool
	// Throttled answers the archive 429 Too Many Requests with Retry-After, as an upstream over its rate limit.
	Throttled bool
}

// File is the file name of the chart's archive, <name>-<version>.tgz.
func (c Chart) File() string { return c.Name + "-" + c.Version + ".tgz" }

type dir struct {
	charts []Chart
	huge   int64
}

// Config names the hosts of a stub that runs as a process of its own (cmd/helmstub, the e2e set helm). Its zero value is the stub of the
// integration areas: IndexHost and CDNHost on the listener's port, no control API.
type Config struct {
	// IndexHost and CDNHost are the host names of the index and of the archives an index names absolute; empty is IndexHost and CDNHost.
	IndexHost, CDNHost string
	// Port is the port an index names the archives' hosts with: empty is the listener's, "443" names none (a Service on 443 in front of
	// the pod's listener).
	Port string
	// ControlToken is the bearer token of the control API below /-/stub/; empty turns the API off.
	ControlToken string
}

// Server is the stub. Its zero value is not usable; call [New] or [NewWith].
type Server struct {
	mu        sync.Mutex
	dirs      map[string]*dir
	port      string
	counts    stubkit.Counter
	indexHost string
	cdnHost   string
	advertise string
	control   string
}

// New creates a stub of the integration areas without charts.
func New() *Server { return NewWith(Config{}) }

// NewWith creates a stub of the configuration without charts.
func NewWith(cfg Config) *Server {
	s := &Server{dirs: map[string]*dir{}, indexHost: IndexHost, cdnHost: CDNHost, advertise: cfg.Port, control: cfg.ControlToken}
	if cfg.IndexHost != "" {
		s.indexHost = strings.ToLower(cfg.IndexHost)
	}
	if cfg.CDNHost != "" {
		s.cdnHost = strings.ToLower(cfg.CDNHost)
	}
	return s
}

// CDNHost is the host the stub's index names absolute archives on: Config.CDNHost, or CDNHost.
func (s *Server) CDNHost() string { return s.cdnHost }

func (s *Server) dir(name string) *dir {
	d := s.dirs[name]
	if d == nil {
		d = &dir{}
		s.dirs[name] = d
	}
	return d
}

// SetCharts sets the charts of a directory's index, in the order the index lists them.
func (s *Server) SetCharts(dirName string, cs ...Chart) {
	s.mu.Lock()
	s.dir(dirName).charts = append([]Chart(nil), cs...)
	s.mu.Unlock()
}

// Huge makes the directory's index answer n bytes of blanks with their Content-Length, written only as far as the client reads; 0
// serves the charts again.
func (s *Server) Huge(dirName string, n int64) {
	s.mu.Lock()
	s.dir(dirName).huge = n
	s.mu.Unlock()
}

// Counts is a snapshot of the counted requests; Reset zeroes them.
func (s *Server) Counts() stubkit.Counts { return s.counts.Snapshot() }
func (s *Server) Reset()                 { s.counts.Reset() }

// Running is a stub listening on a TLS socket.
type Running struct {
	// Addr is the listener's address.
	Addr  string
	srv   *http.Server
	port  string
	index string
	hosts []string
}

// Start listens on addr with the TLS configuration; a client reaches the stub's hosts through DialOverride.
func (s *Server) Start(addr string, cfg *tls.Config) (*Running, error) {
	if cfg == nil || len(cfg.Certificates) == 0 {
		return nil, errors.New("helmstub: a TLS certificate is required")
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
	if err != nil {
		return nil, err
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	s.mu.Lock()
	s.port = port
	if s.advertise != "" {
		s.port = s.advertise
	}
	s.mu.Unlock()
	srv := &http.Server{Handler: s, TLSConfig: cfg.Clone(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	return &Running{Addr: ln.Addr().String(), srv: srv, port: port, index: s.indexHost, hosts: []string{s.indexHost, s.cdnHost, OtherHost}}, nil
}

// URL is the upstream URL of a remote of a directory: "https://charts.localhost:<port>/<dir>/".
func (r *Running) URL(dirName string) string {
	return "https://" + net.JoinHostPort(r.index, r.port) + "/" + dirName + "/"
}

// DialOverride maps each of the stub's "host:port" to the listener: app.Options.DialOverride of a replica.
func (r *Running) DialOverride() map[string]string {
	out := map[string]string{}
	for _, h := range r.hosts {
		out[net.JoinHostPort(h, r.port)] = r.Addr
	}
	return out
}

// HostPort is a host of the stub with the listener's port, as a remote's extraHosts names it.
func (r *Running) HostPort(host string) string { return net.JoinHostPort(host, r.port) }

// Close stops the listener.
func (r *Running) Close() error { return r.srv.Close() }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host, p := stubkit.HostName(r.Host), r.URL.Path
	if strings.HasPrefix(p, controlPrefix) {
		s.serveControl(w, r)
		return
	}
	kind := "other"
	switch {
	case host == s.indexHost && strings.HasSuffix(p, "/index.yaml"):
		kind = KindIndex
	case strings.HasSuffix(p, ".tgz.prov"):
		kind = KindProv
	case strings.HasSuffix(p, ".tgz"):
		kind = KindArchive
	}
	w, done := s.counts.Record(w, r, kind)
	defer done()
	switch kind {
	case KindIndex:
		s.index(w, r, strings.Trim(strings.TrimSuffix(p, "index.yaml"), "/"))
	case KindArchive, KindProv:
		s.file(w, r, host, p)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) index(w http.ResponseWriter, r *http.Request, dirName string) {
	s.mu.Lock()
	d, ok := s.dirs[dirName]
	var charts []Chart
	var huge int64
	if ok {
		charts, huge = append([]Chart(nil), d.charts...), d.huge
	}
	port := s.port
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/x-yaml")
	if huge > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(huge, 10))
		if r.Method != http.MethodHead {
			_, _ = io.CopyN(w, blanks{}, huge)
		}
		return
	}
	body := Index(dirName, port, charts)
	// The index's validator, as a web server sends one: a conditional request of an unchanged index is answered 304 without a body.
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

// Index is the index.yaml of a directory's charts as `helm repo index` writes it, the archives named relative or on their host with
// the port; the port 443 is not written.
func Index(dirName, port string, charts []Chart) []byte {
	var b strings.Builder
	b.WriteString("apiVersion: v1\nentries:\n")
	prev := ""
	for _, c := range charts {
		if c.Unlisted {
			continue
		}
		if c.Name != prev {
			b.WriteString("  " + c.Name + ":\n")
			prev = c.Name
		}
		desc := c.Description
		if desc == "" {
			desc = "A chart of the stub"
		}
		b.WriteString("  - apiVersion: v2\n    name: " + c.Name + "\n    version: " + c.Version + "\n    description: " + desc + "\n" +
			"    created: \"2026-12-01T10:00:00Z\"\n")
		if !c.NoDigest {
			sum := sha256.Sum256(c.Body)
			b.WriteString("    digest: " + hex.EncodeToString(sum[:]) + "\n")
		}
		u := c.File()
		if c.Host != "" {
			host := c.Host
			if port != "443" {
				host = net.JoinHostPort(host, port)
			}
			u = "https://" + host + "/" + dirName + "/" + c.File()
		}
		b.WriteString("    urls:\n    - " + u + "\n")
	}
	b.WriteString("generated: \"2026-12-01T10:00:00Z\"\n")
	return []byte(b.String())
}

func (s *Server) file(w http.ResponseWriter, r *http.Request, host, p string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for name, d := range s.dirs {
		for _, c := range d.charts {
			ch := c.Host
			if ch == "" {
				ch = s.indexHost
			}
			if ch != host {
				continue
			}
			var body []byte
			switch p {
			case "/" + name + "/" + c.File():
				if c.Throttled {
					w.Header().Set("Retry-After", "30")
					http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
					return
				}
				body = append([]byte(nil), c.Body...)
				if c.Tampered && len(body) > 0 {
					body[len(body)-1] ^= 0xff
				}
				w.Header().Set("Content-Type", "application/gzip")
			case "/" + name + "/" + c.File() + ".prov":
				if c.Prov == nil {
					continue
				}
				body = c.Prov
				w.Header().Set("Content-Type", "application/pgp-signature")
			default:
				continue
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			if r.Method != http.MethodHead {
				_, _ = w.Write(body)
			}
			return
		}
	}
	http.NotFound(w, r)
}

// blanks is an endless reader of spaces: a huge index the stub never holds.
type blanks struct{}

func (blanks) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = ' '
	}
	return len(p), nil
}
