// Package vsxstub is a counting test upstream of a VS Code extension remote (formats/vsx.md R-VSX-012 to R-VSX-016): a host that answers
// Open VSX's REST API as open-vsx.org does, over the versions a test adds, with each version's .vsix, .sha256 and .sigzip and the key
// that signs them (internal/formats/vsx/vsxtest). Every request is counted by its kind, path and status (test/stubkit), so a test asserts
// what the remote asked. It runs on TLS in the test process of the integration area vsxremote, where a client reaches its two hosts
// through DialOverride: the registry's and the content host its files redirect to, as open-vsx.org's redirect to
// openvsx.eclipsecontent.org; and as a process of its own in the cluster of the e2e set vsx (NewE2E, cmd/vsxstub), named by its Service.
//
//	GET https://open-vsx.localhost/<reg>/api/version                       ─▶ {"version": …}
//	GET https://open-vsx.localhost/<reg>/api/<ns>/<ext>                     ─▶ the newest version's object
//	GET https://open-vsx.localhost/<reg>/api/v2/-/query?namespaceName=…     ─▶ a page of every version, newest first
//	GET https://open-vsx.localhost/<reg>/api/v2/-/query?extensionUuid=…     ─▶ the newest version of the extension a test gave the UUID
//	GET https://open-vsx.localhost/<reg>/api/-/search?query=…               ─▶ the extensions whose ID holds the text, newest version each
//	GET https://open-vsx.localhost/<reg>/api/<ns>/<ext>[/<tp>]/<v>/file/<f> ─▶ the .vsix, .sha256, .sigzip, package.json,
//	                                                                          extension.vsixmanifest, README.md or icon.png; with Redirect
//	                                                                          302 to https://content.vsx.localhost/<reg>/… , which serves it
//	GET https://open-vsx.localhost/<reg>/api/-/public-key/<id>              ─▶ the key's PEM
//	what the registry does not hold                                         ─▶ 404 with Open VSX's JSON
//	Fail, Throttle                                                          ─▶ its status, 429 with Retry-After: 1
package vsxstub

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/stubkit"
)

// Host is the registry's host name, ContentHost the host its files redirect to.
const (
	Host        = "open-vsx.localhost"
	ContentHost = "content.vsx.localhost"
)

// LoopbackHosts are the names the stub's certificate holds.
func LoopbackHosts() []string { return []string{Host, ContentHost, "127.0.0.1"} }

// Kinds of the counted requests.
const (
	KindDocument = "document"
	KindPage     = "page"
	KindFile     = "file"
	KindKey      = "key"
	KindSearch   = "search"
	KindUUID     = "uuid"
)

// Version is a version of an extension for one target platform as the registry holds it.
type Version struct {
	vsxtest.Spec
	// Key signs the version's .vsix; nil lists no signature.
	Key *vsxtest.Key
	// Published is the timestamp of the version's object, as Open VSX writes it.
	Published string
	// Serve is the .vsix served in place of the spec's, with its .sha256 and signature; nil serves the spec's.
	Serve []byte
	// WrongSHA256 has the .sha256 state another digest; WrongSignature has the .sigzip sign other bytes.
	WrongSHA256, WrongSignature bool
	// Readme and Icon are the version's README.md and icon.png, listed and served where they are not empty.
	Readme string
	Icon   []byte
}

// file is the .vsix the registry serves for the version.
func (v Version) file() []byte {
	if v.Serve != nil {
		return v.Serve
	}
	return vsxtest.VSIX(v.Spec)
}

// registry is what one upstream holds: its versions, newest first, the keys it serves, whether its files redirect, the status every
// request answers with (0 for none) and the requests still to answer 429.
type registry struct {
	versions  []Version
	uuids     map[string]string
	keys      map[string]vsxtest.Key
	redirect  bool
	fail      int
	throttled int
}

// Server is the stub. Its zero value is not usable; call [New].
type Server struct {
	mu     sync.Mutex
	regs   map[string]*registry
	counts stubkit.Counter
	port   string
	// public is the host[:port] the objects' URLs name in place of Host and the listener's port (NewE2E): in the cluster the stub is
	// named by its Service.
	public string
}

// New creates a stub without registries.
func New() *Server { return &Server{regs: map[string]*registry{}} }

func (s *Server) change(reg string, fn func(r *registry)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.regs[reg] == nil {
		s.regs[reg] = &registry{keys: map[string]vsxtest.Key{}, uuids: map[string]string{}}
	}
	fn(s.regs[reg])
}

// Add adds versions to a registry, each as the newest, or replaces the one of its version and platform; the key of a signed one is
// served.
func (s *Server) Add(reg string, vs ...Version) {
	s.change(reg, func(g *registry) {
		for _, v := range vs {
			g.drop(v.Spec)
			g.versions = slices.Insert(g.versions, 0, v)
			if v.Key != nil {
				g.keys[v.Key.ID] = *v.Key
			}
		}
	})
}

// Drop removes a version of one platform: the registry no longer lists or serves it.
func (s *Server) Drop(reg string, spec vsxtest.Spec) {
	s.change(reg, func(g *registry) { g.drop(spec) })
}

