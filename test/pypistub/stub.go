// Package pypistub is a counting test upstream of a Python package index (formats/pypi.md R-PYPI-013 to R-PYPI-015) for the integration
// area pypiremote: an index host that answers the simple API's project pages in PEP 691's JSON or PEP 503's HTML, as pypi.org does, and a
// files host that serves the files the pages name at addresses only the page tells (/packages/<2>/<2>/<60 hex>/<file>), as
// files.pythonhosted.org does. Every request is counted by host, path and authorization scheme (test/stubkit), so a test asserts what
// the remote asked and with what credential. It runs in the test process on TLS; it is no image, and no e2e set starts it.
//
//	GET https://pypi.localhost/simple/<project>/        ─▶ JSON (Accept names it) or HTML, an ETag, max-age=600; 304 on If-None-Match
//	GET https://files.pypi.localhost/packages/…/<file>   ─▶ the file's bytes, or the core metadata at <file>.metadata
package pypistub

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/test/stubkit"
)

// The stub's host names; LoopbackHosts are the names its certificate needs on a loopback address.
const (
	IndexHost = "pypi.localhost"
	FilesHost = "files.pypi.localhost"
	// OtherHost is a third host a page may name a file on: one a remote's extraHosts do not list.
	OtherHost = "elsewhere.localhost"
)

// LoopbackHosts are the names a certificate of the stub needs, and the loopback address.
var LoopbackHosts = []string{IndexHost, FilesHost, OtherHost, "127.0.0.1"}

// The media types of the simple API (PEP 691).
const (
	MediaJSON = "application/vnd.pypi.simple.v1+json"
	MediaHTML = "application/vnd.pypi.simple.v1+html"
)

// Kinds of the counted requests.
const (
	KindPage     = "page"
	KindList     = "list"
	KindFile     = "file"
	KindMetadata = "metadata"
)

// File is one file of a project's page.
type File struct {
	Name string
	Body []byte
	// CoreMetadata is a wheel's core metadata, announced on the page and served at <file>.metadata; nil for none.
	CoreMetadata []byte
	// Yanked marks the file yanked with the reason.
	Yanked     bool
	YankReason string
	// Host is the host the page names the file on: FilesHost when empty.
	Host string
	// Tampered serves bytes that differ from Body in their last byte, while the page announces Body's digest.
	Tampered bool
}

// Server is the stub. Its zero value is not usable; call [New].
type Server struct {
	mu       sync.Mutex
	projects map[string][]File
	htmlOnly bool
	port     string
	counts   stubkit.Counter
}

// New creates a stub without projects.
func New() *Server { return &Server{projects: map[string][]File{}} }

// SetProject sets a project's files, in the order its page lists them; no files removes the project.
func (s *Server) SetProject(project string, files ...File) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(files) == 0 {
		delete(s.projects, project)
		return
	}
	s.projects[project] = append([]File(nil), files...)
}

// HTMLOnly makes the index answer every page in HTML, whatever the client asks: an index that predates PEP 691.
func (s *Server) HTMLOnly(on bool) {
	s.mu.Lock()
	s.htmlOnly = on
	s.mu.Unlock()
}

// Counts is a snapshot of the counted requests; Reset zeroes them.
func (s *Server) Counts() stubkit.Counts { return s.counts.Snapshot() }
func (s *Server) Reset()                 { s.counts.Reset() }

// Running is a stub listening on a TLS socket.
type Running struct {
	// IndexURL is the upstream URL of a remote: "https://pypi.localhost:<port>/simple/".
	IndexURL string
	// Addr is the listener's address.
	Addr string
	srv  *http.Server
	port string
}

// Start listens on addr with the TLS configuration; a client reaches the stub's hosts through DialOverride.
func (s *Server) Start(addr string, cfg *tls.Config) (*Running, error) {
	if cfg == nil || len(cfg.Certificates) == 0 {
		return nil, errors.New("pypistub: a TLS certificate is required")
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
	return &Running{IndexURL: "https://" + net.JoinHostPort(IndexHost, port) + "/simple/", Addr: ln.Addr().String(), srv: srv, port: port}, nil
}

// DialOverride maps each of the stub's "host:port" to the listener: app.Options.DialOverride of a replica.
func (r *Running) DialOverride() map[string]string {
	out := map[string]string{}
	for _, h := range []string{IndexHost, FilesHost, OtherHost} {
		out[net.JoinHostPort(h, r.port)] = r.Addr
	}
	return out
}

// HostPort is a host of the stub with the listener's port, as a remote's extraHosts names it.
func (r *Running) HostPort(host string) string { return net.JoinHostPort(host, r.port) }

// Close stops the listener.
func (r *Running) Close() error { return r.srv.Close() }

// FilePath is the path a page names a file at: /packages/<2>/<2>/<60 hex>/<file>, from the digest of its body.
func FilePath(f File) string {
	sum := sha256.Sum256(f.Body)
	h := hex.EncodeToString(sum[:])
	return "/packages/" + h[:2] + "/" + h[2:4] + "/" + h[4:] + "/" + f.Name
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := stubkit.HostName(r.Host)
	p := r.URL.Path
	switch {
	case host == IndexHost && p == "/simple/":
		w, done := s.counts.Record(w, r, KindList)
		defer done()
		s.list(w, r)
	case host == IndexHost && strings.HasPrefix(p, "/simple/"):
		w, done := s.counts.Record(w, r, KindPage)
		defer done()
		s.page(w, r, strings.TrimSuffix(strings.TrimPrefix(p, "/simple/"), "/"))
	case strings.HasPrefix(p, "/packages/"):
		kind := KindFile
		if strings.HasSuffix(p, ".metadata") {
			kind = KindMetadata
		}
		w, done := s.counts.Record(w, r, kind)
		defer done()
		s.file(w, r, host, p)
	default:
		w, done := s.counts.Record(w, r, "other")
		defer done()
		http.NotFound(w, r)
	}
}

func (s *Server) list(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	names := make([]string, 0, len(s.projects))
	for n := range s.projects {
		names = append(names, n)
	}
	s.mu.Unlock()
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html><head><meta name=\"pypi:repository-version\" content=\"1.4\"><title>Simple index</title></head><body>\n")
	for _, n := range names {
		fmt.Fprintf(&b, "<a href=\"/simple/%s/\">%s</a>\n", n, n)
	}
	b.WriteString("</body></html>\n")
	w.Header().Set("Content-Type", "text/html")
	_, _ = w.Write([]byte(b.String()))
}

