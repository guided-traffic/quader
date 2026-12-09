package manual

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/guided-traffic/quader/internal/packages/readme"
)

// The conventions of a page beyond GitHub's Markdown (Q-UI-1682), each of which GitHub shows as well:
//
//   - an alert, a block quote whose first line is `[!NOTE]`, `[!WARNING]` or `[!TIP]`;
//   - the availability box, a paragraph right under a heading whose lines start with **Who:**, **Where:** or **Formats:**;
//   - raw HTML only as `<details>` and `<summary>`.
//
// The text is the binary's own and trusted, so a heading keeps its plain GitHub slug as its id and no sanitizer runs; what a page
// may hold is enforced here instead, by refusing everything else.

// alertTitle is the title of an alert of a page, "" for a marker that is none (functions, not maps: no package holds mutable
// state, R-ARCH-032).
func alertTitle(marker string) string {
	switch marker {
	case "NOTE":
		return "Note"
	case "WARNING":
		return "Warning"
	case "TIP":
		return "Tip"
	}
	return ""
}

// availabilityTerm is the term of an availability line's label, "" for a label that is none.
func availabilityTerm(label string) string {
	switch label {
	case "Who:", "Where:", "Formats:":
		return strings.TrimSuffix(label, ":")
	}
	return ""
}

var (
	alertMarker = regexp.MustCompile(`^\[!([A-Z]+)\]$`)
	// allowedTag is the raw HTML a page may hold.
	allowedTag = regexp.MustCompile(`</?(details|summary)( open)?>`)
)

var (
	kindAlert            = ast.NewNodeKind("Alert")
	kindAvailability     = ast.NewNodeKind("Availability")
	kindAvailabilityItem = ast.NewNodeKind("AvailabilityItem")
	kindDiagram          = ast.NewNodeKind("Diagram")
	kindShot             = ast.NewNodeKind("Shot")
)

// alertNode is a block quote that is an alert.
type alertNode struct {
	ast.BaseBlock
	typ string
}

func (n *alertNode) Kind() ast.NodeKind               { return kindAlert }
func (n *alertNode) Dump(source []byte, level int)    { ast.DumpHelper(n, source, level, nil, nil) }
func (n *availabilityNode) Kind() ast.NodeKind        { return kindAvailability }
func (n *availabilityNode) Dump(source []byte, l int) { ast.DumpHelper(n, source, l, nil, nil) }
func (n *availabilityItem) Kind() ast.NodeKind        { return kindAvailabilityItem }
func (n *availabilityItem) Dump(source []byte, l int) { ast.DumpHelper(n, source, l, nil, nil) }

func (n *diagramNode) Kind() ast.NodeKind        { return kindDiagram }
func (n *diagramNode) Dump(source []byte, l int) { ast.DumpHelper(n, source, l, nil, nil) }
func (n *shotNode) Kind() ast.NodeKind           { return kindShot }
func (n *shotNode) Dump(source []byte, l int)    { ast.DumpHelper(n, source, l, nil, nil) }

// diagramNode is a Mermaid block, drawn.
type diagramNode struct {
	ast.BaseBlock
	d *diagram
}

// shotNode is an image paragraph that shows a screenshot; light and dark are its pictures' names below AssetDir.
type shotNode struct {
	ast.BaseBlock
	s           *shot
	light, dark string
}

// availabilityNode is the availability box under a heading; its children are availabilityItems.
type availabilityNode struct{ ast.BaseBlock }

// availabilityItem is one line of the box: its label and, as children, the inline text after it.
type availabilityItem struct {
	ast.BaseBlock
	label string
}

// siteRenderer turns the pages of a manual into HTML.
type siteRenderer struct {
	m  *Manual
	md goldmark.Markdown
	// diagrams and shots are the illustrations the pages show, by hash and by id.
	diagrams, shots map[string]bool
	// setupShots is the setup-<id> screenshot of each page of the section formats, outside the bound of the others.
	setupShots map[string]string
}

