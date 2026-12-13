// Package gostub is a counting test upstream of a Go module proxy (formats/go.md R-GO-010, R-GO-011): a proxy host that answers the module
// proxy protocol for modules built in code, and a second host that serves a zip the proxy host redirects to, as proxy.golang.org sends a
// large zip to its storage, and a third host with a checksum database (sumdb.go). Every request is counted by host, path and kind (test/stubkit), so a test asserts what the remote asked. It
// runs on TLS in the test process of the integration area goremote.
//
//	GET https://proxy.go.localhost/<emodule>/@v/list        ─▶ the listed versions, one per line
//	GET https://proxy.go.localhost/<emodule>/@latest        ─▶ the newest listed version's .info, else the newest unlisted one's
//	GET https://proxy.go.localhost/<emodule>/@v/<v>.info    ─▶ {"Version", "Time"}; a query (`master.info`) the version it names
//	GET https://proxy.go.localhost/<emodule>/@v/<v>.mod     ─▶ the version's go.mod
//	GET https://proxy.go.localhost/<emodule>/@v/<v>.zip     ─▶ the module zip; Redirect: 302 to the storage host
//	GET https://storage.go.localhost/<emodule>/@v/<v>.zip   ─▶ the zip a redirect named
//
// A module with Status answers every path with it (404, 410, 500); a module the stub does not hold answers 404, as a proxy does.
package gostub

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/module"

	"github.com/guided-traffic/quader/test/stubkit"
)

// The stub's host names.
const (
	ProxyHost = "proxy.go.localhost"
	// StorageHost is the host a redirected zip lives on: one the redirect names, which a remote follows whatever its extraHosts say
	// (repositories-and-proxy.md R-REPO-039).
	StorageHost = "storage.go.localhost"
)

// LoopbackHosts are the names a certificate of the stub needs, and the loopback address.
func LoopbackHosts() []string { return []string{ProxyHost, StorageHost, SumHost, "127.0.0.1"} }

// Kinds of the counted requests.
const (
	KindList   = "list"
	KindLatest = "latest"
	KindInfo   = "info"
	KindMod    = "mod"
	KindZip    = "zip"
)

// Version is one version of a module the stub holds.
type Version struct {
	Version string
	// Time is the version's time in its .info; zero is a fixed time.
	Time time.Time
	// Unlisted leaves the version out of the list, and out of @latest while another version is listed, as a proxy treats a
	// pseudo-version.
	Unlisted bool
	// Redirect answers the zip with 302 to the same path on StorageHost.
	Redirect bool
	// Folders writes a folder entry into the zip, which the go command's own zips never hold.
	Folders bool
	// NotInSumDB leaves the version out of the checksum database; SumLie records it there with the hashes of other files.
	NotInSumDB bool
	SumLie     bool
}

// Module is a module the stub holds: modules of one file, its go.mod.
type Module struct {
	Path     string
	Versions []Version
	// Status answers every path of the module with it and a line of text: 404 and 410 an absence, 500 a failure.
	Status int
	// Queries map a query a client asks as `<query>.info` (`master`) to the version it names.
	Queries map[string]string
}

// fixedTime is the time of a version without one and of every zip entry: the same bytes in every process.
var fixedTime = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

// Mod is a version's go.mod: the module line and a go line.
func Mod(path string) []byte { return []byte("module " + path + "\n\ngo 1.24\n") }

// Zip is a version's module zip as the go command writes it: its go.mod below `<path>@<version>/`, and with folders a folder entry
// before it.
func Zip(path, v string, folders bool) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	prefix := path + "@" + v + "/"
	if folders {
		if _, err := zw.CreateHeader(&zip.FileHeader{Name: prefix, Method: zip.Store, Modified: fixedTime}); err != nil {
			panic(err)
		}
	}
	w, err := zw.CreateHeader(&zip.FileHeader{Name: prefix + "go.mod", Method: zip.Deflate, Modified: fixedTime})
	if err != nil {
		panic(err)
	}
	_, _ = w.Write(Mod(path))
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// Server is the stub. Its zero value is not usable; call [New].
type Server struct {
	mu      sync.Mutex
	modules map[string]Module
	port    string
	counts  stubkit.Counter
	// sumdb is the checksum database, nil until EnableSumDB.
	sumdb http.Handler
}

// New creates a stub without modules.
func New() *Server { return &Server{modules: map[string]Module{}} }

