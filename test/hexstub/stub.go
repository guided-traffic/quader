// Package hexstub is a counting test upstream of a Hex remote (formats/hex.md R-HEX-016, R-HEX-017, R-HEX-027): a host that serves Hex
// repositories as hex.pm's repository host does, over the releases a test adds, signed with keys made for the test
// (internal/formats/hex/hextest). Every request is counted by its kind, path and status (test/stubkit), so a test asserts what the remote
// asked. It runs on TLS in the test process of the integration area hexremote, which reaches it through DialOverride.
//
//	GET https://hex.localhost/<repo>/names, versions               ─▶ every package, signed
//	GET https://hex.localhost/<repo>/packages/<name>               ─▶ the Package of its releases, signed by the signing key and the RSA key,
//	                                                                 with its x-hex-freshness header
//	GET https://hex.localhost/<repo>/keys/intermediate, signing    ─▶ the key lists
//	GET https://hex.localhost/<repo>/public_key                    ─▶ the RSA key
//	GET https://hex.localhost/<repo>/tarballs/<name>-<v>.tar       ─▶ the tarball
//	GET https://hex.localhost/<repo>/docs/<name>-<v>.tar.gz        ─▶ the documentation of a release that has one
//	what the repository does not hold                              ─▶ 404 text/plain, as hex.pm answers it
//	Fault, Fail                                                    ─▶ names and a package with one check broken; a status for every request
//	/-/stub/ of NewE2E                                             ─▶ the control API of the e2e set (control.go)
package hexstub

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/test/stubkit"
)

// Host is the stub's host name.
const Host = "hex.localhost"

// LoopbackHosts are the names the stub's certificate holds.
func LoopbackHosts() []string { return []string{Host, "127.0.0.1"} }

// Kinds of the counted requests.
const (
	KindKeys     = "keys"
	KindRegistry = "registry"
	KindPackage  = "package"
	KindTarball  = "tarball"
	KindDocs     = "docs"
)

// Fault is one check broken in the names and the packages of a repository.
type Fault int

// The faults: a file signed by other keys, one signed as another resource, no freshness header, an expired one, one of another file, the
// file of another package, one that names another repository, and the key list of other root keys.
const (
	FaultNone Fault = iota
	FaultSignature
	FaultResource
	FaultNoFreshness
	FaultExpiredFreshness
	FaultOtherFreshness
	FaultName
	FaultRepository
	FaultKeyList
)

// Release is a release a repository holds.
type Release struct {
	hextest.Spec
	// Serve is the tarball served in place of the spec's, which the Package goes on describing; nil serves the spec's.
	Serve []byte
	// Docs is the documentation; nil has none.
	Docs []byte
	// Retired is the release's retirement; nil for none.
	Retired *registry.RetirementStatus
	// Undated leaves the release's publication time out of the Package, which the field allows.
	Undated bool
}

// repository is what one upstream holds.
type repository struct {
	releases []Release
	fault    Fault
	fail     int
}

// Server is the stub. Its zero value is not usable; call [New].
type Server struct {
	// Keys sign every repository; other signs what FaultSignature and FaultKeyList serve.
	Keys  *hextest.Signer
	other *hextest.Signer
	// control is the bearer token of the control API below /-/stub/ (NewE2E, control.go); empty turns it off.
	control string
	mu      sync.Mutex
	repos   map[string]*repository
	counts  stubkit.Counter
}

// New creates a stub without repositories.
func New() *Server {
	return &Server{Keys: hextest.NewSigner(), other: hextest.NewSigner(), repos: map[string]*repository{}}
}

func (s *Server) change(repo string, fn func(r *repository)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.repos[repo] == nil {
		s.repos[repo] = &repository{}
	}
	fn(s.repos[repo])
}

// Add adds releases to a repository, each in place of one of its name and version.
func (s *Server) Add(repo string, rs ...Release) {
	s.change(repo, func(g *repository) {
		for _, r := range rs {
			g.drop(r.Name, r.Version)
			g.releases = append(g.releases, r)
		}
	})
}

// Drop removes a release, or every release of a name for the version "".
func (s *Server) Drop(repo, name, version string) {
	s.change(repo, func(g *repository) { g.drop(name, version) })
}

func (g *repository) drop(name, version string) {
	g.releases = slices.DeleteFunc(g.releases, func(r Release) bool { return r.Name == name && (version == "" || r.Version == version) })
}

// Fault breaks one check of a repository's files; FaultNone mends it.
func (s *Server) Fault(repo string, f Fault) { s.change(repo, func(g *repository) { g.fault = f }) }

// Fail has every request of a repository answer with the status; 0 ends it.
func (s *Server) Fail(repo string, status int) {
	s.change(repo, func(g *repository) { g.fail = status })
}

