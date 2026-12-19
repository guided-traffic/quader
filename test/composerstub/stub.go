// Package composerstub is a counting test upstream of a Composer 2 repository (formats/composer.md R-COMPOSER-014 to R-COMPOSER-017):
// a repository host that serves a registry's packages.json and each package's two documents, minified as Packagist serves them, and the
// archives on two further hosts as GitHub serves them, an API host that answers each archive's address with a 302 to a files host. Every
// request is counted by host, path and authorization scheme (test/stubkit), so a test asserts what the remote asked. It runs on TLS in the
// test process of the integration areas composerremote and composervirtual, where a client reaches its hosts through DialOverride, and as
// the program cmd/composerstub behind three Services in the e2e set composer (NewE2E, deploy/dev/composerstub.yaml).
//
//	GET https://repo.composer.localhost/<reg>/packages.json            ─▶ metadata-url, and the filter of the malware list when Lists
//	GET https://repo.composer.localhost/<reg>/p2/<name>.json           ─▶ the tagged versions; Fail: the status set for the package
//	GET https://repo.composer.localhost/<reg>/p2/<name>~dev.json       ─▶ the dev- versions
//	GET https://repo.composer.localhost/<reg>/search.json?q=<q>[&page=] ─▶ the names that hold q, two a page with a next, when Search
//	GET https://api.composer.localhost/<reg>/zipball/<name>/<ref>      ─▶ 302 to the files host
//	GET https://files.composer.localhost/<reg>/archive/<name>/<ref>.zip ─▶ the archive; Tampered: its last byte flipped
//
// A version's reference is the SHA-1 of its archive in hexadecimal; its shasum is empty, as GitHub's archives have none, unless Shasum
// is set. The three host names are the defaults of [Config]; ForeignHost is a host a remote names in no extraHosts.
package composerstub

import (
	"context"
	"crypto/sha1" //nolint:gosec // Composer's reference and shasum are SHA-1
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/test/stubkit"
)

// The stub's host names: the repository's, the archives' API host and their files host, as GitHub's two; and a host no remote reaches.
const (
	RepoHost    = "repo.composer.localhost"
	APIHost     = "api.composer.localhost"
	FilesHost   = "files.composer.localhost"
	ForeignHost = "foreign.composer.localhost"
)

// LoopbackHosts are the names a certificate of the stub needs, and the loopback address.
func LoopbackHosts() []string {
	return []string{RepoHost, APIHost, FilesHost, ForeignHost, "127.0.0.1"}
}

// Kinds of the counted requests.
const (
	KindRoot     = "root"
	KindDocument = "document"
	KindZipball  = "zipball"
	KindArchive  = "archive"
	KindSearch   = "search"
)

// searchPerPage is the hits of a page of the stub's search: small, so that a test pages through a few names.
const searchPerPage = 2

// Version is one version of a package with its archive.
type Version struct {
	// Name is the package's name, vendor/package in lower case; Version the version as its entry writes it, dev- for a branch.
	Name, Version string
	Body          []byte
	// Shasum states the SHA-1 of Body as the entry's shasum; Tampered serves bytes that differ from Body in their last byte.
	Shasum, Tampered bool
	// Abandoned is the entry's abandoned, "" for none and "true" for abandoned without a replacement.
	Abandoned string
	// DistHost, when set, is the host of the entry's dist URL in place of the API host.
	DistHost string
}

// Reference is the version's dist reference: the SHA-1 of its archive in hexadecimal.
func (v Version) Reference() string {
	sum := sha1.Sum(v.Body) //nolint:gosec // a commit-shaped reference
	return hex.EncodeToString(sum[:])
}

func (v Version) dev() bool { return strings.HasPrefix(v.Version, "dev-") }

