// Package pubstub is a counting test upstream of a hosted pub repository (formats/pub.md R-PUB-014 to R-PUB-017): a repository host
// that answers each package's listing of version 2 of the repository specification as pub.dev does, with an ETag, max-age=120 and a 304
// to a conditional request, and the first page of pub.dev's search, and a second host that serves the archives the listings name, as a
// pub server that keeps its archives in object storage does. Every request is counted by host, path and authorization scheme
// (test/stubkit), and the Accept of every listing's request is kept, so a test asserts what the remote asked. It runs on TLS in the
// test process of the integration areas pubremote and pubvirtual, where a client reaches its hosts through DialOverride, and as the program
// cmd/pubstub behind one Service in the e2e set pub (NewE2E, deploy/dev/pubstub.yaml).
//
//	GET https://repo.pub.localhost/<reg>/api/packages/<name>          ─▶ the listing, an ETag, max-age=120, 304 on If-None-Match;
//	                                                                     404 application/xml for an unknown package, as pub.dev's store
//	GET https://repo.pub.localhost/<reg>/api/search?q=<text>          ─▶ pub.dev's first page of a search: the names that hold the text,
//	                                                                     ten at most, and next where there are more
//	GET https://archives.pub.localhost/<reg>/archives/<name>-<v>.tar.gz ─▶ the archive; Tampered: its last byte flipped
//
// A version's archive_sha256 is the SHA-256 of its archive, unless NoSHA leaves it out (the member is optional in the specification).
// The repository's and the archives' host are the defaults of [Config]; ForeignHost is a host a remote names in no extraHosts.
package pubstub

import (
	"context"
	"crypto/sha256"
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

// The stub's host names: the repository's, the archives' and a host no remote reaches.
const (
	RepoHost    = "repo.pub.localhost"
	ArchiveHost = "archives.pub.localhost"
	ForeignHost = "foreign.pub.localhost"
)

// LoopbackHosts are the names a certificate of the stub needs, and the loopback address.
func LoopbackHosts() []string { return []string{RepoHost, ArchiveHost, ForeignHost, "127.0.0.1"} }

// Kinds of the counted requests.
const (
	KindListing = "listing"
	KindArchive = "archive"
	KindSearch  = "search"
)

// searchPage is the number of names a page of the search names, as pub.dev's.
const searchPage = 10

// MediaAPI is the media type of version 2 of the repository specification, the listing's Content-Type and the Accept a client sends.
const MediaAPI = "application/vnd.pub.v2+json"

// AdvisoriesUpdated is the time every listing of the stub names as its advisories' time; a remote serves its own in its place.
const AdvisoriesUpdated = "2026-12-01T10:00:00.000Z"

// QuadersAdvisoriesTime reports whether updated, the advisoriesUpdated of an answer of Quader's asked for after since, is the start of the
// hour of that answer, UTC (formats/pub.md R-PUB-020); the hour may have turned between the two.
func QuadersAdvisoriesTime(updated string, since time.Time) bool {
	at, err := time.Parse(time.RFC3339, updated)
	return err == nil && at.Equal(at.UTC().Truncate(time.Hour)) && !at.Before(since.UTC().Truncate(time.Hour)) && !at.After(time.Now())
}

// Version is one version of a package with its archive.
type Version struct {
	Version string
	Body    []byte
	// Pubspec is the pubspec as JSON; empty is one of the package's name, the version and a Dart SDK constraint.
	Pubspec json.RawMessage
	// Retracted marks the version retracted; NoSHA leaves archive_sha256 out; Tampered serves bytes that differ from Body in their last
	// byte; Dropped leaves the version out of the listing and serves its archive still.
	Retracted, NoSHA, Tampered, Dropped bool
	// Host, when set, is the host of the version's archive_url in place of the archives' host.
	Host string
}

// Package is a package of a registry: its versions, the oldest first as pub.dev lists them, and its discontinuation.
type Package struct {
	Name         string
	Versions     []Version
	Discontinued bool
	ReplacedBy   string
}

// Config names the stub's hosts and the port its listings name them with.
type Config struct {
	// RepoHost and ArchiveHost are the host names of the repository and of its archives, the same one for a repository that keeps its
	// archives on its own origin as pub.dev does; empty is RepoHost and ArchiveHost.
	RepoHost, ArchiveHost string
	// Port is the port the listings name the archives' host with: empty is the listener's, "443" names none (a Service on 443 in front of
	// the pod's listener).
	Port string
}

// Server is the stub. Its zero value is not usable; call [New] or [NewWith].
type Server struct {
	mu        sync.Mutex
	regs      map[string]map[string]Package
	port      string
	advertise string
	repo      string
	archives  string
	counts    stubkit.Counter
	accepts   []string
	before    map[string]func()
}

// New creates a stub of the default hosts without registries.
func New() *Server { return NewWith(Config{}) }

// NewWith creates a stub of the configuration without registries.
func NewWith(cfg Config) *Server {
	s := &Server{regs: map[string]map[string]Package{}, advertise: cfg.Port, repo: RepoHost, archives: ArchiveHost}
	if cfg.RepoHost != "" {
		s.repo = strings.ToLower(cfg.RepoHost)
	}
	if cfg.ArchiveHost != "" {
		s.archives = strings.ToLower(cfg.ArchiveHost)
	}
	return s
}

// origin is "https://<host>[:<port>]" of a host as the listings name it: without a port when the configuration says 443.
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

// SetPackage sets a package of a registry; DropPackage removes it, whose listing then answers 404.
func (s *Server) SetPackage(reg string, p Package) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.regs[reg] == nil {
		s.regs[reg] = map[string]Package{}
	}
	p.Versions = slices.Clone(p.Versions)
	s.regs[reg][p.Name] = p
}

