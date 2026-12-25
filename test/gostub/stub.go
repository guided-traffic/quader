// Package gostub is a counting test upstream of a Go module proxy (formats/go.md R-GO-010, R-GO-011): a proxy host that answers the module
// proxy protocol for modules built in code, and a second host that serves a zip the proxy host redirects to, as proxy.golang.org sends a
// large zip to its storage, and a third host with a checksum database (sumdb.go). Every request is counted by host, path and kind
// (test/stubkit), so a test asserts what the remote asked. It runs on TLS in the test process of the integration areas goremote and
// govirtual, and as a process of its own (cmd/gostub, the image of `make go-stub-image`) in the e2e set go (R-GO-023): there with the host
// names of its Services, the modules of [Corpus], a database key it makes at its start and the control API of control.go.
//
//	GET https://proxy.go.localhost/<emodule>/@v/list        ─▶ the listed versions, one per line
//	GET https://proxy.go.localhost/<emodule>/@latest        ─▶ the newest listed version's .info, else the newest unlisted one's
//	GET https://proxy.go.localhost/<emodule>/@v/<v>.info    ─▶ {"Version", "Time"}; a query (`master.info`) the version it names
//	GET https://proxy.go.localhost/<emodule>/@v/<v>.mod     ─▶ the version's go.mod
//	GET https://proxy.go.localhost/<emodule>/@v/<v>.zip     ─▶ the module zip; Redirect: 302 to the storage host
//	GET https://storage.go.localhost/<emodule>/@v/<v>.zip   ─▶ the zip a redirect named
//	GET https://<any host>/-/stub/…                         ─▶ the control API, with the control token; never counted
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
	"math/rand/v2"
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
	// Pad adds a file pad.bin of that many bytes that do not compress, so that the zip is larger than the tail a remote withholds
	// while it streams a fill (64 KiB). The database's record covers the go.mod alone, so a padded version is set with SumLie.
	Pad int
	// Files adds that many empty files f0, f1, … to the zip, for the count of its entries alone (about 150 bytes each).
	Files int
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
	return ZipOf(path, Version{Version: v, Folders: folders})
}

// ZipOf is the zip of a version as the stub serves it: Zip's, with the version's pad file and its empty files.
func ZipOf(path string, x Version) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	prefix := path + "@" + x.Version + "/"
	if x.Folders {
		if _, err := zw.CreateHeader(&zip.FileHeader{Name: prefix, Method: zip.Store, Modified: fixedTime}); err != nil {
			panic(err)
		}
	}
	file := func(name string, data []byte) {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: prefix + name, Method: zip.Deflate, Modified: fixedTime})
		if err != nil {
			panic(err)
		}
		_, _ = w.Write(data)
	}
	file("go.mod", Mod(path))
	if x.Pad > 0 {
		pad := make([]byte, x.Pad)
		_, _ = rand.NewChaCha8([32]byte{}).Read(pad)
		file("pad.bin", pad)
	}
	for i := range x.Files {
		if _, err := zw.CreateRaw(&zip.FileHeader{Name: prefix + "f" + strconv.Itoa(i)}); err != nil {
			panic(err)
		}
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// Config names the hosts of a stub that runs as a process of its own (cmd/gostub, the e2e set go). Its zero value is the stub of the
// integration areas: ProxyHost, StorageHost and SumHost on the listener's port, no control API.
type Config struct {
	// ProxyHost, StorageHost and SumHost name the module proxy, the host of the zips it redirects to and the checksum database; empty
	// is ProxyHost, StorageHost and SumHost.
	ProxyHost, StorageHost, SumHost string
	// Port is the port a redirect names the storage host with: empty is the listener's, "443" names none (a Service on 443 in front of
	// the pod's listener).
	Port string
	// ControlToken is the bearer token of the control API below /-/stub/; empty turns the API off.
	ControlToken string
}

// Server is the stub. Its zero value is not usable; call [New] or [NewWith].
type Server struct {
	mu      sync.Mutex
	modules map[string]Module
	port    string
	counts  stubkit.Counter
	// sumdb is the checksum database, nil until EnableSumDB; verifier is its key's verifier once GenerateSumDB made the key.
	sumdb    http.Handler
	verifier string

	proxyHost, storageHost, sumHost string
	advertise, control              string
}

// New creates a stub of the integration areas without modules.
func New() *Server { return NewWith(Config{}) }

// NewWith creates a stub of the configuration without modules.
func NewWith(cfg Config) *Server {
	host := func(h, def string) string { return strings.ToLower(cmp.Or(h, def)) }
	return &Server{
		modules: map[string]Module{}, proxyHost: host(cfg.ProxyHost, ProxyHost), storageHost: host(cfg.StorageHost, StorageHost),
		sumHost: host(cfg.SumHost, SumHost), advertise: cfg.Port, control: cfg.ControlToken,
	}
}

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
	s    *Server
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
	return &Running{Addr: ln.Addr().String(), srv: srv, port: port, s: s}, nil
}

// URL is the upstream URL of a remote of the stub: "https://proxy.go.localhost:<port>/".
func (r *Running) URL() string { return "https://" + net.JoinHostPort(r.s.proxyHost, r.port) + "/" }

// DialOverride maps each of the stub's "host:port" to the listener: app.Options.DialOverride of a replica.
func (r *Running) DialOverride() map[string]string {
	return map[string]string{
		net.JoinHostPort(r.s.proxyHost, r.port): r.Addr, net.JoinHostPort(r.s.storageHost, r.port): r.Addr,
		net.JoinHostPort(r.s.sumHost, r.port): r.Addr,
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
	if strings.HasPrefix(r.URL.Path, controlPrefix) {
		s.serveControl(w, r)
		return
	}
	host := stubkit.HostName(r.Host)
	if host == s.sumHost {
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
	if !ok || (host == s.storageHost && rq.kind != KindZip) || (host != s.storageHost && host != s.proxyHost) {
		text(w, r, http.StatusNotFound, "not found")
		return
	}
	s.mu.Lock()
	m, found := s.modules[rq.module]
	port := cmp.Or(s.advertise, s.port)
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
		if v.Redirect && host == s.proxyHost {
			storage := s.storageHost
			if port != "443" {
				storage = net.JoinHostPort(storage, port)
			}
			http.Redirect(w, r, "https://"+storage+r.URL.Path, http.StatusFound) //nolint:gosec // G710: the stub's own storage host, as a module mirror redirects to its storage
			return
		}
		body(w, r, "application/zip", ZipOf(m.Path, v))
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
