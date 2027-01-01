package manual

import (
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	docs "github.com/guided-traffic/quader/docs/manual"
)

// TestR_API_054_TheSiteLoads: the documentation the binary embeds loads and lays out without a problem: every page of nav.yaml
// exists, starts with a title and a summary, has section headings, and every link between pages reaches a page and a heading
// that exist; the site has the home page, a section index each and a document per page.
func TestR_API_054_TheSiteLoads(t *testing.T) {
	m, err := Load(docs.Files, "/docs/")
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSite(m, Assets{Stylesheet: "docs-ABCDEFGH.css", Script: "main-ABCDEFGH.js"})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Sections()) != 8 {
		t.Fatalf("got %d sections", len(m.Sections()))
	}
	for _, p := range m.Pages() {
		if p.Title == "" || p.Summary == "" || p.HTML == "" || len(p.Headings) == 0 {
			t.Errorf("%s: title %q, summary %q, %d bytes of HTML, %d headings", p.Key(), p.Title, p.Summary, len(p.HTML), len(p.Headings))
		}
		if _, ok := s.Document(p.Key()); !ok {
			t.Errorf("%s has no document", p.Key())
		}
	}
	for _, sec := range m.Sections() {
		if _, ok := s.Document(sec.ID + "/"); !ok {
			t.Errorf("the section %s has no index", sec.ID)
		}
	}
	if _, ok := s.Document(""); !ok {
		t.Error("no home page")
	}
	if !strings.HasPrefix(s.ETag(), `"`) || s.NotFound().Status != 404 || s.SignIn().Status != 401 || s.SessionEnded().Status != 401 {
		t.Errorf("ETag %q, not found %d, sign-in %d, session ended %d", s.ETag(), s.NotFound().Status, s.SignIn().Status, s.SessionEnded().Status)
	}
}

// TestR_API_054_AnEndedSessionsPagePromisesNoReturn: the link of an ended session's page leads into the application, which does not return to
// a page under /docs, so the page promises no return and says that the documentation is opened again. Unit tier, milliseconds.
func TestR_API_054_AnEndedSessionsPagePromisesNoReturn(t *testing.T) {
	m, err := Load(small(), "/docs/")
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSite(m, Assets{Stylesheet: "docs-ABCDEFGH.css", Script: "main-ABCDEFGH.js"})
	if err != nil {
		t.Fatal(err)
	}
	body := string(s.SessionEnded().Body)
	if !strings.Contains(body, `<a class="sign-in" href="/ui/">Sign in to Quader</a>, then open the documentation again.`) {
		t.Fatalf("the page's link leads elsewhere: %s", body)
	}
	if !strings.Contains(body, "Your session has ended") || strings.Contains(body, "where you left off") {
		t.Errorf("the page promises a return its link does not make: %s", body)
	}
}

func page(title, body string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte("# " + title + "\n\nWhat the page is for.\n\n" + body)}
}

const smallNav = `sections:
  - id: use
    title: Use
    icon: inventory_2
    summary: Using it.
    pages:
      - { id: start, kind: task }
      - { id: tokens, kind: task }
  - id: operate
    title: Install and operate
    icon: dns
    summary: Running it.
    pages:
      - { id: setup, kind: concept }
`

func small() fstest.MapFS {
	return fstest.MapFS{
		"nav.yaml":         {Data: []byte(smallNav)},
		"use/start.md":     page("Start", "## Next steps\n\nSee [tokens](tokens.md#create-a-token), [setup](../operate/setup.md) and [below](#next-steps).\n"),
		"use/tokens.md":    page("Tokens", "## Create a token\n\nText.\n"),
		"operate/setup.md": page("Setup", "## Install\n\nText.\n\n### Verify `it` now\n\nText.\n\n## Install\n\nAgain.\n"),
	}
}

