package manual

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strings"
)

// The slots of a document that the server fills per request (R-API-054, Q-UI-1676, R-UI-293): the version of the binary where the
// caller may read it, the scheme stored in the caller's account, the theme (the caller's, else the installation's), and the nonce of
// the response's CSP. A document holds the version, the scheme and the theme exactly once, the nonce in its meta element, in the tags of
// its script and stylesheet, and in every diagram it inlines.
const (
	// VersionSlot is replaced by the version label of the header, or by nothing.
	VersionSlot = "<!--QUADER_DOCS_VERSION-->"
	// SchemeSlot is the value of the root element's data-account-scheme: "light", "dark" or empty.
	SchemeSlot = "QUADER_DOCS_SCHEME"
	// ThemeSlot is the value of the root element's data-theme: "cold", "warm" or empty (the tokens' own theme, Cold).
	ThemeSlot = "QUADER_DOCS_THEME"
	// NonceSlot is the nonce of the response's CSP: the value of the meta element csp-nonce, which a style the page adds
	// carries, and of the nonce attribute of the script, of the stylesheet and of a diagram's style element (R-UI-276).
	NonceSlot = "QUADER_CSP_NONCE"
)

// AssetDir is the directory below the base that holds the site's styles, script and fonts, and the screenshots' pictures.
const AssetDir = "_/"

// Favicon is the name below AssetDir of the site's icon, which `npm run build:embed` copies from the UI's beside the build.
const Favicon = "favicon.svg"

// csp is the policy of a document, with %[1]s wherever the nonce goes (R-API-054, R-ARCH-039). The documents hold no inline script and
// no style attribute. The nonce alone admits a script or a stylesheet, never the origin, because an installation serves the files people
// upload from the same one (Q-UI-3432): the layout's two tags carry it, the style element of each diagram the page inlines (R-UI-276), and
// one a tool adds, which finds it in the meta element csp-nonce. An installation's /docs/ and the public site send it alike.
const csp = "default-src 'self'; script-src 'nonce-%[1]s'; style-src 'nonce-%[1]s'; img-src 'self' data:; font-src 'self'; " +
	"connect-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; " +
	"require-trusted-types-for 'script'; trusted-types 'none'"

// ContentSecurityPolicy is the Content-Security-Policy header of a document whose NonceSlot the server filled with nonce.
func ContentSecurityPolicy(nonce string) string { return fmt.Sprintf(csp, nonce) }

//go:embed layout.html
var layoutSource string

// Assets are the files of the site's styles and script (web/src/docs, copied by `npm run build:embed` into internal/manual/dist):
// the paths of the stylesheet and the script below AssetDir, empty in a binary built without the web build, whose pages then
// load neither.
type Assets struct {
	Stylesheet string
	Script     string
}

// FindAssets finds the stylesheet `docs-<hash>.css` and the script `main-<hash>.js` at the top of the build.
func FindAssets(build fs.FS) (Assets, error) {
	var a Assets
	css, _ := fs.Glob(build, "docs-*.css")
	js, _ := fs.Glob(build, "main-*.js")
	if len(css) > 1 || len(js) > 1 {
		return Assets{}, fmt.Errorf("manual: the docs build holds %d stylesheets and %d scripts, not one each", len(css), len(js))
	}
	if len(css) == 1 {
		a.Stylesheet = css[0]
	}
	if len(js) == 1 {
		a.Script = js[0]
	}
	return a, nil
}

// Document is a page of the site as the server writes it: its status and its bytes, which hold the slots.
type Document struct {
	Status int
	Body   []byte
}

// Site is the documentation laid out as HTML documents. It does not change after NewSite and is safe for concurrent use.
type Site struct {
	m        *Manual
	docs     map[string]*Document
	notFound *Document
	signIn   *Document
	ended    *Document
	etag     string
	// indexGzip is the search index compressed, for a browser that takes gzip.
	indexGzip []byte
	// tmpl and errorView render the page of an error per answer (Error).
	tmpl      *template.Template
	errorView view
}

// Document returns the document at a path below the base: "" the home page, "<section>/" a section's index, "<section>/<page>" a
// page.
func (s *Site) Document(p string) (*Document, bool) {
	d, ok := s.docs[p]
	return d, ok
}

// NotFound is the page of an address the site does not have (404).
func (s *Site) NotFound() *Document { return s.notFound }

// SignIn is the page of a caller the installation does not show the documentation to (401); nil on the public site.
func (s *Site) SignIn() *Document { return s.signIn }

// SessionEnded is the sign-in page of a caller whose session has ended (401): it says so, whether or not the installation shows
// the documentation to anonymous readers (R-UI-004); nil on the public site.
func (s *Site) SessionEnded() *Document { return s.ended }

