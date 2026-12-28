// Package cargostub is a counting test upstream of a Cargo sparse registry (formats/cargo.md R-CARGO-015): an index host that serves
// a registry's config.json and one index file per crate, the .crate files on a second host as the `dl` of crates.io names them
// (static.crates.io, no markers, so a client appends /{crate}/{version}/download), and the web API's search on a third host. Every
// request is counted by host, path and authorization scheme (test/stubkit), so a test asserts what the remote asked. It runs on TLS in
// the test process of the integration areas cargoremote and cargovirtual, where a client reaches its hosts through DialOverride, and as
// the program cmd/cargostub behind three Services in the e2e set cargo (NewE2E, deploy/dev/cargostub.yaml).
//
//	GET https://index.crates.localhost/<reg>/config.json             ─▶ {"dl","api","auth-required"} of the registry
//	GET https://index.crates.localhost/<reg>/<dir>/<lname>           ─▶ one line per version; Fail: the status set for the crate
//	GET https://static.crates.localhost/<reg>/crates/<name>/<v>/download ─▶ the .crate; Tampered: its last byte flipped
//	GET https://crates.localhost/<reg>/api/v1/crates?q=&per_page=    ─▶ the crates whose name contains q
//	GET https://crates.localhost/<reg>/api/v1/crates/<name>          ─▶ the crate of the name in any spelling of - and _ and any case
//
// The three host names are the defaults of [Config]. A registry with a token answers 401 to every request that does not carry it as
// "Bearer <token>", and says auth-required.
package cargostub

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/test/stubkit"
)

// The stub's host names, as crates.io's three: the index, the files and the web API.
const (
	IndexHost = "index.crates.localhost"
	DLHost    = "static.crates.localhost"
	APIHost   = "crates.localhost"
)

// LoopbackHosts are the names a certificate of the stub needs, and the loopback address.
func LoopbackHosts() []string { return []string{IndexHost, DLHost, APIHost, "127.0.0.1"} }

// Kinds of the counted requests.
const (
	KindConfig = "config"
	KindIndex  = "index"
	KindCrate  = "crate"
	KindSearch = "search"
	KindLookup = "lookup"
)

// Version is one version of a crate in its index file, with the .crate the line's cksum is the SHA-256 of.
type Version struct {
	// Name is the crate's name as published; its lower case names the index file.
	Name, Version string
	Body          []byte
	Yanked        bool
	// Tampered serves bytes that differ from Body in their last byte, while the line states Body's digest.
	Tampered bool
	// Raw, when set, is the version's line as the index file serves it, "\n" included: a line no reader may take for valid.
	Raw []byte
}

type registry struct {
	crates map[string][]Version
	fail   map[string]int
	token  string
}

// Config names the stub's hosts and the port config.json names them with.
type Config struct {
	// IndexHost, DLHost and APIHost are the host names of the index, the files and the web API; empty is IndexHost, DLHost and APIHost.
	IndexHost, DLHost, APIHost string
	// Port is the port config.json names the files' and the web API's hosts with: empty is the listener's, "443" names none (a Service
	// on 443 in front of the pod's listener).
	Port string
}

// Server is the stub. Its zero value is not usable; call [New] or [NewWith].
type Server struct {
	mu        sync.Mutex
	regs      map[string]*registry
	port      string
	advertise string
	hosts     [3]string // the index, the files and the web API
	counts    stubkit.Counter
}

// New creates a stub of the default hosts without registries.
func New() *Server { return NewWith(Config{}) }

// NewWith creates a stub of the configuration without registries.
func NewWith(cfg Config) *Server {
	s := &Server{regs: map[string]*registry{}, advertise: cfg.Port, hosts: [3]string{IndexHost, DLHost, APIHost}}
	for i, h := range []string{cfg.IndexHost, cfg.DLHost, cfg.APIHost} {
		if h != "" {
			s.hosts[i] = strings.ToLower(h)
		}
	}
	return s
}

func (s *Server) reg(name string) *registry {
	r := s.regs[name]
	if r == nil {
		r = &registry{crates: map[string][]Version{}, fail: map[string]int{}}
		s.regs[name] = r
	}
	return r
}

