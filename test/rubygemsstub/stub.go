// Package rubygemsstub is a counting test upstream of rubygems.org (formats/rubygems.md R-GEMS-015 to R-GEMS-017): the compact index on
// the host index.rubygems.org and the files on the host rubygems.org, as rubygems.org splits them. Every request is counted by host, path,
// authorization scheme and status (test/stubkit), so a test asserts what the remote asked and what it was answered. It runs on TLS in the
// test process of the integration areas rubygemsremote and rubygemsvirtual, where a client reaches its two hosts through DialOverride, and
// as the program cmd/rubygemsstub behind one Service in the e2e set rubygems (NewE2E, deploy/dev/rubygemsstub.yaml), where its two hosts
// are one, as on a gem server other than rubygems.org.
//
//	GET https://index.rubygems.org/versions      ─▶ the append-only file: Range, ETag, Repr-Digest; Publish and Remove append a line,
//	                                                Rewrite writes it anew as the month's recalculation does
//	GET https://index.rubygems.org/info/<name>   ─▶ a line per version with its .gem's checksum; Fail: the status set for the gem
//	GET https://index.rubygems.org/names         ─▶ the names
//	GET https://rubygems.org/gems/<full>.gem     ─▶ the .gem; Tampered: its last byte flipped; one it does not hold: 403 application/xml
//	GET https://rubygems.org/quick/Marshal.4.8/<full>.gemspec.rz ─▶ the version's RZ, else a few deflated bytes; one it does not hold:
//	                                                403 application/xml
//	GET https://rubygems.org/specs.4.8.gz        ─▶ a few gzipped bytes
//	GET https://rubygems.org/versions            ─▶ the same versions, as rubygems.org serves it on its own host too [V-live]: the
//	                                                connection test's probe, counted apart from the remote's reads (KindSourceVersions)
//	GET https://rubygems.org/api/v1/search.json  ─▶ the gems whose name holds the query, as gem search reads them, 30 at most
//
// Any other path of the index on the files host, or of a file on the index host, is 404: a remote that asks the wrong host fails. The two
// host names are the defaults of [Config].
package rubygemsstub

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"crypto/md5" //nolint:gosec // the compact index names an info file by its MD5
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/test/stubkit"
)

// The stub's host names: rubygems.org's files host and its index host.
const (
	FilesHost = "rubygems.org"
	IndexHost = "index.rubygems.org"
)

// LoopbackHosts are the names a certificate of the stub needs, and the loopback address.
func LoopbackHosts() []string { return []string{FilesHost, IndexHost, "127.0.0.1"} }

// Kinds of the counted requests.
const (
	KindVersions = "versions"
	KindInfo     = "info"
	KindNames    = "names"
	KindGem      = "gem"
	KindRZ       = "rz"
	KindSpecs    = "specs"
	// KindSourceVersions is versions asked of the files host, which the connection test asks; KindSearch the search API.
	KindSourceVersions = "source-versions"
	KindSearch         = "search"
)

// Version is one file of a version of a gem: its pure .gem, or with Part one of a platform.
type Version struct {
	Version string
	Body    []byte
	// Part is the last part of the file's name as rubygems.org lists it, "" for the pure .gem: a platform or a content address, whose line
	// names BuiltFor, the platform of its specification, under the key platform.
	Part, BuiltFor string
	// Tampered serves bytes that differ from Body in their last byte; Missing lists the version and serves no file, as a .gem the
	// store lost.
	Tampered, Missing bool
	// RZ is the version's quick/Marshal.4.8 file; nil serves a few deflated bytes no client loads.
	RZ []byte
}

// entry is the file as versions and info list it: <version> or <version>-<part>.
func (v Version) entry() string {
	if v.Part == "" {
		return v.Version
	}
	return v.Version + "-" + v.Part
}

func (v Version) checksum() string {
	sum := sha256.Sum256(v.Body)
	return hex.EncodeToString(sum[:])
}

// Config names the stub's hosts.
type Config struct {
	// IndexHost and FilesHost are the host names of the compact index and of the files; empty is IndexHost and FilesHost. The same name
	// for both serves the whole source on one host, as a gem server other than rubygems.org does.
	IndexHost, FilesHost string
}

// Server is the stub. Its zero value is not usable; call [New] or [NewWith].
type Server struct {
	mu       sync.Mutex
	gems     map[string][]Version
	fail     map[string]int
	versions []byte
	port     string
	index    string
	files    string
	counts   stubkit.Counter
}

// New creates a stub of the default hosts without gems, its versions file of the header alone.
func New() *Server { return NewWith(Config{}) }