func (g *registry) drop(spec vsxtest.Spec) {
	g.versions = slices.DeleteFunc(g.versions, func(v Version) bool { return v.VSIXPath() == spec.VSIXPath() })
}

// UUID gives an extension of a registry the UUID Open VSX knows it by, as api/v2/-/query?extensionUuid= finds it.
func (s *Server) UUID(reg, id, uuid string) {
	s.change(reg, func(g *registry) { g.uuids[strings.ToLower(uuid)] = id })
}

// ForgetKey has the registry answer 404 for a key it signed with.
func (s *Server) ForgetKey(reg, id string) { s.change(reg, func(g *registry) { delete(g.keys, id) }) }

// Redirect has a registry's files answer 302 to ContentHost, which serves them.
func (s *Server) Redirect(reg string, on bool) { s.change(reg, func(g *registry) { g.redirect = on }) }

// Fail has every request of a registry answer with the status; 0 ends it.
func (s *Server) Fail(reg string, status int) { s.change(reg, func(g *registry) { g.fail = status }) }

// Throttle has the next n requests of a registry answer 429 with Retry-After: 1.
func (s *Server) Throttle(reg string, n int) { s.change(reg, func(g *registry) { g.throttled = n }) }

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
		return nil, errors.New("vsxstub: a TLS certificate is required")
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

// URL is a registry's URL: "https://open-vsx.localhost:<port>/<reg>/".
func (r *Running) URL(reg string) string {
	return "https://" + net.JoinHostPort(Host, r.port) + "/" + reg + "/"
}

// DialOverride maps both hosts' "host:port" to the listener: app.Options.DialOverride of a replica.
func (r *Running) DialOverride() map[string]string {
	return map[string]string{net.JoinHostPort(Host, r.port): r.Addr, net.JoinHostPort(ContentHost, r.port): r.Addr}
}

// Close stops the listener.
func (r *Running) Close() error { return r.srv.Close() }

// base is a registry's URL as its objects name it.
func (s *Server) base(reg string) string {
	if s.public != "" {
		return "https://" + s.public + "/" + reg + "/"
	}
	return "https://" + net.JoinHostPort(Host, s.port) + "/" + reg + "/"
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reg, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	content := stubkit.HostName(r.Host) == ContentHost
	kind := KindDocument
	switch {
	case rest == "api/v2/-/query" && r.URL.Query().Has("extensionUuid"):
		kind = KindUUID
	case rest == "api/v2/-/query":
		kind = KindPage
	case rest == "api/-/search":
		kind = KindSearch
	case strings.Contains(rest, "/file/"):
		kind = KindFile
	case strings.HasPrefix(rest, "api/-/public-key/"):
		kind = KindKey
	}
	w, done := s.counts.Record(w, r, kind)
	defer done()
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.regs[reg]
	switch {
	case g == nil || r.Method != http.MethodGet:
		notFound(w, "")
	case g.fail != 0:
		w.WriteHeader(g.fail)
	case g.throttled > 0:
		g.throttled--
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusTooManyRequests)
	case kind == KindFile && g.redirect && !content:
		w.Header().Set("Location", "https://"+net.JoinHostPort(ContentHost, s.port)+r.URL.Path)
		w.WriteHeader(http.StatusFound)
	case content && kind != KindFile:
		notFound(w, "")
	case kind == KindFile:
		g.file(w, rest)
	case kind == KindKey:
		k, ok := g.keys[strings.TrimPrefix(rest, "api/-/public-key/")]
		if !ok {
			notFound(w, "")
			return
		}
		write(w, "application/x-pem-file", k.PEM())
	case kind == KindUUID:
		s.byUUID(w, reg, g, r.URL.Query().Get("extensionUuid"))
	case kind == KindSearch:
		q := r.URL.Query()
		size, _ := strconv.Atoi(q.Get("size"))
		offset, _ := strconv.Atoi(q.Get("offset"))
		s.search(w, reg, g, q.Get("query"), size, offset)
	case kind == KindPage:
		q := r.URL.Query()
		offset, _ := strconv.Atoi(q.Get("offset"))
		s.page(w, reg, g, q.Get("namespaceName"), q.Get("extensionName"), offset)
	case rest == "api/version":
		write(w, "application/json", []byte(`{"version":"0.29.0"}`))
	default:
		s.document(w, reg, g, rest)
	}
}

// of is the versions of an extension, newest first, its ID compared without case as Open VSX compares it.
func (g *registry) of(ns, name string) []Version {
	var out []Version
	for _, v := range g.versions {
		if strings.EqualFold(v.Namespace, ns) && strings.EqualFold(v.Name, name) {
			out = append(out, v)
		}
	}
	return out
}

// object is a version's object with the registry's file URLs, its README and icon among them where it has them.
func (s *Server) object(reg string, v Version) map[string]any {
	o := vsxtest.Object(s.base(reg), v.Spec, v.Key, v.Published)
	files, _ := o["files"].(map[string]any)
	if v.Readme != "" {
		files["readme"] = s.base(reg) + v.Dir() + "README.md"
	}
	if len(v.Icon) > 0 {
		files["icon"] = s.base(reg) + v.Dir() + "icon.png"
	}
	return o
}