// Error is the page of an error the server answers a browser's request for a document with, in place of a problem body (R-API-054,
// Q-UI-1878): the problem's title, its sentence and the request ID, under the problem's status. It has neither the navigation nor
// the search, like the sign-in page, because the request may have been refused before the gate of the pages. It is rendered per
// answer and is not part of the site's entity tag.
func (s *Site) Error(status int, title, detail, requestID string) (*Document, error) {
	v := s.errorView
	v.Title, v.Summary, v.RequestID = title, detail, requestID
	var b bytes.Buffer
	if err := s.tmpl.Execute(&b, v); err != nil {
		return nil, fmt.Errorf("manual: the error page: %w", err)
	}
	return &Document{Status: status, Body: b.Bytes()}, nil
}

// ETag is a strong entity tag of the site: it changes with any document.
func (s *Site) ETag() string { return s.etag }

// Manual is the documentation the site lays out.
func (s *Site) Manual() *Manual { return s.m }

// SearchIndex is the site's search index (Q-UI-1675): its name below AssetDir, its bytes, and the bytes compressed with gzip.
func (s *Site) SearchIndex() (name string, data, gzipped []byte) {
	name, data = s.m.SearchIndex()
	return name, data, s.indexGzip
}

// navEntry is a section in the navigation of one document.
type navEntry struct {
	*Section
	Open    bool
	Current bool
	Pages   []navPage
}

type navPage struct {
	*Page
	Current bool
}

type crumb struct {
	Title, Href string
}

// LegalPage is a page of the public site's operator, its imprint or its privacy notice (R-ARCH-039): its address below the base,
// its title and its body as sanitized HTML.
type LegalPage struct {
	Path, Title, HTML string
}

// view is what the layout renders.
type view struct {
	Base, Stylesheet, Script, Favicon string
	// Public is the public site (R-ARCH-039): no link into an installation, no sign-in page; Legal are its operator's pages,
	// linked from every document's footer.
	Public bool
	Legal  []LegalPage
	// SearchIndex is the address of the search index; empty on a document without the search field (the sign-in page).
	SearchIndex                        string
	VersionSlot, SchemeSlot, ThemeSlot template.HTML
	NonceSlot                          string
	Title, Summary                     string
	// Kind is home, section, page, legal, not-found, sign-in or error.
	Kind string
	// RequestID is the request ID an error page names (Kind error).
	RequestID string
	Nav       []navEntry
	Crumbs    []crumb
	Headings  []Heading
	Body      template.HTML
	Page      *Page
	Section   *Section
	Sections  []*Section
}

// NewSite lays out every page of m, the home page, the index of every section and the two error pages, as an installation serves
// them under /docs/ (R-API-054).
func NewSite(m *Manual, a Assets) (*Site, error) { return newSite(m, a, false, nil) }

// NewPublicSite lays out the public site of a release (R-ARCH-039): the documents of NewSite without the parts of an installation
// (the link that opens Quader, the sign-in page), and the operator's legal pages, each a document at its path and a link in every
// document's footer. A path is lower-case words joined by hyphens that no section takes.
func NewPublicSite(m *Manual, a Assets, legal []LegalPage) (*Site, error) {
	for _, l := range legal {
		if !idPattern.MatchString(l.Path) || strings.TrimSpace(l.Title) == "" {
			return nil, fmt.Errorf("manual: the legal page %q lacks a path of lower-case words or a title", l.Path)
		}
		for _, sec := range m.sections {
			if sec.ID == l.Path {
				return nil, fmt.Errorf("manual: the legal page %q takes the address of a section", l.Path)
			}
		}
	}
	return newSite(m, a, true, legal)
}

