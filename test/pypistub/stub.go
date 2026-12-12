// Package pypistub is a counting test upstream of a Python package index (formats/pypi.md R-PYPI-013 to R-PYPI-015): an index host that
// answers the simple API's project pages in PEP 691's JSON or PEP 503's HTML, as pypi.org does, and a files host that serves the files the
// pages name at addresses only the page tells (/packages/<2>/<2>/<60 hex>/<file>), as files.pythonhosted.org does. Every request is
// counted by host, path and authorization scheme (test/stubkit), so a test asserts what the remote asked and with what credential. It
// runs on TLS in the test process of the integration areas pypiremote and pypivirtual, and as a process of its own (cmd/pypistub, the
// image of `make pypi-stub-image`) in the e2e set pypi (R-PYPI-025), there with the host names of its Services, the projects of
// [Corpus] and the control API.
//
//	GET https://pypi.localhost/simple/<project>/        ─▶ JSON (Accept names it) or HTML, an ETag, max-age=600; 304 on If-None-Match
//	GET https://files.pypi.localhost/packages/…/<file>   ─▶ the file's bytes, or the core metadata at <file>.metadata
//	GET https://pypi.localhost/integrity/<project>/<version>/<file>/provenance ─▶ the file's PEP 740 provenance, as pypi.org's integrity
//	                                                      API serves it (an ETag, max-age=600; 304 on If-None-Match), 404 for none
//	GET https://<any host>/-/stub/counts                ─▶ the counters, with the control token (control.go); never counted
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
	KindPage       = "page"
	KindList       = "list"
	KindFile       = "file"
	KindMetadata   = "metadata"
	KindProvenance = "provenance"
)

// MediaProvenance is the type of the integrity API's provenance (PEP 740).
const MediaProvenance = "application/vnd.pypi.integrity.v1+json"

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
	// Provenance is the file's PEP 740 provenance, named on the page and served by the index host's integrity API; nil names none
	// (null in JSON, no attribute in HTML).
	Provenance []byte
}

// Config names the hosts of a stub that runs as a process of its own (cmd/pypistub, the e2e set pypi). Its zero value is the stub of the
// integration areas: IndexHost and FilesHost on the listener's port, no control API.
type Config struct {
	// IndexHost and FilesHost are the host names of the index and of the files; empty is IndexHost and FilesHost.
	IndexHost, FilesHost string
	// Port is the port the pages name the files host with: empty is the listener's, "443" names none (a Service on 443 in front of the
	// pod's listener).
	Port string
	// ControlToken is the bearer token of the control API below /-/stub/; empty turns the API off.
	ControlToken string
}

// Server is the stub. Its zero value is not usable; call [New] or [NewWith].
type Server struct {
	mu        sync.Mutex
	projects  map[string][]File
	htmlOnly  bool
	port      string
	counts    stubkit.Counter
	indexHost string
	filesHost string
	advertise string
	control   string
}

// New creates a stub of the integration areas without projects.
func New() *Server { return NewWith(Config{}) }

