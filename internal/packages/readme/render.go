package readme

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	mdhtml "github.com/yuin/goldmark/renderer/html"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/guided-traffic/quader/internal/bidi"
)

// Version is the renderer version. It is part of the ETag of a README answer
// (R-API-029) and is raised whenever Quader's own renderer code or the sanitizer
// policy changes what a source renders to; a library upgrade changes PolicyHash
// by itself.
const Version = 4

// The limits of R-UI-008 that are not configuration.
const (
	// MaxHTMLBytes is the largest rendered document.
	MaxHTMLBytes = 1 << 20
	// RenderTimeout is the longest a caller waits for a slot and a rendering. goldmark cannot be stopped: a rendering over it runs to
	// its end in its slot (Work).
	RenderTimeout = 2 * time.Second
)

// UserContent is the prefix of every id and name a README keeps.
const UserContent = "user-content-"

// ExternalRel is the rel of every link that leaves quader.
const ExternalRel = "nofollow noopener noreferrer"

// Options configure [New].
type Options struct {
	// MaxSourceBytes is ui.readme.max_source_bytes; a longer source is cut.
	MaxSourceBytes int
	// ImageOrigins are the exact https origins whose images stay
	// (ui.readme.external_image_origins).
	ImageOrigins []string
	// OwnOrigins are the origins of quader itself (server.base_url and the endpoint
	// base URLs): an image from one of them is dropped, so that a README cannot make
	// the viewer's browser send authenticated requests to package or file endpoints
	// (R-AUTHZ-008).
	OwnOrigins []string
	// Work is the replica's shared state of its renderers: the slots of the renderings that run at once and the Store of finished
	// ones. nil gives the renderer a Work of its own without a Store.
	Work *Work
}

// Renderer renders READMEs. It is safe for concurrent use.
type Renderer struct {
	maxSource int
	allowed   map[string]bool
	own       map[string]bool
	policy    *bluemonday.Policy
	md        goldmark.Markdown
	hash      string
	work      *Work
	// timeout is RenderTimeout; a test of the size limit gives a slow machine more.
	timeout time.Duration
}

// New builds a renderer. An origin that is not an exact https origin is an error.
func New(o Options) (*Renderer, error) {
	if o.MaxSourceBytes < 1 {
		return nil, fmt.Errorf("readme: max source bytes must be positive, got %d", o.MaxSourceBytes)
	}
	r := &Renderer{maxSource: o.MaxSourceBytes, allowed: map[string]bool{}, own: map[string]bool{}, work: o.Work, timeout: RenderTimeout}
	if r.work == nil {
		r.work = NewWork(WorkOptions{})
	}
	for _, s := range o.ImageOrigins {
		origin, err := ExactOrigin(s)
		if err != nil {
			return nil, fmt.Errorf("readme: image origin %q: %w", s, err)
		}
		r.allowed[origin] = true
	}
	for _, s := range o.OwnOrigins {
		if u, err := url.Parse(s); err == nil && u.Host != "" {
			r.own[originOf(u)] = true
		}
	}
	for origin := range r.allowed {
		if r.own[origin] {
			return nil, fmt.Errorf("readme: image origin %q is an origin of this installation", origin)
		}
	}
	r.policy = newPolicy()
	r.md = goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithRendererOptions(mdhtml.WithUnsafe()),
	)
	origins := make([]string, 0, len(r.allowed))
	for k := range r.allowed {
		origins = append(origins, k)
	}
	sort.Strings(origins)
	sum := sha256.Sum256([]byte(fmt.Sprintf("renderer %d\nlibraries\n%s\norigins\n", Version, libraries()) + strings.Join(origins, "\n")))
	r.hash = hex.EncodeToString(sum[:8])
	return r, nil
}

// ExactOrigin checks the form of an external image origin of R-UI-008: scheme
// https, a host, an optional port, and nothing else. It returns the origin in the
// form it is compared in.
func ExactOrigin(s string) (string, error) {
	if strings.ContainsAny(s, "*; ,'\"\r\n") {
		return "", fmt.Errorf("contains a character that is not allowed in an origin")
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", err
	}
	if u.Scheme != "https" || u.Host == "" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", fmt.Errorf("must be an https origin of the form https://host[:port]")
	}
	return originOf(u), nil
}

