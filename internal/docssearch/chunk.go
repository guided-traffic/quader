package docssearch

import (
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"

	"github.com/guided-traffic/quader/internal/manual"
)

// MaxChunkWords bounds a chunk: a section longer than this is split between its blocks, and a block longer than this between its
// lines (a long table). With the manual's tables and code a word is one to three of the model's tokens, so a chunk stays below the
// 512 tokens a text is cut at (Q-AGENT-14's measurement chunked the manual so).
const MaxChunkWords = 200

// Page is a page of the manual as the index holds it.
type Page struct {
	// Key is the page's address below the site's base, `<section>/<page>`.
	Key   string
	Title string
	// Section is the title of the page's section.
	Section string
	// Markdown is the page's file, line ends normalised to "\n".
	Markdown string
	// Sections are the page's headings below its title, each with the byte range of Markdown from its heading to the next heading
	// of the same or a higher level.
	Sections []Section
}

// Section is a heading of a page and the part of the page it heads.
type Section struct {
	Anchor  string
	Heading string
	Level   int
	// Start and End are byte offsets into Page.Markdown: the heading's line and the end of its section.
	Start, End int
}

// Chunk is the unit the index ranks: a part of a page's section under its heading path.
type Chunk struct {
	// Page is the page's key.
	Page string
	// Title is the page's title.
	Title string
	// Heading is the path of the `##` and `###` headings above the chunk, joined by " › "; empty for the text above the first.
	Heading string
	// Anchor is the id of the chunk's nearest `##` or `###` heading; empty for the text above the first.
	Anchor string
	Body   string
}

// HeadPath is the chunk's title and heading path.
func (c Chunk) HeadPath() string {
	if c.Heading == "" {
		return c.Title
	}
	return c.Title + " › " + c.Heading
}

// EmbedText is what the model embeds: the head path, a blank line and the body.
func (c Chunk) EmbedText() string { return c.HeadPath() + "\n\n" + c.Body }

// Split splits every page of m, whose sources are files, into its chunks, in reading order (R-AGENT-016): the text above the first
// `##` heading with the page's summary, then one chunk per `##` and `###` section, a long one split further (MaxChunkWords). A
// Mermaid diagram's source and raw HTML are left out; a table's cells are joined by " | ".
func Split(m *manual.Manual, files fs.FS) ([]Page, []Chunk, error) {
	var (
		pages  []Page
		chunks []Chunk
	)
	for _, p := range m.Pages() {
		raw, err := fs.ReadFile(files, p.Key()+".md")
		if err != nil {
			return nil, nil, fmt.Errorf("docssearch: %w", err)
		}
		page, cs, err := SplitPage(p, string(raw))
		if err != nil {
			return nil, nil, err
		}
		pages = append(pages, page)
		chunks = append(chunks, cs...)
	}
	if len(chunks) == 0 {
		return nil, nil, fmt.Errorf("docssearch: the manual has no text")
	}
	return pages, chunks, nil
}

// markdown parses as internal/manual does, so that the headings and their order are the site's.
var markdown = goldmark.New(goldmark.WithExtensions(
	extension.Table, extension.Strikethrough, extension.Linkify, extension.TaskList,
))

// SplitPage splits one page, p of a loaded manual with raw its file.
func SplitPage(p *manual.Page, raw string) (Page, []Chunk, error) {
	key := p.Key()
	md := strings.ReplaceAll(raw, "\r\n", "\n")
	body, err := manual.Body(key, md)
	if err != nil {
		return Page{}, nil, fmt.Errorf("docssearch: %w", err)
	}
	offset := len(md) - len(body)
	src := []byte(body)
	doc := markdown.Parser().Parse(text.NewReader(src))

	// The anchors in the order the site gives them: every heading in document order (internal/manual's prepare).
	anchors := map[ast.Node]string{}
	var headings []*ast.Heading
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering {
			headings = append(headings, h)
		}
		return ast.WalkContinue, nil
	})
	if len(headings) != len(p.Anchors) {
		return Page{}, nil, fmt.Errorf("docssearch: %s: %d headings, the site names %d anchors", key, len(headings), len(p.Anchors))
	}
	page := Page{Key: key, Title: p.Title, Section: p.Section.Title, Markdown: md}
	for i, h := range headings {
		anchors[h] = p.Anchors[i]
		page.Sections = append(page.Sections, Section{
			Anchor: p.Anchors[i], Heading: strings.TrimSpace(inlineText(h, src)), Level: h.Level, Start: offset + lineStart(h, src),
		})
	}
	for i := range page.Sections {
		page.Sections[i].End = len(md)
		for _, next := range page.Sections[i+1:] {
			if next.Level <= page.Sections[i].Level {
				page.Sections[i].End = next.Start
				break
			}
		}
	}

	s := splitter{page: key, title: p.Title}
	s.add(p.Summary)
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok && h.Level <= 3 {
			s.heading(h.Level, strings.TrimSpace(inlineText(h, src)), anchors[h])
			continue
		}
		s.add(strings.TrimSpace(blockText(n, src)))
	}
	s.flush()
	return page, s.out, nil
}