// DropPackage removes a package of a registry.
func (s *Server) DropPackage(reg, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.regs[reg], name)
}

// BeforeArchive runs f once, when the next request for the version's archive has arrived and before it is answered: what a test changes
// while a remote fetches the archive.
func (s *Server) BeforeArchive(reg, name, version string, f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.before == nil {
		s.before = map[string]func(){}
	}
	s.before[ArchivePath(reg, name, version)] = f
}

// arrived runs what BeforeArchive set for the path, without the stub's lock.
func (s *Server) arrived(path string) {
	s.mu.Lock()
	f := s.before[path]
	delete(s.before, path)
	s.mu.Unlock()
	if f != nil {
		f()
	}
}

// Counts is a snapshot of the counted requests.
func (s *Server) Counts() stubkit.Counts { return s.counts.Snapshot() }

// Reset zeroes the counted requests and the kept Accept headers.
func (s *Server) Reset() {
	s.counts.Reset()
	s.mu.Lock()
	s.accepts = nil
	s.mu.Unlock()
}

// Accepts are the Accept headers of the listings' requests, in their order.
func (s *Server) Accepts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.accepts)
}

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
		return nil, errors.New("pubstub: a TLS certificate is required")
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

// URL is a registry's hosted URL: "https://repo.pub.localhost:<port>/<reg>/".
func (r *Running) URL(reg string) string { return "https://" + r.HostPort(RepoHost) + "/" + reg + "/" }

// DialOverride maps each of the stub's "host:port" to the listener: app.Options.DialOverride of a replica.
func (r *Running) DialOverride() map[string]string {
	out := map[string]string{}
	for _, h := range []string{RepoHost, ArchiveHost, ForeignHost} {
		out[r.HostPort(h)] = r.Addr
	}
	return out
}

// HostPort is a host of the stub with the listener's port, as a remote's extraHosts names it.
func (r *Running) HostPort(host string) string { return net.JoinHostPort(host, r.port) }

// Close stops the listener.
func (r *Running) Close() error { return r.srv.Close() }

// ArchivePath is the path of a version's archive on the archive host, below the registry.
func ArchivePath(reg, name, version string) string {
	return "/" + reg + "/archives/" + name + "-" + version + ".tar.gz"
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := stubkit.HostName(r.Host)
	reg, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	kind := "other"
	switch {
	case strings.HasPrefix(rest, "api/packages/") && host == s.repo:
		kind = KindListing
	case strings.HasPrefix(rest, "archives/") && strings.HasSuffix(rest, ".tar.gz"):
		kind = KindArchive
	case rest == "api/search" && host == s.repo:
		kind = KindSearch
	}
	w, done := s.counts.Record(w, r, kind)
	defer done()
	s.arrived(r.URL.Path)
	s.mu.Lock()
	defer s.mu.Unlock()
	pkgs, ok := s.regs[reg]
	switch {
	case kind == KindListing:
		s.accepts = append(s.accepts, r.Header.Get("Accept"))
		s.listing(w, r, reg, pkgs, strings.TrimPrefix(rest, "api/packages/"))
	case kind == KindArchive && ok:
		s.archive(w, r, pkgs, strings.TrimSuffix(strings.TrimPrefix(rest, "archives/"), ".tar.gz"))
	case kind == KindSearch && ok:
		search(w, r, reg, pkgs, r.URL.Query().Get("q"))
	default:
		http.NotFound(w, r)
	}
}