// TestR_API_054_LinksAndAnchorsResolve: a link to another page becomes the page's address on the site, a heading fragment the
// heading's plain GitHub slug, a repeated heading the slug with -1, and the reading order links the neighbours across sections.
func TestR_API_054_LinksAndAnchorsResolve(t *testing.T) {
	m, err := Load(small(), "/docs/")
	if err != nil {
		t.Fatal(err)
	}
	start, _ := m.Page("use/start")
	for _, want := range []string{
		`href="/docs/use/tokens#create-a-token"`,
		`href="/docs/operate/setup"`,
		`href="#next-steps"`,
		`<h2 id="next-steps">Next steps</h2>`,
	} {
		if !strings.Contains(start.HTML, want) {
			t.Errorf("missing %s in %s", want, start.HTML)
		}
	}
	if strings.Contains(start.HTML, "What the page is for.") || start.Summary != "What the page is for." || start.Title != "Start" {
		t.Errorf("title %q, summary %q, the summary stays in the body: %s", start.Title, start.Summary, start.HTML)
	}
	setup, _ := m.Page("operate/setup")
	want := []Heading{{2, "install", "Install"}, {3, "verify-it-now", "Verify it now"}, {2, "install-1", "Install"}}
	if len(setup.Headings) != 3 || setup.Headings[0] != want[0] || setup.Headings[1] != want[1] || setup.Headings[2] != want[2] {
		t.Errorf("headings %+v", setup.Headings)
	}
	tokens, _ := m.Page("use/tokens")
	if tokens.Previous != start || tokens.Next != setup || start.Previous != nil || setup.Next != nil {
		t.Error("the reading order does not link the neighbours")
	}
}

// TestR_API_054_NavCoversEveryFileOnce: nav.yaml lists every page file exactly once and names only files that exist.
func TestR_API_054_NavCoversEveryFileOnce(t *testing.T) {
	cases := map[string]struct {
		change func(fstest.MapFS)
		want   string
	}{
		"a file the tree does not list": {func(f fstest.MapFS) { f["use/extra.md"] = page("Extra", "## A\n") }, "use/extra: the page is not in nav.yaml"},
		"a page without its file":       {func(f fstest.MapFS) { delete(f, "operate/setup.md") }, "has no file operate/setup.md"},
		"a page listed twice": {func(f fstest.MapFS) {
			f["nav.yaml"] = &fstest.MapFile{Data: []byte(strings.Replace(smallNav, "- { id: tokens, kind: task }", "- { id: tokens, kind: task }\n      - { id: start, kind: task }", 1))}
		}, "use/start is listed twice"},
		"a kind that is none": {func(f fstest.MapFS) {
			f["nav.yaml"] = &fstest.MapFile{Data: []byte(strings.Replace(smallNav, "kind: concept", "kind: essay", 1))}
		}, `kind "essay"`},
		"a section without an icon": {func(f fstest.MapFS) {
			f["nav.yaml"] = &fstest.MapFile{Data: []byte(strings.Replace(smallNav, "    icon: dns\n", "", 1))}
		}, "names no icon"},
		"an unknown key": {func(f fstest.MapFS) {
			f["nav.yaml"] = &fstest.MapFile{Data: []byte(strings.Replace(smallNav, "icon: dns", "icon: dns\n    colour: red", 1))}
		}, "colour"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := small()
			c.change(f)
			_, err := Load(f, "/docs/")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error with %q", err, c.want)
			}
		})
	}
}