func newRenderer(m *Manual) *siteRenderer {
	return &siteRenderer{m: m, diagrams: map[string]bool{}, shots: map[string]bool{}, setupShots: map[string]string{}, md: goldmark.New(
		goldmark.WithExtensions(
			// An alignment is an attribute, never a style attribute, which the site's CSP refuses.
			extension.NewTable(extension.WithTableCellAlignMethod(extension.TableCellAlignAttribute)),
			extension.Strikethrough, extension.Linkify, extension.TaskList,
		),
		goldmark.WithRendererOptions(html.WithUnsafe(), renderer.WithNodeRenderers(util.Prioritized(nodeRenderers{}, 100))),
	)}
}

// pageSource is a page between parsing and rendering.
type pageSource struct {
	page *Page
	src  []byte
	doc  ast.Node
	// images and mermaid are the page's images and Mermaid blocks, which illustrate turns into its screenshots and diagrams.
	images  []*ast.Image
	mermaid []*ast.FencedCodeBlock
}

// renderAll parses every page, gives its headings their slugs, checks what it may hold, resolves its links against the anchors of
// every page and renders it.
func (r *siteRenderer) renderAll(fsys fs.FS) []error {
	var problems []error
	var sources []*pageSource
	for _, p := range r.m.order {
		raw, err := fs.ReadFile(fsys, p.Key()+".md")
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", p.Key(), err))
			continue
		}
		if len(raw) > maxSourceBytes {
			problems = append(problems, fmt.Errorf("%s: the page exceeds %d bytes", p.Key(), maxSourceBytes))
			continue
		}
		// The slots the server fills per response stay the layout's: a page that wrote one would get the response's nonce.
		if slot := containsSlot(raw); slot != "" {
			problems = append(problems, fmt.Errorf("%s: the text holds %s, a slot of the server's", p.Key(), slot))
			continue
		}
		title, summary, body, err := parse(p.Key(), string(raw))
		if err != nil {
			problems = append(problems, err)
			continue
		}
		p.Title, p.Summary = title, summary
		src := []byte(body)
		ps := &pageSource{page: p, src: src, doc: r.md.Parser().Parse(text.NewReader(src))}
		problems = append(problems, ps.prepare()...)
		problems = append(problems, r.illustrate(fsys, ps)...)
		p.stats = measure(ps.doc, ps.src)
		p.search = pageEntries(p, ps.doc, ps.src)
		sources = append(sources, ps)
	}
	problems = append(problems, checkIllustrationFiles(fsys, r.diagrams, r.shots, r.setupShots)...)
	if len(problems) > 0 {
		return problems
	}
	anchors := map[string]map[string]bool{}
	for _, ps := range sources {
		set := map[string]bool{}
		for _, a := range ps.page.Anchors {
			set[a] = true
		}
		anchors[ps.page.Key()] = set
	}
	for _, ps := range sources {
		problems = append(problems, r.resolveLinks(ps, anchors)...)
		var b bytes.Buffer
		if err := r.md.Renderer().Render(&b, ps.src, ps.doc); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", ps.page.Key(), err))
			continue
		}
		out := b.String()
		// Tables sit in a container of the text column's width (R-UI-215: a wide table scrolls sideways in it, the page alone up
		// and down). The text is trusted and escaped, so the only <table> tags are the renderer's.
		out = strings.ReplaceAll(out, "<table>", `<div class="table-wrap"><table>`)
		out = strings.ReplaceAll(out, "</table>", "</table></div>")
		ps.page.HTML = out
	}
	return problems
}

