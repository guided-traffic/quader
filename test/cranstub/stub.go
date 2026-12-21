// Package cranstub is a counting test upstream of CRAN-like repositories (formats/cran.md R-CRAN-015 to R-CRAN-018): per root the
// source index in its three forms, Meta/archive.rds written by the format's writer, the current source packages, the archived ones below
// Archive/, the recommended ones below the Path an entry names, and one Windows binary with its directory's index, as a web server
// serves a repository written by write_PACKAGES. Every request is counted by host, path and kind (test/stubkit), so a test asserts what
// the remote asked; every answer carries an ETag and answers 304 to it. It runs on TLS in the test process of the integration area
// cranremote.
//
//	GET https://cran.localhost/<root>/src/contrib/PACKAGES[.gz|.rds]           ─▶ the source index; .gz 404 with Options.NoGz
//	GET https://cran.localhost/<root>/src/contrib/Meta/archive.rds             ─▶ the archived versions; 404 with Options.NoArchive
//	GET https://cran.localhost/<root>/src/contrib/<file>                       ─▶ a current source package
//	GET https://cran.localhost/<root>/src/contrib/Archive/<pkg>/<file>         ─▶ an archived source package
//	GET https://cran.localhost/<root>/src/contrib/<Path>/<file>                ─▶ a package an entry's Path places
//	GET https://cran.localhost/<root>/bin/windows/contrib/4.6/PACKAGES[.gz]    ─▶ the binaries' index, and the binaries beside it
package cranstub

import (
	"context"
	"crypto/md5" //nolint:gosec // G501: CRAN's index names a file by its MD5 sum, which the stub writes as CRAN does
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/test/stubkit"
)

// Host is the stub's host name.
const Host = "cran.localhost"

// FileHost is the second host name of the stub: the host a root with Options.FileHost serves its files from, as R-universe serves its
// files from another host (formats/cran.md Q-CRAN-78).
const FileHost = "files.cran.localhost"

// LoopbackHosts are the names a certificate of the stub needs, and the loopback address.
func LoopbackHosts() []string { return []string{Host, FileHost, "127.0.0.1"} }

// Kinds of the counted requests.
const (
	KindIndex    = "index"     // PACKAGES and PACKAGES.gz
	KindIndexRDS = "index-rds" // PACKAGES.rds, which a remote never reads
	KindArchive  = "archive"   // Meta/archive.rds
	KindFile     = "file"      // a package file
	KindRedirect = "redirect"  // a package file's 302 to FileHost
)

// Paths below a root.
const (
	Sources   = "src/contrib"
	Binaries  = "bin/windows/contrib/4.6"
	Recommend = "4.7.0/Recommended"
)

// Root is a repository's packages, as its upstream serves them.
type Root struct {
	// Current are the source packages its index lists at src/contrib.
	Current []crantest.Spec
	// Recommended are source packages its index lists with "Path: 4.7.0/Recommended", served below that path.
	Recommended []crantest.Spec
	// Archived are older source packages of one name, served below Archive/<pkg>/ and listed in Meta/archive.rds.
	Archived []crantest.Spec
	// Binaries are Windows binaries its index of bin/windows/contrib/4.6 lists.
	Binaries []crantest.Spec
}

// Options shape a root as its upstream serves it.
type Options struct {
	// NoGz answers PACKAGES.gz 404, as a repository that writes only PACKAGES; NoArchive answers Meta/archive.rds 404, as Bioconductor
	// and R-universe do.
	NoGz, NoArchive bool
	// SHA256 names each source package by its SHA256 and no MD5sum, as R-universe does.
	SHA256 bool
	// Tampered are file names served with their last byte changed while the index names the true bytes.
	Tampered []string
	// Broken serves a source index that is no index.
	Broken bool
	// FileHost answers each file with a 302 to the same path on FileHost, which serves it.
	FileHost bool
}

type root struct {
	o     Options
	docs  map[string][]byte // path below the root -> body
	files map[string][]byte
}

// Server is the stub. Call [New].
type Server struct {
	// anyHost answers every host name as Host (NewE2E): in the cluster the stub is named by its Service.
	anyHost bool
	mu      sync.Mutex
	roots   map[string]*root
	port    string
	counts  stubkit.Counter
}

// New creates a stub without roots.
func New() *Server { return &Server{roots: map[string]*root{}} }

