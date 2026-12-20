// Package conanstub is a counting test upstream of a Conan remote (formats/conan.md R-CONAN-017 to R-CONAN-019): a host that answers
// Conan's server API v2 as ConanCenter does, over the revisions a test adds. Every request is counted by its kind, path and status
// (test/stubkit), so a test asserts what the remote asked. It runs on TLS in the test process of the integration area conanremote, where a
// client reaches its host through DialOverride.
//
//	GET https://center.conan.localhost/<reg>/v2/conans/<ref>/latest, /revisions, …/files, …/search ─▶ ConanCenter's JSON, times with +0000
//	GET https://center.conan.localhost/<reg>/v2/conans/search?q=<pattern>                          ─▶ the references, name/version@_/_
//	GET https://center.conan.localhost/<reg>/v2/conans/<ref>/revisions/<rrev>/files/<file>         ─▶ the file with X-Checksum-Sha256
//	what the registry does not hold                                                               ─▶ 404 with ConanCenter's JSON
//	Fail                                                                                           ─▶ its status for every request
package conanstub

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	conanrefs "github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/test/stubkit"
)

// Host is the stub's host name.
const Host = "center.conan.localhost"

// Kinds of the counted requests.
const (
	KindDocument = "document"
	KindFile     = "file"
	KindSearch   = "search"
)

// Revision is a recipe or a package revision with its time as ConanCenter writes it (2026-12-01T10:00:00.250+0000).
type Revision struct {
	conantest.Revision
	Time string
}

// registry is what one upstream holds: its revisions, newest first as their lists name them, the SHA-256 it states for a file in place of
// the right one, and the status every request of it answers with, 0 for none.
type registry struct {
	revisions []Revision
	stated    map[string]string
	fail      int
}

// Server is the stub. Its zero value is not usable; call [New].
type Server struct {
	mu     sync.Mutex
	regs   map[string]*registry
	counts stubkit.Counter
}

// New creates a stub without registries.
func New() *Server { return &Server{regs: map[string]*registry{}} }

// change runs fn on a registry, which is made when there is none.
func (s *Server) change(reg string, fn func(r *registry)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.regs[reg] == nil {
		s.regs[reg] = &registry{stated: map[string]string{}}
	}
	fn(s.regs[reg])
}

// Add adds revisions to a registry, each as the newest of its list, or replaces the one at its path.
func (s *Server) Add(reg string, rs ...Revision) {
	s.change(reg, func(g *registry) {
		for _, r := range rs {
			g.drop(r.Dir())
			g.revisions = slices.Insert(g.revisions, 0, r)
		}
	})
}

// Drop removes a revision, with a recipe revision its binaries.
func (s *Server) Drop(reg string, r conantest.Revision) {
	s.change(reg, func(g *registry) { g.drop(r.Dir()) })
}

func (g *registry) drop(dir string) {
	g.revisions = slices.DeleteFunc(g.revisions, func(r Revision) bool { return r.Dir() == dir || strings.HasPrefix(r.Dir(), dir+"/") })
}

// State has the answer with a file, by its path below the registry, state another SHA-256 than the file's.
func (s *Server) State(reg, file, sha256 string) {
	s.change(reg, func(g *registry) { g.stated[file] = sha256 })
}

// Fail has every request of a registry answer with the status; 0 ends it.
func (s *Server) Fail(reg string, status int) { s.change(reg, func(g *registry) { g.fail = status }) }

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
		return nil, errors.New("conanstub: a TLS certificate is required")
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

// URL is a registry's remote URL: "https://center.conan.localhost:<port>/<reg>/".
func (r *Running) URL(reg string) string {
	return "https://" + net.JoinHostPort(Host, r.port) + "/" + reg + "/"
}

// DialOverride maps the stub's "host:port" to the listener: app.Options.DialOverride of a replica.
func (r *Running) DialOverride() map[string]string {
	return map[string]string{net.JoinHostPort(Host, r.port): r.Addr}
}