// prepare gives every heading its slug, turns alerts and availability boxes into their nodes and refuses what a page may not hold.
func (ps *pageSource) prepare() []error {
	var problems []error
	key := ps.page.Key()
	seen := map[string]int{}
	var alerts []*ast.Blockquote
	var boxes []*ast.Paragraph
	_ = ast.Walk(ps.doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Heading:
			if n.Level == 1 {
				problems = append(problems, fmt.Errorf("%s: a second `# ` heading; below the title use `##` and lower", key))
			}
			txt := strings.TrimSpace(plainText(n, ps.src))
			slug := readme.HeadingSlug(txt, seen)
			n.SetAttributeString("id", []byte(slug))
			ps.page.Anchors = append(ps.page.Anchors, slug)
			if n.Level == 2 || n.Level == 3 {
				ps.page.Headings = append(ps.page.Headings, Heading{Level: n.Level, ID: slug, Text: txt})
			}
		case *ast.Blockquote:
			alerts = append(alerts, n)
		case *ast.Paragraph:
			if _, ok := n.PreviousSibling().(*ast.Heading); ok && availabilityLabel(n.FirstChild(), ps.src) != "" {
				boxes = append(boxes, n)
			}
		case *ast.Image:
			ps.images = append(ps.images, n)
		case *ast.FencedCodeBlock:
			if string(n.Language(ps.src)) == "mermaid" {
				ps.mermaid = append(ps.mermaid, n)
			}
		case *ast.HTMLBlock:
			var raw strings.Builder
			for i := 0; i < n.Lines().Len(); i++ {
				seg := n.Lines().At(i)
				raw.Write(seg.Value(ps.src))
			}
			if n.HasClosure() {
				raw.Write(n.ClosureLine.Value(ps.src))
			}
			if rest := allowedTag.ReplaceAllString(raw.String(), ""); strings.ContainsAny(rest, "<>") {
				problems = append(problems, fmt.Errorf("%s: raw HTML other than <details> and <summary>: %q", key, strings.TrimSpace(raw.String())))
			}
		case *ast.RawHTML:
			var raw strings.Builder
			for i := 0; i < n.Segments.Len(); i++ {
				seg := n.Segments.At(i)
				raw.Write(seg.Value(ps.src))
			}
			if allowedTag.FindString(raw.String()) != raw.String() {
				problems = append(problems, fmt.Errorf("%s: raw HTML %q; write a literal angle bracket as \\< and \\>", key, raw.String()))
			}
		}
		return ast.WalkContinue, nil
	})
	for _, b := range alerts {
		if err := ps.alert(b); err != nil {
			problems = append(problems, err)
		}
	}
	for _, p := range boxes {
		if err := ps.availability(p); err != nil {
			problems = append(problems, err)
		}
	}
	return problems
}

// alert turns a block quote that starts with an alert's marker into the alert.
func (ps *pageSource) alert(b *ast.Blockquote) error {
	first, ok := b.FirstChild().(*ast.Paragraph)
	if !ok {
		return nil
	}
	// The marker is the paragraph's first line: the inline nodes up to the first line break.
	var marker strings.Builder
	var line []ast.Node
	for c := first.FirstChild(); c != nil; c = c.NextSibling() {
		line = append(line, c)
		t, isText := c.(*ast.Text)
		if !isText {
			marker.WriteString("\x00")
			break
		}
		marker.Write(t.Segment.Value(ps.src))
		if t.SoftLineBreak() || t.HardLineBreak() {
			break
		}
	}
	g := alertMarker.FindStringSubmatch(strings.TrimSpace(marker.String()))
	if g == nil {
		return nil
	}
	title := alertTitle(g[1])
	if title == "" {
		return fmt.Errorf("%s: the alert [!%s]; a page has NOTE, WARNING and TIP", ps.page.Key(), g[1])
	}
	for _, c := range line {
		first.RemoveChild(first, c)
	}
	if first.ChildCount() == 0 {
		b.RemoveChild(b, first)
	}
	a := &alertNode{typ: strings.ToLower(g[1])}
	a.SetAttributeString("title", []byte(title))
	for c := b.FirstChild(); c != nil; c = b.FirstChild() {
		a.AppendChild(a, c)
	}
	b.Parent().ReplaceChild(b.Parent(), b, a)
	return nil
}

// availabilityLabel is the label of an availability line that starts with n, or "".
func availabilityLabel(n ast.Node, src []byte) string {
	e, ok := n.(*ast.Emphasis)
	if !ok || e.Level != 2 {
		return ""
	}
	return availabilityTerm(plainText(e, src))
}

