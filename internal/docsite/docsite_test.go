package docsite

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	docs "github.com/guided-traffic/quader/docs/manual"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/manual"
	"github.com/guided-traffic/quader/internal/webui"
)

func page(title, body string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte("# " + title + "\n\nWhat the page is for.\n\n" + body)}
}

// sources are three pages in two sections; the first links the second and a heading of the third.
func sources() fstest.MapFS {
	return fstest.MapFS{
		"nav.yaml": {Data: []byte(`sections:
  - id: use
    title: Use
    icon: inventory_2
    summary: Using it.
    pages:
      - { id: start, kind: task }
      - { id: tokens, kind: task }
  - id: operate
    title: Operate
    icon: dns
    summary: Running it.
    pages:
      - { id: setup, kind: task }
`)},
		"use/start.md":     page("Start", "## First\n\nSee [tokens](tokens.md) and [the setup](../operate/setup.md#install).\n"),
		"use/tokens.md":    page("Tokens", "## Create a token\n\n| Scope | Grants |\n|---|---|\n| read | reads |\n"),
		"operate/setup.md": page("Setup", "## Install\n\nText.\n"),
	}
}

// build is the docs build as build:embed leaves it, with the Go file of its package.
func build() fstest.MapFS {
	return fstest.MapFS{
		"docs-ABCDEFGH.css":          {Data: []byte("body{}")},
		"main-ABCDEFGH.js":           {Data: []byte("void 0;")},
		"media/inter-ABCDEFGH.woff2": {Data: []byte("font")},
		manual.Favicon:               {Data: []byte("<svg/>")},
		"3rdpartylicenses.txt":       {Data: []byte("notices")},
		"embed.go":                   {Data: []byte("package dist")},
	}
}

const imprint = "# Impressum\n\nExample Operations GmbH\\\nMusterstraße 1\n\n![Logo](https://cdn.example.org/logo.png)\n\n<script>alert(1)</script>\n"