// Set adds or replaces modules.
func (s *Server) Set(ms ...Module) {
	s.mu.Lock()
	for _, m := range ms {
		s.modules[m.Path] = m
	}
	s.mu.Unlock()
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

// Start listens on addr with the TLS configuration; a client reaches the stub's hosts through DialOverride.
func (s *Server) Start(addr string, cfg *tls.Config) (*Running, error) {
	if cfg == nil || len(cfg.Certificates) == 0 {
		return nil, errors.New("gostub: a TLS certificate is required")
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

// URL is the upstream URL of a remote of the stub: "https://proxy.go.localhost:<port>/".
func (r *Running) URL() string { return "https://" + net.JoinHostPort(ProxyHost, r.port) + "/" }

// DialOverride maps each of the stub's "host:port" to the listener: app.Options.DialOverride of a replica.
func (r *Running) DialOverride() map[string]string {
	return map[string]string{
		net.JoinHostPort(ProxyHost, r.port): r.Addr, net.JoinHostPort(StorageHost, r.port): r.Addr, net.JoinHostPort(SumHost, r.port): r.Addr,
	}
}

// Close stops the listener.
func (r *Running) Close() error { return r.srv.Close() }

// request is a path of the protocol read: the module, the kind and, for .info, .mod and .zip, the version as the path names it.
type request struct {
	module, kind, version string
}

// parse reads a path of the protocol; ok is false for any other path.
func parse(p string) (request, bool) {
	p = strings.TrimPrefix(p, "/")
	if e, ok := strings.CutSuffix(p, "/@latest"); ok {
		m, err := module.UnescapePath(e)
		return request{module: m, kind: KindLatest}, err == nil
	}
	e, rest, ok := strings.Cut(p, "/@v/")
	if !ok {
		return request{}, false
	}
	m, err := module.UnescapePath(e)
	if err != nil {
		return request{}, false
	}
	if rest == "list" {
		return request{module: m, kind: KindList}, true
	}
	for _, k := range []string{KindInfo, KindMod, KindZip} {
		if ev, ok := strings.CutSuffix(rest, "."+k); ok {
			v, err := module.UnescapeVersion(ev)
			return request{module: m, kind: k, version: v}, err == nil && v != ""
		}
	}
	return request{}, false
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := stubkit.HostName(r.Host)
	if host == SumHost {
		w, done := s.counts.Record(w, r, sumKind(r.URL.Path))
		defer done()
		s.serveSumDB(w, r)
		return
	}
	rq, ok := parse(r.URL.Path)
	kind := "other"
	if ok {
		kind = rq.kind
	}
	w, done := s.counts.Record(w, r, kind)
	defer done()
	if !ok || (host == StorageHost && rq.kind != KindZip) || (host != StorageHost && host != ProxyHost) {
		text(w, r, http.StatusNotFound, "not found")
		return
	}
	s.mu.Lock()
	m, found := s.modules[rq.module]
	port := s.port
	s.mu.Unlock()
	switch {
	case !found:
		text(w, r, http.StatusNotFound, "not found: module "+rq.module+": no such module")
		return
	case m.Status != 0:
		text(w, r, m.Status, http.StatusText(m.Status)+": "+rq.module)
		return
	}
	switch rq.kind {
	case KindList:
		var b strings.Builder
		for _, v := range m.Versions {
			if !v.Unlisted {
				b.WriteString(v.Version + "\n")
			}
		}
		body(w, r, "text/plain; charset=utf-8", []byte(b.String()))
	case KindLatest:
		// The newest listed version; of a module that lists none, its newest pseudo-version, as proxy.golang.org answers for a module
		// without a tag.
		var newest, unlisted *Version
		for i := range m.Versions {
			if !m.Versions[i].Unlisted {
				newest = &m.Versions[i]
			} else {
				unlisted = &m.Versions[i]
			}
		}
		newest = cmp.Or(newest, unlisted)
		if newest == nil {
			text(w, r, http.StatusNotFound, "not found: module "+rq.module+": no versions")
			return
		}
		body(w, r, "application/json", info(*newest))
	default:
		s.file(w, r, host, port, m, rq)
	}
}

// file answers a version's .info, .mod or .zip.
func (s *Server) file(w http.ResponseWriter, r *http.Request, host, port string, m Module, rq request) {
	v, ok := versionOf(m, rq.version)
	if !ok && rq.kind == KindInfo {
		if named, q := m.Queries[rq.version]; q {
			v, ok = versionOf(m, named)
		}
	}
	if !ok {
		text(w, r, http.StatusNotFound, "not found: "+rq.module+"@"+rq.version+": invalid version: unknown revision "+rq.version)
		return
	}
	switch rq.kind {
	case KindInfo:
		body(w, r, "application/json", info(v))
	case KindMod:
		body(w, r, "text/plain; charset=utf-8", Mod(m.Path))
	case KindZip:
		if v.Redirect && host == ProxyHost {
			http.Redirect(w, r, "https://"+net.JoinHostPort(StorageHost, port)+r.URL.Path, http.StatusFound) //nolint:gosec // G710: the stub's own storage host, as a module mirror redirects to its storage
			return
		}
		body(w, r, "application/zip", Zip(m.Path, v.Version, v.Folders))
	}
}

func versionOf(m Module, v string) (Version, bool) {
	for _, x := range m.Versions {
		if x.Version == v {
			return x, true
		}
	}
	return Version{}, false
}

// info is a version's .info as a proxy answers it.
func info(v Version) []byte {
	t := v.Time
	if t.IsZero() {
		t = fixedTime
	}
	b, _ := json.Marshal(struct {
		Version string
		Time    time.Time
	}{v.Version, t.UTC()})
	return b
}

func body(w http.ResponseWriter, r *http.Request, contentType string, b []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(b)
	}
}

// text answers a status with one line of text, as a module proxy does.
func text(w http.ResponseWriter, r *http.Request, status int, line string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(line + "\n"))
	}
}