func originOf(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if u.Scheme == "https" && port == "443" || u.Scheme == "http" && port == "80" {
		port = ""
	}
	if port != "" {
		host += ":" + port
	}
	return strings.ToLower(u.Scheme) + "://" + host
}

// PolicyHash identifies what, besides the source, decides the rendered HTML: the
// renderer version (Quader's own code), the versions of the libraries that parse,
// render and sanitize and of the Go toolchain, read from the binary's build
// information so that an upgrade changes it without anyone raising Version, and
// the list of external image origins. It is part of the ETag of a README answer
// and of the key of the replica's renderings, and a Bastion's catalogue renders
// every document again when it changes.
func (r *Renderer) PolicyHash() string { return r.hash }

// renderingModules are the modules whose code decides what a source renders to: the Markdown parser, the sanitizer, the CSS
// parser the sanitizer reads style values with, and the HTML tokenizer of the finisher. A test holds the list to the package's
// dependencies, so a library that enters the renderer enters the key.
func renderingModules() []string {
	return []string{
		"github.com/aymerick/douceur",
		"github.com/gorilla/css",
		"github.com/microcosm-cc/bluemonday",
		"github.com/yuin/goldmark",
		"golang.org/x/net",
	}
}

// libraries is one line per rendering module, "path version sum" as the binary was built with it (the replacement where one is
// set), "path unknown" for a module the build information does not name, and the Go version, whose standard library escapes and
// parses URLs.
var libraries = sync.OnceValue(func() string {
	deps := map[string]*debug.Module{}
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			if d.Replace != nil {
				deps[d.Path] = d.Replace
			} else {
				deps[d.Path] = d
			}
		}
	}
	mods := renderingModules()
	lines := make([]string, 0, len(mods)+1)
	for _, p := range mods {
		if d := deps[p]; d != nil {
			lines = append(lines, p+" "+d.Path+"@"+d.Version+" "+d.Sum)
		} else {
			lines = append(lines, p+" unknown")
		}
	}
	return strings.Join(append(lines, runtime.Version()), "\n")
})

// Result is a rendered README.
type Result struct {
	// HTML is sanitized.
	HTML string
	// Truncated is true when the source or the rendered HTML exceeded a limit, the
	// source's shape would take goldmark too long, or the caller waited too long.
	Truncated bool
	// ExternalImagesBlocked counts the images replaced by links.
	ExternalImagesBlocked int32
}

// Render renders a Markdown source. It always returns sanitized HTML: a source above
// the limit is cut, and a rendering that is too large, of a shape too slow for goldmark
// (shapeCost) or not done within RenderTimeout falls back to the escaped text, with
// Truncated set. A finished rendering is kept in the Work's Store.
func (r *Renderer) Render(source string) Result {
	return r.render(source, resolve{})
}

// SanitizeHTML applies the allowlist and the link and image rules of the policy to HTML that somebody else wrote, such as the
// documentation an upstream Ansible Galaxy sends (ADR-196, R-ANS-039). It does no Markdown: the input is HTML, and what the policy does
// not allow is removed. An input above [MaxHTMLBytes] is not parsed; it comes back as escaped text, cut as the fallback of a rendering is,
// and so does one whose result is above it.
func (r *Renderer) SanitizeHTML(src string) string {
	if len(src) > MaxHTMLBytes {
		return plain(src)
	}
	return r.work.cached(key(kindSanitize, r.hash, src), func() Result { return r.sanitize(src, resolve{}) }).HTML
}

// SanitizeHTMLLinked is [Renderer.SanitizeHTML] for HTML whose relative links point at pages the caller knows, such as the links the
// Ansible documentation's converter makes to an entry or an option (R-ANS-048): every link target that is not an absolute address goes
// through links, which keeps or removes it. rule names links with its version when links depends on the target alone: the result is then
// kept in the Work's Store under the rule, so the same HTML is sanitized once; "" keeps nothing.
func (r *Renderer) SanitizeHTMLLinked(src string, links Links, rule string) string {
	if len(src) > MaxHTMLBytes {
		return plain(src)
	}
	job := func() Result { return r.sanitize(src, resolve{links: links}) }
	if rule == "" {
		return job().HTML
	}
	return r.work.cached(key(kindSanitize+"\x00"+rule, r.hash, src), job).HTML
}