func newSite(m *Manual, a Assets, public bool, legal []LegalPage) (*Site, error) {
	tmpl, err := template.New("layout").Funcs(template.FuncMap{
		"first3": func(ps []*Page) []*Page { return ps[:min(3, len(ps))] },
	}).Parse(layoutSource)
	if err != nil {
		return nil, fmt.Errorf("manual: the layout: %w", err)
	}
	asset := func(name string) string {
		if name == "" {
			return ""
		}
		return m.base + AssetDir + name
	}
	base := view{
		Base: m.base, Stylesheet: asset(a.Stylesheet), Script: asset(a.Script), Favicon: m.base + AssetDir + Favicon,
		Public: public, Legal: legal,
		// #nosec G203 -- the three slots are constants of this package
		VersionSlot: template.HTML(VersionSlot), SchemeSlot: template.HTML(SchemeSlot), ThemeSlot: template.HTML(ThemeSlot),
		NonceSlot: NonceSlot, Sections: m.sections,
	}
	s := &Site{m: m, docs: map[string]*Document{}}
	s.tmpl = tmpl
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if _, err := zw.Write(m.index); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	s.indexGzip = gz.Bytes()
	base.SearchIndex = m.base + AssetDir + m.indexName
	sum := sha256.New()
	render := func(v view, status int) (*Document, error) {
		var b bytes.Buffer
		if err := tmpl.Execute(&b, v); err != nil {
			return nil, err
		}
		body := b.Bytes()
		if bytes.Count(body, []byte(VersionSlot)) != 1 || bytes.Count(body, []byte(SchemeSlot)) != 1 || bytes.Count(body, []byte(ThemeSlot)) != 1 ||
			bytes.Count(body, []byte(NonceSlot)) < 1 {
			return nil, fmt.Errorf("manual: the document %q does not hold each slot once", v.Title)
		}
		fmt.Fprintf(sum, "%d\x00%s\x00", status, body)
		return &Document{Status: status, Body: body}, nil
	}

	home := base
	home.Kind, home.Title = "home", "Quader documentation"
	home.Summary = "Keep and fetch your packages with Quader, and run it."
	home.Nav = navFor(m, nil, nil)
	if s.docs[""], err = render(home, http.StatusOK); err != nil {
		return nil, err
	}
	for _, sec := range m.sections {
		v := base
		v.Kind, v.Title, v.Summary, v.Section = "section", sec.Title, sec.Summary, sec
		v.Nav = navFor(m, sec, nil)
		v.Crumbs = []crumb{{"Docs", m.base}, {sec.Title, ""}}
		if s.docs[sec.ID+"/"], err = render(v, http.StatusOK); err != nil {
			return nil, err
		}
	}
	for _, p := range m.order {
		v := base
		v.Kind, v.Title, v.Summary, v.Page, v.Section = "page", p.Title, p.Summary, p, p.Section
		v.Nav = navFor(m, p.Section, p)
		v.Crumbs = []crumb{{"Docs", m.base}, {p.Section.Title, m.base + p.Section.ID + "/"}, {p.Title, ""}}
		v.Headings = p.Headings
		v.Body = template.HTML(p.HTML) // #nosec G203 -- the binary's own text, rendered by renderAll, which admits no raw HTML but <details>
		if s.docs[p.Key()], err = render(v, http.StatusOK); err != nil {
			return nil, err
		}
	}
	for _, l := range legal {
		v := base
		v.Kind, v.Title = "legal", l.Title
		v.Nav = navFor(m, nil, nil)
		v.Crumbs = []crumb{{"Docs", m.base}, {l.Title, ""}}
		v.Body = template.HTML(l.HTML) // #nosec G203 -- the operator's text, sanitized by the README renderer (R-UI-225)
		if s.docs[l.Path], err = render(v, http.StatusOK); err != nil {
			return nil, err
		}
	}
	nf := base
	nf.Kind, nf.Title, nf.Summary = "not-found", "Page not found", "The documentation has no page at this address."
	nf.Nav = navFor(m, nil, nil)
	if s.notFound, err = render(nf, http.StatusNotFound); err != nil {
		return nil, err
	}
	// The page of an error: no navigation and no search, the caller may not have passed the pages' gate.
	s.errorView = base
	s.errorView.SearchIndex, s.errorView.Kind = "", "error"
	if _, err := s.Error(http.StatusInternalServerError, "Internal error", "", "-"); err != nil {
		return nil, err
	}
	if public {
		s.etag = `"` + hex.EncodeToString(sum.Sum(nil)[:12]) + `"`
		return s, nil
	}
	si := base
	// The caller may not read the pages, so neither their index.
	si.SearchIndex = ""
	si.Kind, si.Title = "sign-in", "Sign in to read the documentation"
	si.Summary = "This installation shows its documentation to signed-in users."
	if s.signIn, err = render(si, http.StatusUnauthorized); err != nil {
		return nil, err
	}
	si.Title, si.Summary = "Your session has ended", "Sign in again to continue where you left off."
	if s.ended, err = render(si, http.StatusUnauthorized); err != nil {
		return nil, err
	}
	s.etag = `"` + hex.EncodeToString(sum.Sum(nil)[:12]) + `"`
	return s, nil
}

// navFor is the navigation of a document: every section, the current one open and its current page marked.
func navFor(m *Manual, current *Section, page *Page) []navEntry {
	out := make([]navEntry, 0, len(m.sections))
	for _, sec := range m.sections {
		e := navEntry{Section: sec, Open: sec == current, Current: sec == current && page == nil}
		for _, p := range sec.Pages {
			e.Pages = append(e.Pages, navPage{Page: p, Current: p == page})
		}
		out = append(out, e)
	}
	return out
}