// availability turns the paragraph under a heading into its box: one item per line, each line starting with its label.
func (ps *pageSource) availability(p *ast.Paragraph) error {
	box := &availabilityNode{}
	var item *availabilityItem
	labels := map[string]bool{}
	startLine := true
	for c := p.FirstChild(); c != nil; c = p.FirstChild() {
		if startLine {
			label := availabilityLabel(c, ps.src)
			if label == "" {
				return fmt.Errorf("%s: a line of an availability box does not start with **Who:**, **Where:** or **Formats:**", ps.page.Key())
			}
			if labels[label] {
				return fmt.Errorf("%s: the availability box names %s twice", ps.page.Key(), label)
			}
			labels[label] = true
			item = &availabilityItem{label: label}
			box.AppendChild(box, item)
			p.RemoveChild(p, c)
			startLine = false
			// The space after the label.
			if t, ok := p.FirstChild().(*ast.Text); ok {
				v := t.Segment.Value(ps.src)
				trimmed := bytes.TrimLeft(v, " ")
				t.Segment = t.Segment.WithStart(t.Segment.Start + len(v) - len(trimmed))
			}
			continue
		}
		if t, ok := c.(*ast.Text); ok && (t.SoftLineBreak() || t.HardLineBreak()) {
			t.SetSoftLineBreak(false)
			t.SetHardLineBreak(false)
			startLine = true
		}
		item.AppendChild(item, c)
	}
	p.Parent().ReplaceChild(p.Parent(), p, box)
	return nil
}

// resolveLinks turns a page's links to other pages into the site's addresses and refuses one to no page or no heading.
func (r *siteRenderer) resolveLinks(ps *pageSource, anchors map[string]map[string]bool) []error {
	var problems []error
	from := ps.page.Key()
	_ = ast.Walk(ps.doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		l, ok := n.(*ast.Link)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		href := string(l.Destination)
		if u, err := url.Parse(href); err == nil && u.Scheme != "" {
			return ast.WalkContinue, nil // an absolute link: upstream documentation, the repository on GitHub
		}
		target, fragment, _ := strings.Cut(href, "#")
		if f, err := url.PathUnescape(fragment); err == nil {
			fragment = f
		}
		key := from
		if target != "" {
			k, ok := pageKey(ps.page.Section.ID, target)
			if !ok {
				problems = append(problems, fmt.Errorf("%s: the link %q does not point at a page of the manual", from, href))
				return ast.WalkContinue, nil
			}
			key = k
		}
		set, ok := anchors[key]
		if !ok {
			problems = append(problems, fmt.Errorf("%s: the link %q points at no page of the manual", from, href))
			return ast.WalkContinue, nil
		}
		if fragment != "" && !set[fragment] {
			problems = append(problems, fmt.Errorf("%s: the link %q points at no heading of %s", from, href, key))
			return ast.WalkContinue, nil
		}
		out := ""
		if target != "" {
			out = r.m.base + key
		}
		if fragment != "" {
			out += "#" + fragment
		}
		l.Destination = []byte(out)
		return ast.WalkContinue, nil
	})
	return problems
}

// pageKey is the key of the page a relative link of a page of the section names, `<section>/<page>`; ok is false for a target
// that is no relative link to a Markdown file.
func pageKey(section, target string) (string, bool) {
	p, err := url.PathUnescape(target)
	if err != nil || !strings.HasSuffix(p, ".md") || strings.HasPrefix(p, "/") {
		return "", false
	}
	return strings.TrimSuffix(path.Clean(path.Join(section, p)), ".md"), true
}

// plainText is the text of a node and its descendants.
func plainText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch c := c.(type) {
		case *ast.Text:
			b.Write(c.Segment.Value(src))
			if c.SoftLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(c.Value)
		case *ast.AutoLink:
			b.Write(c.Label(src))
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

// nodeRenderers write the site's own forms of a node: the alerts, the availability box, the code blocks and the inline code.
type nodeRenderers struct{}

func (nodeRenderers) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindAlert, renderAlert)
	reg.Register(kindAvailability, renderAvailability)
	reg.Register(kindAvailabilityItem, renderAvailabilityItem)
	reg.Register(ast.KindFencedCodeBlock, renderCode)
	reg.Register(ast.KindCodeBlock, renderCode)
	reg.Register(ast.KindCodeSpan, renderCodeSpan)
	reg.Register(kindDiagram, renderDiagram)
	reg.Register(kindShot, renderShot)
}