func (s *Server) page(w http.ResponseWriter, r *http.Request, project string) {
	s.mu.Lock()
	files, ok := s.projects[project]
	htmlOnly, port := s.htmlOnly, s.port
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	asJSON := !htmlOnly && strings.Contains(r.Header.Get("Accept"), MediaJSON)
	var body []byte
	ctype := MediaHTML
	if asJSON {
		body, ctype = jsonPage(project, files, port), MediaJSON
	} else {
		body = htmlPage(project, files, port)
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "max-age=600, public")
	w.Header().Set("Vary", "Accept")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}

// address is a file's absolute address on its host.
func address(f File, port string) string {
	host := f.Host
	if host == "" {
		host = FilesHost
	}
	return "https://" + net.JoinHostPort(host, port) + FilePath(f)
}

func jsonPage(project string, files []File, port string) []byte {
	type entry struct {
		Filename     string            `json:"filename"`
		URL          string            `json:"url"`
		Hashes       map[string]string `json:"hashes"`
		Size         int               `json:"size"`
		UploadTime   string            `json:"upload-time"`
		Yanked       any               `json:"yanked"`
		CoreMetadata any               `json:"core-metadata"`
	}
	doc := map[string]any{"meta": map[string]string{"api-version": "1.4"}, "name": project}
	entries := []entry{}
	for _, f := range files {
		sum := sha256.Sum256(f.Body)
		e := entry{
			Filename: f.Name, URL: address(f, port), Hashes: map[string]string{"sha256": hex.EncodeToString(sum[:])}, Size: len(f.Body),
			UploadTime: "2026-10-01T10:00:00.000000Z", Yanked: false, CoreMetadata: false,
		}
		if f.Yanked {
			e.Yanked = true
			if f.YankReason != "" {
				e.Yanked = f.YankReason
			}
		}
		if f.CoreMetadata != nil {
			ms := sha256.Sum256(f.CoreMetadata)
			e.CoreMetadata = map[string]string{"sha256": hex.EncodeToString(ms[:])}
		}
		entries = append(entries, e)
	}
	doc["files"] = entries
	b, err := json.Marshal(doc)
	if err != nil {
		panic(err)
	}
	return b
}

func htmlPage(project string, files []File, port string) []byte {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html><head><meta name=\"pypi:repository-version\" content=\"1.4\"><title>Links for " + html.EscapeString(project) + "</title></head><body>\n")
	for _, f := range files {
		sum := sha256.Sum256(f.Body)
		attrs := ""
		if f.CoreMetadata != nil {
			ms := sha256.Sum256(f.CoreMetadata)
			attrs += ` data-core-metadata="sha256=` + hex.EncodeToString(ms[:]) + `"`
		}
		if f.Yanked {
			attrs += ` data-yanked="` + html.EscapeString(f.YankReason) + `"`
		}
		fmt.Fprintf(&b, "<a href=\"%s#sha256=%s\"%s>%s</a><br />\n", address(f, port), hex.EncodeToString(sum[:]), attrs, html.EscapeString(f.Name))
	}
	b.WriteString("</body></html>\n")
	return []byte(b.String())
}

func (s *Server) file(w http.ResponseWriter, r *http.Request, host, p string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, files := range s.projects {
		for _, f := range files {
			fh := f.Host
			if fh == "" {
				fh = FilesHost
			}
			if fh != host {
				continue
			}
			var body []byte
			switch p {
			case FilePath(f):
				body = append([]byte(nil), f.Body...)
				if f.Tampered && len(body) > 0 {
					body[len(body)-1] ^= 0xff
				}
			case FilePath(f) + ".metadata":
				if f.CoreMetadata == nil {
					continue
				}
				body = f.CoreMetadata
			default:
				continue
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.Header().Set("Cache-Control", "max-age=365000000, immutable, public")
			if r.Method != http.MethodHead {
				_, _ = w.Write(body)
			}
			return
		}
	}
	http.NotFound(w, r)
}
