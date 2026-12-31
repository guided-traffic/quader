// Package docserver serves Quader's documentation site under /docs/ (R-API-054, Q-UI-1669): the documents internal/manual lays out
// from the embedded sources, and the site's hashed styles, script and fonts below /docs/_/. It belongs to the family ui, so every
// role that serves the UI serves it.
//
// Behaviour:
//   - /docs/ is the home page, /docs/<section>/ a section's index, /docs/<section>/<page> a page; /docs/<section> redirects to
//     /docs/<section>/, and any other address is the site's 404 page in the layout.
//   - A page is read under the gate of the management API's public reads (Q-UI-1676): a signed-in caller, or an anonymous one
//     while the installation has public content (R-AUTH-037); any other caller gets the sign-in page (401), and so does a request the
//     authentication stage refused, through the site's error shape (WriteError): the page of an ended session for its cookie. Any other
//     error of the chain answers a browser's request for a document with the site's error page, everything else with the problem
//     body every UI route answers (Q-UI-1878). The header shows the
//     binary's version only where GET /api/v1/system/version would answer the caller. The root element carries the colour scheme
//     stored in the caller's account, which a choice made in the site's own toggle overrides in the browser, and the theme of the
//     page: the reader's own, else the installation's (R-UI-293, R-UI-294); every page has one, the sign-in page included.
//   - Every document is rendered once, on the first request that needs it (Q-OPS-157), carries an entity tag of the site and the
//     caller's variant, is revalidated (Cache-Control: private, no-cache), and has a Content-Security-Policy of its own with a fresh
//     nonce, no inline script and Trusted Types required.
//   - A file below /docs/_/ is served from the binary's build and cached as immutable when its name is hashed; a hashed file the
//     build lacks, asked for by a page of the other release of a rolling upgrade, is read from the UI's shared asset store, where
//     the replicas publish the docs' files beside the UI's (R-HA-020).
//   - The search index (/docs/_/search-<hash>.json, Q-UI-1675) is rendered with the site and stands behind the pages' gate (401
//     without a body for a caller the pages refuse); it is sent compressed to a browser that takes gzip and kept by the browser
//     alone. The index of the other release comes from the shared store, where its replicas publish it once their site is rendered.
package docserver

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"html"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/manual"
	"github.com/guided-traffic/quader/internal/webui"
)

// MountPath is the path prefix the handler serves. Register it as "/docs/".
const MountPath = "/docs/"

// StoreDir is the directory under which the replicas publish the site's hashed files to the UI's shared asset store, in place
// of a UI locale.
const StoreDir = "docs"

// sharedTimeout bounds what a file from the shared store may cost a request.
const sharedTimeout = 10 * time.Second

// Options configures New.
type Options struct {
	// Load produces the site; it is called on every request for a document and should render once (sync.OnceValues).
	// Required.
	Load func() (*manual.Site, error)
	// Assets is the site's build (internal/manual/dist), rooted as the files below /docs/_/. Required.
	Assets fs.FS
	// PublicContent reports whether the endpoint of the request shows public content to anonymous callers (R-AUTH-037): an
	// anonymous caller reads the documentation only then. Optional; nil admits signed-in callers alone.
	PublicContent func(ctx context.Context) bool
	// Version is the label of the header, shown to a signed-in caller and, with PublicVersion (system.public_version), to an
	// anonymous one: where GET /api/v1/system/version answers the caller. Optional; empty shows none.
	Version       string
	PublicVersion bool
	// Look returns the caller's look: the colour scheme stored in the account ("light", "dark" or "") and the theme of the page,
	// the reader's own or else the installation's ("cold", "warm"). Optional; nil leaves both to the stylesheet.
	Look func(r *http.Request) (scheme, theme string)
	// Shared is the UI's shared asset store. Optional; nil answers a hashed file the build lacks 404.
	Shared webui.Shared
	// OnSharedError is told about a store that could not be asked, which the request answers 503. Optional.
	OnSharedError func(path string, err error)
	// OnLoadError is told about a site that could not be rendered, which the request answers 503. Optional.
	OnLoadError func(err error)
}

// Handler serves the site. It is safe for concurrent use.
type Handler struct{ o Options }