// splitter collects the blocks of the current section and cuts a chunk at a heading or at MaxChunkWords.
type splitter struct {
	page, title string
	h2, h3      string
	anchor      string
	blocks      []string
	words       int
	out         []Chunk
}

func (s *splitter) heading(level int, text, anchor string) {
	s.flush()
	if level == 2 {
		s.h2, s.h3 = text, ""
	} else {
		s.h3 = text
	}
	s.anchor = anchor
}

func (s *splitter) add(block string) {
	for _, b := range splitBlock(block) {
		w := len(strings.Fields(b))
		if s.words > 0 && s.words+w > MaxChunkWords {
			s.flush()
		}
		s.blocks = append(s.blocks, b)
		s.words += w
	}
}

func (s *splitter) flush() {
	if len(s.blocks) == 0 {
		return
	}
	var path []string
	for _, h := range []string{s.h2, s.h3} {
		if h != "" {
			path = append(path, h)
		}
	}
	s.out = append(s.out, Chunk{
		Page: s.page, Title: s.title, Heading: strings.Join(path, " › "), Anchor: s.anchor,
		Body: strings.Join(s.blocks, "\n"),
	})
	s.blocks, s.words = nil, 0
}

// splitBlock cuts a block longer than MaxChunkWords between its lines.
func splitBlock(b string) []string {
	if b == "" {
		return nil
	}
	if len(strings.Fields(b)) <= MaxChunkWords {
		return []string{b}
	}
	var (
		out   []string
		cur   []string
		words int
	)
	for _, l := range strings.Split(b, "\n") {
		w := len(strings.Fields(l))
		if words > 0 && words+w > MaxChunkWords {
			out = append(out, strings.Join(cur, "\n"))
			cur, words = nil, 0
		}
		cur = append(cur, l)
		words += w
	}
	return append(out, strings.Join(cur, "\n"))
}

// lineStart is the byte offset of the start of a heading's first line in src.
func lineStart(h *ast.Heading, src []byte) int {
	pos := 0
	if h.Lines().Len() > 0 {
		pos = h.Lines().At(0).Start
	} else if t, ok := h.FirstChild().(*ast.Text); ok {
		pos = t.Segment.Start
	}
	for pos > 0 && src[pos-1] != '\n' {
		pos--
	}
	return pos
}

// blockText is the plain text of a block: paragraphs and list items on lines of their own, table cells joined by " | ", code as it
// stands; a Mermaid diagram's source and raw HTML give nothing.
func blockText(n ast.Node, src []byte) string {
	switch b := n.(type) {
	case *ast.FencedCodeBlock:
		if string(b.Language(src)) == "mermaid" {
			return ""
		}
		return linesText(b, src)
	case *ast.CodeBlock:
		return linesText(b, src)
	case *ast.HTMLBlock:
		return ""
	case *ast.Heading:
		return inlineText(b, src)
	case *extast.Table:
		var rows []string
		for r := b.FirstChild(); r != nil; r = r.NextSibling() {
			var cells []string
			for c := r.FirstChild(); c != nil; c = c.NextSibling() {
				cells = append(cells, strings.TrimSpace(inlineText(c, src)))
			}
			rows = append(rows, strings.Join(cells, " | "))
		}
		return strings.Join(rows, "\n")
	case *ast.Paragraph, *ast.TextBlock:
		return inlineText(b, src)
	}
	var parts []string
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if t := strings.TrimSpace(blockText(c, src)); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n")
}

func linesText(n ast.Node, src []byte) string {
	var sb strings.Builder
	lines := n.Lines()
	for i := range lines.Len() {
		seg := lines.At(i)
		sb.Write(seg.Value(src))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// inlineText is the text of an inline subtree: text, code spans, the texts of links and images; raw HTML gives nothing.
func inlineText(n ast.Node, src []byte) string {
	var sb strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := c.(type) {
		case *ast.Text:
			sb.Write(t.Segment.Value(src))
			if t.SoftLineBreak() || t.HardLineBreak() {
				sb.WriteByte(' ')
			}
		case *ast.String:
			sb.Write(t.Value)
		case *ast.AutoLink:
			sb.Write(t.Label(src))
		case *ast.RawHTML:
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return sb.String()
}

// sortByLength orders chunk indexes by the length of their text, so that a batch of the model pads little.
func sortByLength(texts []string) []int {
	order := make([]int, len(texts))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return len(texts[order[a]]) < len(texts[order[b]]) })
	return order
}
