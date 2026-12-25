// Package webui serves the embedded Angular UI under /ui/{locale}/ (R-ARCH-004, R-UI-001).
//
// Mount the handler at the pattern "/ui/" of the client listener without stripping the prefix:
//
//	h, err := webui.New(webui.Options{Locales: []string{"en", "de"}, DefaultLocale: "en"})
//	mux.Handle("/ui/", h)
//
// Behavior:
//   - /ui/ and /ui/<route> without a locale redirect (302) to the same route under the preferred
//     locale: Options.Preference, then Accept-Language, then Options.InstallationLocale, then Options.DefaultLocale.
//   - /ui/<locale> redirects to /ui/<locale>/.
//   - /ui/<locale>/<file> serves the file; hashed build output is cached as immutable, other
//     files are revalidated. A hashed file the bundle lacks is served from Options.Shared, the
//     store every release's replicas publish their hashed files to (R-HA-020, Q-HA-120). Any
//     other missing path whose last segment has an extension is a 404, except below `packages/`, where a dot belongs to a package name.
//   - every other path under a locale is a client-side route and answers with the locale's
//     index.html (SPA fallback), with a fresh CSP nonce, the theme of Options.Theme in its root element and the document headers of
//     R-UI-001.
package webui

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// NoncePlaceholder is the literal in index.html that is replaced with the per-response nonce. The
// Angular build copies it into the nonce attribute of every script and style tag it writes.
const NoncePlaceholder = "QUADER_CSP_NONCE"

// MountPath is the path prefix the handler serves. Register it as "/ui/".
const MountPath = "/ui/"

// The slots of a document that [Options.Page] fills: a comment in the head of index.html and one in its root element.
const (
	HeadSlot = "<!--QUADER_HEAD-->"
	PageSlot = "<!--QUADER_PAGE-->"
)

// ThemeSlot is the value of the data-theme attribute of a document's root element (`<html data-theme="QUADER_THEME">`), which
// [Options.Theme] fills before the first paint (R-UI-293); a document without the slot is left as it is.
const ThemeSlot = "QUADER_THEME"

// themeName is what a theme may be: the slot is an attribute's value, so nothing else is written into it.
var themeName = regexp.MustCompile(`^[a-z]{1,16}$`)

// Fill is what [Options.Page] answers for a document: its status, 0 for 200, and the bytes that replace [HeadSlot] and
// [PageSlot]. The bytes are written as they are: the caller escapes what it puts in.
type Fill struct {
	Status int
	Head   []byte
	Body   []byte
}

// Options configures New.
type Options struct {
	// Locales are the served locale codes (ui.locales), for example ["en", "de"]. Required.
	Locales []string
	// DefaultLocale (ui.default_locale) must be one of Locales. Required.
	DefaultLocale string
	// InstallationLocale answers the installation's language where it can change while the replica runs: the Bastion's comes with its
	// configuration (R-BAS-128). It goes before DefaultLocale; a value outside Locales is ignored. Optional.
	InstallationLocale func() string
	// ImageOrigins are exact https origins added to the CSP img-src
	// (ui.readme.external_image_origins and server.content_base_url). Optional.
	ImageOrigins []string
	// Preference returns the signed-in user's locale preference (R-API-021) or "". Optional;
	// a value outside Locales is ignored.
	Preference func(r *http.Request) string
	// Assets is the build the handler serves, rooted like a dist/ directory: <locale>/index.html per locale, or a single
	// index.html as placeholder. Required: the main installation passes its build (internal/webui/dist), the Bastion its own
	// (internal/bastion/gui, R-BAS-116), and tests a tree of their own.
	Assets fs.FS
	// CSP replaces the Content-Security-Policy of the documents (R-UI-001): a policy with %[1]s wherever the per-response nonce goes.
	// ImageOrigins is then not used. Optional; the Bastion's web interface sets its stricter policy (R-BAS-117).
	CSP string
	// ReferrerPolicy replaces the Referrer-Policy of the documents, same-origin by default. Optional.
	ReferrerPolicy string
	// Page is called before a document (a locale's index.html) is written, with the locale and the nonce of the response: it may
	// set headers and returns the status (0 for 200) and what fills the document's two slots, [HeadSlot] in its head and
	// [PageSlot] in its root element; a slot without a fill stays the comment it is. Optional; the Bastion answers a page 503 while
	// it holds no state to show (R-BAS-117) and fills the slots with the page's head and text from its catalogue (R-BAS-121).
	Page func(w http.ResponseWriter, r *http.Request, locale, nonce string) Fill
	// Problem writes an error answer of the handler (a method it does not serve, a file it does not hold, the shared store that
	// could not be asked) in place of its minimal problem details. Optional; the Bastion renders its own (Q-BAS-321).
	Problem func(w http.ResponseWriter, r *http.Request, status int)
	// Shared is the shared asset store (R-HA-020, Q-HA-120): a hashed file the bundle lacks is
	// looked up there. Optional; nil answers such a file 404, as a replica without the store did.
	Shared Shared
	// OnSharedError is told about a store that could not be asked, which the request answers 503.
	// Optional; the app logs it.
	OnSharedError func(locale, path string, err error)
	// Build names the build of Assets ([BuildOf]): every document carries it in a meta element [BuildMeta] at [HeadSlot], so that
	// the window knows the build it runs (R-UI-213). Optional; the main installation passes it, the Bastion does not.
	Build string
	// Theme answers the theme a document shows from its first paint (R-UI-293, R-UI-294): the signed-in reader's, else the
	// installation's. It fills [ThemeSlot]; an answer that is no lower-case word, and a nil Theme, leave the attribute empty, which
	// is the tokens' own theme. Optional; the main installation passes it.
	Theme func(r *http.Request) string
}

