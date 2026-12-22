// Package mavenstub is a counting test upstream of a Maven repository (formats/maven.md R-MVN-014): one host that answers GET and HEAD
// of the Maven 2 layout from files set in code, with the ETag and the 304 of a repository such as Maven Central. Every request is counted
// by path and kind (test/stubkit), so a test asserts what the remote asked. It runs on TLS in the test process of the integration areas
// mavenremote and mavenvirtual, and as a process of its own (cmd/mavenstub) with the artifacts of [SetE2ECorpus] in the e2e set maven,
// where the control API of control.go reads and zeroes the counters.
//
//	GET https://repo.maven.localhost/<g>/<a>/maven-metadata.xml          ─▶ a document (KindDocument), ETag, 304 on If-None-Match
//	GET https://repo.maven.localhost/<g>/<a>/<v>/<file>                  ─▶ a file (KindFile)
//	GET https://repo.maven.localhost/<g>/<a>/<v>/<file>.sha1, .md5, …    ─▶ a checksum file (KindChecksum)
//	GET https://<any host>/-/stub/…                                      ─▶ the control API, with the control token; never counted
//
// A path the stub does not hold answers 404, as a Maven repository does; a path of [Server.Fail] answers 503; a path of [Server.Hold]
// sends its body but the tail until the tail is released, as a slow upstream sends a large file.
package mavenstub

import (
	"cmp"
	"context"
	"crypto/sha1" //nolint:gosec // the checksum files Maven repositories serve
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/test/stubkit"
)

// Host is the stub's host name.
const Host = "repo.maven.localhost"

// LoopbackHosts are the names a certificate of the stub needs, and the loopback address.
func LoopbackHosts() []string { return []string{Host, "127.0.0.1"} }

// Kinds of the counted requests.
const (
	KindDocument = "document"
	KindChecksum = "checksum"
	KindFile     = "file"
)

// Config names the host of a stub that runs as a process of its own (cmd/mavenstub, the e2e set maven). Its zero value is the stub of
// the integration areas: Host, no control API.
type Config struct {
	// Host is the host name the stub answers; empty is Host.
	Host string
	// ControlToken is the bearer token of the control API below /-/stub/; empty turns the API off.
	ControlToken string
}

// Server is the stub. Its zero value is not usable; call [New] or [NewWith].
type Server struct {
	mu            sync.Mutex
	files         map[string][]byte
	failing       map[string]bool
	held          map[string]hold
	counts        stubkit.Counter
	host, control string
}

// New creates a stub of the integration areas that holds nothing.
func New() *Server { return NewWith(Config{}) }

// NewWith creates a stub of the configuration that holds nothing.
func NewWith(cfg Config) *Server {
	return &Server{files: map[string][]byte{}, failing: map[string]bool{}, held: map[string]hold{}, host: strings.ToLower(cmp.Or(cfg.Host, Host)), control: cfg.ControlToken}
}

// Put stores a file at its path with its `.sha1`, as a deploy to Maven Central leaves it.
func (s *Server) Put(path string, body []byte) {
	s.mu.Lock()
	s.files[path] = body
	s.files[path+".sha1"] = SHA1(body)
	s.mu.Unlock()
}

// PutRaw stores the bytes at the path and nothing beside them: a document, a file without a `.sha1`, a `.sha1` that lies.
func (s *Server) PutRaw(path string, body []byte) {
	s.mu.Lock()
	s.files[path] = body
	s.mu.Unlock()
}

// Delete removes the paths.
func (s *Server) Delete(paths ...string) {
	s.mu.Lock()
	for _, p := range paths {
		delete(s.files, p)
	}
	s.mu.Unlock()
}

// Fail makes the paths answer 503, as an upstream that cannot answer does.
func (s *Server) Fail(paths ...string) {
	s.mu.Lock()
	for _, p := range paths {
		s.failing[p] = true
	}
	s.mu.Unlock()
}