// SetCrate sets the versions of a crate's index file in a registry, in the order the file lists them; none removes the crate.
func (s *Server) SetCrate(reg, name string, vs ...Version) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.reg(reg)
	if len(vs) == 0 {
		delete(r.crates, strings.ToLower(name))
		return
	}
	r.crates[strings.ToLower(name)] = slices.Clone(vs)
}

// Fail makes the crate's index file answer the status; 0 serves it again.
func (s *Server) Fail(reg, name string, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if status == 0 {
		delete(s.reg(reg).fail, strings.ToLower(name))
		return
	}
	s.reg(reg).fail[strings.ToLower(name)] = status
}

// RequireToken makes a registry say auth-required and answer 401 to a request without "Bearer <token>".
func (s *Server) RequireToken(reg, token string) {
	s.mu.Lock()
	s.reg(reg).token = token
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
	hosts [3]string
}

// Start listens on addr with the TLS configuration.
func (s *Server) Start(addr string, cfg *tls.Config) (*Running, error) {
	if cfg == nil || len(cfg.Certificates) == 0 {
		return nil, errors.New("cargostub: a TLS certificate is required")
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
	if err != nil {
		return nil, err
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	s.mu.Lock()
	s.port = port
	s.mu.Unlock()
	srv := &http.Server{Handler: s, TLSConfig: cfg.Clone(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	return &Running{Addr: ln.Addr().String(), srv: srv, port: port, hosts: s.hosts}, nil
}

// URL is the sparse index URL of a registry: "https://index.crates.localhost:<port>/<reg>/".
func (r *Running) URL(reg string) string {
	return "https://" + r.HostPort(r.hosts[0]) + "/" + reg + "/"
}

// DialOverride maps each of the stub's "host:port" to the listener: app.Options.DialOverride of a replica.
func (r *Running) DialOverride() map[string]string {
	out := map[string]string{}
	for _, h := range r.hosts {
		out[r.HostPort(h)] = r.Addr
	}
	return out
}

// HostPort is a host of the stub with the listener's port, as a remote's extraHosts names it.
func (r *Running) HostPort(host string) string { return net.JoinHostPort(host, r.port) }

// Close stops the listener.
func (r *Running) Close() error { return r.srv.Close() }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := stubkit.HostName(r.Host)
	reg, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	kind := "other"
	switch {
	case host == s.hosts[0] && rest == "config.json":
		kind = KindConfig
	case host == s.hosts[0]:
		kind = KindIndex
	case host == s.hosts[1] && strings.HasPrefix(rest, "crates/") && strings.HasSuffix(rest, "/download"):
		kind = KindCrate
	case host == s.hosts[2] && rest == "api/v1/crates":
		kind = KindSearch
	case host == s.hosts[2] && strings.HasPrefix(rest, "api/v1/crates/"):
		kind = KindLookup
	}
	w, done := s.counts.Record(w, r, kind)
	defer done()
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.regs[reg]
	if !ok || kind == "other" {
		http.NotFound(w, r)
		return
	}
	if g.token != "" && r.Header.Get("Authorization") != "Bearer "+g.token {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"errors":[{"detail":"this registry requires a token"}]}`))
		return
	}
	switch kind {
	case KindConfig:
		s.config(w, reg, g)
	case KindIndex:
		s.index(w, r, g, rest)
	case KindCrate:
		s.crate(w, r, g, strings.TrimSuffix(strings.TrimPrefix(rest, "crates/"), "/download"))
	case KindLookup:
		s.lookup(w, r, g, strings.TrimPrefix(rest, "api/v1/crates/"))
	default:
		s.search(w, r, g)
	}
}

func (s *Server) config(w http.ResponseWriter, reg string, g *registry) {
	doc, _ := json.Marshal(map[string]any{
		"dl":  "https://" + s.named(s.hosts[1]) + "/" + reg + "/crates",
		"api": "https://" + s.named(s.hosts[2]) + "/" + reg, "auth-required": g.token != "",
	})
	write(w, "application/json", doc)
}

// named is a host as config.json names it: with the listener's port, the configured one, or none for 443.
func (s *Server) named(host string) string {
	switch s.advertise {
	case "":
		return net.JoinHostPort(host, s.port)
	case "443":
		return host
	}
	return net.JoinHostPort(host, s.advertise)
}

// Dir is the directory of a lower-case name in a sparse index: 1, 2, 3/<first>, or the first two and the next two characters.
func Dir(lname string) string {
	switch len(lname) {
	case 1, 2:
		return strconv.Itoa(len(lname))
	case 3:
		return "3/" + lname[:1]
	}
	return lname[:2] + "/" + lname[2:4]
}

func (s *Server) index(w http.ResponseWriter, r *http.Request, g *registry, rest string) {
	i := strings.LastIndexByte(rest, '/')
	if i < 0 || rest[:i] != Dir(rest[i+1:]) {
		http.NotFound(w, r)
		return
	}
	lname := rest[i+1:]
	if st := g.fail[lname]; st != 0 {
		http.Error(w, http.StatusText(st), st)
		return
	}
	vs, ok := g.crates[lname]
	if !ok {
		http.NotFound(w, r)
		return
	}
	var b []byte
	for _, v := range vs {
		b = append(b, Line(v)...)
	}
	w.Header().Set("Cache-Control", "public,max-age=600")
	write(w, "text/plain", b)
}

// Line is a version's line of its index file: name, vers, deps, cksum, features and yanked, as crates.io writes them; Raw when set.
func Line(v Version) []byte {
	if v.Raw != nil {
		return v.Raw
	}
	sum := sha256.Sum256(v.Body)
	b, _ := json.Marshal(map[string]any{
		"name": v.Name, "vers": v.Version, "deps": []any{}, "cksum": hex.EncodeToString(sum[:]), "features": map[string]any{},
		"yanked": v.Yanked,
	})
	return append(b, '\n')
}

func (s *Server) crate(w http.ResponseWriter, r *http.Request, g *registry, nameVersion string) {
	name, version, ok := strings.Cut(nameVersion, "/")
	if ok {
		for _, v := range g.crates[strings.ToLower(name)] {
			if v.Name != name || v.Version != version {
				continue
			}
			body := slices.Clone(v.Body)
			if v.Tampered && len(body) > 0 {
				body[len(body)-1] ^= 0xff
			}
			write(w, "application/gzip", body)
			return
		}
	}
	http.NotFound(w, r)
}

// lookup answers a crate by its name as crates.io's web API does: every spelling of - and _ and every case names the crate, whose own
// spelling the answer holds.
func (s *Server) lookup(w http.ResponseWriter, r *http.Request, g *registry, name string) {
	fold := func(n string) string { return strings.ReplaceAll(strings.ToLower(n), "-", "_") }
	for lname, vs := range g.crates {
		if fold(lname) == fold(name) && len(vs) > 0 {
			doc, _ := json.Marshal(map[string]any{"crate": map[string]any{"id": vs[0].Name, "name": vs[0].Name}, "versions": []any{}})
			write(w, "application/json", doc)
			return
		}
	}
	http.NotFound(w, r)
}

func (s *Server) search(w http.ResponseWriter, r *http.Request, g *registry) {
	q := strings.ToLower(r.URL.Query().Get("q"))
	type hit struct {
		Name        string `json:"name"`
		MaxVersion  string `json:"max_version"`
		Description string `json:"description"`
	}
	hits := []hit{}
	for lname, vs := range g.crates {
		if strings.Contains(lname, q) && len(vs) > 0 {
			last := vs[len(vs)-1]
			hits = append(hits, hit{Name: last.Name, MaxVersion: last.Version, Description: "A crate of the stub"})
		}
	}
	slices.SortFunc(hits, func(a, b hit) int { return strings.Compare(a.Name, b.Name) })
	total := len(hits)
	if n, err := strconv.Atoi(r.URL.Query().Get("per_page")); err == nil && n >= 0 && n < len(hits) {
		hits = hits[:n]
	}
	doc, _ := json.Marshal(map[string]any{"crates": hits, "meta": map[string]any{"total": total}})
	write(w, "application/json", doc)
}

func write(w http.ResponseWriter, ctype string, b []byte) {
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	_, _ = w.Write(b)
}
