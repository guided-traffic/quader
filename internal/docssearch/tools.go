package docssearch

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// The bounds of the two tools (R-AGENT-018).
const (
	MaxQueryChars   = 512
	DefaultLimit    = 5
	MaxLimit        = 10
	MaxSnippetChars = 600
	// MaxPageBytes bounds read_page's Markdown, the line that names what was left out included.
	MaxPageBytes = 64 << 10
)

// ErrInvalidArgument is an argument outside the tool's bounds; ErrUnknownPage a page or anchor the index does not hold. Both are a
// tool's error to its caller, not a failure of the server.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrUnknownPage     = errors.New("unknown page")
)

// SearchArgs are search_docs' arguments.
type SearchArgs struct {
	// Query is the question or the words to find, 1 to 512 characters.
	Query string `json:"query" jsonschema:"the question or the words to find in Quader's manual, 1 to 512 characters"`
	// Limit is the number of hits, 1 to 10, 5 when zero.
	Limit int `json:"limit,omitempty" jsonschema:"the number of hits, 1 to 10; 5 when left out"`
}

// SearchResult is search_docs' answer.
type SearchResult struct {
	Hits []Hit `json:"hits"`
}

// Hit is one section of the manual that answers a query.
type Hit struct {
	// Page is the page's key, `<section>/<page>`, read_page's argument.
	Page  string `json:"page"`
	Title string `json:"title"`
	// Heading is the path of the section's headings, empty for the text above the page's first.
	Heading string `json:"heading"`
	// Anchor is the section's heading id, read_page's argument; empty for the text above the page's first heading.
	Anchor string `json:"anchor"`
	// Snippet is the section's text, at most 600 characters.
	Snippet string `json:"snippet"`
	// Version is the release whose manual the index holds.
	Version string `json:"version"`
	// URL is the section's address on the manual's site, when the server knows the site's address.
	URL string `json:"url,omitempty"`
}

// ReadArgs are read_page's arguments.
type ReadArgs struct {
	Page   string `json:"page" jsonschema:"the page's key as search_docs names it, <section>/<page>"`
	Anchor string `json:"anchor,omitempty" jsonschema:"a heading's anchor as search_docs names it, for that section alone"`
}

// PageText is read_page's answer.
type PageText struct {
	Page   string `json:"page"`
	Title  string `json:"title"`
	Anchor string `json:"anchor,omitempty"`
	// Markdown is the page's source, or its section's, at most MaxPageBytes; a longer one is cut at a heading and ends with a line
	// that names what was left out.
	Markdown string `json:"markdown"`
	Version  string `json:"version"`
	URL      string `json:"url,omitempty"`
}