// newest is the newest version of each extension, in the order of the registry's versions, newest first.
func (g *registry) newest() []Version {
	seen := map[string]bool{}
	var out []Version
	for _, v := range g.versions {
		if id := strings.ToLower(v.ID()); !seen[id] {
			seen[id] = true
			out = append(out, v)
		}
	}
	return out
}

// byUUID answers api/v2/-/query?extensionUuid=: the newest version's object of the extension of the UUID, none for a UUID it does not
// know.
func (s *Server) byUUID(w http.ResponseWriter, reg string, g *registry, uuid string) {
	var objects []map[string]any
	if id, ok := g.uuids[strings.ToLower(uuid)]; ok {
		ns, name, _ := strings.Cut(id, ".")
		if vs := g.of(ns, name); len(vs) > 0 {
			objects = append(objects, s.object(reg, vs[0]))
		}
	}
	write(w, "application/json", vsxtest.Page(0, len(objects), objects...))
}

// search answers api/-/search: the newest version of each extension whose ID holds the text, without case, as Open VSX's search entries.
func (s *Server) search(w http.ResponseWriter, reg string, g *registry, text string, size, offset int) {
	var hits []Version
	for _, v := range g.newest() {
		if strings.Contains(strings.ToLower(v.ID()), strings.ToLower(text)) {
			hits = append(hits, v)
		}
	}
	entries := []map[string]any{}
	for i := offset; i < len(hits) && i < offset+max(size, 1); i++ {
		v := hits[i]
		entries = append(entries, map[string]any{
			"url": s.base(reg) + "api/" + v.Namespace + "/" + v.Name, "files": map[string]any{"download": s.base(reg) + v.VSIXPath()},
			"name": v.Name, "namespace": v.Namespace, "version": v.Version, "timestamp": v.Published, "displayName": v.Name,
			"description": "An extension of a test.", "verified": false, "deprecated": false,
		})
	}
	write(w, "application/json", mustJSON(map[string]any{"offset": offset, "totalSize": len(hits), "extensions": entries}))
}

func (s *Server) document(w http.ResponseWriter, reg string, g *registry, p string) {
	parts := strings.Split(p, "/")
	if len(parts) != 3 || parts[0] != "api" {
		notFound(w, "")
		return
	}
	vs := g.of(parts[1], parts[2])
	if len(vs) == 0 {
		notFound(w, parts[1]+"."+parts[2])
		return
	}
	write(w, "application/json", vsxtest.Document(s.object(reg, vs[0])))
}

// page answers the versions from offset, at most 100, of the extension's in all.
func (s *Server) page(w http.ResponseWriter, reg string, g *registry, ns, name string, offset int) {
	vs := g.of(ns, name)
	var objects []map[string]any
	for i := offset; i < len(vs) && i < offset+100; i++ {
		objects = append(objects, s.object(reg, vs[i]))
	}
	write(w, "application/json", vsxtest.Page(offset, len(vs), objects...))
}

// file answers a version's .vsix, .sha256, .sigzip or one of its documents below p's directory.
func (g *registry) file(w http.ResponseWriter, p string) {
	for _, v := range g.versions {
		name, ok := strings.CutPrefix(p, v.Dir())
		if !ok {
			continue
		}
		data := v.file()
		switch name {
		case v.FileName(".vsix"):
			write(w, "application/octet-stream", data)
		case v.FileName(".sha256"):
			if v.WrongSHA256 {
				data = append(bytes.Clone(data), 0)
			}
			write(w, "text/plain", vsxtest.SHA256(data))
		case "package.json":
			write(w, "application/json", vsxtest.PackageJSON(v.Spec))
		case "extension.vsixmanifest":
			write(w, "application/xml", vsxtest.VSIXManifest(v.Spec))
		case "README.md":
			if v.Readme == "" {
				notFound(w, "")
				return
			}
			write(w, "text/markdown", []byte(v.Readme))
		case "icon.png":
			if len(v.Icon) == 0 {
				notFound(w, "")
				return
			}
			write(w, "image/png", v.Icon)
		case v.FileName(".sigzip"):
			if v.Key == nil {
				notFound(w, "")
				return
			}
			if v.WrongSignature {
				data = append(bytes.Clone(data), 0)
			}
			write(w, "application/zip", v.Key.Sigzip(data))
		default:
			continue
		}
		return
	}
	notFound(w, "")
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // maps of strings, numbers and booleans encode
	}
	return b
}

func write(w http.ResponseWriter, contentType string, b []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	_, _ = w.Write(b) //nolint:gosec // G705: a document or a file of the test extensions, written with its own Content-Type
}

// notFound is Open VSX's 404: its JSON naming the extension, or the empty error of a path it does not know.
func notFound(w http.ResponseWriter, id string) {
	body := []byte(`{"error":"Not Found"}`)
	if id != "" {
		body = vsxtest.NotFoundJSON(id)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write(body) //nolint:gosec // G705: Open VSX's 404 JSON, the ID encoded by encoding/json
}