// RenderHTML sanitizes HTML an upstream rendered (an Ansible role's readme_html, R-ANS-039): the allowlist, the link rules and the image
// rules of a rendered Markdown source, with the count of the external images it replaced. A source or a result above MaxHTMLBytes is shown
// as the source's escaped text, cut, with Truncated set.
func (r *Renderer) RenderHTML(src string) Result {
	if len(src) > MaxHTMLBytes {
		return Result{HTML: plain(cutRunes(src, MaxHTMLBytes)), Truncated: true}
	}
	return r.work.cached(key(kindHTML, r.hash, src), func() Result { return r.sanitize(src, resolve{}) })
}

// sanitize is the job of the three HTML entries. A dropped image becomes a link several times its size, so the result is measured too:
// one above MaxHTMLBytes is the escaped source, which is what the caller gets and what the Store keeps (Q-UI-3431).
func (r *Renderer) sanitize(src string, rs resolve) Result {
	out, blocked := r.finish(r.policy.SanitizeBytes([]byte(src)), rs)
	if len(out) > MaxHTMLBytes {
		return Result{HTML: plain(src), Truncated: true}
	}
	return Result{HTML: out, ExternalImagesBlocked: blocked}
}

// RenderText shows a source in a markup Quader does not render (a PyPI description of reStructuredText or plain text, formats/pypi.md
// R-PYPI-021) as it is: escaped, in a pre element, never read as Markdown. A source above the limit is cut, with Truncated set.
func (r *Renderer) RenderText(src string) Result {
	cut := len(src) > r.maxSource || len(src) > MaxHTMLBytes/6-16
	return Result{HTML: plain(cutRunes(src, r.maxSource)), Truncated: cut}
}

// Links resolves the target of a link that is neither an absolute http, https or
// mailto address: a fragment or a relative reference. It returns the target the
// link keeps, or false to remove it like any other relative link.
type Links func(href string) (string, bool)

// resolve are the caller's resolvers of a rendering: links for the targets of links, images for the relative sources of images; nil
// applies the policy of a README.
type resolve struct {
	links, images Links
}

// RenderLinked renders a source whose relative links point at documents the caller
// knows, such as the pages of the manual: every link target that is not an absolute
// address goes through links, which decides what it becomes. With images, every
// relative image source goes through images, and one it refuses is the image's
// alternative text (a model card's image the remote has not stored, formats/huggingface.md
// R-HF-018). Everything else is [Renderer.Render].
func (r *Renderer) RenderLinked(source string, links, images Links) Result {
	return r.render(source, resolve{links: links, images: images})
}

func (r *Renderer) render(source string, rs resolve) Result {
	cut := false
	if len(source) > r.maxSource {
		source, cut = cutRunes(source, r.maxSource), true
	}
	// A source with links of the caller's is rendered for that call alone: what the links make of it is not part of the key.
	k := ""
	if rs.links == nil && rs.images == nil {
		k = key(kindMarkdown, r.hash, source)
	}
	fallback := func() Result { return Result{HTML: plain(source), Truncated: true} }
	res := r.work.bounded(k, r.timeout, fallback, func() Result { return r.passes(source, rs) })
	res.Truncated = res.Truncated || cut
	return res
}

// passes renders source, and again from a proportionally shorter source while the HTML is over its limit. A source whose shape would
// cost goldmark more than the time limit allows is not rendered (shapeCost).
func (r *Renderer) passes(source string, rs resolve) Result {
	if shapeCost(source) > maxShapeCost {
		return Result{HTML: plain(source), Truncated: true}
	}
	truncated := false
	for range 8 {
		res := r.pipeline(source, rs)
		if len(res.HTML) <= MaxHTMLBytes {
			res.Truncated = res.Truncated || truncated
			return res
		}
		// Too large: keep the share of the source that fits, with a tenth to spare, so
		// that the next pass is the last in all but a degenerate case.
		source, truncated = cutRunes(source, int(int64(len(source))*MaxHTMLBytes/int64(len(res.HTML))*9/10)), true
	}
	return Result{HTML: plain(source), Truncated: true}
}

func (r *Renderer) pipeline(source string, rs resolve) Result {
	var buf bytes.Buffer
	if err := r.md.Convert([]byte(source), &buf); err != nil {
		return Result{HTML: plain(source), Truncated: true}
	}
	clean := r.policy.SanitizeBytes(buf.Bytes())
	out, blocked := r.finish(clean, rs)
	return Result{HTML: out, ExternalImagesBlocked: blocked}
}