// TestR_API_054_DefectsAreRefused: a broken link, a page without a title or summary, raw HTML beyond <details>, an image that is no screenshot and an
// alert the site does not know each stop Load.
func TestR_API_054_DefectsAreRefused(t *testing.T) {
	cases := map[string]struct {
		body string
		want string
	}{
		"link to no page":      {"[x](nothing.md)\n", "points at no page"},
		"link to no heading":   {"[x](tokens.md#nothing)\n", "no heading"},
		"link to the repo":     {"[x](../../spec/README.md)\n", "points at no page"},
		"link to a file":       {"[x](values.yaml)\n", "does not point at a page"},
		"raw HTML block":       {"<div>\nx\n</div>\n", "raw HTML other than"},
		"inline raw HTML":      {"The **<Format> settings** section.\n", "raw HTML \"<Format>\""},
		"an image":             {"![logo](logo.png)\n", "screenshots only"},
		"an unknown alert":     {"> [!CAUTION]\n> Careful.\n", "[!CAUTION]"},
		"a second title":       {"# Again\n", "second `# ` heading"},
		"an availability line": {"## A\n\n**Who:** everyone\nand more\n", "does not start with"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := small()
			f["use/start.md"] = page("Start", c.body)
			_, err := Load(f, "/docs/")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error with %q", err, c.want)
			}
		})
	}
	for name, raw := range map[string]string{"no title": "Text\n", "no summary": "# Start\n\n## A\n", "a summary with a link": "# Start\n\nSee [x](tokens.md).\n"} {
		t.Run(name, func(t *testing.T) {
			f := small()
			f["use/start.md"] = &fstest.MapFile{Data: []byte(raw)}
			if _, err := Load(f, "/docs/"); err == nil || !strings.Contains(err.Error(), "use/start: the ") {
				t.Fatalf("got %v", err)
			}
		})
	}
	if _, err := Load(small(), "docs"); err == nil {
		t.Error("a base without slashes was taken")
	}
}