// Handler serves the UI. It is safe for concurrent use.
type Handler struct {
	locales       []string
	def           string
	preference    func(*http.Request) string
	installation  func() string
	cspFormat     string
	bundles       map[string]*bundle
	placeholder   bool
	shared        *sharedCache // nil without Options.Shared
	onSharedError func(locale, path string, err error)
	referrer      string
	page          func(http.ResponseWriter, *http.Request, string, string) Fill
	problem       func(http.ResponseWriter, *http.Request, int)
	buildMeta     []byte // nil without Options.Build
	theme         func(*http.Request) string
}

// bundle is one locale: the index.html template and, for a real build, the asset tree.
type bundle struct {
	locale string
	index  []byte
	assets fs.FS // nil in placeholder mode
}

var localeCode = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// New validates the options and the UI tree and returns the handler.
//
// If no locale directory exists in the tree, New serves the committed placeholder index.html for
// every locale (a binary built without the web build). If some locales are built and a configured
// one is missing, New fails: a half-built UI must not start.
func New(opts Options) (*Handler, error) {
	if len(opts.Locales) == 0 {
		return nil, errors.New("webui: no locales configured")
	}
	seen := map[string]bool{}
	for _, l := range opts.Locales {
		if !localeCode.MatchString(l) {
			return nil, fmt.Errorf("webui: locale %q is not a valid locale code", l)
		}
		if seen[l] {
			return nil, fmt.Errorf("webui: locale %q is listed twice", l)
		}
		seen[l] = true
	}
	if !seen[opts.DefaultLocale] {
		return nil, fmt.Errorf("webui: default locale %q is not in the locale list", opts.DefaultLocale)
	}
	csp := opts.CSP
	if csp == "" {
		var err error
		if csp, err = buildCSP(opts.ImageOrigins); err != nil {
			return nil, err
		}
	} else if rest := strings.ReplaceAll(csp, "%[1]s", ""); rest == csp || strings.ContainsAny(rest, "%\r\n") {
		return nil, errors.New("webui: the CSP holds the slot %[1]s for the nonce, no other verb and no line break")
	}
	root := opts.Assets
	if root == nil {
		return nil, errors.New("webui: no build to serve (Options.Assets)")
	}

	h := &Handler{
		locales:       append([]string(nil), opts.Locales...),
		def:           opts.DefaultLocale,
		preference:    opts.Preference,
		installation:  opts.InstallationLocale,
		cspFormat:     csp,
		bundles:       make(map[string]*bundle, len(opts.Locales)),
		onSharedError: opts.OnSharedError,
		referrer:      opts.ReferrerPolicy,
		page:          opts.Page,
		problem:       opts.Problem,
		buildMeta:     buildMetaTag(opts.Build),
		theme:         opts.Theme,
	}
	if h.referrer == "" {
		h.referrer = "same-origin"
	}
	if h.problem == nil {
		h.problem = problem
	}
	if opts.Shared != nil {
		h.shared = newSharedCache(opts.Shared)
	}

	var missing []string
	for _, l := range h.locales {
		index, err := fs.ReadFile(root, l+"/index.html")
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				missing = append(missing, l)
				continue
			}
			return nil, fmt.Errorf("webui: read %s/index.html: %w", l, err)
		}
		sub, err := fs.Sub(root, l)
		if err != nil {
			return nil, fmt.Errorf("webui: locale %s: %w", l, err)
		}
		if err := checkIndex(l, index); err != nil {
			return nil, err
		}
		h.bundles[l] = &bundle{locale: l, index: index, assets: sub}
	}

	switch {
	case len(missing) == len(h.locales):
		index, err := fs.ReadFile(root, "index.html")
		if err != nil {
			return nil, fmt.Errorf("webui: neither locale directories nor a placeholder index.html: %w", err)
		}
		if err := checkIndex("placeholder", index); err != nil {
			return nil, err
		}
		for _, l := range h.locales {
			h.bundles[l] = &bundle{locale: l, index: index}
		}
		h.placeholder = true
	case len(missing) > 0:
		return nil, fmt.Errorf("webui: built UI lacks configured locale(s) %s", strings.Join(missing, ", "))
	}
	return h, nil
}