func mustBuild(t *testing.T, o Options) *Site {
	t.Helper()
	if o.Sources == nil {
		o.Sources = sources()
	}
	if o.Build == nil {
		o.Build = build()
	}
	s, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func get(h http.Handler, target string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

var localRef = regexp.MustCompile(`(?:href|src|data-index)="(/[^"#]*)`)

// TestR_ARCH_039_TheExportOfAThreePageSite: the export holds every document, the files below _/ and the search index for its
// base path, every address a document names resolves to one of them, no part of an installation is in it, and the legal pages
// and their footer links are there only with their texts.
func TestR_ARCH_039_TheExportOfAThreePageSite(t *testing.T) {
	for _, base := range []string{"/", "/handbook/"} {
		t.Run("base "+base, func(t *testing.T) {
			s := mustBuild(t, Options{Base: base, Version: "1.2.3", URL: "https://docs.example.com" + base})
			paths := map[string]bool{}
			for _, p := range s.Paths() {
				paths[p] = true
			}
			for _, want := range []string{
				"", "use/", "use/start", "use/tokens", "operate/", "operate/setup", "_/docs-ABCDEFGH.css",
				"_/main-ABCDEFGH.js", "_/media/inter-ABCDEFGH.woff2", "_/" + manual.Favicon, "_/3rdpartylicenses.txt", RobotsPath, SitemapPath,
			} {
				if !paths[want] {
					t.Errorf("the export lacks %q", want)
				}
			}
			if paths["_/embed.go"] || paths[ImprintPath] || paths[PrivacyPath] {
				t.Errorf("the export holds the build's Go file or a legal page without its text: %v", s.Paths())
			}
			index := 0
			for p := range paths {
				if strings.HasPrefix(p, "_/search-") {
					index++
				}
			}
			if index != 1 {
				t.Errorf("%d search indexes", index)
			}
			for _, p := range append(s.Paths(), "no/such/page") {
				w := get(s, base+p)
				if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
					continue
				}
				body := w.Body.String()
				for _, m := range localRef.FindAllStringSubmatch(body, -1) {
					ref, ok := strings.CutPrefix(m[1], base)
					if !ok || !paths[ref] {
						t.Errorf("%s names %s, which the site does not answer", p, m[1])
					}
				}
				for _, bad := range []string{"open-app", "/ui/", manual.SchemeSlot, manual.ThemeSlot, manual.VersionSlot, "docs-footer", "docs-drawer", "support-note", "Sign in"} {
					if strings.Contains(body, bad) {
						t.Errorf("%s holds %q, a part of an installation or of a legal page without text", p, bad)
					}
				}
				// No reader's scheme, and the factory theme the product's own pages show without a setting (R-UI-294).
				if !strings.Contains(body, `data-account-scheme=""`) || !strings.Contains(body, `data-theme="`+config.FactoryTheme+`"`) ||
					!strings.Contains(body, `>1.2.3</span>`) {
					t.Errorf("%s does not name the release, carries a scheme or lacks the factory theme", p)
				}
			}
			if robots := get(s, base+RobotsPath).Body.String(); robots != "User-agent: *\nAllow: /\nSitemap: https://docs.example.com"+base+"sitemap.xml\n" {
				t.Errorf("robots.txt = %q", robots)
			}
			sitemap := get(s, base+SitemapPath).Body.String()
			for _, want := range []string{"<loc>https://docs.example.com" + base + "</loc>", "<loc>https://docs.example.com" + base + "operate/setup</loc>"} {
				if !strings.Contains(sitemap, want) {
					t.Errorf("the sitemap lacks %s:\n%s", want, sitemap)
				}
			}
			if strings.Contains(sitemap, "/_/") {
				t.Error("the sitemap lists a file")
			}
		})
	}
	t.Run("the legal pages with their texts, linked from every document", func(t *testing.T) {
		s := mustBuild(t, Options{Base: "/", Imprint: imprint, Privacy: "We keep no record of you.\n"})
		w := get(s, "/"+ImprintPath)
		body := w.Body.String()
		if w.Code != 200 || !strings.Contains(body, "<h1>Impressum</h1>") || !strings.Contains(body, "Musterstraße 1") {
			t.Fatalf("imprint %d:\n%s", w.Code, body)
		}
		if strings.Count(body, "<h1") != 1 || strings.Contains(body, "<script>alert") || strings.Contains(body, `src="https://cdn.example.org`) {
			t.Error("the imprint repeats its title, keeps raw script or loads an image of another host")
		}
		if p := get(s, "/"+PrivacyPath).Body.String(); !strings.Contains(p, "<h1>Privacy notice</h1>") {
			t.Error("a text without a heading is not titled Privacy notice")
		}
		// The links stand in the legal bar and open the drawer of the site's script (R-UI-226 on the public site); a page marks its own.
		for _, target := range []string{"/", "/use/tokens", "/no/such/page", "/" + ImprintPath} {
			d := get(s, target).Body.String()
			if !strings.Contains(d, `<nav class="legal-bar" aria-label="Legal information">`) ||
				!strings.Contains(d, `<a href="/imprint" aria-haspopup="dialog"`) || !strings.Contains(d, `<a href="/privacy" aria-haspopup="dialog">Privacy notice</a>`) ||
				strings.Count(d, `<dialog class="docs-drawer" aria-labelledby="docs-drawer-title">`) != 1 {
				t.Errorf("%s does not link both legal pages in its legal bar with the drawer", target)
			}
			// The support note is the main application's alone, never the public site's (R-UI-226).
			if strings.Contains(d, "support-note") || strings.Contains(d, "Professional support for Quader") {
				t.Errorf("%s carries the support note", target)
			}
			if own := strings.Contains(d, `<a href="/imprint" aria-haspopup="dialog" aria-current="page">Impressum</a>`); own != (target == "/"+ImprintPath) {
				t.Errorf("%s marks the imprint's link as its own: %v", target, own)
			}
		}
		if s := mustBuild(t, Options{Base: "/", Imprint: " \n\t"}); get(s, "/"+ImprintPath).Code != 404 {
			t.Error("a blank imprint is a page")
		}
	})
	t.Run("without an address no sitemap", func(t *testing.T) {
		s := mustBuild(t, Options{Base: "/"})
		if get(s, "/"+SitemapPath).Code != 404 || get(s, "/"+RobotsPath).Body.String() != "User-agent: *\nAllow: /\n" {
			t.Error("a site without its address has a sitemap or names one")
		}
	})
	t.Run("refused", func(t *testing.T) {
		for name, o := range map[string]Options{
			"an address beside the base": {Base: "/handbook/", URL: "https://docs.example.com/"},
			"an address that is no URL":  {Base: "/", URL: "docs.example.com"},
			"an address with a query":    {Base: "/", URL: "https://docs.example.com/?x=1"},
			"a base without its slash":   {Base: "/handbook"},
			"an imprint above its bound": {Base: "/", Imprint: strings.Repeat("x", LegalMaxBytes+1)},
			"no sources":                 {Base: "/", Build: build()},
		} {
			if name != "no sources" {
				o.Sources = sources()
			}
			if o.Build == nil {
				o.Build = build()
			}
			if _, err := Build(o); err == nil {
				t.Errorf("%s: no error", name)
			}
		}
	})
}

// TestR_ARCH_039_TheReleasesDocumentationExports: the documentation the image embeds builds for the root path, and every address
// a document names is an address of the site.
func TestR_ARCH_039_TheReleasesDocumentationExports(t *testing.T) {
	s := mustBuild(t, Options{Sources: docs.Files, Build: build(), Base: "/", Version: "0.0.0", URL: "https://docs.example.com/"})
	paths := map[string]bool{}
	for _, p := range s.Paths() {
		paths[p] = true
	}
	docsCount := 0
	for p, f := range s.files {
		if !f.document {
			continue
		}
		docsCount++
		for _, m := range localRef.FindAllStringSubmatch(string(f.body), -1) {
			if !paths[strings.TrimPrefix(m[1], "/")] {
				t.Errorf("%s names %s, which the site does not answer", p, m[1])
			}
		}
		if bytes.Contains(f.body, []byte(`href="/ui/`)) || bytes.Contains(f.body, []byte(`href="/docs/`)) {
			t.Errorf("%s links into an installation", p)
		}
	}
	if docsCount < 50 {
		t.Errorf("%d documents", docsCount)
	}
}

// TestR_ARCH_039_TheHandlersAnswers: the headers of every answer, the CSP of a document with a fresh nonce and frame-ancestors,
// the 404 page in the layout, caching and revalidation, gzip, the redirect of a section, and no cookie on any answer.
func TestR_ARCH_039_TheHandlersAnswers(t *testing.T) {
	s := mustBuild(t, Options{Base: "/", Version: "1.2.3", URL: "https://docs.example.com/", Imprint: imprint})
	var answers []*httptest.ResponseRecorder
	check := func(w *httptest.ResponseRecorder) *httptest.ResponseRecorder {
		answers = append(answers, w)
		return w
	}
	t.Run("a document", func(t *testing.T) {
		w := check(get(s, "/use/tokens"))
		csp := w.Header().Get("Content-Security-Policy")
		if w.Code != 200 || !strings.Contains(csp, "frame-ancestors 'none'") ||
			!strings.Contains(csp, "require-trusted-types-for 'script'") {
			t.Fatalf("%d, CSP %q", w.Code, csp)
		}
		nonce := csp[strings.Index(csp, "'nonce-")+7 : strings.Index(csp, "'; style-src")]
		if !strings.Contains(w.Body.String(), `<meta name="csp-nonce" content="`+nonce+`">`) || strings.Contains(w.Body.String(), manual.NonceSlot) {
			t.Error("the document does not carry the response's nonce")
		}
		if !strings.Contains(csp, "; script-src 'nonce-"+nonce+"'; style-src 'nonce-"+nonce+"'; ") ||
			!strings.Contains(w.Body.String(), `.js" nonce="`+nonce+`"></script>`) || !strings.Contains(w.Body.String(), `.css" nonce="`+nonce+`">`) {
			t.Errorf("the nonce alone admits a script or a stylesheet, and the layout's tags carry it: %q", csp)
		}
		if again := get(s, "/use/tokens").Header().Get("Content-Security-Policy"); again == csp {
			t.Error("two responses share a nonce")
		}
		if w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("ETag") == "" {
			t.Errorf("Cache-Control %q, ETag %q", w.Header().Get("Cache-Control"), w.Header().Get("ETag"))
		}
		nm := check(get(s, "/use/tokens", "If-None-Match", w.Header().Get("ETag")))
		if nm.Code != http.StatusNotModified || nm.Body.Len() != 0 || nm.Header().Get("Content-Security-Policy") != "" {
			t.Errorf("revalidation: %d, %d bytes, CSP %q", nm.Code, nm.Body.Len(), nm.Header().Get("Content-Security-Policy"))
		}
	})
	t.Run("the 404 page in the layout", func(t *testing.T) {
		w := check(get(s, "/no/such/page"))
		if w.Code != 404 || !strings.Contains(w.Body.String(), "<h1>Page not found</h1>") || !strings.Contains(w.Body.String(), `class="docs-nav"`) ||
			!strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") || w.Header().Get("ETag") != "" {
			t.Errorf("%d, ETag %q:\n%s", w.Code, w.Header().Get("ETag"), w.Body.String())
		}
		if nm := check(get(s, "/no/such/page", "If-None-Match", "*")); nm.Code != 404 {
			t.Errorf("a 404 revalidates as %d", nm.Code)
		}
	})
	t.Run("files", func(t *testing.T) {
		w := check(get(s, "/_/docs-ABCDEFGH.css"))
		if w.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" || w.Header().Get("Content-Type") != "text/css; charset=utf-8" ||
			w.Header().Get("Content-Security-Policy") != webui.FileCSP {
			t.Errorf("a hashed file: %v", w.Header())
		}
		if f := check(get(s, "/_/"+manual.Favicon)); f.Code != 200 || f.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("the icon: %d %q", f.Code, f.Header().Get("Cache-Control"))
		}
		var index string
		for _, p := range s.Paths() {
			if strings.HasPrefix(p, "_/search-") {
				index = "/" + p
			}
		}
		plain, gz := check(get(s, index)), check(get(s, index, "Accept-Encoding", "br, gzip"))
		if gz.Header().Get("Content-Encoding") != "gzip" || gz.Body.Len() >= plain.Body.Len() || gz.Header().Get("ETag") == plain.Header().Get("ETag") ||
			plain.Header().Get("Vary") != "Accept-Encoding" {
			t.Errorf("the index: plain %d bytes, gzip %d bytes, %v", plain.Body.Len(), gz.Body.Len(), gz.Header())
		}
		if !json.Valid(plain.Body.Bytes()) {
			t.Error("the plain index is no JSON")
		}
		if nm := check(get(s, index, "If-None-Match", plain.Header().Get("ETag"))); nm.Code != http.StatusNotModified {
			t.Errorf("the index revalidates as %d", nm.Code)
		}
	})
	t.Run("a section without its slash, another method, HEAD", func(t *testing.T) {
		w := check(get(s, "/use"))
		if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/use/" {
			t.Errorf("%d %q", w.Code, w.Header().Get("Location"))
		}
		r := httptest.NewRequest(http.MethodPost, "/use/", strings.NewReader("x"))
		p := check(httptest.NewRecorder())
		s.ServeHTTP(p, r)
		if p.Code != http.StatusMethodNotAllowed || p.Header().Get("Allow") != "GET, HEAD" {
			t.Errorf("POST: %d %q", p.Code, p.Header().Get("Allow"))
		}
		h := check(httptest.NewRecorder())
		s.ServeHTTP(h, httptest.NewRequest(http.MethodHead, "/", nil))
		if h.Code != 200 || h.Body.Len() != 0 || h.Header().Get("Content-Length") == "0" {
			t.Errorf("HEAD: %d, %d bytes, length %q", h.Code, h.Body.Len(), h.Header().Get("Content-Length"))
		}
	})
	t.Run("outside the base", func(t *testing.T) {
		hb := mustBuild(t, Options{Base: "/handbook/"})
		if w := check(get(hb, "/")); w.Code != 404 || !strings.Contains(w.Body.String(), "<h1>Page not found</h1>") {
			t.Errorf("%d", w.Code)
		}
	})
	for _, p := range s.Paths() {
		check(get(s, "/"+p, "Accept-Encoding", "gzip"))
	}
	for i, w := range answers {
		hd := w.Header()
		if c := hd.Values("Set-Cookie"); len(c) > 0 {
			t.Errorf("answer %d sets a cookie: %v", i, c)
		}
		if w.Code == http.StatusNotModified {
			continue
		}
		for k, v := range map[string]string{
			"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Referrer-Policy": "same-origin",
			"Cross-Origin-Resource-Policy": "same-origin", "Cross-Origin-Opener-Policy": "same-origin",
		} {
			if hd.Get(k) != v {
				t.Errorf("answer %d (%d): %s = %q", i, w.Code, k, hd.Get(k))
			}
		}
		if !strings.Contains(hd.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Errorf("answer %d (%d) without frame-ancestors: %q", i, w.Code, hd.Get("Content-Security-Policy"))
		}
	}
}