// listing answers a package's listing as pub.dev does: the versions with their archives' addresses and SHA-256, latest, the advisories'
// time; an unknown package is the store's XML 404.
func (s *Server) listing(w http.ResponseWriter, r *http.Request, reg string, pkgs map[string]Package, name string) {
	p, ok := pkgs[name]
	if !ok {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`<?xml version='1.0' encoding='UTF-8'?><Error><Code>NoSuchKey</Code></Error>`))
		return
	}
	var versions []map[string]any
	var latest map[string]any
	for _, v := range p.Versions {
		if v.Dropped {
			continue
		}
		e := s.entry(reg, p.Name, v)
		versions = append(versions, e)
		if !v.Retracted {
			latest = e
		}
	}
	doc := map[string]any{"name": p.Name, "advisoriesUpdated": AdvisoriesUpdated, "versions": versions}
	if latest != nil {
		doc["latest"] = latest
	}
	if p.Discontinued {
		doc["isDiscontinued"] = true
		if p.ReplacedBy != "" {
			doc["replacedBy"] = p.ReplacedBy
		}
	}
	b, _ := json.Marshal(doc)
	sum := sha256.Sum256(b)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "public, max-age=120")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	write(w, MediaAPI, b)
}

// search answers the first page of a search as pub.dev's api/search does: the names of the registry's packages that hold the text, in
// their order, and the address of the next page where there are more. A registry the stub does not hold answers 404.
func search(w http.ResponseWriter, r *http.Request, reg string, pkgs map[string]Package, text string) {
	var found []string
	for name := range pkgs {
		if strings.Contains(name, strings.ToLower(text)) {
			found = append(found, name)
		}
	}
	slices.Sort(found)
	doc := map[string]any{}
	hits := []map[string]string{}
	for _, n := range found[:min(len(found), searchPage)] {
		hits = append(hits, map[string]string{"package": n})
	}
	doc["packages"] = hits
	if len(found) > searchPage {
		doc["next"] = "https://" + r.Host + "/" + reg + "/api/search?q=" + url.QueryEscape(text) + "&page=2"
	}
	b, _ := json.Marshal(doc)
	write(w, `application/json; charset="utf-8"`, b)
}

// entry is a version's object of a listing.
func (s *Server) entry(reg, name string, v Version) map[string]any {
	host := s.archives
	if v.Host != "" {
		host = v.Host
	}
	pubspec := v.Pubspec
	if len(pubspec) == 0 {
		pubspec, _ = json.Marshal(map[string]any{"name": name, "version": v.Version, "environment": map[string]string{"sdk": "^3.5.0"}})
	}
	e := map[string]any{
		"version":     v.Version,
		"archive_url": s.origin(host) + ArchivePath(reg, name, v.Version),
		"pubspec":     pubspec,
		"published":   "2026-12-01T10:00:00.000Z",
	}
	if !v.NoSHA {
		sum := sha256.Sum256(v.Body)
		e["archive_sha256"] = hex.EncodeToString(sum[:])
	}
	if v.Retracted {
		e["retracted"] = true
	}
	return e
}

// archive answers "<name>-<version>" of the registry, on whichever host the request reached.
func (s *Server) archive(w http.ResponseWriter, r *http.Request, pkgs map[string]Package, nameVersion string) {
	for _, p := range pkgs {
		version, ok := strings.CutPrefix(nameVersion, p.Name+"-")
		if !ok {
			continue
		}
		for _, v := range p.Versions {
			if v.Version != version {
				continue
			}
			body := slices.Clone(v.Body)
			if v.Tampered && len(body) > 0 {
				body[len(body)-1] ^= 0xff
			}
			write(w, "application/octet-stream", body)
			return
		}
	}
	http.NotFound(w, r)
}

func write(w http.ResponseWriter, ctype string, b []byte) {
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	_, _ = w.Write(b)
}
