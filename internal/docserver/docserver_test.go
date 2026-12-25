package docserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/manual"
	"github.com/guided-traffic/quader/internal/webui"
)

const nav = `sections:
  - id: use
    title: Use
    icon: inventory_2
    summary: Using it.
    pages:
      - { id: start, kind: task }
`

func site(t *testing.T) func() (*manual.Site, error) {
	t.Helper()
	m, err := manual.Load(fstest.MapFS{
		"nav.yaml":     {Data: []byte(nav)},
		"use/start.md": {Data: []byte("# Start\n\nWhat the page is for.\n\n## Install\n\nText.\n")},
	}, MountPath)
	if err != nil {
		t.Fatal(err)
	}
	s, err := manual.NewSite(m, manual.Assets{Stylesheet: "docs-ABCDEFGH.css", Script: "main-ABCDEFGH.js"})
	if err != nil {
		t.Fatal(err)
	}
	return func() (*manual.Site, error) { return s, nil }
}

var assets = fstest.MapFS{
	"docs-ABCDEFGH.css":          {Data: []byte("body{}")},
	"main-ABCDEFGH.js":           {Data: []byte("void 0")},
	"media/font-ABCDEFGH.woff2":  {Data: []byte("font")},
	"3rdpartylicenses.txt":       {Data: []byte("notices")},
	"embed.go":                   {Data: []byte("package dist")},
	"media/.hidden-ABCDEFGH.css": {Data: []byte("x")},
}