// TestR_ARCH_039_TheRequestLogKeepsNoClientAddress: a request's line names its method, path, status, duration and bytes, and
// nothing that identifies the reader: no address, no forwarded header, no agent, no referrer, no query.
func TestR_ARCH_039_TheRequestLogKeepsNoClientAddress(t *testing.T) {
	s := mustBuild(t, Options{Base: "/"})
	var buf bytes.Buffer
	h := Logged(s, slog.New(slog.NewJSONHandler(&buf, nil)))
	r := httptest.NewRequest(http.MethodGet, "/use/tokens?q=private-term", nil)
	r.RemoteAddr = "203.0.113.7:51234"
	r.Header.Set("X-Forwarded-For", "198.51.100.9")
	r.Header.Set("Forwarded", "for=192.0.2.60")
	r.Header.Set("User-Agent", "Reader-Agent/1.0")
	r.Header.Set("Referer", "https://search.example.org/?q=quader")
	h.ServeHTTP(httptest.NewRecorder(), r)
	line := buf.String()
	for _, secret := range []string{"203.0.113", "198.51.100", "192.0.2", "Reader-Agent", "search.example.org", "private-term"} {
		if strings.Contains(line, secret) {
			t.Errorf("the log line keeps %q: %s", secret, line)
		}
	}
	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	for k := range rec {
		keys[k] = true
	}
	for _, k := range []string{"time", "level", "msg", "method", "path", "status", "duration_ms", "bytes"} {
		if !keys[k] {
			t.Errorf("the line lacks %s: %s", k, line)
		}
		delete(keys, k)
	}
	if len(keys) != 0 {
		t.Errorf("the line holds more: %v", keys)
	}
	if rec["path"] != "/use/tokens" || rec["status"] != float64(200) || rec["bytes"].(float64) < 100 {
		t.Errorf("the line: %s", line)
	}
}