func renderAlert(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*alertNode)
	if entering {
		title, _ := n.AttributeString("title")
		fmt.Fprintf(w, "<div class=\"alert alert-%s\" role=\"note\">\n<p class=\"alert-title\">%s</p>\n", n.typ, title)
	} else {
		_, _ = w.WriteString("</div>\n")
	}
	return ast.WalkContinue, nil
}

func renderAvailability(w util.BufWriter, _ []byte, _ ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		_, _ = w.WriteString("<dl class=\"availability\">\n")
	} else {
		_, _ = w.WriteString("</dl>\n")
	}
	return ast.WalkContinue, nil
}

func renderAvailabilityItem(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		fmt.Fprintf(w, "<div><dt>%s</dt><dd>", node.(*availabilityItem).label)
	} else {
		_, _ = w.WriteString("</dd></div>\n")
	}
	return ast.WalkContinue, nil
}

// renderCode writes a code block with its language as a label; the site's script adds the copy button to the label's bar.
func renderCode(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	lang := ""
	if f, ok := node.(*ast.FencedCodeBlock); ok {
		lang = string(f.Language(src))
	}
	if lang == "" {
		_, _ = w.WriteString("<div class=\"code-block\"><div class=\"code-head\"></div><pre><code>")
	} else {
		l := util.EscapeHTML([]byte(lang))
		fmt.Fprintf(w, "<div class=\"code-block\"><div class=\"code-head\"><span class=\"code-lang\">%s</span></div><pre><code class=\"language-%s\">", l, l)
	}
	lines := node.Lines()
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		_, _ = w.Write(util.EscapeHTML(seg.Value(src)))
	}
	_, _ = w.WriteString("</code></pre></div>\n")
	return ast.WalkSkipChildren, nil
}

// renderCodeSpan writes inline code with a line-break opportunity (<wbr>) at each of its own separators: after a /, _ or - and
// before a ., where a word of the code ends and the next begins. A narrow column breaks a key or a path there and never inside a
// word (R-UI-050); a code span that is still wider widens its table, which scrolls in its box. A line end inside the span is a
// space, as GitHub renders it.
func renderCodeSpan(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		_, _ = w.WriteString("</code>")
		return ast.WalkContinue, nil
	}
	var code []byte
	for c := node.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*ast.Text); ok {
			v := t.Segment.Value(src)
			if bytes.HasSuffix(v, []byte("\n")) {
				code = append(append(code, v[:len(v)-1]...), ' ')
				continue
			}
			code = append(code, v...)
		}
	}
	_, _ = w.WriteString("<code>")
	_, _ = w.WriteString(breakAtSeparators(string(code)))
	return ast.WalkSkipChildren, nil
}

// breakAtSeparators escapes inline code and puts a <wbr> after each run of /, _ or - that follows a word and precedes one (no break
// after a flag's leading --), and before each . between a word and a letter (a host's or a key's parts, not a version's 1.27.4).
func breakAtSeparators(code string) string {
	var b strings.Builder
	letter := func(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
	word := func(c byte) bool { return letter(c) || c >= '0' && c <= '9' }
	seenWord := false
	for i := 0; i < len(code); i++ {
		c := code[i]
		if i > 0 && seenWord && word(c) && strings.IndexByte("/_-", code[i-1]) >= 0 {
			b.WriteString("<wbr>")
		}
		if c == '.' && i > 0 && word(code[i-1]) && i+1 < len(code) && letter(code[i+1]) {
			b.WriteString("<wbr>")
		}
		if esc := util.EscapeHTMLByte(c); esc != nil {
			b.Write(esc)
		} else {
			b.WriteByte(c)
		}
		seenWord = seenWord || word(c)
	}
	return b.String()
}