// New validates the options and returns the handler.
func New(o Options) (*Handler, error) {
	if o.Load == nil || o.Assets == nil {
		return nil, errors.New("docserver: Load and Assets are required")
	}
	return &Handler{o: o}, nil
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		plain(w, http.StatusMethodNotAllowed)
		return
	}
	rest, ok := strings.CutPrefix(r.URL.Path, MountPath)
	if !ok {
		plain(w, http.StatusNotFound)
		return
	}
	name, isAsset := strings.CutPrefix(rest, manual.AssetDir)
	if isAsset && !isIndex(name) {
		h.serveAsset(w, r, name)
		return
	}
	site, ok := h.site(w)
	if !ok {
		return
	}
	// The gate of the management API's public reads (Q-UI-1676): the stage has authenticated the caller, a session cookie
	// included (R-AUTH-001 item 3). The search index holds the pages' text, so it stands behind the same gate.
	anonymous := caller.PrincipalFrom(r.Context()).Anonymous
	if anonymous && (h.o.PublicContent == nil || !h.o.PublicContent(r.Context())) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="quader"`)
		if isAsset {
			plain(w, http.StatusUnauthorized)
			return
		}
		h.write(w, r, site, site.SignIn(), false)
		return
	}
	if isAsset {
		h.serveIndex(w, r, site, name)
		return
	}
	doc, found := site.Document(rest)
	if !found {
		// A section's address without its slash: the redirect names the section of the site, never the request's text.
		for _, sec := range site.Manual().Sections() {
			if sec.ID == rest {
				http.Redirect(w, r, MountPath+sec.ID+"/", http.StatusMovedPermanently)
				return
			}
		}
		doc = site.NotFound()
	}
	show := h.o.Version != "" && (!anonymous || h.o.PublicVersion)
	h.write(w, r, site, doc, show)
}

// WriteError is the error shape of /docs/ (httpserver.Router.HandleErrorShape): it renders the refusals of the chain's stages on
// the site. A browser tab gets a page, never a problem body: a request the authentication stage refused gets the sign-in page,
// 401 with the stage's challenge, and the page that says the session has ended for the cookie of an ended session (R-API-054,
// R-UI-004); the files below /docs/_/ are served to every caller, so the stylesheet of that page is too, and the search index
// answers 401 without a body. Any other error answers a GET or HEAD of a document whose Accept header prefers HTML (a browser's
// navigation) with the site's error page under the problem's status and headers (Q-UI-1878); every other request, a file below
// /docs/_/ and the search index included, gets the problem body every UI route answers.
func (h *Handler) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	e, ok := errs.As(err)
	document := r.Method == http.MethodGet || r.Method == http.MethodHead
	rest, _ := strings.CutPrefix(r.URL.Path, MountPath)
	if !ok || e.Kind != errs.Unauthenticated || !document {
		if !document || strings.HasPrefix(rest, manual.AssetDir) || !httpserver.PrefersHTML(r.Header.Get("Accept")) || !h.errorPage(w, r, err) {
			errs.Write(w, r, err, httpserver.RequestID(r.Context()), httpserver.Logger(r.Context()))
		}
		return
	}
	if name, isAsset := strings.CutPrefix(rest, manual.AssetDir); isAsset && !isIndex(name) {
		h.serveAsset(w, r, name)
		return
	}
	challenge := e.Challenge
	if challenge == "" {
		challenge = `Bearer realm="quader"`
	}
	w.Header().Set("WWW-Authenticate", challenge)
	site, ok := h.site(w)
	if !ok {
		return
	}
	doc := site.SignIn()
	if e.Code == errs.CodeSessionExpired {
		doc = site.SessionEnded()
	}
	if doc == nil || strings.HasPrefix(rest, manual.AssetDir) {
		plain(w, http.StatusUnauthorized)
		return
	}
	h.write(w, r, site, doc, false)
}

// errorPage answers with the site's error page for err (Q-UI-1878): the problem's title, sentence and request ID, its status and the
// headers its kind requires, no-store, and the log line of any answered error. It reports false, having written nothing, when the
// site or the page cannot be rendered, and the caller answers the problem body.
func (h *Handler) errorPage(w http.ResponseWriter, r *http.Request, err error) bool {
	site, lerr := h.o.Load()
	if lerr != nil || site == nil {
		return false
	}
	rid := httpserver.RequestID(r.Context())
	p, _ := errs.ProblemFor(r, err, rid)
	doc, derr := site.Error(p.Status, p.Title, p.Detail, p.RequestID)
	if derr != nil {
		return false
	}
	p, e := errs.PrepareAnswer(w, r, err, rid)
	nonce := rand.Text()
	body := fillSlots(doc.Body, "", h.look(r), nonce)
	hd := w.Header()
	hd.Set("Content-Security-Policy", manual.ContentSecurityPolicy(nonce))
	hd.Set("Content-Type", "text/html; charset=utf-8")
	hd.Set("Content-Length", strconv.Itoa(len(body)))
	hd.Set("Cache-Control", "no-store")
	hd.Set("Referrer-Policy", "same-origin")
	hd.Set("Cross-Origin-Opener-Policy", "same-origin")
	w.WriteHeader(doc.Status)
	if r.Method != http.MethodHead {
		// #nosec G705 -- the binary's own document; the problem's title, sentence and request ID are escaped by the layout's template
		_, _ = w.Write(body)
	}
	errs.LogAnswer(httpserver.Logger(r.Context()), r, rid, p, e)
	return true
}

// look is the caller's colour scheme and theme, each a name of its few values or "".
type look struct{ scheme, theme string }

// themeName is the shape of a theme's name; the root element takes nothing else.
var themeName = regexp.MustCompile(`^[a-z]{1,16}$`)

// look answers the look of r's page (Options.Look), with any answer that is no scheme's or theme's name left out.
func (h *Handler) look(r *http.Request) look {
	if h.o.Look == nil {
		return look{}
	}
	scheme, theme := h.o.Look(r)
	var l look
	if scheme == "light" || scheme == "dark" {
		l.scheme = scheme
	}
	if themeName.MatchString(theme) {
		l.theme = theme
	}
	return l
}

// fillSlots fills the slots of a document: the version label (HTML), the scheme and the theme of the root element and the nonce
// of the answer's CSP.
func fillSlots(body []byte, version string, l look, nonce string) []byte {
	body = bytes.Replace(body, []byte(manual.VersionSlot), []byte(version), 1)
	body = bytes.Replace(body, []byte(manual.SchemeSlot), []byte(l.scheme), 1)
	body = bytes.Replace(body, []byte(manual.ThemeSlot), []byte(l.theme), 1)
	return bytes.ReplaceAll(body, []byte(manual.NonceSlot), []byte(nonce))
}

// site is the rendered site, or false after it answered 503.
func (h *Handler) site(w http.ResponseWriter) (*manual.Site, bool) {
	site, err := h.o.Load()
	if err != nil || site == nil {
		if h.o.OnLoadError != nil && err != nil {
			h.o.OnLoadError(err)
		}
		plain(w, http.StatusServiceUnavailable)
		return nil, false
	}
	return site, true
}

// isIndex reports whether a name below the asset directory is a search index's (Q-UI-1675).
func isIndex(name string) bool {
	return strings.HasPrefix(name, manual.SearchIndexPrefix) && strings.HasSuffix(name, ".json") && !strings.Contains(name, "/")
}

// indexCache is the Cache-Control of a search index: hashed, so immutable, and for the caller alone, who passed the gate.
const indexCache = "private, max-age=31536000, immutable"

// serveIndex serves the site's search index, compressed for a browser that takes gzip, or the index of the other release of a
// rolling upgrade from the shared store.
func (h *Handler) serveIndex(w http.ResponseWriter, r *http.Request, site *manual.Site, name string) {
	own, data, gzipped := site.SearchIndex()
	if name != own {
		h.serveShared(w, r, name, indexCache)
		return
	}
	hd := w.Header()
	hd.Set("Content-Type", "application/json")
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Cache-Control", indexCache)
	hd.Set("Vary", "Accept-Encoding")
	if acceptsGzip(r.Header.Get("Accept-Encoding")) {
		hd.Set("Content-Encoding", "gzip")
		data = gzipped
	}
	hd.Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

// acceptsGzip reports whether an Accept-Encoding header admits gzip.
func acceptsGzip(header string) bool {
	for t := range strings.SplitSeq(header, ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(t), ";")
		if !strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			continue
		}
		q, found := strings.CutPrefix(strings.ReplaceAll(params, " ", ""), "q=")
		if !found {
			return true
		}
		v, err := strconv.ParseFloat(q, 64)
		return err == nil && v > 0
	}
	return false
}

// write writes a document with its slots filled and the headers of a document.
func (h *Handler) write(w http.ResponseWriter, r *http.Request, site *manual.Site, doc *manual.Document, showVersion bool) {
	hd := w.Header()
	variant := "a"
	if showVersion {
		variant = "v"
	}
	l := h.look(r)
	etag := strings.TrimSuffix(site.ETag(), `"`) + "-" + variant + l.scheme + "-" + l.theme + `"`
	hd.Set("ETag", etag)
	hd.Set("Cache-Control", "private, no-cache")
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Referrer-Policy", "same-origin")
	hd.Set("Cross-Origin-Opener-Policy", "same-origin")
	// A 304 carries no CSP: the browser keeps the stored one, whose nonce is the stored document's.
	if doc.Status == http.StatusOK && etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	nonce := rand.Text()
	hd.Set("Content-Security-Policy", manual.ContentSecurityPolicy(nonce))
	version := ""
	if showVersion {
		version = `<span class="docs-version" title="The version of this installation">` + html.EscapeString(h.o.Version) + "</span>"
	}
	body := fillSlots(doc.Body, version, l, nonce)
	hd.Set("Content-Type", "text/html; charset=utf-8")
	hd.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(doc.Status)
	if r.Method != http.MethodHead {
		// #nosec G705 -- the binary's own document; what it takes from the request is a scheme of two values, a theme's lower-case name and the escaped version
		_, _ = w.Write(body)
	}
}

// etagMatches reports whether an If-None-Match header names etag (or is *).
func etagMatches(header, etag string) bool {
	for t := range strings.SplitSeq(header, ",") {
		t = strings.TrimSpace(t)
		if t == "*" || strings.TrimPrefix(t, "W/") == etag {
			return true
		}
	}
	return false
}

// serveAsset serves a file of the site's build, or a hashed file of the other release from the shared store.
func (h *Handler) serveAsset(w http.ResponseWriter, r *http.Request, name string) {
	if !fs.ValidPath(name) || name == "." || strings.HasSuffix(name, ".go") || strings.HasPrefix(path.Base(name), ".") {
		plain(w, http.StatusNotFound)
		return
	}
	if data, err := fs.ReadFile(h.o.Assets, name); err == nil {
		serveFile(w, r, name, data)
		return
	}
	h.serveShared(w, r, name, "")
}

// serveShared serves a hashed file of the other release from the shared store; cache, when not empty, is its Cache-Control.
func (h *Handler) serveShared(w http.ResponseWriter, r *http.Request, name, cache string) {
	if h.o.Shared == nil || !webui.IsHashed(name) {
		plain(w, http.StatusNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), sharedTimeout)
	defer cancel()
	data, err := h.o.Shared.Asset(ctx, StoreDir, name)
	switch {
	case errors.Is(err, webui.ErrNotShared):
		plain(w, http.StatusNotFound)
	case err != nil:
		if h.o.OnSharedError != nil {
			h.o.OnSharedError(name, err)
		}
		plain(w, http.StatusServiceUnavailable)
	default:
		if cache != "" {
			w.Header().Set("Cache-Control", cache)
		}
		serveFile(w, r, name, data)
	}
}

// serveFile writes a file with its type, nosniff, the policy of a file (webui.FileCSP), and immutable caching for a hashed name,
// revalidation for any other; a Cache-Control the caller set stands.
func serveFile(w http.ResponseWriter, r *http.Request, name string, data []byte) {
	hd := w.Header()
	ct := mime.TypeByExtension(path.Ext(name))
	switch path.Ext(name) {
	case ".js":
		ct = "text/javascript; charset=utf-8"
	case ".css":
		ct = "text/css; charset=utf-8"
	case ".txt":
		ct = "text/plain; charset=utf-8"
	case ".woff2":
		ct = "font/woff2"
	case ".json":
		ct = "application/json"
	}
	if ct == "" {
		ct = "application/octet-stream"
	}
	hd.Set("Content-Type", ct)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", webui.FileCSP)
	switch {
	case hd.Get("Cache-Control") != "":
	case webui.IsHashed(name):
		hd.Set("Cache-Control", "public, max-age=31536000, immutable")
	default:
		hd.Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, path.Base(name), time.Time{}, bytes.NewReader(data))
}

// plain writes a short text answer for a status that has no page: a method, a file, the store or the site that failed.
func plain(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, http.StatusText(status)+"\n")
}

// HashedFiles lists the hashed files of the site's build as files of the shared asset store's directory StoreDir, for the
// replicas to publish beside the UI's (R-HA-020).
func HashedFiles(assets fs.FS) ([]webui.File, error) {
	var out []webui.File
	err := fs.WalkDir(assets, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !webui.IsHashed(p) {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out = append(out, webui.File{Locale: StoreDir, Path: p, Size: info.Size()})
		return nil
	})
	return out, err
}