// TestR_UI_050_PageLayout: a page of the site has one h1 and its summary as the lead, breadcrumbs, the navigation with the current
// section open and the current page marked, the table of contents twice (the column and the disclosure of a narrow window), the
// neighbours, and the page's conventions: the availability box, the alerts, code with its language, tables in their container
// and <details>.
// TestR_UI_050_InlineCodeBreaksAtItsSeparators: inline code offers a line break only at its own separators, after a /, _ or - and
// before a . that starts a word, so that a narrow table column breaks a key or a path there and never inside a word; a flag's
// leading -- and a version's dots stay whole, and the code is escaped.
func TestR_UI_050_InlineCodeBreaksAtItsSeparators(t *testing.T) {
	for in, want := range map[string]string{
		"auth.tokens.last_used_granularity": "auth<wbr>.tokens<wbr>.last_<wbr>used_<wbr>granularity",
		"/api/v1/system/backups":            "/api/<wbr>v1/<wbr>system/<wbr>backups",
		"vuln-scanner-trivy":                "vuln-<wbr>scanner-<wbr>trivy",
		"--no-prune":                        "--no-<wbr>prune",
		"1.27.4":                            "1.27.4",
		"registry.npmjs.org":                "registry<wbr>.npmjs<wbr>.org",
		"malwareUpdaterFreshclam":           "malwareUpdaterFreshclam",
		"a<b>&\"c\"":                        "a&lt;b&gt;&amp;&quot;c&quot;",
		".npmrc":                            ".npmrc",
	} {
		if got := breakAtSeparators(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	f := small()
	f["use/tokens.md"] = page("Tokens", "## Create a token\n\n| Key | Meaning |\n|---|---|\n| `server.base_url` | The `a/b`\naddress. |\n")
	m, err := Load(f, "/docs/")
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSite(m, Assets{Stylesheet: "docs-ABCDEFGH.css", Script: "main-ABCDEFGH.js"})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := s.Document("use/tokens")
	for _, want := range []string{"<td><code>server<wbr>.base_<wbr>url</code></td>", "<td>The <code>a/<wbr>b</code>"} {
		if !strings.Contains(string(d.Body), want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestR_UI_050_PageLayout(t *testing.T) {
	f := small()
	f["use/tokens.md"] = page("Tokens", "## Create a token\n\n**Who:** every signed-in user\n**Where:** the main installation\n\n"+
		"> [!NOTE]\n> A token is shown once.\n\n> [!TIP]\n> Keep it secret.\n\n> [!WARNING] On the marker's line.\n\n> A plain quote.\n\n"+
		"```bash\nnpm login --registry https://x\n```\n\n| Scope | Grants |\n|:---|---:|\n| read | reads |\n\n"+
		"<details>\n<summary>More</summary>\n\nHidden **text**.\n\n</details>\n\n## Revoke\n\nText.\n")
	m, err := Load(f, "/docs/")
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSite(m, Assets{Stylesheet: "docs-ABCDEFGH.css", Script: "main-ABCDEFGH.js"})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := s.Document("use/tokens")
	doc := string(d.Body)
	if n := strings.Count(doc, "<h1"); n != 1 {
		t.Errorf("%d h1 elements", n)
	}
	for _, want := range []string{
		`<html lang="en" data-account-scheme="` + SchemeSlot + `" data-theme="` + ThemeSlot + `">`,
		VersionSlot,
		`<meta name="csp-nonce" content="` + NonceSlot + `">`,
		`<link rel="stylesheet" href="/docs/_/docs-ABCDEFGH.css" nonce="` + NonceSlot + `">`,
		`<script src="/docs/_/main-ABCDEFGH.js" nonce="` + NonceSlot + `"></script>`,
		`<title>Tokens · Quader Docs</title>`,
		`<h1>Tokens</h1>`,
		`<p class="lead">What the page is for.</p>`,
		`<li><a href="/docs/">Docs</a></li>`,
		`<li><a href="/docs/use/">Use</a></li>`,
		`<li aria-current="page">Tokens</li>`,
		`<details open>`,
		`<li><a href="/docs/use/tokens" aria-current="page">Tokens</a></li>`,
		`<li class="toc-level-2"><a href="#create-a-token">Create a token</a></li>`,
		`<a class="pager-previous" rel="prev" href="/docs/use/start">`,
		`<a class="pager-next" rel="next" href="/docs/operate/setup">`,
		"<dl class=\"availability\">\n<div><dt>Who</dt><dd>every signed-in user</dd></div>\n<div><dt>Where</dt><dd>the main installation</dd></div>\n</dl>",
		"<div class=\"alert alert-note\" role=\"note\">\n<p class=\"alert-title\">Note</p>\n<p>A token is shown once.</p>\n</div>",
		"<div class=\"alert alert-tip\" role=\"note\">\n<p class=\"alert-title\">Tip</p>\n<p>Keep it secret.</p>\n</div>",
		// A marker with text on its line is no alert, on GitHub neither.
		"<blockquote>\n<p>[!WARNING] On the marker's line.</p>\n</blockquote>",
		"<blockquote>\n<p>A plain quote.</p>\n</blockquote>",
		`<div class="code-block"><div class="code-head"><span class="code-lang">bash</span></div><pre><code class="language-bash">npm login --registry https://x` + "\n</code></pre></div>",
		`<div class="table-wrap"><table>`,
		`<th align="left">Scope</th>`,
		"<details>\n<summary>More</summary>",
		"<p>Hidden <strong>text</strong>.</p>",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("missing %q", want)
		}
	}
	if n := strings.Count(doc, `aria-current="page"`); n != 2 {
		t.Errorf("%d aria-current marks, want the page's entry and its crumb", n)
	}
	if regexp.MustCompile(`style="`).MatchString(doc) {
		t.Error("a style attribute, which the site's CSP refuses")
	}
	if opened := strings.Count(doc, "<details open>"); opened != 1 {
		t.Errorf("%d sections open, want the current one", opened)
	}
	// The home page lists every section with its first pages; a section's index lists its pages with their summaries.
	home, _ := s.Document("")
	for _, want := range []string{`<a class="section-card-title" href="/docs/use/">`, `<li><a href="/docs/use/tokens">Tokens</a></li>`} {
		if !strings.Contains(string(home.Body), want) {
			t.Errorf("home lacks %q", want)
		}
	}
	idx, _ := s.Document("use/")
	if !strings.Contains(string(idx.Body), `<li><a href="/docs/use/" aria-current="page">Overview</a></li>`) ||
		!strings.Contains(string(idx.Body), "<a href=\"/docs/use/tokens\">Tokens</a>\n            <p>What the page is for.</p>") {
		t.Error("the section's index does not list its pages or mark itself")
	}
	for _, d := range []*Document{s.SignIn(), s.SessionEnded()} {
		if strings.Contains(string(d.Body), `class="docs-nav"`) {
			t.Error("a sign-in page shows the navigation")
		}
	}
}