// plain is the fallback: the source as escaped text, cut so that the escaped text fits
// the limit for the rendered document. Escaping grows a character by at most a factor
// of six (&#34;), so a source of a sixth of the limit always fits. It is preformatted text, so it holds no bidirectional control (codeOrder).
func plain(source string) string {
	return "<pre>" + html.EscapeString(bidi.Strip(cutRunes(source, MaxHTMLBytes/6-16))) + "</pre>"
}

func cutRunes(s string, n int) string {
	if n >= len(s) {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

var (
	langClass   = regexp.MustCompile(`^language-[A-Za-z0-9_+.#-]{1,40}$`)
	userContent = regexp.MustCompile(`^user-content-[A-Za-z0-9_.:\p{L}\p{N}%-]{0,200}$`)
	alignValue  = regexp.MustCompile(`^(left|center|right)$`)
	numeric     = regexp.MustCompile(`^[0-9]{1,4}$`)
)

// newPolicy is the allowlist of R-UI-008. Elements and attributes outside it are
// removed; the content of the elements that carry code or foreign documents is
// removed with them.
func newPolicy() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("h1", "h2", "h3", "h4", "h5", "h6", "p", "br", "hr", "blockquote", "ul", "ol", "li",
		"dl", "dt", "dd", "pre", "code", "kbd", "samp", "em", "strong", "del", "ins", "sup", "sub", "a", "img",
		"table", "thead", "tbody", "tfoot", "tr", "th", "td", "details", "summary", "input")
	p.SkipElementsContent("script", "style", "iframe", "object", "embed", "svg", "math", "noscript", "template",
		"form", "select", "textarea", "title")
	p.AllowURLSchemes("http", "https", "mailto")
	p.AllowRelativeURLs(true)
	p.AllowAttrs("href").OnElements("a")
	p.AllowAttrs("src", "alt").OnElements("img")
	p.AllowAttrs("width", "height").Matching(numeric).OnElements("img")
	p.AllowAttrs("id", "name").Matching(userContent).Globally()
	p.AllowAttrs("class").Matching(langClass).OnElements("code")
	p.AllowAttrs("align").Matching(alignValue).OnElements("th", "td")
	p.AllowAttrs("colspan", "rowspan").Matching(numeric).OnElements("th", "td")
	p.AllowAttrs("open").OnElements("details")
	p.AllowAttrs("type").Matching(regexp.MustCompile(`^checkbox$`)).OnElements("input")
	p.AllowAttrs("checked", "disabled").OnElements("input")
	return p
}

// finish applies what the allowlist cannot say to the sanitized fragment.
func (r *Renderer) finish(clean []byte, rs resolve) (string, int32) {
	root := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Div, Data: "div"}
	nodes, err := xhtml.ParseFragment(bytes.NewReader(clean), root)
	if err != nil {
		return plain(string(clean)), 0
	}
	for _, n := range nodes {
		root.AppendChild(n)
	}
	f := &finisher{r: r, links: rs.links, images: rs.images, seen: map[string]int{}}
	f.walk(root)
	codeOrder(root, false)
	var out bytes.Buffer
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		if err := xhtml.Render(&out, c); err != nil {
			return plain(string(clean)), 0
		}
	}
	return out.String(), f.blocked
}

type finisher struct {
	r       *Renderer
	links   Links
	images  Links
	seen    map[string]int
	blocked int32
}

// walk visits the children before the element, so that an anchor is judged after
// the images inside it and an unwrapped anchor leaves no unvisited child behind.
func (f *finisher) walk(n *xhtml.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		f.walk(c)
		if c.Type == xhtml.ElementNode {
			f.element(c)
		}
		c = next
	}
}

// codeOrder removes the bidirectional controls from every text inside code and preformatted text, so that a command reads in the order it
// is copied. Prose keeps them, because right-to-left scripts need them (Q-UI-3430). It runs over the finished tree, once, so that the label
// of a dropped image is covered and nested elements cost nothing extra.
func codeOrder(n *xhtml.Node, code bool) {
	if n.Type == xhtml.TextNode {
		if code {
			n.Data = bidi.Strip(n.Data)
		}
		return
	}
	switch n.DataAtom {
	case atom.Pre, atom.Code, atom.Kbd, atom.Samp:
		code = true
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		codeOrder(c, code)
	}
}

