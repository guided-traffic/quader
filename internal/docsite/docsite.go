// Package docsite is the public documentation site of a release (R-ARCH-039, Q-ARCH-1076): every document internal/manual lays
// out from the release's embedded sources, for a base path of the site's own host, with the files below `_/`, `sitemap.xml`,
// `robots.txt`, `llms.txt` (R-AGENT-023), a 404 page in the layout and the operator's imprint and privacy notice, held in memory
// and served by Site. cmd/quader-docs runs it in an image of its own; the product's binary never links it (internal/archtest,
// CheckDocsSiteImports).
//
// The pages are the renderer's, not a second rendering: manual.Load and manual.NewPublicSite, the same templates, links and CSP as
// /docs/ of an installation, without an installation's parts (the gate, the account's theme, the link that opens Quader, the
// sign-in page). The header names the release. Build runs once at start; nothing changes afterwards, and the site writes nothing.
package docsite

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"mime"
	"net/url"
	"path"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/manual"
	"github.com/guided-traffic/quader/internal/packages/readme"
	"github.com/guided-traffic/quader/internal/webui"
)

// LegalMaxBytes bounds the imprint and the privacy notice, as the chart's values schema does and as an installation's legal texts
// are bounded (R-UI-225).
const LegalMaxBytes = 64 << 10

// The addresses below the base of the operator's pages and the crawlers' files.
const (
	ImprintPath = "imprint"
	PrivacyPath = "privacy"
	SitemapPath = "sitemap.xml"
	RobotsPath  = "robots.txt"
	LLMSPath    = "llms.txt"
)

// Options configures Build.
type Options struct {
	// Sources hold nav.yaml and the pages (docs/manual.Files). Required.
	Sources fs.FS
	// Build is the docs build, the styles, script, fonts and notices (internal/manual/dist). Required.
	Build fs.FS
	// Base is the path the site is served under: an absolute path with a trailing slash, "/" for a host of its own.
	Base string
	// Version is the release the pages describe, named in every document's header. Empty names none.
	Version string
	// URL is the public address of Base (`https://docs.example.com/`), for the sitemap's absolute addresses and the line of
	// robots.txt that names it. Empty leaves the sitemap out.
	URL string
	// MCP is the public address of the manual's search over MCP (`https://docs.example.com/mcp`, R-AGENT-021), which llms.txt
	// names. Empty names none.
	MCP string
	// Imprint and Privacy are the operator's texts in Markdown (R-ARCH-039): a blank one leaves its page and its footer link out.
	// A first line `# Title` is the page's title; without one the title is "Imprint" or "Privacy notice".
	Imprint, Privacy string
}

// file is an answer of the site.
type file struct {
	body []byte
	// gz is the body compressed, for a client that takes gzip; nil where compressing gains nothing.
	gz          []byte
	contentType string
	status      int
	// document is an HTML document whose nonce slot the handler fills per response, with the CSP of the documents.
	document bool
	// immutable is a hashed name, cached for a year.
	immutable bool
	etag      string
}

// Site is the public site, built once. It is safe for concurrent use.
type Site struct {
	base     string
	files    map[string]*file
	notFound *file
	// sections maps a section's id to its index's address, the target of the redirect of its address without the slash.
	sections map[string]string
}

