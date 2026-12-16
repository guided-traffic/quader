package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// chunk is one piece of the manual as AG-3 would index it: a page's section under its heading path.
type chunk struct {
	ID      int
	Page    string // "<section>/<page>", the manual's page key
	Title   string // the page's "# Title"
	Heading string // the heading path below the title, "" for the text before the first "##"
	Body    string
}

// embedText is what a model embeds: the title, the heading path and the body.
func (c chunk) embedText() string {
	return c.headPath() + "\n\n" + c.Body
}

func (c chunk) headPath() string {
	if c.Heading == "" {
		return c.Title
	}
	return c.Title + " › " + c.Heading
}

// maxWords splits a long section at a block boundary; with the manual's tables and code a word is one to three tokens, so a chunk
// stays below the 512 tokens a model is truncated at.
const maxWords = 200

// chunkManual reads every page the site serves (docs/manual/<section>/<page>.md) and splits it by its headings ("#" to "###") with
// goldmark; a section longer than maxWords is split between its blocks.
func chunkManual(dir string) ([]chunk, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*", "*.md"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	md := goldmark.New(goldmark.WithExtensions(extension.GFM))
	var out []chunk
	for _, f := range files {
		src, err := os.ReadFile(f) //nolint:gosec // the manual's own files, named by the glob above
		if err != nil {
			return nil, err
		}
		rel, _ := filepath.Rel(dir, f)
		page := strings.TrimSuffix(filepath.ToSlash(rel), ".md")
		out = append(out, chunkPage(md, page, src)...)
	}
	for i := range out {
		out[i].ID = i
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no pages under %s", dir)
	}
	return out, nil
}

func chunkPage(md goldmark.Markdown, page string, src []byte) []chunk {
	doc := md.Parser().Parse(text.NewReader(src))
	var (
		out      []chunk
		title    string
		path     [4]string // the headings of level 2 and 3 above the current block
		blocks   []string
		words    int
		curPath  string
		flushOne = func() {
			if len(blocks) == 0 {
				return
			}
			out = append(out, chunk{Page: page, Title: title, Heading: curPath, Body: strings.Join(blocks, "\n")})
			blocks, words = nil, 0
		}
	)
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok && h.Level <= 3 {
			flushOne()
			t := strings.TrimSpace(inlineText(h, src))
			switch h.Level {
			case 1:
				if title == "" {
					title = t
				}
				path = [4]string{}
			case 2:
				path[2], path[3] = t, ""
			case 3:
				path[3] = t
			}
			var parts []string
			for _, p := range path[2:] {
				if p != "" {
					parts = append(parts, p)
				}
			}
			curPath = strings.Join(parts, " › ")
			continue
		}
		for _, b := range splitBlock(strings.TrimSpace(blockText(n, src))) {
			w := len(strings.Fields(b))
			if words > 0 && words+w > maxWords {
				flushOne()
			}
			blocks = append(blocks, b)
			words += w
		}
	}
	flushOne()
	return out
}

// splitBlock cuts a block longer than maxWords (a long table, list or code block) between its lines.
func splitBlock(b string) []string {
	if b == "" {
		return nil
	}
	if len(strings.Fields(b)) <= maxWords {
		return []string{b}
	}
	var (
		out   []string
		cur   []string
		words int
	)
	for _, l := range strings.Split(b, "\n") {
		w := len(strings.Fields(l))
		if words > 0 && words+w > maxWords {
			out = append(out, strings.Join(cur, "\n"))
			cur, words = nil, 0
		}
		cur = append(cur, l)
		words += w
	}
	return append(out, strings.Join(cur, "\n"))
}

// blockText is the plain text of a block: paragraphs and list items on their own lines, table cells joined by " | ", code as it
// stands; a Mermaid diagram's source and raw HTML are left out.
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
	return sb.String()
}

// inlineText concatenates the text of an inline subtree (text, code spans, link and image texts).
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
		case *ast.RawHTML:
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return sb.String()
}

// runChunks prints the chunks' count and the distribution of their words.
func runChunks(manual string) error {
	chunks, err := chunkManual(manual)
	if err != nil {
		return err
	}
	words := make([]int, len(chunks))
	total := 0
	for i, c := range chunks {
		words[i] = len(strings.Fields(c.embedText()))
		total += words[i]
	}
	sort.Ints(words)
	fmt.Printf("%d chunks of %d pages, %d words; words per chunk: median %d, p95 %d, max %d\n",
		len(chunks), countPages(chunks), total, words[len(words)/2], words[len(words)*95/100], words[len(words)-1])
	return nil
}