// Registry is how a registry's packages.json names its documents.
type Registry struct {
	// MetadataHost, when set, names the documents absolutely on that host; empty names them host-relative ("/<reg>/p2/%package%.json").
	MetadataHost string
	// Lists announces the malware list with metadata true, and gives each document a filter member.
	Lists bool
	// Search names the registry's search in its packages.json, host-relative as Drupal's.
	Search bool
}

type registry struct {
	cfg  Registry
	pkgs map[string][]Version
	fail map[string]int
}

// Config names the stub's hosts and the port its documents name them with.
type Config struct {
	// RepoHost, APIHost and FilesHost are the host names of the repository, the archives' addresses and their files; empty is RepoHost,
	// APIHost and FilesHost.
	RepoHost, APIHost, FilesHost string
	// Port is the port the documents name the hosts with: empty is the listener's, "443" names none (a Service on 443 in front of the
	// pod's listener).
	Port string
}

// Server is the stub. Its zero value is not usable; call [New] or [NewWith].
type Server struct {
	mu        sync.Mutex
	regs      map[string]*registry
	port      string
	advertise string
	hosts     [3]string // the repository, the archives' addresses and their files
	counts    stubkit.Counter
}

// New creates a stub of the default hosts without registries.
func New() *Server { return NewWith(Config{}) }

// NewWith creates a stub of the configuration without registries.
func NewWith(cfg Config) *Server {
	s := &Server{regs: map[string]*registry{}, advertise: cfg.Port, hosts: [3]string{RepoHost, APIHost, FilesHost}}
	for i, h := range []string{cfg.RepoHost, cfg.APIHost, cfg.FilesHost} {
		if h != "" {
			s.hosts[i] = strings.ToLower(h)
		}
	}
	return s
}

// origin is "https://<host>[:<port>]" of a host as the documents name it: without a port when the configuration says 443.
func (s *Server) origin(host string) string {
	port := s.port
	if s.advertise != "" {
		port = s.advertise
	}
	if port == "443" {
		return "https://" + host
	}
	return "https://" + net.JoinHostPort(host, port)
}

func (s *Server) reg(name string) *registry {
	r := s.regs[name]
	if r == nil {
		r = &registry{pkgs: map[string][]Version{}, fail: map[string]int{}}
		s.regs[name] = r
	}
	return r
}

// SetRegistry sets how a registry's packages.json names its documents.
func (s *Server) SetRegistry(reg string, cfg Registry) {
	s.mu.Lock()
	s.reg(reg).cfg = cfg
	s.mu.Unlock()
}

// SetPackage sets the versions of a package in a registry, the newest first as Packagist lists them; none removes the package, whose
// documents then answer 404.
func (s *Server) SetPackage(reg, name string, vs ...Version) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(vs) == 0 {
		delete(s.reg(reg).pkgs, name)
		return
	}
	s.reg(reg).pkgs[name] = slices.Clone(vs)
}

// Fail makes the package's documents answer the status, a 429 with Retry-After: 120; 0 serves them again.
func (s *Server) Fail(reg, name string, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if status == 0 {
		delete(s.reg(reg).fail, name)
		return
	}
	s.reg(reg).fail[name] = status
}

// Counts is a snapshot of the counted requests; Reset zeroes them.
func (s *Server) Counts() stubkit.Counts { return s.counts.Snapshot() }
func (s *Server) Reset()                 { s.counts.Reset() }

// Running is a stub listening on a TLS socket.
type Running struct {
	// Addr is the listener's address.
	Addr string
	srv  *http.Server
	port string
}