// Build renders the site: every document, the files below `_/`, the search index, the operator's pages and the crawlers' files.
// A broken page, a legal text above LegalMaxBytes or a URL that is not the http(s) address of a directory is an error.
func Build(o Options) (*Site, error) {
	if o.Sources == nil || o.Build == nil {
		return nil, errors.New("docsite: Sources and Build are required")
	}
	siteURL, err := checkURL(o.URL, o.Base)
	if err != nil {
		return nil, err
	}
	if err := checkMCP(o.MCP); err != nil {
		return nil, err
	}
	m, err := manual.Load(o.Sources, o.Base)
	if err != nil {
		return nil, err
	}
	found, err := manual.FindAssets(o.Build)
	if err != nil {
		return nil, err
	}
	legal, err := legalPages(o, siteURL)
	if err != nil {
		return nil, err
	}
	ms, err := manual.NewPublicSite(m, found, legal)
	if err != nil {
		return nil, err
	}
	s := &Site{base: o.Base, files: map[string]*file{}, sections: map[string]string{}}
	version := ""
	if o.Version != "" {
		version = `<span class="docs-version" title="The release this documentation describes">` + html.EscapeString(o.Version) + "</span>"
	}
	doc := func(d *manual.Document) *file {
		body := bytes.Replace(d.Body, []byte(manual.VersionSlot), []byte(version), 1)
		body = bytes.Replace(body, []byte(manual.SchemeSlot), nil, 1)
		// The public site has no installation and no reader's account: it shows the factory theme (R-UI-294, config.FactoryTheme,
		// which this site may not import).
		body = bytes.Replace(body, []byte(manual.ThemeSlot), []byte("warm"), 1)
		return &file{body: body, contentType: "text/html; charset=utf-8", status: d.Status, document: true, etag: etagOf(body)}
	}
	paths := []string{""}
	for _, sec := range m.Sections() {
		s.sections[sec.ID] = o.Base + sec.ID + "/"
		paths = append(paths, sec.ID+"/")
		for _, p := range sec.Pages {
			paths = append(paths, p.Key())
		}
	}
	for _, l := range legal {
		paths = append(paths, l.Path)
	}
	for _, p := range paths {
		d, ok := ms.Document(p)
		if !ok {
			return nil, fmt.Errorf("docsite: the site has no document %q", p)
		}
		s.files[p] = doc(d)
	}
	s.notFound = doc(ms.NotFound())
	assets, err := manual.SiteAssets(o.Build, o.Sources)
	if err != nil {
		return nil, err
	}
	if err := s.addAssets(assets); err != nil {
		return nil, err
	}
	name, index := m.SearchIndex()
	s.files[manual.AssetDir+name] = static(name, index)
	s.files[RobotsPath] = static(RobotsPath, robots(siteURL))
	s.files[LLMSPath] = static(LLMSPath, llmsTxt(m, siteURL, o))
	if siteURL != "" {
		sitemap, err := sitemapOf(siteURL, paths)
		if err != nil {
			return nil, err
		}
		s.files[SitemapPath] = static(SitemapPath, sitemap)
	}
	return s, nil
}

// checkURL returns the site's public address with a trailing slash, or "" for none.
func checkURL(raw, base string) (string, error) {
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", fmt.Errorf("docsite: the URL %q is not the http(s) address of the site", raw)
	}
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	if u.Path != base {
		return "", fmt.Errorf("docsite: the URL %q does not end in the base path %q", raw, base)
	}
	return u.String(), nil
}

// checkMCP refuses an MCP address that is not an absolute http(s) URL without a query.
func checkMCP(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return fmt.Errorf("docsite: the MCP address %q is not an http(s) URL", raw)
	}
	return nil
}

// legalPages renders the operator's texts under the README renderer's sanitizer, as an installation renders its own (R-UI-225):
// no raw HTML that the policy refuses, and an image becomes a link, so a page loads nothing from another host.
func legalPages(o Options, siteURL string) ([]manual.LegalPage, error) {
	var own []string
	if siteURL != "" {
		own = []string{siteURL}
	}
	rd, err := readme.New(readme.Options{MaxSourceBytes: LegalMaxBytes, OwnOrigins: own})
	if err != nil {
		return nil, fmt.Errorf("docsite: the renderer of the legal pages: %w", err)
	}
	var out []manual.LegalPage
	for _, t := range []struct{ path, title, text string }{
		{ImprintPath, "Imprint", o.Imprint},
		{PrivacyPath, "Privacy notice", o.Privacy},
	} {
		if strings.TrimSpace(t.text) == "" {
			continue
		}
		if len(t.text) > LegalMaxBytes {
			return nil, fmt.Errorf("docsite: the text of %s holds %d bytes, more than %d", t.path, len(t.text), LegalMaxBytes)
		}
		title, body := splitTitle(t.text, t.title)
		out = append(out, manual.LegalPage{Path: t.path, Title: title, HTML: rd.Render(body).HTML})
	}
	return out, nil
}

// splitTitle takes a first line `# Title` off a text as its title.
func splitTitle(text, fallback string) (title, body string) {
	text = strings.TrimLeft(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	first, rest, _ := strings.Cut(text, "\n")
	if t, ok := strings.CutPrefix(first, "# "); ok && strings.TrimSpace(t) != "" {
		return strings.TrimSpace(strings.TrimRight(t, "#")), rest
	}
	return fallback, text
}

// addAssets adds every file of the asset tree below AssetDir, the Go source of the build's package and hidden files left out.
func (s *Site) addAssets(assets fs.FS) error {
	return fs.WalkDir(assets, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".go") || strings.HasPrefix(path.Base(p), ".") {
			return err
		}
		data, err := fs.ReadFile(assets, p)
		if err != nil {
			return err
		}
		s.files[manual.AssetDir+p] = static(p, data)
		return nil
	})
}