// TestR_AGENT_023_LlmsTxtListsEveryPageOfTheNavigationOnce: llms.txt of the release's manual lists every page of the navigation once,
// by its section and with its absolute address, names the MCP endpoint only where it is given, and is plain text with the headers
// of every answer; without the site's address the pages' addresses lie below the base.
func TestR_AGENT_023_LlmsTxtListsEveryPageOfTheNavigationOnce(t *testing.T) {
	s := mustBuild(t, Options{
		Sources: docs.Files, Build: build(), Base: "/", Version: "1.2.3", URL: "https://docs.example.com/",
		MCP: "https://docs.example.com/mcp",
	})
	w := get(s, "/"+LLMSPath)
	body := w.Body.String()
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("llms.txt: %d, %v", w.Code, w.Header())
	}
	if !strings.HasPrefix(body, "# Quader documentation\n\n> ") || !strings.Contains(body, "Quader 1.2.3") ||
		!strings.Contains(body, "over MCP (streamable HTTP, POST only, no credential) at https://docs.example.com/mcp, with the tools search_docs and read_page") {
		t.Errorf("llms.txt's head:\n%s", body[:min(len(body), 800)])
	}
	m, err := manual.Load(docs.Files, "/")
	if err != nil {
		t.Fatal(err)
	}
	pages := 0
	for _, sec := range m.Sections() {
		if !strings.Contains(body, "\n## "+sec.Title+"\n") {
			t.Errorf("no section %q", sec.Title)
		}
		for _, p := range sec.Pages {
			pages++
			if n := strings.Count(body, "](https://docs.example.com/"+p.Key()+")"); n != 1 {
				t.Errorf("the page %s is listed %d times", p.Key(), n)
			}
		}
	}
	if links := strings.Count(body, "\n- ["); links != pages || pages < 50 {
		t.Errorf("%d links for %d pages", links, pages)
	}

	plain := get(mustBuild(t, Options{Base: "/handbook/"}), "/handbook/"+LLMSPath).Body.String()
	if strings.Contains(plain, "MCP") || !strings.Contains(plain, "- [Tokens](/handbook/use/tokens): What the page is for.\n") {
		t.Errorf("llms.txt without the site's address or an MCP endpoint:\n%s", plain)
	}
	if _, err := Build(Options{Sources: sources(), Build: build(), Base: "/", MCP: "docs.example.com/mcp"}); err == nil {
		t.Error("an MCP address that is no URL is accepted")
	}
}