// SetRoot sets a root's packages and shape, replacing what it served.
func (s *Server) SetRoot(name string, o Options, r Root) {
	built := &root{o: o, docs: map[string][]byte{}, files: map[string][]byte{}}
	var src []string
	for _, sp := range r.Current {
		b := crantest.Build(sp)
		built.files[Sources+"/"+crantest.SourceFile(sp)] = b
		src = append(src, entry(sp, b, o))
	}
	for _, sp := range r.Recommended {
		b := crantest.Build(sp)
		built.files[Sources+"/"+Recommend+"/"+crantest.SourceFile(sp)] = b
		src = append(src, entry(sp, b, o, "Path: "+Recommend))
	}
	index := crantest.Index(src...)
	if o.Broken {
		index = []byte("<html><body>Not an index</body></html>\n")
	}
	built.docs[Sources+"/PACKAGES"] = index
	built.docs[Sources+"/PACKAGES.gz"] = crantest.Gzip(index)
	built.docs[Sources+"/PACKAGES.rds"] = []byte("RDS of the upstream, which a remote never reads\n")
	if len(r.Archived) > 0 {
		var names []string
		size := 0
		for _, sp := range r.Archived {
			b := crantest.Build(sp)
			built.files[Sources+"/Archive/"+sp.Name+"/"+crantest.SourceFile(sp)] = b
			names, size = append(names, crantest.SourceFile(sp)), len(b)
		}
		built.docs[Sources+"/Meta/archive.rds"] = crantest.ArchiveRDS(r.Archived[0].Name, size,
			time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC), names...)
	}
	if len(r.Binaries) > 0 {
		var bin []string
		for _, sp := range r.Binaries {
			b := crantest.Build(sp)
			built.files[Binaries+"/"+crantest.File(sp)] = b
			bin = append(bin, crantest.Entry(sp, b, ""))
		}
		built.docs[Binaries+"/PACKAGES"] = crantest.Index(bin...)
		built.docs[Binaries+"/PACKAGES.gz"] = crantest.Gzip(crantest.Index(bin...))
	}
	s.mu.Lock()
	s.roots[name] = built
	s.mu.Unlock()
}

// entry is a source package's entry: CRAN's, or R-universe's with SHA256 in place of MD5sum.
func entry(sp crantest.Spec, body []byte, o Options, extra ...string) string {
	if !o.SHA256 {
		return crantest.Entry(sp, body, "", extra...)
	}
	sum := sha256.Sum256(body)
	e := "Package: " + sp.Name + "\nVersion: " + sp.Version + "\nLicense: MIT\nSHA256: " + hex.EncodeToString(sum[:]) + "\nNeedsCompilation: no\n"
	for _, x := range extra {
		e += x + "\n"
	}
	return e
}

// MD5 is the MD5 sum of a file as an index names it.
func MD5(b []byte) string { return fmt.Sprintf("%x", md5.Sum(b)) } //nolint:gosec // see the import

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

// Start listens on addr with the TLS configuration; a client reaches the stub's host through DialOverride.
func (s *Server) Start(addr string, cfg *tls.Config) (*Running, error) {
	if cfg == nil || len(cfg.Certificates) == 0 {
		return nil, errors.New("cranstub: a TLS certificate is required")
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

// URL is the upstream URL of a remote of a root: "https://cran.localhost:<port>/<root>/".
func (r *Running) URL(name string) string {
	return "https://" + net.JoinHostPort(Host, r.port) + "/" + name + "/"
}

// DialOverride maps the stub's "host:port" of both its names to the listener: app.Options.DialOverride of a replica.
func (r *Running) DialOverride() map[string]string {
	return map[string]string{net.JoinHostPort(Host, r.port): r.Addr, net.JoinHostPort(FileHost, r.port): r.Addr}
}

// Close stops the listener.
func (r *Running) Close() error { return r.srv.Close() }

// KindOf is the kind of a request's path.
func KindOf(p string) string {
	switch {
	case strings.HasSuffix(p, "/PACKAGES"), strings.HasSuffix(p, "/PACKAGES.gz"):
		return KindIndex
	case strings.HasSuffix(p, "/PACKAGES.rds"):
		return KindIndexRDS
	case strings.HasSuffix(p, "/Meta/archive.rds"):
		return KindArchive
	case strings.HasSuffix(p, ".tar.gz"), strings.HasSuffix(p, ".zip"), strings.HasSuffix(p, ".tgz"):
		return KindFile
	}
	return "other"
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	kind := KindOf(r.URL.Path)
	name, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	s.mu.Lock()
	rt, port := s.roots[name], s.port
	s.mu.Unlock()
	host := stubkit.HostName(r.Host)
	if s.anyHost && host != FileHost {
		host = Host
	}
	redirect := rt != nil && rt.o.FileHost && host == Host && kind == KindFile
	if redirect {
		kind = KindRedirect
	}
	w, done := s.counts.Record(w, r, kind)
	defer done()
	switch {
	case rt == nil || (host != Host && host != FileHost):
		http.NotFound(w, r)
		return
	case host == FileHost && (!rt.o.FileHost || kind != KindFile):
		http.NotFound(w, r)
		return
	case redirect:
		http.Redirect(w, r, "https://"+net.JoinHostPort(FileHost, port)+r.URL.Path, http.StatusFound) //nolint:gosec // G710: the stub sends to its own second host; only the path is the request's
		return
	}
	body, found := rt.lookup(kind, rest)
	if !found {
		http.NotFound(w, r)
		return
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	if strings.HasSuffix(rest, "/PACKAGES") {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(body) //nolint:gosec // G705: an index or a package file of the test repository, written with its own Content-Type
	}
}

// lookup finds what a path below a root serves.
func (rt *root) lookup(kind, rest string) ([]byte, bool) {
	switch kind {
	case KindFile:
		b, ok := rt.files[rest]
		if ok && slices.Contains(rt.o.Tampered, rest[strings.LastIndex(rest, "/")+1:]) {
			b = append([]byte(nil), b...)
			b[len(b)-1] ^= 0xff
		}
		return b, ok
	case KindIndex:
		if rt.o.NoGz && strings.HasSuffix(rest, ".gz") {
			return nil, false
		}
	case KindArchive:
		if rt.o.NoArchive {
			return nil, false
		}
	}
	b, ok := rt.docs[rest]
	return b, ok
}