// Counts is a snapshot of the counted requests.
func (s *Server) Counts() stubkit.Counts { return s.counts.Snapshot() }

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
		return nil, errors.New("hexstub: a TLS certificate is required")
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
	if err != nil {
		return nil, err
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	srv := &http.Server{Handler: s, TLSConfig: cfg.Clone(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	return &Running{Addr: ln.Addr().String(), srv: srv, port: port}, nil
}

// URL is a repository's URL: "https://hex.localhost:<port>/<repo>/".
func (r *Running) URL(repo string) string {
	return "https://" + net.JoinHostPort(Host, r.port) + "/" + repo + "/"
}

// DialOverride maps the host's "host:port" to the listener: app.Options.DialOverride of a replica.
func (r *Running) DialOverride() map[string]string {
	return map[string]string{net.JoinHostPort(Host, r.port): r.Addr}
}

// Close stops the listener.
func (r *Running) Close() error { return r.srv.Close() }

// Published is when every release was published.
func Published() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC) }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, controlPrefix) {
		s.serveControl(w, r)
		return
	}
	repo, path, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	kind := KindRegistry
	dir, file, _ := strings.Cut(path, "/")
	switch dir {
	case "keys":
		kind = KindKeys
	case "packages":
		kind = KindPackage
	case "tarballs":
		kind = KindTarball
	case "docs":
		kind = KindDocs
	}
	w, done := s.counts.Record(w, r, kind)
	defer done()
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.repos[repo]
	switch {
	case g == nil || r.Method != http.MethodGet && r.Method != http.MethodHead:
		notFound(w)
	case g.fail != 0:
		w.WriteHeader(g.fail)
	case kind == KindKeys:
		s.keyList(w, g, file)
	case kind == KindPackage:
		s.pkg(w, g, file)
	case kind == KindTarball, kind == KindDocs:
		g.file(w, kind, file)
	case path == "public_key":
		write(w, "text/plain", []byte(s.Keys.PublicKeyPEM()))
	case path == "names":
		names := registry.Names{Repository: "hexpm"}
		if g.fault == FaultRepository {
			names.Repository = "acme"
		}
		for _, n := range g.names() {
			names.Packages = append(names.Packages, registry.NamesPackage{Name: n, UpdatedAt: &registry.Timestamp{Seconds: Published().Unix()}})
		}
		s.signed(w, g.fault, registry.ResourceNames, names.Marshal())
	case path == "versions":
		versions := registry.Versions{Repository: "hexpm"}
		for _, n := range g.names() {
			p := registry.VersionsPackage{Name: n}
			for _, r := range g.releases {
				if r.Name == n {
					p.Versions = append(p.Versions, r.Version)
				}
			}
			versions.Packages = append(versions.Packages, p)
		}
		s.signed(w, FaultNone, registry.ResourceVersions, versions.Marshal())
	default:
		notFound(w)
	}
}

// names are the packages a repository holds, sorted.
func (g *repository) names() []string {
	var out []string
	for _, r := range g.releases {
		if !slices.Contains(out, r.Name) {
			out = append(out, r.Name)
		}
	}
	slices.Sort(out)
	return out
}

// keyList serves the key lists: the versions hex.pm's stand at in shape, valid well within what a client accepts. They are signed anew for
// every request, as ECDSA signatures differ: the payload is what a client compares.
func (s *Server) keyList(w http.ResponseWriter, g *repository, file string) {
	keys := s.Keys
	if g.fault == FaultKeyList {
		keys = s.other
	}
	day := time.Now().UTC().Truncate(24 * time.Hour)
	switch file {
	case "intermediate":
		write(w, "binary/octet-stream", keys.IntermediateList(4, day.Add(300*24*time.Hour)))
	case "signing":
		write(w, "binary/octet-stream", keys.SigningList(7, day.Add(30*24*time.Hour)))
	default:
		notFound(w)
	}
}

// pkg serves the Package of a name with the repository's fault.
func (s *Server) pkg(w http.ResponseWriter, g *repository, name string) {
	msg := registry.Package{Name: name, Repository: "hexpm"}
	for _, r := range g.releases {
		if r.Name == name {
			rel := hextest.ReleaseOf(hextest.Build(r.Spec), Published())
			rel.Retired = r.Retired
			if r.Undated {
				rel.PublishedAt = nil
			}
			msg.Releases = append(msg.Releases, rel)
		}
	}
	if len(msg.Releases) == 0 {
		notFound(w)
		return
	}
	switch g.fault {
	case FaultName:
		msg.Name = "another"
	case FaultRepository:
		msg.Repository = "acme"
	}
	s.signed(w, g.fault, registry.ResourcePackage, msg.Marshal())
}

// signed serves a registry file and its freshness with the fault.
func (s *Server) signed(w http.ResponseWriter, fault Fault, resource registry.Resource, payload []byte) {
	keys := s.Keys
	switch fault {
	case FaultSignature:
		keys = s.other
	case FaultResource:
		resource = registry.ResourceVersions
	}
	of, expires := payload, time.Now().Add(time.Hour)
	switch fault {
	case FaultExpiredFreshness:
		expires = time.Now().Add(-time.Hour)
	case FaultOtherFreshness:
		of = []byte("another file")
	}
	if fault != FaultNoFreshness {
		w.Header().Set(registry.FreshnessHeader, s.Keys.FreshnessOf(of, expires))
	}
	write(w, "binary/octet-stream", keys.File(resource, payload))
}

// file serves a release's tarball or its documentation.
func (g *repository) file(w http.ResponseWriter, kind, file string) {
	for _, r := range g.releases {
		id := r.Name + "-" + r.Version
		switch {
		case kind == KindTarball && file == id+".tar":
			body := r.Serve
			if body == nil {
				body = hextest.Build(r.Spec)
			}
			writeFile(w, body)
			return
		case kind == KindDocs && file == id+".tar.gz" && r.Docs != nil:
			writeFile(w, r.Docs)
			return
		}
	}
	notFound(w)
}

// writeFile answers a package's file, a tarball or its documentation, with its length.
func writeFile(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	write(w, "application/octet-stream", body)
}

// write answers a file as hex.pm's store does: an ETag beside it.
func write(w http.ResponseWriter, contentType string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("ETag", `"stub"`)
	_, _ = w.Write(body)
}

func notFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte("not found"))
}