// NewWith creates a stub of the configuration's hosts without gems.
func NewWith(cfg Config) *Server {
	s := &Server{gems: map[string][]Version{}, fail: map[string]int{}, index: IndexHost, files: FilesHost}
	if cfg.IndexHost != "" {
		s.index = strings.ToLower(cfg.IndexHost)
	}
	if cfg.FilesHost != "" {
		s.files = strings.ToLower(cfg.FilesHost)
	}
	s.versions = []byte(header(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)))
	return s
}

func header(at time.Time) string { return "created_at: " + at.UTC().Format(time.RFC3339) + "\n---\n" }

// Publish adds versions to a gem, the oldest first, and appends their line to versions as rubygems.org does at a push.
func (s *Server) Publish(name string, vs ...Version) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gems[name] = append(s.gems[name], vs...)
	nums := make([]string, len(vs))
	for i, v := range vs {
		nums[i] = v.entry()
	}
	s.versions = append(s.versions, name+" "+strings.Join(nums, ",")+" "+s.md5(name)+"\n"...)
}

// Remove takes a version with all its files out of a gem's info file, as a yank does, and appends its line "-<version>" to versions.
func (s *Server) Remove(name, version string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gems[name] = slices.DeleteFunc(s.gems[name], func(v Version) bool { return v.Version == version })
	s.versions = append(s.versions, name+" -"+version+" "+s.md5(name)+"\n"...)
}

// Rewrite writes versions anew, one line per gem, as rubygems.org's monthly recalculation does.
func (s *Server) Rewrite(at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var b strings.Builder
	b.WriteString(header(at))
	for _, name := range s.names() {
		var nums []string
		for _, v := range s.gems[name] {
			nums = append(nums, v.entry())
		}
		b.WriteString(name + " " + strings.Join(nums, ",") + " " + s.md5(name) + "\n")
	}
	s.versions = []byte(b.String())
}

// Fail makes a gem's info file answer the status; 0 serves it again.
func (s *Server) Fail(name string, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if status == 0 {
		delete(s.fail, name)
		return
	}
	s.fail[name] = status
}

// Versions is the stub's versions file as it stands.
func (s *Server) Versions() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.versions)
}

// Info is a gem's info file as it stands.
func (s *Server) Info(name string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.info(name)
}

// Line is the info line of a version as the stub writes it.
func Line(v Version) string {
	line := v.entry() + " |checksum:" + v.checksum()
	if v.BuiltFor != "" {
		line += ",platform:" + v.BuiltFor
	}
	return line + ",created_at:2026-12-01T10:00:00Z"
}

// Counts is a snapshot of the counted requests; Reset zeroes them.
func (s *Server) Counts() stubkit.Counts { return s.counts.Snapshot() }
func (s *Server) Reset()                 { s.counts.Reset() }

func (s *Server) info(name string) []byte {
	var b strings.Builder
	b.WriteString("---\n")
	for _, v := range s.gems[name] {
		b.WriteString(Line(v) + "\n")
	}
	return []byte(b.String())
}

func (s *Server) md5(name string) string {
	sum := md5.Sum(s.info(name)) //nolint:gosec // the compact index's own digest
	return hex.EncodeToString(sum[:])
}