// minCompressed is the size from which a file is kept compressed as well: below it the headers outweigh the gain.
const minCompressed = 256

// static is a file that is the same in every response.
func static(name string, data []byte) *file {
	f := &file{body: data, contentType: contentType(name), status: 200, immutable: webui.IsHashed(name), etag: etagOf(data)}
	if compressible(f.contentType) && len(data) > minCompressed {
		var b bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
		_, _ = zw.Write(data)
		_ = zw.Close()
		if b.Len() < len(data) {
			f.gz = b.Bytes()
		}
	}
	return f
}

func etagOf(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:12]) + `"`
}

// contentType is the type of a file by its extension.
func contentType(name string) string {
	switch path.Ext(name) {
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".txt":
		return "text/plain; charset=utf-8"
	case ".woff2":
		return "font/woff2"
	case ".json":
		return "application/json"
	case ".xml":
		return "application/xml; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	}
	if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

func compressible(ct string) bool {
	return strings.HasPrefix(ct, "text/") || strings.HasPrefix(ct, "application/json") ||
		strings.HasPrefix(ct, "application/xml") || ct == "image/svg+xml"
}

// robots lets every crawler read the site and names the sitemap where the site knows its address.
func robots(siteURL string) []byte {
	out := "User-agent: *\nAllow: /\n"
	if siteURL != "" {
		out += "Sitemap: " + siteURL + SitemapPath + "\n"
	}
	return []byte(out)
}

// llmsTxt is the site's index for language models (R-AGENT-023, the format of llmstxt.org): the site's title, what Quader is, the
// manual's search over MCP where the site knows its address, and every page of the navigation by section, with its title, its
// address (absolute where the site knows its own, else below the base) and its summary.
func llmsTxt(m *manual.Manual, siteURL string, o Options) []byte {
	var b strings.Builder
	b.WriteString("# Quader documentation\n\n")
	b.WriteString("> Quader keeps the packages, container images and files of every team on its own Kubernetes cluster: what the teams " +
		"publish, and the public registries they depend on, cached on demand behind one address per format.\n\n")
	if o.Version != "" {
		fmt.Fprintf(&b, "This is the manual of Quader %s. ", o.Version)
	}
	b.WriteString("Each page below is an HTML page of this site.\n")
	if o.MCP != "" {
		fmt.Fprintf(&b, "\nAgents search this manual over MCP (streamable HTTP, POST only, no credential) at %s, with the tools "+
			"search_docs and read_page; every hit names the release its manual is from.\n", o.MCP)
	}
	prefix := o.Base
	if siteURL != "" {
		prefix = siteURL
	}
	for _, sec := range m.Sections() {
		fmt.Fprintf(&b, "\n## %s\n\n", oneLine(sec.Title))
		if sec.Summary != "" {
			b.WriteString(oneLine(sec.Summary) + "\n\n")
		}
		for _, p := range sec.Pages {
			fmt.Fprintf(&b, "- [%s](%s%s)", strings.NewReplacer("[", "(", "]", ")").Replace(oneLine(p.Title)), prefix, p.Key())
			if p.Summary != "" {
				b.WriteString(": " + oneLine(p.Summary))
			}
			b.WriteString("\n")
		}
	}
	return []byte(b.String())
}

// oneLine collapses a text's white space into single spaces.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// sitemapOf lists every document of the site by its absolute address (sitemaps.org protocol 0.9).
func sitemapOf(siteURL string, paths []string) ([]byte, error) {
	type loc struct {
		Loc string `xml:"loc"`
	}
	set := struct {
		XMLName xml.Name `xml:"urlset"`
		NS      string   `xml:"xmlns,attr"`
		URLs    []loc    `xml:"url"`
	}{NS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	sorted := append([]string(nil), paths...)
	sort.Strings(sorted)
	for _, p := range sorted {
		set.URLs = append(set.URLs, loc{Loc: siteURL + p})
	}
	out, err := xml.MarshalIndent(set, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), append(out, '\n')...), nil
}

// Paths lists every address the site answers 200 below its base, sorted: the export's table of contents.
func (s *Site) Paths() []string {
	out := make([]string, 0, len(s.files))
	for p := range s.files {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// Base is the path the site is served under.
func (s *Site) Base() string { return s.base }