// hold is a body held back before its last tail bytes until release is closed.
type hold struct {
	tail    int
	release chan struct{}
}

// Hold makes a GET of the path send its body but the last tail bytes, flush them and wait for release before it sends the rest (or
// for the request's end), so that a test sees what reached a client of the remote while the upstream's tail is still on its way.
// release may be called more than once.
func (s *Server) Hold(path string, tail int) (release func()) {
	h := hold{tail: tail, release: make(chan struct{})}
	s.mu.Lock()
	s.held[path] = h
	s.mu.Unlock()
	var once sync.Once
	return func() { once.Do(func() { close(h.release) }) }
}

// Counts is a snapshot of the counted requests; Reset zeroes them.
func (s *Server) Counts() stubkit.Counts { return s.counts.Snapshot() }
func (s *Server) Reset()                 { s.counts.Reset() }

// SHA1 is the `.sha1` of a body as Maven Central writes it: the hex alone.
func SHA1(b []byte) []byte {
	sum := sha1.Sum(b) //nolint:gosec // see the import
	return []byte(hex.EncodeToString(sum[:]))
}

// kindOf is the kind of a path.
func kindOf(p string) string {
	switch {
	case strings.HasSuffix(p, ".sha1"), strings.HasSuffix(p, ".md5"), strings.HasSuffix(p, ".sha256"), strings.HasSuffix(p, ".sha512"):
		return KindChecksum
	case strings.HasSuffix(p, "/maven-metadata.xml"):
		return KindDocument
	}
	return KindFile
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, controlPrefix) {
		s.serveControl(w, r)
		return
	}
	p := strings.TrimPrefix(r.URL.Path, "/")
	w, done := s.counts.Record(w, r, kindOf(p))
	defer done()
	s.mu.Lock()
	b, ok := s.files[p]
	failing := s.failing[p]
	held, holds := s.held[p]
	s.mu.Unlock()
	if failing {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if !ok || stubkit.HostName(r.Host) != s.host || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	sum := sha256.Sum256(b)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	ct := "application/octet-stream"
	switch {
	case kindOf(p) == KindDocument, strings.HasSuffix(p, ".pom"):
		ct = "text/xml"
	case kindOf(p) == KindChecksum:
		ct = "text/plain"
	case strings.HasSuffix(p, ".jar"):
		ct = "application/java-archive"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	switch {
	case r.Method == http.MethodHead:
	case holds && held.tail > 0 && held.tail < len(b):
		n := len(b) - held.tail
		if _, err := w.Write(b[:n]); err != nil {
			return
		}
		_ = http.NewResponseController(w).Flush()
		select {
		case <-held.release:
		case <-r.Context().Done():
			return
		}
		_, _ = w.Write(b[n:])
	default:
		_, _ = w.Write(b)
	}
}

// Running is a stub listening on a TLS socket.
type Running struct {
	// Addr is the listener's address.
	Addr string
	srv  *http.Server
	port string
	host string
}

// Start listens on addr with the TLS configuration; a client reaches the stub's host through DialOverride.
func (s *Server) Start(addr string, cfg *tls.Config) (*Running, error) {
	if cfg == nil || len(cfg.Certificates) == 0 {
		return nil, errors.New("mavenstub: a TLS certificate is required")
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
	if err != nil {
		return nil, err
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	srv := &http.Server{Handler: s, TLSConfig: cfg.Clone(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	return &Running{Addr: ln.Addr().String(), srv: srv, port: port, host: s.host}, nil
}

// URL is the upstream URL of a remote of the stub: "https://repo.maven.localhost:<port>/".
func (r *Running) URL() string { return "https://" + net.JoinHostPort(r.host, r.port) + "/" }

// DialOverride maps the stub's "host:port" to the listener: app.Options.DialOverride of a replica.
func (r *Running) DialOverride() map[string]string {
	return map[string]string{net.JoinHostPort(r.host, r.port): r.Addr}
}

// Close stops the listener.
func (r *Running) Close() error { return r.srv.Close() }