func (s *Server) names() []string {
	out := make([]string, 0, len(s.gems))
	for n := range s.gems {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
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
		return nil, errors.New("rubygemsstub: a TLS certificate is required")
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

// URL is the source URL a remote names: "https://rubygems.org:<port>/".
func (r *Running) URL() string { return "https://" + r.HostPort(FilesHost) + "/" }

// DialOverride maps each of the stub's "host:port" to the listener: app.Options.DialOverride of a replica.
func (r *Running) DialOverride() map[string]string {
	return map[string]string{r.HostPort(FilesHost): r.Addr, r.HostPort(IndexHost): r.Addr}
}

// HostPort is a host of the stub with the listener's port.
func (r *Running) HostPort(host string) string { return net.JoinHostPort(host, r.port) }

// Close stops the listener.
func (r *Running) Close() error { return r.srv.Close() }

// kindOf is the kind of a request by its host and path; on one host for both, versions is the index's.
func (s *Server) kindOf(host, p string) string {
	switch {
	case host == s.index && p == "versions":
		return KindVersions
	case host == s.index && p == "names":
		return KindNames
	case host == s.index && strings.HasPrefix(p, "info/"):
		return KindInfo
	case host == s.files && strings.HasPrefix(p, "gems/") && strings.HasSuffix(p, ".gem"):
		return KindGem
	case host == s.files && strings.HasPrefix(p, "quick/Marshal.4.8/") && strings.HasSuffix(p, ".gemspec.rz"):
		return KindRZ
	case host == s.files && p == "specs.4.8.gz":
		return KindSpecs
	case host == s.files && p == "versions":
		return KindSourceVersions
	case host == s.files && p == "api/v1/search.json":
		return KindSearch
	}
	return "other"
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/")
	kind := s.kindOf(stubkit.HostName(r.Host), p)
	w, done := s.counts.Record(w, r, kind)
	defer done()
	s.mu.Lock()
	defer s.mu.Unlock()
	switch kind {
	case KindVersions, KindSourceVersions:
		serveDoc(w, r, "text/plain; charset=utf-8", s.versions)
	case KindSearch:
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(s.search(r.URL.Query().Get("query")))
	case KindNames:
		serveDoc(w, r, "text/plain; charset=utf-8", []byte("---\n"+strings.Join(s.names(), "\n")+"\n"))
	case KindInfo:
		name := strings.TrimPrefix(p, "info/")
		if st := s.fail[name]; st != 0 {
			http.Error(w, http.StatusText(st), st)
			return
		}
		if _, ok := s.gems[name]; !ok {
			http.Error(w, "This gem could not be found", http.StatusNotFound)
			return
		}
		serveDoc(w, r, "text/plain; charset=utf-8", s.info(name))
	case KindGem:
		v, ok := s.find(strings.TrimSuffix(strings.TrimPrefix(p, "gems/"), ".gem"))
		if !ok {
			denied(w)
			return
		}
		body := slices.Clone(v.Body)
		if v.Tampered {
			body[len(body)-1] ^= 0xff
		}
		serveDoc(w, r, "application/octet-stream", body)
	case KindRZ:
		full := strings.TrimSuffix(strings.TrimPrefix(p, "quick/Marshal.4.8/"), ".gemspec.rz")
		v, ok := s.find(full)
		if !ok {
			denied(w)
			return
		}
		rz := v.RZ
		if rz == nil {
			rz = deflate("rz of " + full)
		}
		serveDoc(w, r, "application/octet-stream", rz)
	case KindSpecs:
		serveDoc(w, r, "application/octet-stream", gzipped("specs of the stub"))
	default:
		http.NotFound(w, r)
	}
}

// searchHit is a gem of the search API's answer, the members gem search reads.
type searchHit struct {
	Name      string `json:"name"`
	Info      string `json:"info"`
	Version   string `json:"version"`
	Downloads int    `json:"downloads"`
}

// search is the page of the search API for a query: the gems whose name holds it, in the order of their names, 30 at most.
func (s *Server) search(query string) []searchHit {
	out := []searchHit{}
	for _, name := range s.names() {
		vs := s.gems[name]
		if len(out) == 30 || len(vs) == 0 || !strings.Contains(strings.ToLower(name), strings.ToLower(query)) {
			continue
		}
		out = append(out, searchHit{Name: name, Info: "The gem " + name + ".", Version: vs[len(vs)-1].Version, Downloads: 100 * len(vs)})
	}
	return out
}

// find is the file of a gem the stub holds, by its name without .gem.
func (s *Server) find(full string) (Version, bool) {
	for name, vs := range s.gems {
		for _, v := range vs {
			if name+"-"+v.entry() == full && !v.Missing {
				return v, true
			}
		}
	}
	return Version{}, false
}

// serveDoc answers as rubygems.org does: an ETag, the whole document's Repr-Digest, and Range and If-None-Match by net/http.
func serveDoc(w http.ResponseWriter, r *http.Request, ctype string, b []byte) {
	sum := sha256.Sum256(b)
	m := md5.Sum(b) //nolint:gosec // rubygems.org's ETag is the MD5 of the file
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("ETag", `"`+hex.EncodeToString(m[:])+`"`)
	w.Header().Set("Repr-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(sum[:])+":")
	w.Header().Set("Cache-Control", "max-age=60, public")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
}

// denied is the answer of rubygems.org's store to a file it does not hold [V-live].
func denied(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>` + "\n<Error><Code>AccessDenied</Code><Message>Access Denied</Message></Error>"))
}

func deflate(s string) []byte {
	var b bytes.Buffer
	z := zlib.NewWriter(&b)
	_, _ = z.Write([]byte(s))
	_ = z.Close()
	return b.Bytes()
}

func gzipped(s string) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	_, _ = z.Write([]byte(s))
	_ = z.Close()
	return b.Bytes()
}