func (f *finisher) element(n *xhtml.Node) {
	switch n.DataAtom {
	case atom.A:
		f.anchor(n)
	case atom.Img:
		f.image(n)
	case atom.Input:
		f.checkbox(n)
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		if slug := HeadingSlug(textOf(n), f.seen); slug != "" {
			setAttr(n, "id", UserContent+slug)
		}
	}
}

// anchor keeps a link to a fragment, an http or https address or a mail address.
// Any other target is removed; an anchor left with neither target nor name is
// reduced to its text. With [Links], every target that is not an absolute address
// is what links makes of it.
func (f *finisher) anchor(n *xhtml.Node) {
	href := strings.TrimSpace(attr(n, "href"))
	switch {
	case href == "":
	case f.links != nil && !absolute(href):
		if to, ok := f.links(href); ok {
			setAttr(n, "href", to)
		} else {
			delAttr(n, "href")
		}
	case strings.HasPrefix(href, "#"):
		setAttr(n, "href", href)
	case absolute(href):
		setAttr(n, "href", href)
		setAttr(n, "rel", ExternalRel)
	default:
		delAttr(n, "href")
	}
	delAttr(n, "target")
	if attr(n, "href") == "" && attr(n, "id") == "" && attr(n, "name") == "" {
		unwrap(n)
	}
}

// absolute reports whether s is an absolute http, https or mailto address.
func absolute(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Host != ""
	case "mailto":
		return true
	}
	return false
}

// image applies the image policy of Q-UI-6: an https image of a listed origin
// stays, an image of quader's own origin and a relative or other source is dropped,
// and every other image becomes a link, or only its text inside a link. With an images
// resolver (RenderLinked), a relative source is what it makes of it, and one it refuses is the image's
// alternative text: the image of a model card the remote holds is its stored file, one
// it does not hold is asked of nobody (formats/huggingface.md R-HF-018).
func (f *finisher) image(n *xhtml.Node) {
	src := strings.TrimSpace(attr(n, "src"))
	u, err := url.Parse(src)
	if err == nil && f.images != nil && src != "" && u.Scheme == "" && u.Host == "" {
		f.linkedImage(n, src)
		return
	}
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		remove(n)
		return
	}
	origin := originOf(u)
	switch {
	case f.r.own[origin]:
		remove(n)
	case u.Scheme == "https" && f.r.allowed[origin]:
		delAttr(n, "srcset")
	default:
		f.blocked++
		text := externalImageLabel(strings.TrimSpace(attr(n, "alt")))
		if insideAnchor(n) {
			replace(n, text)
			return
		}
		a := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.A, Data: "a", Attr: []xhtml.Attribute{
			{Key: "href", Val: src}, {Key: "rel", Val: ExternalRel},
		}}
		a.AppendChild(text)
		replace(n, a)
	}
}

// linkedImage gives a relative image the source links makes of it, or puts its alternative text in its place.
func (f *finisher) linkedImage(n *xhtml.Node, src string) {
	if to, ok := f.images(src); ok {
		setAttr(n, "src", to)
		delAttr(n, "srcset")
		return
	}
	if alt := strings.TrimSpace(attr(n, "alt")); alt != "" {
		replace(n, &xhtml.Node{Type: xhtml.TextNode, Data: alt})
		return
	}
	remove(n)
}

// The classes of the label of a dropped image. The policy allows a class on code
// alone, so no source can forge them; the UI writes the label in the reader's
// language from them (R-UI-008), and a client without the UI shows the English.
const (
	ExternalImageClass    = "external-image"
	ExternalImageAltClass = "external-image-alt"
)

// externalImageLabel is the label of a dropped image: "External image", and the
// image's alternative text in a span of its own.
func externalImageLabel(alt string) *xhtml.Node {
	label := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Span, Data: "span", Attr: []xhtml.Attribute{{Key: "class", Val: ExternalImageClass}}}
	if alt == "" {
		label.AppendChild(&xhtml.Node{Type: xhtml.TextNode, Data: "External image"})
		return label
	}
	label.AppendChild(&xhtml.Node{Type: xhtml.TextNode, Data: "External image: "})
	span := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Span, Data: "span", Attr: []xhtml.Attribute{{Key: "class", Val: ExternalImageAltClass}}}
	span.AppendChild(&xhtml.Node{Type: xhtml.TextNode, Data: alt})
	label.AppendChild(span)
	return label
}