var (
	pageKeyPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*/[a-z0-9]+(-[a-z0-9]+)*$`)
	anchorPattern  = regexp.MustCompile(`^[\p{L}\p{N}_-]{1,200}$`)
)

// SearchDocs is the tool search_docs: the sections that answer a query best, each section once.
func (ix *Index) SearchDocs(ctx context.Context, a SearchArgs) (SearchResult, error) {
	limit, err := checkSearch(a)
	if err != nil {
		return SearchResult{}, err
	}
	ranked, err := ix.Rank(ctx, a.Query)
	if err != nil {
		return SearchResult{}, err
	}
	hits := []Hit{}
	seen := map[[2]string]bool{}
	for start := 0; start < len(ranked) && len(hits) < limit; start += MaxLimit * 2 {
		batch := ranked[start:min(start+MaxLimit*2, len(ranked))]
		rows, err := ix.db.Query(ctx, `SELECT c.page, c.title, c.heading, c.anchor, c.body FROM unnest($1::bigint[]) WITH ORDINALITY AS r(id, n)
			JOIN docs_chunks c ON c.id = r.id ORDER BY r.n`, batch)
		if err != nil {
			return SearchResult{}, fmt.Errorf("docssearch: reading the hits: %w", err)
		}
		found, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Hit, error) {
			var h Hit
			err := r.Scan(&h.Page, &h.Title, &h.Heading, &h.Anchor, &h.Snippet)
			return h, err
		})
		if err != nil {
			return SearchResult{}, fmt.Errorf("docssearch: reading the hits: %w", err)
		}
		for _, h := range found {
			key := [2]string{h.Page, h.Anchor}
			if seen[key] || len(hits) == limit {
				continue
			}
			seen[key] = true
			h.Snippet = Snippet(h.Snippet)
			h.Version = ix.meta.Version
			h.URL = ix.url(h.Page, h.Anchor)
			hits = append(hits, h)
		}
	}
	return SearchResult{Hits: hits}, nil
}

// checkSearch answers the hits a search asks for, or ErrInvalidArgument.
func checkSearch(a SearchArgs) (int, error) {
	n := utf8.RuneCountInString(a.Query)
	switch {
	case strings.TrimSpace(a.Query) == "":
		return 0, fmt.Errorf("%w: the query is empty", ErrInvalidArgument)
	case n > MaxQueryChars:
		return 0, fmt.Errorf("%w: the query has %d characters, at most %d are searched", ErrInvalidArgument, n, MaxQueryChars)
	case !utf8.ValidString(a.Query):
		return 0, fmt.Errorf("%w: the query is no UTF-8 text", ErrInvalidArgument)
	case a.Limit == 0:
		return DefaultLimit, nil
	case a.Limit < 1 || a.Limit > MaxLimit:
		return 0, fmt.Errorf("%w: the limit is %d, not 1 to %d", ErrInvalidArgument, a.Limit, MaxLimit)
	}
	return a.Limit, nil
}

// Snippet is a section's text for a hit: its white space collapsed to single spaces and, when longer than MaxSnippetChars, cut at
// the last word that fits, with an ellipsis.
func Snippet(body string) string {
	s := strings.Join(strings.Fields(body), " ")
	if utf8.RuneCountInString(s) <= MaxSnippetChars {
		return s
	}
	r := []rune(s)[:MaxSnippetChars-1]
	cut := string(r)
	if i := strings.LastIndexByte(cut, ' '); i > MaxSnippetChars/2 {
		cut = cut[:i]
	}
	return cut + "…"
}

// ReadPage is the tool read_page: a page's Markdown, or the section of one of its headings.
func (ix *Index) ReadPage(ctx context.Context, a ReadArgs) (PageText, error) {
	if !pageKeyPattern.MatchString(a.Page) {
		return PageText{}, fmt.Errorf("%w: %q is no page key of the form <section>/<page>", ErrInvalidArgument, a.Page)
	}
	if a.Anchor != "" && !anchorPattern.MatchString(a.Anchor) {
		return PageText{}, fmt.Errorf("%w: %q is no heading anchor", ErrInvalidArgument, a.Anchor)
	}
	var out PageText
	var md string
	err := ix.db.QueryRow(ctx, `SELECT key, title, markdown FROM docs_pages WHERE key = $1`, a.Page).Scan(&out.Page, &out.Title, &md)
	if errors.Is(err, pgx.ErrNoRows) {
		return PageText{}, fmt.Errorf("%w: the manual of %s has no page %s", ErrUnknownPage, ix.meta.Version, a.Page)
	}
	if err != nil {
		return PageText{}, fmt.Errorf("docssearch: reading the page: %w", err)
	}
	rows, err := ix.db.Query(ctx, `SELECT anchor, heading, level, start_byte, end_byte FROM docs_sections WHERE page = $1 ORDER BY start_byte`, a.Page)
	if err != nil {
		return PageText{}, fmt.Errorf("docssearch: reading the page's headings: %w", err)
	}
	sections, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Section, error) {
		var s Section
		err := r.Scan(&s.Anchor, &s.Heading, &s.Level, &s.Start, &s.End)
		return s, err
	})
	if err != nil {
		return PageText{}, fmt.Errorf("docssearch: reading the page's headings: %w", err)
	}
	from, to := 0, len(md)
	if a.Anchor != "" {
		found := false
		for _, s := range sections {
			if s.Anchor == a.Anchor {
				from, to, found = s.Start, s.End, true
				break
			}
		}
		if !found {
			return PageText{}, fmt.Errorf("%w: the page %s has no heading #%s", ErrUnknownPage, a.Page, a.Anchor)
		}
		out.Anchor = a.Anchor
	}
	out.Markdown = Cut(md, from, to, sections)
	out.Version = ix.meta.Version
	out.URL = ix.url(out.Page, out.Anchor)
	return out, nil
}

// noteReserve is the room Cut keeps for its closing line.
const noteReserve = 4 << 10

// Cut is md[from:to], or, when that is longer than MaxPageBytes, its part before the last heading that leaves room for a closing
// line, and that line, which names the sections left out with their anchors. A part without such a heading is cut at its last
// blank line before the bound.
func Cut(md string, from, to int, sections []Section) string {
	text := md[from:to]
	if len(text) <= MaxPageBytes {
		return text
	}
	bound := from + MaxPageBytes - noteReserve
	cut := -1
	for _, s := range sections {
		if s.Start > from && s.Start <= bound && s.Start < to {
			cut = s.Start
		}
	}
	if cut < 0 {
		i := strings.LastIndex(md[from:bound], "\n\n")
		if i <= 0 {
			i = strings.LastIndexByte(md[from:bound], '\n')
		}
		if i <= 0 {
			i = bound - from
		}
		for i > 0 && !utf8.RuneStart(md[from+i]) {
			i--
		}
		cut = from + i
		return md[from:cut] + "\n\n> " + fmt.Sprintf("Left out: the rest of this section, %d bytes beyond the %d KiB of one answer.\n",
			to-cut, MaxPageBytes>>10)
	}
	var names []string
	more := 0
	size := 0
	for _, s := range sections {
		if s.Start < cut || s.Start >= to || s.Level > 3 {
			continue
		}
		name := fmt.Sprintf("%q (#%s)", s.Heading, s.Anchor)
		if size+len(name) > noteReserve-512 {
			more++
			continue
		}
		names = append(names, name)
		size += len(name) + 2
	}
	note := "Left out, beyond the " + fmt.Sprint(MaxPageBytes>>10) + " KiB of one answer: the sections " + strings.Join(names, ", ")
	if more > 0 {
		note += fmt.Sprintf(" and %d more", more)
	}
	note += ". read_page with a section's anchor reads it.\n"
	return strings.TrimRight(md[from:cut], "\n") + "\n\n> " + note
}
