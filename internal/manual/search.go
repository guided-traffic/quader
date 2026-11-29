package manual

import (
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
)

// The search index of the site (R-UI-050, Q-UI-1675): one entry per page for its title, its summary and the text above its first
// `##` heading, and one entry per `##` heading for the heading and the text below it up to the next, `###` sections included. The
// site's script fetches it from its hashed name below AssetDir when the reader first uses the header's field and searches it in the
// browser, so the static export of the site (D5) searches without a server.

// SearchIndexPrefix starts the name of the index below AssetDir: `search-<hash>.json`.
const SearchIndexPrefix = "search-"

// searchIndex is the index as the script reads it (web/src/docs/search.ts).
type searchIndex struct {
	// Base is the path the site is served under.
	Base string `json:"base"`
	// Pages are the pages in reading order.
	Pages []searchPage `json:"pages"`
	// Entries are the entries in reading order.
	Entries []searchEntry `json:"entries"`
}

type searchPage struct {
	// Key is the page's address below Base, `<section>/<page>`.
	Key string `json:"k"`
	// Title is the page's title, Section its section's.
	Title   string `json:"t"`
	Section string `json:"s"`
}

type searchEntry struct {
	// Page is the index of the entry's page in Pages.
	Page int `json:"p"`
	// Heading and Anchor are the `##` heading's text and id; both empty for the page's own entry.
	Heading string `json:"h,omitempty"`
	Anchor  string `json:"a,omitempty"`
	// Text is the plain text of the entry, its words separated by single spaces.
	Text string `json:"x"`
}

// pageEntries are the entries of a page from its parsed text: the page's own first, then one per `##` heading.
func pageEntries(p *Page, doc ast.Node, src []byte) []searchEntry {
	var b strings.Builder
	b.WriteString(p.Summary)
	out := []searchEntry{{}}
	flush := func() {
		out[len(out)-1].Text = strings.Join(strings.Fields(b.String()), " ")
		b.Reset()
	}
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok && h.Level == 2 {
			flush()
			id, _ := h.AttributeString("id")
			anchor, _ := id.([]byte)
			out = append(out, searchEntry{Heading: strings.TrimSpace(plainText(h, src)), Anchor: string(anchor)})
			continue
		}
		b.WriteByte(' ')
		searchText(&b, n, src)
	}
	flush()
	return out
}

// searchText writes the words of a block: its text with a space after every block, table cell and line break, code as it stands;
// a diagram, a screenshot and raw HTML write nothing.
func searchText(b *strings.Builder, n ast.Node, src []byte) {
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			if c.Type() == ast.TypeBlock || c.Kind() == east.KindTableCell {
				b.WriteByte(' ')
			}
			return ast.WalkContinue, nil
		}
		switch c := c.(type) {
		case *diagramNode, *shotNode, *ast.HTMLBlock:
			return ast.WalkSkipChildren, nil
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			lines := c.Lines()
			for i := 0; i < lines.Len(); i++ {
				seg := lines.At(i)
				b.Write(seg.Value(src))
			}
			b.WriteByte(' ')
			return ast.WalkSkipChildren, nil
		case *ast.Text:
			b.Write(c.Segment.Value(src))
			if c.SoftLineBreak() || c.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(c.Value)
		case *ast.AutoLink:
			b.Write(c.Label(src))
		}
		return ast.WalkContinue, nil
	})
}

// buildSearchIndex is the index of every page of m, whose entries renderAll collected.
func buildSearchIndex(m *Manual) ([]byte, error) {
	idx := searchIndex{Base: m.base, Pages: make([]searchPage, 0, len(m.order))}
	for i, p := range m.order {
		idx.Pages = append(idx.Pages, searchPage{Key: p.Key(), Title: p.Title, Section: p.Section.Title})
		for _, e := range p.search {
			e.Page = i
			idx.Entries = append(idx.Entries, e)
		}
	}
	return json.Marshal(idx)
}

// SearchIndexName is the name of an index below AssetDir: SearchIndexPrefix, a hash of its bytes and `.json`, a hashed name the
// UI's shared asset store takes (R-HA-020).
func SearchIndexName(data []byte) string {
	sum := sha256.Sum256(data)
	return SearchIndexPrefix + base32.StdEncoding.EncodeToString(sum[:5]) + ".json"
}

// SearchIndex is the site's search index: its name below AssetDir and its bytes.
func (m *Manual) SearchIndex() (name string, data []byte) {
	return m.indexName, m.index
}