// Close stops the listener.
func (r *Running) Close() error { return r.srv.Close() }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reg, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	kind := KindDocument
	switch {
	case rest == "v2/conans/search":
		kind = KindSearch
	case strings.Contains(rest, "/files/"):
		kind = KindFile
	}
	w, done := s.counts.Record(w, r, kind)
	defer done()
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.regs[reg]
	switch {
	case g == nil || r.Method != http.MethodGet:
		notFound(w)
	case g.fail != 0:
		w.WriteHeader(g.fail)
	case kind == KindSearch:
		g.search(w, r.URL.Query().Get("q"))
	case kind == KindFile:
		g.file(w, rest)
	default:
		g.document(w, rest)
	}
}

// search answers the references whose name/version matches the pattern, each once, read as Quader reads the client's pattern
// (refs.CompilePattern): its * also spans the slash, so the q=* of `conan search "*"` matches every reference.
func (g *registry) search(w http.ResponseWriter, pattern string) {
	match := conanrefs.CompilePattern(pattern, false)
	var found []string
	for _, r := range g.revisions {
		ref := r.Ref.String()
		if match.Match(r.Ref) && !slices.Contains(found, ref) {
			found = append(found, ref)
		}
	}
	writeJSON(w, "private", conantest.ResultsJSON(found...))
}

// file answers a file of a revision with the SHA-256 the registry states of it.
func (g *registry) file(w http.ResponseWriter, p string) {
	for _, r := range g.revisions {
		name, ok := strings.CutPrefix(p, r.Dir()+"/files/")
		// A file the revision holds, an empty one too (a header-only library's conaninfo.txt).
		if !ok || !slices.ContainsFunc(r.Files, func(f conantest.File) bool { return f.Name == name }) {
			continue
		}
		data := r.File(name).Data
		sum := sha256.Sum256(data)
		stated := hex.EncodeToString(sum[:])
		if other, ok := g.stated[p]; ok {
			stated = other
		}
		w.Header().Set("X-Checksum-Sha256", stated)
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
		return
	}
	notFound(w)
}

// document answers latest, revisions, files and the binary searches.
func (g *registry) document(w http.ResponseWriter, p string) {
	dir, seg := path.Split(p)
	dir = strings.TrimSuffix(dir, "/")
	var named []conantest.Dated
	var binaries []conantest.Revision
	for _, r := range g.revisions {
		// The revision's directory without /revisions/<r> is what latest and revisions are asked of.
		list := path.Dir(path.Dir(r.Dir()))
		switch {
		case seg == "files" && r.Dir() == dir:
			writeJSON(w, "max-age=3600", conantest.FilesJSON(r.Revision))
			return
		case list == dir:
			named = append(named, conantest.Dated{Revision: map[bool]string{true: r.RRev, false: r.PRev}[r.PkgID == ""], Time: r.Time})
		case seg == "search" && r.PkgID != "" && strings.HasPrefix(r.Dir(), dir+"/"):
			binaries = append(binaries, r.Revision)
		}
	}
	held := slices.ContainsFunc(g.revisions, func(r Revision) bool { return r.PkgID == "" && (r.Dir() == dir || strings.HasPrefix(r.Dir(), dir+"/")) })
	switch {
	case seg == "latest" && len(named) > 0:
		writeJSON(w, "public,max-age=300", conantest.LatestJSON(named[0]))
	case seg == "revisions" && len(named) > 0:
		writeJSON(w, "public,max-age=300", conantest.RevisionsJSON(named...))
	case seg == "search" && held:
		writeJSON(w, "public,max-age=300", conantest.BinariesJSON(binaries...))
	default:
		notFound(w)
	}
}

func writeJSON(w http.ResponseWriter, cache string, b []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", cache)
	_, _ = w.Write(b)
}

func notFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(conantest.NotFoundJSON))
}