// checkbox keeps the checkboxes of task lists and makes them read-only.
func (f *finisher) checkbox(n *xhtml.Node) {
	if !strings.EqualFold(attr(n, "type"), "checkbox") {
		remove(n)
		return
	}
	setAttr(n, "disabled", "")
}

func insideAnchor(n *xhtml.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.DataAtom == atom.A {
			return true
		}
	}
	return false
}

func attr(n *xhtml.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func setAttr(n *xhtml.Node, key, val string) {
	for i := range n.Attr {
		if n.Attr[i].Key == key {
			n.Attr[i].Val = val
			return
		}
	}
	n.Attr = append(n.Attr, xhtml.Attribute{Key: key, Val: val})
}

func delAttr(n *xhtml.Node, key string) {
	out := n.Attr[:0]
	for _, a := range n.Attr {
		if a.Key != key {
			out = append(out, a)
		}
	}
	n.Attr = out
}

func remove(n *xhtml.Node) {
	if n.Parent != nil {
		n.Parent.RemoveChild(n)
	}
}

func replace(n, with *xhtml.Node) {
	if n.Parent != nil {
		n.Parent.InsertBefore(with, n)
		n.Parent.RemoveChild(n)
	}
}

// unwrap replaces an element by its children.
func unwrap(n *xhtml.Node) {
	p := n.Parent
	if p == nil {
		return
	}
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		n.RemoveChild(c)
		p.InsertBefore(c, n)
		c = next
	}
	p.RemoveChild(n)
}

func textOf(n *xhtml.Node) string {
	var b strings.Builder
	var rec func(*xhtml.Node)
	rec = func(x *xhtml.Node) {
		if x.Type == xhtml.TextNode {
			b.WriteString(x.Data)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			rec(c)
		}
	}
	rec(n)
	return b.String()
}

// HeadingSlug is the anchor name of a heading: trimmed, lower case, every character
// that is no letter, digit, white space, underscore or hyphen removed, white space
// to hyphens. seen counts a repeated name so that the second "Usage" is "usage-1".
// It is the rule of headingSlug in web/src/app/features/packages/package-readme.ts
// and the two are kept identical (Q-UI-76): the component derives the anchors again
// from the text of the headings, so that the links of a table of contents that this
// renderer wrote resolve. The text functions are those of JavaScript's trim,
// toLowerCase and \s, not Go's, because the browser runs the other half.
func HeadingSlug(heading string, seen map[string]int) string {
	var b strings.Builder
	for _, r := range jsLower(strings.TrimFunc(heading, jsSpace)) {
		switch {
		case jsSpace(r):
			b.WriteByte('-')
		case unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' || r == '-':
			b.WriteRune(r)
		}
	}
	base := b.String()
	n := seen[base]
	seen[base] = n + 1
	if n == 0 {
		return base
	}
	return base + "-" + strconv.Itoa(n)
}

// jsSpace is what JavaScript calls white space (the regular expression class \s and
// String.prototype.trim): the ECMAScript WhiteSpace and LineTerminator productions.
// Go's unicode.IsSpace differs: it counts U+0085 and lacks U+FEFF.
func jsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// jsLower is String.prototype.toLowerCase: the simple mapping of Unicode, the one
// unconditional special case (U+0130 becomes "i" and a combining dot) and the
// context rule for the final sigma, which strings.ToLower does not know.
func jsLower(s string) string {
	rs := []rune(s)
	out := make([]rune, 0, len(rs))
	for i, r := range rs {
		switch {
		case r == 0x130:
			out = append(out, 'i', 0x307)
		case r == 'Σ' && finalSigma(rs, i):
			out = append(out, 'ς')
		default:
			out = append(out, unicode.ToLower(r))
		}
	}
	return string(out)
}

// finalSigma is the Final_Sigma condition: a cased letter before the sigma, with
// only case-ignorable characters between, and none after it.
func finalSigma(rs []rune, i int) bool {
	before := false
	for j := i - 1; j >= 0; j-- {
		if caseIgnorable(rs[j]) {
			continue
		}
		before = cased(rs[j])
		break
	}
	if !before {
		return false
	}
	for j := i + 1; j < len(rs); j++ {
		if caseIgnorable(rs[j]) {
			continue
		}
		return !cased(rs[j])
	}
	return true
}

func cased(r rune) bool { return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r) }

func caseIgnorable(r rune) bool {
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk) ||
		strings.ContainsRune("'.:·‘\u2019․‧︓﹒﹕＇．：", r)
}