// loadingTag matches the tags of an index.html that the policy admits by their nonce alone; loadingRel tells a link that loads a stylesheet or
// a script from any other.
var (
	loadingTag = regexp.MustCompile(`(?i)<(?:script|style|link)\b[^>]*>`)
	loadingRel = regexp.MustCompile(`(?i)^<link\b[^>]*\brel=["']?(?:stylesheet|modulepreload)\b`)
)

// checkIndex fails for a document whose script, stylesheet or module preload lacks the nonce placeholder, so that such a build stops the
// start and not the page in a browser, whose policy would refuse the file (Q-UI-3432).
func checkIndex(name string, index []byte) error {
	if !bytes.Contains(index, []byte(NoncePlaceholder)) {
		return fmt.Errorf("webui: %s index.html lacks the %s placeholder", name, NoncePlaceholder)
	}
	for _, tag := range loadingTag.FindAll(index, -1) {
		if bytes.HasPrefix(bytes.ToLower(tag), []byte("<link")) && !loadingRel.Match(tag) {
			continue
		}
		if !bytes.Contains(tag, []byte(`nonce="`+NoncePlaceholder+`"`)) {
			return fmt.Errorf("webui: %s index.html holds a tag without the %s placeholder in its nonce: %s", name, NoncePlaceholder, tag)
		}
	}
	return nil
}

// Placeholder reports whether the handler serves the placeholder page because the binary holds
// no web build.
func (h *Handler) Placeholder() bool { return h.placeholder }

// Locales returns the served locale codes.
func (h *Handler) Locales() []string { return append([]string(nil), h.locales...) }

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		h.problem(w, r, http.StatusMethodNotAllowed)
		return
	}
	rest, ok := strings.CutPrefix(r.URL.Path, MountPath)
	if !ok {
		h.problem(w, r, http.StatusNotFound)
		return
	}

	first, tail, hasTail := strings.Cut(rest, "/")
	if b := h.bundles[first]; b != nil {
		if !hasTail {
			h.redirect(w, r, MountPath+first+"/")
			return
		}
		h.serveLocale(w, r, b, tail)
		return
	}
	h.redirect(w, r, MountPath+h.preferred(r)+"/"+rest)
}

// preferred returns the locale for a request without one in its path.
func (h *Handler) preferred(r *http.Request) string {
	if h.preference != nil {
		if l := h.preference(r); h.bundles[l] != nil {
			return l
		}
	}
	installation := ""
	if h.installation != nil {
		installation = h.installation()
	}
	return Choose(r.Header.Get("Accept-Language"), h.locales, installation, h.def)
}

func (h *Handler) redirect(w http.ResponseWriter, r *http.Request, target string) {
	u := url.URL{Path: target, RawQuery: r.URL.RawQuery}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Add("Vary", "Accept-Language")
	http.Redirect(w, r, u.String(), http.StatusFound)
}

// IsDocument reports whether the path below a locale (the <route> of /ui/<locale>/<route>) is answered with the locale's
// index.html, a page of the application, and not with a file of its build: the locale's root, a route whose last segment has no
// extension, a package's page and a repository's file page.
func IsDocument(tail string) bool {
	last := tail[strings.LastIndexByte(tail, '/')+1:]
	return tail == "" || tail == "index.html" || !strings.Contains(last, ".") || isPackageRoute(tail) || isFilesRoute(tail)
}

func (h *Handler) serveLocale(w http.ResponseWriter, r *http.Request, b *bundle, tail string) {
	if IsDocument(tail) {
		h.serveIndex(w, r, b)
		return
	}
	// A path whose last segment has an extension names a file. It never falls back to the
	// index, so a missing script or stylesheet is a 404 and not an HTML page.
	if !fs.ValidPath(tail) {
		h.problem(w, r, http.StatusNotFound)
		return
	}
	if b.assets != nil {
		if served := h.serveFrom(w, r, b.assets, tail); served {
			return
		}
	}
	// A hashed file of another release: during a rolling upgrade the page that asks for it got its
	// index.html from a replica of that release (R-HA-020, Q-HA-120). Nothing else is ever looked up.
	if h.shared != nil && IsHashed(tail) {
		h.serveShared(w, r, b.locale, tail)
		return
	}
	h.problem(w, r, http.StatusNotFound)
}