// NewWith creates a stub of the configuration without projects.
func NewWith(cfg Config) *Server {
	s := &Server{projects: map[string][]File{}, indexHost: IndexHost, filesHost: FilesHost, advertise: cfg.Port, control: cfg.ControlToken}
	if cfg.IndexHost != "" {
		s.indexHost = strings.ToLower(cfg.IndexHost)
	}
	if cfg.FilesHost != "" {
		s.filesHost = strings.ToLower(cfg.FilesHost)
	}
	return s
}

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
	Addr  string
	srv   *http.Server
	port  string
	hosts []string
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
	if s.advertise != "" {
		s.port = s.advertise
	}
	s.mu.Unlock()
	srv := &http.Server{Handler: s, TLSConfig: cfg.Clone(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	return &Running{
		IndexURL: "https://" + net.JoinHostPort(s.indexHost, port) + "/simple/", Addr: ln.Addr().String(), srv: srv, port: port,
		hosts: []string{s.indexHost, s.filesHost, OtherHost},
	}, nil
}

// DialOverride maps each of the stub's "host:port" to the listener: app.Options.DialOverride of a replica.
func (r *Running) DialOverride() map[string]string {
	out := map[string]string{}
	for _, h := range r.hosts {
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
	case strings.HasPrefix(p, controlPrefix):
		s.serveControl(w, r)
	case host == s.indexHost && p == "/simple/":
		w, done := s.counts.Record(w, r, KindList)
		defer done()
		s.list(w, r)
	case host == s.indexHost && strings.HasPrefix(p, "/simple/"):
		w, done := s.counts.Record(w, r, KindPage)
		defer done()
		s.page(w, r, strings.TrimSuffix(strings.TrimPrefix(p, "/simple/"), "/"))
	case host == s.indexHost && strings.HasPrefix(p, "/integrity/"):
		w, done := s.counts.Record(w, r, KindProvenance)
		defer done()
		s.provenance(w, r, p)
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
		body, ctype = jsonPage(project, files, s.filesHost, s.indexHost, port), MediaJSON
	} else {
		body = htmlPage(project, files, s.filesHost, s.indexHost, port)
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

// address is a file's absolute address on its host, the files host when the file names none; port 443 is not written.
func address(f File, filesHost, port string) string {
	host := f.Host
	if host == "" {
		host = filesHost
	}
	if port != "443" {
		host = net.JoinHostPort(host, port)
	}
	return "https://" + host + FilePath(f)
}

// ProvenancePath is the path the integrity API serves a file's provenance at, as pypi.org's: /integrity/<project>/<version>/<file>/provenance,
// the version read from the file name.
func ProvenancePath(project string, f File) string {
	version := ""
	if parts := strings.Split(f.Name, "-"); len(parts) > 1 {
		version = strings.TrimSuffix(strings.TrimSuffix(parts[1], ".tar.gz"), ".zip")
	}
	return "/integrity/" + project + "/" + version + "/" + f.Name + "/provenance"
}

// provenanceAddress is a file's provenance's absolute address on the index host; port 443 is not written.
func provenanceAddress(project string, f File, indexHost, port string) string {
	host := indexHost
	if port != "443" {
		host = net.JoinHostPort(host, port)
	}
	return "https://" + host + ProvenancePath(project, f)
}

func jsonPage(project string, files []File, filesHost, indexHost, port string) []byte {
	type entry struct {
		Filename     string            `json:"filename"`
		URL          string            `json:"url"`
		Hashes       map[string]string `json:"hashes"`
		Size         int               `json:"size"`
		UploadTime   string            `json:"upload-time"`
		Yanked       any               `json:"yanked"`
		CoreMetadata any               `json:"core-metadata"`
		Provenance   *string           `json:"provenance"`
	}
	doc := map[string]any{"meta": map[string]string{"api-version": "1.4"}, "name": project}
	entries := []entry{}
	for _, f := range files {
		sum := sha256.Sum256(f.Body)
		e := entry{
			Filename: f.Name, URL: address(f, filesHost, port), Hashes: map[string]string{"sha256": hex.EncodeToString(sum[:])}, Size: len(f.Body),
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
		if f.Provenance != nil {
			u := provenanceAddress(project, f, indexHost, port)
			e.Provenance = &u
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

func htmlPage(project string, files []File, filesHost, indexHost, port string) []byte {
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
		if f.Provenance != nil {
			attrs += ` data-provenance="` + html.EscapeString(provenanceAddress(project, f, indexHost, port)) + `"`
		}
		fmt.Fprintf(&b, "<a href=\"%s#sha256=%s\"%s>%s</a><br />\n", address(f, filesHost, port), hex.EncodeToString(sum[:]), attrs, html.EscapeString(f.Name))
	}
	b.WriteString("</body></html>\n")
	return []byte(b.String())
}

// provenance serves a file's provenance at the integrity API's path, with an ETag and max-age=600 as pypi.org's; 404 for a file without.
func (s *Server) provenance(w http.ResponseWriter, r *http.Request, p string) {
	s.mu.Lock()
	var body []byte
	for project, files := range s.projects {
		for _, f := range files {
			if f.Provenance != nil && ProvenancePath(project, f) == p {
				body = f.Provenance
			}
		}
	}
	s.mu.Unlock()
	if body == nil {
		http.NotFound(w, r)
		return
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "max-age=600, public")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", MediaProvenance)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

func (s *Server) file(w http.ResponseWriter, r *http.Request, host, p string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, files := range s.projects {
		for _, f := range files {
			fh := f.Host
			if fh == "" {
				fh = s.filesHost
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