// Start listens on addr with the TLS configuration.
func (s *Server) Start(addr string, cfg *tls.Config) (*Running, error) {
	if cfg == nil || len(cfg.Certificates) == 0 {
		return nil, errors.New("composerstub: a TLS certificate is required")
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
	return &Running{Addr: ln.Addr().String(), srv: srv, port: port}, nil
}

// URL is a registry's repository URL, the one before packages.json: "https://repo.composer.localhost:<port>/<reg>/".
func (r *Running) URL(reg string) string { return "https://" + r.HostPort(RepoHost) + "/" + reg + "/" }

// DialOverride maps each of the stub's "host:port" to the listener: app.Options.DialOverride of a replica.
func (r *Running) DialOverride() map[string]string {
	out := map[string]string{}
	for _, h := range []string{RepoHost, APIHost, FilesHost, ForeignHost} {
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
	case rest == "packages.json" && host == s.hosts[0]:
		kind = KindRoot
	case strings.HasPrefix(rest, "p2/") && strings.HasSuffix(rest, ".json"):
		kind = KindDocument
	case rest == "search.json" && host == s.hosts[0]:
		kind = KindSearch
	case strings.HasPrefix(rest, "zipball/"):
		kind = KindZipball
	case strings.HasPrefix(rest, "archive/") && host == s.hosts[2]:
		kind = KindArchive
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
	switch kind {
	case KindRoot:
		s.root(w, reg, g)
	case KindDocument:
		s.document(w, r, reg, g, strings.TrimSuffix(strings.TrimPrefix(rest, "p2/"), ".json"))
	case KindSearch:
		s.search(w, r, reg, g)
	case KindZipball:
		s.zipball(w, r, reg, g, strings.TrimPrefix(rest, "zipball/"))
	default:
		s.archive(w, r, g, strings.TrimSuffix(strings.TrimPrefix(rest, "archive/"), ".zip"))
	}
}

func (s *Server) root(w http.ResponseWriter, reg string, g *registry) {
	metadata := "/" + reg + "/p2/%package%.json"
	if g.cfg.MetadataHost != "" {
		metadata = s.origin(g.cfg.MetadataHost) + metadata
	}
	doc := map[string]any{"packages": []any{}, "metadata-url": metadata, "notify-batch": s.origin(s.hosts[0]) + "/downloads/"}
	if g.cfg.Search {
		doc["search"] = "/" + reg + "/search.json?q=%query%&type=%type%"
	}
	if g.cfg.Lists {
		doc["filter"] = map[string]any{
			"metadata": true, "lists": map[string]any{"malware": map[string]any{"enabled": true}},
			"summary-url": s.origin(s.hosts[0]) + "/" + reg + "/lists/summary.json",
		}
	}
	b, _ := json.Marshal(doc)
	write(w, "application/json", b)
}

// document answers a package's tagged or dev versions' document, minified: the first entry whole, each later one with the members that
// differ from the one before.
func (s *Server) document(w http.ResponseWriter, r *http.Request, reg string, g *registry, base string) {
	name, dev := strings.CutSuffix(base, "~dev")
	if st := g.fail[name]; st != 0 {
		if st == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "120")
		}
		http.Error(w, http.StatusText(st), st)
		return
	}
	vs, ok := g.pkgs[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	var entries []map[string]any
	var prev map[string]any
	for _, v := range vs {
		if v.dev() != dev {
			continue
		}
		e := s.entry(reg, v)
		entries = append(entries, minified(prev, e))
		prev = e
	}
	if entries == nil {
		entries = []map[string]any{}
	}
	doc := map[string]any{"minified": "composer/2.0", "packages": map[string]any{name: entries}}
	if g.cfg.Lists {
		doc["filter"] = map[string]any{"malware": []any{map[string]any{"package": name, "constraint": "<0.0.1", "reason": "the stub's mark"}}}
	}
	b, _ := json.Marshal(doc)
	w.Header().Set("Cache-Control", "max-age=900")
	write(w, "application/json", b)
}

// entry is a version's entry as Packagist writes it: its dist on the API host, its source, and the members Quader keeps.
func (s *Server) entry(reg string, v Version) map[string]any {
	host := s.hosts[1]
	if v.DistHost != "" {
		host = v.DistHost
	}
	ref := v.Reference()
	shasum := ""
	if v.Shasum {
		shasum = ref
	}
	e := map[string]any{
		"name": v.Name, "version": v.Version, "description": "A package of the stub",
		"dist": map[string]any{
			"type": "zip", "url": s.origin(host) + "/" + reg + "/zipball/" + v.Name + "/" + ref, "reference": ref,
			"shasum": shasum,
		},
		"source":           map[string]any{"type": "git", "url": s.origin(host) + "/" + v.Name + ".git", "reference": ref},
		"notification-url": s.origin(s.hosts[0]) + "/downloads/",
		"require":          map[string]any{"php": ">=8.1"},
		"time":             "2026-12-01T10:00:00+00:00",
	}
	switch v.Abandoned {
	case "":
	case "true":
		e["abandoned"] = true
	default:
		e["abandoned"] = v.Abandoned
	}
	return e
}

// minified is an entry as Composer's minifier writes it after prev: the members that changed, "__unset" for one prev had and e has not.
func minified(prev, e map[string]any) map[string]any {
	if prev == nil {
		return e
	}
	out := map[string]any{}
	for k, v := range e {
		a, _ := json.Marshal(prev[k])
		b, _ := json.Marshal(v)
		if _, had := prev[k]; !had || string(a) != string(b) {
			out[k] = v
		}
	}
	for k := range prev {
		if _, ok := e[k]; !ok {
			out[k] = "__unset"
		}
	}
	return out
}

// search answers a page of the registry's search as Packagist does: the names that hold q, sorted, searchPerPage a page from page 1,
// with the total and the next page's address while there is one; 404 for a registry without Search.
func (s *Server) search(w http.ResponseWriter, r *http.Request, reg string, g *registry) {
	if !g.cfg.Search {
		http.NotFound(w, r)
		return
	}
	q := strings.ToLower(r.URL.Query().Get("q"))
	var hits []string
	for name := range g.pkgs {
		if strings.Contains(name, q) {
			hits = append(hits, name)
		}
	}
	slices.Sort(hits)
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	page = max(page, 1)
	from := min((page-1)*searchPerPage, len(hits))
	to := min(from+searchPerPage, len(hits))
	results := []map[string]any{}
	for _, name := range hits[from:to] {
		results = append(results, map[string]any{"name": name, "description": "A package of the stub", "downloads": 1, "favers": 0})
	}
	doc := map[string]any{"results": results, "total": len(hits)}
	if to < len(hits) {
		doc["next"] = s.origin(s.hosts[0]) + "/" + reg + "/search.json?q=" + url.QueryEscape(q) + "&page=" + strconv.Itoa(page+1)
	}
	b, _ := json.Marshal(doc)
	write(w, "application/json", b)
}

// zipball answers an archive's address on the API host as GitHub does: 302 to the files host.
func (s *Server) zipball(w http.ResponseWriter, r *http.Request, reg string, g *registry, nameRef string) {
	if _, ok := s.find(g, nameRef); !ok {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, s.origin(s.hosts[2])+"/"+reg+"/archive/"+nameRef+".zip", http.StatusFound) //nolint:gosec // G710: the stub's own files host and an archive of its corpus, found above
}

func (s *Server) archive(w http.ResponseWriter, r *http.Request, g *registry, nameRef string) {
	v, ok := s.find(g, nameRef)
	if !ok {
		http.NotFound(w, r)
		return
	}
	body := slices.Clone(v.Body)
	if v.Tampered && len(body) > 0 {
		body[len(body)-1] ^= 0xff
	}
	write(w, "application/zip", body)
}

// find is the version of "<name>/<ref>".
func (s *Server) find(g *registry, nameRef string) (Version, bool) {
	i := strings.LastIndexByte(nameRef, '/')
	if i < 0 {
		return Version{}, false
	}
	for _, v := range g.pkgs[nameRef[:i]] {
		if v.Reference() == nameRef[i+1:] {
			return v, true
		}
	}
	return Version{}, false
}

func write(w http.ResponseWriter, ctype string, b []byte) {
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	_, _ = w.Write(b)
}