// isPackageRoute reports whether tail is a package page of the UI (`projects/<key>/packages/<format>/<name>`): the name of a package can
// have a dot (an Ansible collection is `namespace.name`), which is no file extension, so a reload or a link to the page must reach the
// index and not a 404 (R-UI-007).
func isPackageRoute(tail string) bool {
	return strings.HasPrefix(tail, "packages/") || strings.Contains(tail, "/packages/")
}

// isFilesRoute reports whether tail is the page of a folder or a file of a repository (`projects/<key>/repositories/<key>/files/<path>`,
// R-UI-010): the page of a file ends in the file's name, `…/files/docs/readme.txt`, which is no asset of the UI, so a reload or a link
// to it must reach the index and not a 404. The UI's own assets are never below a `repositories` segment.
func isFilesRoute(tail string) bool {
	_, rest, found := strings.Cut(tail, "/repositories/")
	if !found {
		return false
	}
	_, _, found = strings.Cut(rest, "/files/")
	return found
}

// serveFrom serves the file at tail of the bundle and reports whether it did: false for a path
// that is missing or a directory, which the caller answers.
func (h *Handler) serveFrom(w http.ResponseWriter, r *http.Request, assets fs.FS, tail string) bool {
	f, err := assets.Open(tail)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return false
	}
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		data, err := io.ReadAll(f)
		if err != nil {
			h.problem(w, r, http.StatusInternalServerError)
			return true
		}
		rs = bytes.NewReader(data)
	}
	serveFile(w, r, tail, rs)
	return true
}

// serveFile writes a file of a bundle or of the shared store with the headers of R-UI-001: its
// content type, nosniff, the policy of a file (FileCSP), and immutable caching for a hashed name, revalidation for any other.
func serveFile(w http.ResponseWriter, r *http.Request, tail string, rs io.ReadSeeker) {
	last := tail[strings.LastIndexByte(tail, '/')+1:]
	hd := w.Header()
	hd.Set("Content-Type", contentType(tail))
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", FileCSP)
	if IsHashed(tail) {
		hd.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		hd.Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, last, time.Time{}, rs)
}

func (h *Handler) serveIndex(w http.ResponseWriter, r *http.Request, b *bundle) {
	nonce := rand.Text()
	body := bytes.ReplaceAll(b.index, []byte(NoncePlaceholder), []byte(nonce))

	hd := w.Header()
	status := http.StatusOK
	// The slots are filled after the nonce went in, so that nothing a fill carries can take the nonce of the page.
	var f Fill
	if h.page != nil {
		f = h.page(w, r, b.locale, nonce)
		if f.Status != 0 {
			status = f.Status
		}
	}
	body = fillSlot(body, HeadSlot, append(slices.Clip(h.buildMeta), f.Head...))
	body = fillSlot(body, PageSlot, f.Body)
	body = bytes.Replace(body, []byte(ThemeSlot), []byte(h.themeOf(r)), 1)
	hd.Set("Content-Type", "text/html; charset=utf-8")
	hd.Set("Content-Length", strconv.Itoa(len(body)))
	hd.Set("Cache-Control", "no-cache")
	hd.Set("Content-Security-Policy", fmt.Sprintf(h.cspFormat, nonce))
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Referrer-Policy", h.referrer)
	hd.Set("Cross-Origin-Opener-Policy", "same-origin")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

// themeOf is the theme of the document of r, "" without Options.Theme or for an answer that is no theme's name.
func (h *Handler) themeOf(r *http.Request) string {
	if h.theme == nil {
		return ""
	}
	if t := h.theme(r); themeName.MatchString(t) {
		return t
	}
	return ""
}

// fillSlot replaces the first slot of a document with fill; a document without the slot, or no fill, is left as it is.
func fillSlot(doc []byte, slot string, fill []byte) []byte {
	if len(fill) == 0 {
		return doc
	}
	return bytes.Replace(doc, []byte(slot), fill, 1)
}

func contentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	case ".json", ".map":
		return "application/json"
	case ".ico":
		return "image/x-icon"
	case ".svg":
		return "image/svg+xml"
	case ".txt":
		return "text/plain; charset=utf-8"
	}
	if t := mime.TypeByExtension(path.Ext(name)); t != "" {
		return t
	}
	return "application/octet-stream"
}

// problem writes a minimal problem+json answer whose title is the status's phrase. The edge's error model (R-ARCH-023) is not
// imported on purpose: webui stays free of other internal packages.
func problem(w http.ResponseWriter, _ *http.Request, status int) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"type":"about:blank","title":%q,"status":%d}`+"\n", http.StatusText(status), status)
}