func signedIn(*http.Request) (caller.Principal, error) {
	return caller.Principal{Kind: caller.KindUser, ID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10", Name: "alice"}, nil
}

// serve builds the handler behind the client chain, which authenticates every request as authn says (nil: anonymous).
func serve(t *testing.T, o Options, authn func(*http.Request) (caller.Principal, error)) http.Handler {
	t.Helper()
	if o.Load == nil {
		o.Load = site(t)
	}
	if o.Assets == nil {
		o.Assets = assets
	}
	h, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	router.Handle(MountPath, h)
	router.HandleErrorShape(MountPath, h.WriteError)
	res, err := httpserver.NewResolver(nil, "https://quader.example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	return httpserver.Chain{Router: router, Resolver: res, Authenticate: caller.Stage(authn), Replica: "r", ReplicaHeader: httpserver.ReplicaAuthenticated}.Handler()
}

func get(h http.Handler, path string, hdr ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func public(on bool) func(context.Context) bool { return func(context.Context) bool { return on } }

// TestR_API_054_DocsGate: a signed-in caller reads the documentation; an anonymous one only while the endpoint shows public
// content, and gets the sign-in page (401, without the navigation) otherwise. The site's files are no secret and are served to
// every caller.
func TestR_API_054_DocsGate(t *testing.T) {
	if w := get(serve(t, Options{PublicContent: public(false)}, signedIn), "/docs/use/start"); w.Code != 200 || !strings.Contains(w.Body.String(), "<h1>Start</h1>") {
		t.Fatalf("signed in: %d %s", w.Code, w.Body.String())
	}
	if w := get(serve(t, Options{PublicContent: public(true)}, nil), "/docs/use/start"); w.Code != 200 {
		t.Fatalf("anonymous with public content: %d", w.Code)
	}
	for name, o := range map[string]Options{"without public content": {PublicContent: public(false)}, "without the switch": {}} {
		w := get(serve(t, o, nil), "/docs/use/start")
		body := w.Body.String()
		if w.Code != 401 || w.Header().Get("WWW-Authenticate") == "" || !strings.Contains(body, "Sign in to read the documentation") ||
			strings.Contains(body, "Start</a>") || strings.Contains(body, "<h1>Start</h1>") {
			t.Errorf("anonymous %s: %d %q %s", name, w.Code, w.Header().Get("WWW-Authenticate"), body)
		}
	}
	h := serve(t, Options{PublicContent: public(false)}, nil)
	if w := get(h, "/docs/_/docs-ABCDEFGH.css"); w.Code != 200 {
		t.Errorf("an anonymous caller's stylesheet: %d", w.Code)
	}
}

// TestR_API_054_AnEndedSessionGetsAPageNeverAProblem: a browser that still sends the cookie of an ended session is refused by
// the authentication stage, and the chain renders that refusal through the site's error shape: the page that says the session
// has ended, 401 with the challenge, also where anonymous readers may read the documentation (R-UI-004: told, not made a
// visitor); the stylesheet of that page is served; the search index answers 401 without a body. A refused token gets the
// sign-in page, and an error that is no refusal stays the problem it is.
func TestR_API_054_AnEndedSessionGetsAPageNeverAProblem(t *testing.T) {
	refuse := func(err error) func(*http.Request) (caller.Principal, error) {
		return func(*http.Request) (caller.Principal, error) { return caller.Principal{}, err }
	}
	ended := errs.E(errs.Unauthenticated, errs.CodeSessionExpired, "The session has ended. Sign in again.", errs.WithChallenge(`Bearer realm="quader"`))
	h := serve(t, Options{PublicContent: public(true)}, refuse(ended))
	w := get(h, "/docs/use/start", "Sec-Fetch-Mode", "navigate")
	body := w.Body.String()
	if w.Code != http.StatusUnauthorized || w.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
		w.Header().Get("WWW-Authenticate") != `Bearer realm="quader"` || !strings.Contains(body, "Your session has ended") ||
		!strings.Contains(body, `<a class="sign-in" href="/ui/">`) || strings.Contains(body, "<h1>Start</h1>") || strings.Contains(body, `class="docs-nav"`) {
		t.Fatalf("an ended session's page: %d %v %s", w.Code, w.Header(), body)
	}
	if w := get(h, "/docs/_/docs-ABCDEFGH.css"); w.Code != http.StatusOK || w.Body.String() != "body{}" {
		t.Errorf("the stylesheet of the page, with the ended session's cookie: %d", w.Code)
	}
	s, _ := site(t)()
	index, _, _ := s.SearchIndex()
	if w := get(h, "/docs/_/"+index); w.Code != http.StatusUnauthorized || strings.Contains(w.Body.String(), "{") {
		t.Errorf("the search index, with the ended session's cookie: %d %q", w.Code, w.Body.String())
	}
	token := errs.E(errs.Unauthenticated, errs.CodeInvalidToken, "The token is not valid.", errs.WithChallenge(`Bearer realm="quader", error="invalid_token"`))
	if w := get(serve(t, Options{}, refuse(token)), "/docs/use/start"); w.Code != http.StatusUnauthorized ||
		!strings.Contains(w.Body.String(), "Sign in to read the documentation") || w.Header().Get("WWW-Authenticate") != `Bearer realm="quader", error="invalid_token"` {
		t.Errorf("a refused token: %d %v", w.Code, w.Header())
	}
	busy := errs.E(errs.Unavailable, errs.CodeServerBusy, "The server is busy.")
	if w := get(serve(t, Options{}, refuse(busy)), "/docs/use/start"); w.Code != http.StatusServiceUnavailable || w.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("an error that is no refusal: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
}

// TestR_API_054_AnotherErrorIsAPageForABrowser: an error of the chain other than a refused credential answers a browser's request for
// a document (GET or HEAD, Accept preferring HTML) with the site's error page under the problem's status and headers: the problem's
// title, its sentence and the request ID, without the navigation and the search, not stored, with the site's CSP (Q-UI-1878). A
// client that does not prefer HTML, another method, a file below /docs/_/ and the search index get the problem body every UI route
// answers. Unit, milliseconds, a site of one page.
func TestR_API_054_AnotherErrorIsAPageForABrowser(t *testing.T) {
	refuse := func(err error) func(*http.Request) (caller.Principal, error) {
		return func(*http.Request) (caller.Principal, error) { return caller.Principal{}, err }
	}
	const browser = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	limited := errs.E(errs.RateLimited, errs.CodeRateLimited, "Slow down: <b>3</b> requests a second.", errs.WithRetryAfter(3*time.Second))
	h := serve(t, Options{Version: "0.239.0"}, refuse(limited))

	t.Run("a browser's page", func(t *testing.T) {
		w := get(h, "/docs/use/start", "Accept", browser)
		body, hd := w.Body.String(), w.Header()
		rid := hd.Get(httpserver.HeaderRequestID)
		if w.Code != http.StatusTooManyRequests || hd.Get("Content-Type") != "text/html; charset=utf-8" || hd.Get("Retry-After") != "3" ||
			hd.Get("Cache-Control") != "no-store" || hd.Get("ETag") != "" || !strings.Contains(hd.Get("Content-Security-Policy"), "'nonce-") {
			t.Fatalf("%d %v", w.Code, hd)
		}
		for _, want := range []string{
			"<h1>Too many requests</h1>", "Slow down: &lt;b&gt;3&lt;/b&gt; requests a second.", `href="/docs/"`,
			"<code>" + rid + "</code>", `class="docs-error"`,
		} {
			if rid == "" || !strings.Contains(body, want) {
				t.Errorf("the page lacks %q: %s", want, body)
			}
		}
		for _, leak := range []string{`class="docs-nav"`, "docs-search", "<h1>Start</h1>", "0.239.0", manual.NonceSlot, manual.SchemeSlot, manual.ThemeSlot} {
			if strings.Contains(body, leak) {
				t.Errorf("the page holds %q", leak)
			}
		}
		head := httptest.NewRequest(http.MethodHead, "/docs/use/start", nil)
		head.Header.Set("Accept", browser)
		hw := httptest.NewRecorder()
		h.ServeHTTP(hw, head)
		if hw.Code != http.StatusTooManyRequests || hw.Header().Get("Content-Type") != "text/html; charset=utf-8" || hw.Body.Len() != 0 {
			t.Errorf("HEAD: %d %q %d bytes", hw.Code, hw.Header().Get("Content-Type"), hw.Body.Len())
		}
	})

	t.Run("an internal error says only the generic sentence", func(t *testing.T) {
		w := get(serve(t, Options{}, refuse(errors.New("pool exhausted at 10.0.0.7"))), "/docs/", "Accept", browser)
		if body := w.Body.String(); w.Code != http.StatusInternalServerError || !strings.Contains(body, errs.DetailInternal) || strings.Contains(body, "10.0.0.7") {
			t.Errorf("%d %s", w.Code, body)
		}
	})

	t.Run("the problem body for everything else", func(t *testing.T) {
		s, _ := site(t)()
		index, _, _ := s.SearchIndex()
		for name, tc := range map[string]struct{ method, path, accept string }{
			"no Accept":                    {"GET", "/docs/use/start", ""},
			"curl":                         {"GET", "/docs/use/start", "*/*"},
			"JSON first":                   {"GET", "/docs/use/start", "application/json, text/html;q=0.5"},
			"another method":               {"POST", "/docs/use/start", browser},
			"a file below /docs/_/":        {"GET", "/docs/_/docs-ABCDEFGH.css", browser},
			"the search index":             {"GET", "/docs/_/" + index, browser},
			"the asset directory's prefix": {"GET", "/docs/_/", browser},
		} {
			r := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.accept != "" {
				r.Header.Set("Accept", tc.accept)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusTooManyRequests || w.Header().Get("Content-Type") != "application/problem+json" || w.Header().Get("Retry-After") != "3" {
				t.Errorf("%s: %d %q", name, w.Code, w.Header().Get("Content-Type"))
			}
		}
	})
}

// TestR_API_054_ETagAndCSP: a document carries an entity tag of the site and the caller's variant, answers 304 to it, is
// revalidated and private, and has the site's own CSP with a fresh nonce; a hashed file is immutable, the notices are not, and
// neither the package file nor a hidden file nor a path outside the build is served.
func TestR_API_054_ETagAndCSP(t *testing.T) {
	h := serve(t, Options{}, signedIn)
	w := get(h, "/docs/use/start")
	etag, cc, csp := w.Header().Get("ETag"), w.Header().Get("Cache-Control"), w.Header().Get("Content-Security-Policy")
	if w.Code != 200 || !strings.HasPrefix(etag, `"`) || cc != "private, no-cache" || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("%d etag %q cache %q type %q", w.Code, etag, cc, w.Header().Get("Content-Type"))
	}
	for _, want := range []string{"require-trusted-types-for 'script'", "frame-ancestors 'none'", "object-src 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q lacks %q", csp, want)
		}
	}
	if again := get(h, "/docs/use/start").Header().Get("Content-Security-Policy"); again == csp {
		t.Error("two documents share a nonce")
	}
	nonce := csp[strings.Index(csp, "'nonce-")+7:]
	nonce = nonce[:strings.Index(nonce, "'")]
	if !strings.Contains(w.Body.String(), `<meta name="csp-nonce" content="`+nonce+`">`) {
		t.Error("the document does not name the nonce of its CSP")
	}
	// The nonce alone admits a script or a stylesheet, and the layout's two tags carry it (Q-UI-3432).
	if !strings.Contains(csp, "; script-src 'nonce-"+nonce+"'; style-src 'nonce-"+nonce+"'; ") {
		t.Errorf("a script or a stylesheet needs more or less than the nonce: %q", csp)
	}
	for _, tag := range []string{`<link rel="stylesheet" href="/docs/_/docs-ABCDEFGH.css" nonce="` + nonce + `">`, `<script src="/docs/_/main-ABCDEFGH.js" nonce="` + nonce + `">`} {
		if !strings.Contains(w.Body.String(), tag) {
			t.Errorf("the document lacks %s", tag)
		}
	}
	if w := get(h, "/docs/use/start", "If-None-Match", etag); w.Code != http.StatusNotModified || w.Body.Len() != 0 || w.Header().Get("Content-Security-Policy") != "" {
		t.Errorf("If-None-Match: %d, CSP %q", w.Code, w.Header().Get("Content-Security-Policy"))
	}
	if other := get(serve(t, Options{Look: func(*http.Request) (string, string) { return "dark", "" }}, signedIn), "/docs/use/start"); other.Header().Get("ETag") == etag ||
		!strings.Contains(other.Body.String(), `data-account-scheme="dark"`) {
		t.Errorf("the account's scheme: etag %q, %s", other.Header().Get("ETag"), other.Body.String()[:200])
	}
	// The theme of the page (R-UI-293): its own variant of the entity tag, and an answer that is no theme's name is left out.
	cold := get(serve(t, Options{Look: func(*http.Request) (string, string) { return "", "cold" }}, signedIn), "/docs/use/start")
	if cold.Header().Get("ETag") == etag || !strings.Contains(cold.Body.String(), `data-theme="cold"`) {
		t.Errorf("the page's theme: etag %q, %s", cold.Header().Get("ETag"), cold.Body.String()[:200])
	}
	forged := get(serve(t, Options{Look: func(*http.Request) (string, string) { return `x" onload="y`, `warm" onload="y` }}, signedIn), "/docs/use/start")
	if b := forged.Body.String(); strings.Contains(b, "onload") || !strings.Contains(b, `data-theme=""`) {
		t.Errorf("a forged look reached the page: %s", b[:200])
	}
	if w := get(h, "/docs/_/media/font-ABCDEFGH.woff2"); w.Code != 200 || w.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" || w.Header().Get("Content-Type") != "font/woff2" || w.Header().Get("Content-Security-Policy") != webui.FileCSP {
		t.Errorf("hashed file: %d %v", w.Code, w.Header())
	}
	if w := get(h, "/docs/_/3rdpartylicenses.txt"); w.Code != 200 || w.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("notices: %d %q", w.Code, w.Header().Get("Cache-Control"))
	}
	for _, p := range []string{"/docs/_/embed.go", "/docs/_/media/.hidden-ABCDEFGH.css", "/docs/_/../nav.yaml", "/docs/_/nothing-ABCDEFGH.js"} {
		if w := get(h, p); w.Code == 200 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	r := httptest.NewRequest("POST", "/docs/use/start", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", rec.Code)
	}
}

// TestR_API_054_VersionFollowsItsGate: the header shows the version to a signed-in caller, to an anonymous one only with
// system.public_version, as GET /api/v1/system/version answers; the entity tag differs between the two variants.
func TestR_API_054_VersionFollowsItsGate(t *testing.T) {
	label := `<span class="docs-version" title="The version of this installation">0.171.0</span>`
	cases := []struct {
		name    string
		authn   func(*http.Request) (caller.Principal, error)
		public  bool
		visible bool
	}{
		{"signed in", signedIn, false, true},
		{"anonymous", nil, false, false},
		{"anonymous with public_version", nil, true, true},
	}
	etags := map[bool]string{}
	for _, c := range cases {
		w := get(serve(t, Options{PublicContent: public(true), Version: "0.171.0", PublicVersion: c.public}, c.authn), "/docs/use/start")
		body := w.Body.String()
		if w.Code != 200 || strings.Contains(body, label) != c.visible || strings.Contains(body, manual.VersionSlot) {
			t.Errorf("%s: %d, version shown %v", c.name, w.Code, strings.Contains(body, label))
		}
		if prev, ok := etags[c.visible]; ok && prev != w.Header().Get("ETag") {
			t.Errorf("%s: the same variant has two entity tags", c.name)
		}
		etags[c.visible] = w.Header().Get("ETag")
	}
	if etags[true] == etags[false] {
		t.Error("the variants with and without the version share an entity tag")
	}
}

// TestR_API_054_UnknownPageIsTheLayout404: an address the site does not have is its 404 page in the layout, a section without its
// slash redirects to its index, and a site that cannot be rendered answers 503.
func TestR_API_054_UnknownPageIsTheLayout404(t *testing.T) {
	h := serve(t, Options{}, signedIn)
	for _, p := range []string{"/docs/use/nothing", "/docs/nothing/", "/docs/use/start/", "/docs/use/start.md"} {
		w := get(h, p)
		if w.Code != 404 || !strings.Contains(w.Body.String(), "<h1>Page not found</h1>") || !strings.Contains(w.Body.String(), `class="docs-nav"`) {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	if w := get(h, "/docs/use"); w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/docs/use/" {
		t.Errorf("/docs/use: %d %q", w.Code, w.Header().Get("Location"))
	}
	for _, p := range []string{"/docs/", "/docs/use/"} {
		if w := get(h, p); w.Code != 200 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	var logged error
	broken := serve(t, Options{Load: func() (*manual.Site, error) { return nil, errors.New("broken") }, OnLoadError: func(err error) { logged = err }}, signedIn)
	if w := get(broken, "/docs/"); w.Code != http.StatusServiceUnavailable || logged == nil {
		t.Errorf("a site that cannot be rendered: %d, logged %v", w.Code, logged)
	}
}

// TestR_API_054_TheSiteIsRenderedByTheFirstRequest: building the handler renders nothing (Q-OPS-157); the first document does, once.
func TestR_API_054_TheSiteIsRenderedByTheFirstRequest(t *testing.T) {
	loads := 0
	inner := site(t)
	h := serve(t, Options{Load: sync.OnceValues(func() (*manual.Site, error) { loads++; return inner() })}, signedIn)
	if loads != 0 {
		t.Fatal("the site was rendered when the handler was built")
	}
	_ = get(h, "/docs/_/docs-ABCDEFGH.css")
	if loads != 0 {
		t.Fatal("a file of the build rendered the site")
	}
	for range 3 {
		_ = get(h, "/docs/use/start")
	}
	if loads != 1 {
		t.Fatalf("rendered %d times", loads)
	}
}

type store map[string][]byte

func (s store) Asset(_ context.Context, locale, path string) ([]byte, error) {
	if b, ok := s[locale+"/"+path]; ok {
		return b, nil
	}
	if locale == "fail" {
		return nil, errors.New("down")
	}
	return nil, webui.ErrNotShared
}

// TestR_HA_020_TheDocsFilesOfTheOtherRelease: a hashed file the build lacks is read from the shared asset store under the docs'
// directory; an unhashed one never is; the build's own hashed files are listed for the replicas to publish.
func TestR_HA_020_TheDocsFilesOfTheOtherRelease(t *testing.T) {
	h := serve(t, Options{Shared: store{"docs/main-ZYXWVUTS.js": []byte("other")}}, signedIn)
	if w := get(h, "/docs/_/main-ZYXWVUTS.js"); w.Code != 200 || w.Body.String() != "other" || w.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Errorf("the other release's script: %d %q", w.Code, w.Body.String())
	}
	if w := get(h, "/docs/_/main-QQQQQQQQ.js"); w.Code != 404 {
		t.Errorf("a file no release published: %d", w.Code)
	}
	files, err := HashedFiles(assets)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Name())
	}
	if strings.Join(names, " ") != "docs/docs-ABCDEFGH.css docs/main-ABCDEFGH.js docs/media/font-ABCDEFGH.woff2" {
		t.Errorf("published %v", names)
	}
}
