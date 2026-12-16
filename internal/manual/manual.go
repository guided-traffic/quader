// Package manual renders Quader's documentation site (R-API-054, R-UI-050, Q-UI-1670): the pages of docs/manual in the tree
// of docs/manual/nav.yaml, each a GitHub-compatible Markdown file with four conventions (Q-UI-1682), laid out as the site's
// HTML documents (site.go). The binary embeds the sources, so an installation shows the documentation of the version it runs.
//
// A page starts with a `# Title` line and one paragraph of plain text, its summary. Links to another page are relative links to
// its file, optionally with the GitHub slug of a heading (`access-tokens.md#create-a-token`); Load refuses a tree with a link to a
// page or heading that does not exist, a file the tree does not list or lists twice, raw HTML other than `<details>` and
// `<summary>`, an image that is no screenshot of docs/manual/shots, a Mermaid block without its drawing, and a drawing or a
// screenshot no page shows (illustrations.go), so a defect fails the test of this package and never reaches a build. The page
// rules of length and illustration are CheckRules (rules.go).
package manual

// The generated reference first (docs/manual/reference, Q-UI-1681), then the typed page list, which names its pages and headings.
//go:generate go run ../tools/refdocs -root ../..
//go:generate go run ./pagesgen -out ../../web/src/app/core/docs-pages.generated.ts

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// NavFile is the tree of the site in the sources.
const NavFile = "nav.yaml"

// maxSourceBytes bounds a page; the manual is trusted text and far below it.
const maxSourceBytes = 1 << 20

// Kind is what a page is; it sets the page's length and the illustration it must carry (Q-UI-1678, rules.go).
type Kind string

// The kinds of page.
const (
	KindConcept   Kind = "concept"
	KindTask      Kind = "task"
	KindFormat    Kind = "format"
	KindRunbook   Kind = "runbook"
	KindReference Kind = "reference"
)

var (
	idPattern   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	iconPattern = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)
)

// nav is docs/manual/nav.yaml.
type nav struct {
	Sections []struct {
		ID      string `yaml:"id"`
		Title   string `yaml:"title"`
		Icon    string `yaml:"icon"`
		Summary string `yaml:"summary"`
		Pages   []struct {
			ID   string `yaml:"id"`
			Kind Kind   `yaml:"kind"`
		} `yaml:"pages"`
	} `yaml:"sections"`
}

// Section is a section of the site: its pages in reading order.
type Section struct {
	ID    string
	Title string
	// Icon is the name of a Material icon (ligature) of the section's card and navigation entry.
	Icon string
	// Summary is the one line of the section's card and index page.
	Summary string
	Pages   []*Page
}

// Page is a rendered page.
type Page struct {
	Section *Section
	ID      string
	Kind    Kind
	Title   string
	// Summary is the first paragraph, plain text.
	Summary string
	// HTML is the page below its title and summary.
	HTML string
	// Headings are the second- and third-level headings, for the table of contents.
	Headings []Heading
	// Anchors are the ids of every heading of the page, the targets a link may name.
	Anchors []string
	// Previous and Next are the neighbours in reading order across the sections, nil at either end.
	Previous, Next *Page
	// stats is what the page rules measure (rules.go).
	stats pageStats
	// search are the page's entries of the search index (search.go).
	search []searchEntry
}

// Key is the page's address below the site's base, `<section>/<page>`.
func (p *Page) Key() string { return p.Section.ID + "/" + p.ID }

// Heading is a heading of a page.
type Heading struct {
	Level int
	// ID is the heading's anchor, its GitHub slug.
	ID   string
	Text string
}

// Manual is the loaded documentation. It does not change after Load and is safe for concurrent use.
type Manual struct {
	base     string
	sections []*Section
	pages    map[string]*Page
	order    []*Page
	// index and indexName are the search index and its name below AssetDir (search.go).
	index     []byte
	indexName string
}

// Base is the path the site is served under, with a trailing slash.
func (m *Manual) Base() string { return m.base }

// Sections returns the sections in order.
func (m *Manual) Sections() []*Section { return m.sections }

// Pages returns every page in reading order.
func (m *Manual) Pages() []*Page { return m.order }

// Page returns a page by its key, `<section>/<page>`.
func (m *Manual) Page(key string) (*Page, bool) {
	p, ok := m.pages[key]
	return p, ok
}

// Load reads and renders the documentation from fsys, which holds nav.yaml and `<section>/<page>.md`, for a site served under
// base (an absolute path with a trailing slash, `/docs/` on an installation).
func Load(fsys fs.FS, base string) (*Manual, error) {
	if !strings.HasPrefix(base, "/") || !strings.HasSuffix(base, "/") {
		return nil, fmt.Errorf("manual: the base %q is no absolute path with a trailing slash", base)
	}
	raw, err := fs.ReadFile(fsys, NavFile)
	if err != nil {
		return nil, fmt.Errorf("manual: %w", err)
	}
	var tree nav
	dec := yaml.NewDecoder(strings.NewReader(string(raw)))
	dec.KnownFields(true)
	if err := dec.Decode(&tree); err != nil {
		return nil, fmt.Errorf("manual: %s: %w", NavFile, err)
	}
	m := &Manual{base: base, pages: map[string]*Page{}}
	problems := m.build(fsys, tree)
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	r := newRenderer(m)
	if problems := r.renderAll(fsys); len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	for i, p := range m.order {
		if i > 0 {
			p.Previous = m.order[i-1]
		}
		if i < len(m.order)-1 {
			p.Next = m.order[i+1]
		}
	}
	if m.index, err = buildSearchIndex(m); err != nil {
		return nil, fmt.Errorf("manual: the search index: %w", err)
	}
	m.indexName = SearchIndexName(m.index)
	return m, nil
}

// build checks the tree against the files and creates its sections and pages, not yet rendered.
func (m *Manual) build(fsys fs.FS, tree nav) []error {
	var problems []error
	if len(tree.Sections) == 0 {
		problems = append(problems, fmt.Errorf("%s: no section", NavFile))
	}
	seen := map[string]bool{}
	for _, s := range tree.Sections {
		switch {
		case !idPattern.MatchString(s.ID):
			problems = append(problems, fmt.Errorf("%s: the section id %q is not lower-case words joined by hyphens", NavFile, s.ID))
		case seen["section "+s.ID]:
			problems = append(problems, fmt.Errorf("%s: the section %s is listed twice", NavFile, s.ID))
		case strings.TrimSpace(s.Title) == "" || strings.TrimSpace(s.Summary) == "":
			problems = append(problems, fmt.Errorf("%s: the section %s lacks its title or summary", NavFile, s.ID))
		case !iconPattern.MatchString(s.Icon):
			problems = append(problems, fmt.Errorf("%s: the section %s names no icon", NavFile, s.ID))
		case len(s.Pages) == 0:
			problems = append(problems, fmt.Errorf("%s: the section %s has no page", NavFile, s.ID))
		}
		seen["section "+s.ID] = true
		sec := &Section{ID: s.ID, Title: strings.TrimSpace(s.Title), Icon: s.Icon, Summary: strings.TrimSpace(s.Summary)}
		for _, p := range s.Pages {
			key := s.ID + "/" + p.ID
			switch {
			case !idPattern.MatchString(p.ID):
				problems = append(problems, fmt.Errorf("%s: the page id %q of %s is not lower-case words joined by hyphens", NavFile, p.ID, s.ID))
				continue
			case seen[key]:
				problems = append(problems, fmt.Errorf("%s: the page %s is listed twice", NavFile, key))
				continue
			case !slices.Contains([]Kind{KindConcept, KindTask, KindFormat, KindRunbook, KindReference}, p.Kind):
				problems = append(problems, fmt.Errorf("%s: the page %s has the kind %q, not concept, task, format, runbook or reference", NavFile, key, p.Kind))
			}
			seen[key] = true
			if _, err := fs.Stat(fsys, key+".md"); err != nil {
				problems = append(problems, fmt.Errorf("%s: the page %s has no file %s.md", NavFile, key, key))
				continue
			}
			page := &Page{Section: sec, ID: p.ID, Kind: p.Kind}
			sec.Pages = append(sec.Pages, page)
			m.pages[key] = page
			m.order = append(m.order, page)
		}
		m.sections = append(m.sections, sec)
	}
	files, _ := fs.Glob(fsys, "*/*.md")
	for _, f := range files {
		if key := strings.TrimSuffix(f, ".md"); !seen[key] {
			problems = append(problems, fmt.Errorf("%s: the page is not in %s", key, NavFile))
		}
	}
	return problems
}

// Body is a page's Markdown below its title and summary, the text whose headings Page.Anchors names in order; raw is the page's
// file. internal/docssearch splits it at its headings.
func Body(key, raw string) (string, error) {
	_, _, body, err := parse(key, raw)
	return body, err
}

// parse splits a page into its title, its summary and the body below the summary.
func parse(key, raw string) (title, summary, body string, err error) {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	first, rest, _ := strings.Cut(strings.TrimLeft(text, "\n"), "\n")
	title, ok := strings.CutPrefix(first, "# ")
	if !ok || strings.TrimSpace(title) == "" {
		return "", "", "", fmt.Errorf("%s: the page does not start with a `# Title` line", key)
	}
	rest = strings.TrimLeft(rest, "\n")
	var lines []string
	for {
		line, tail, more := strings.Cut(rest, "\n")
		if strings.TrimSpace(line) == "" {
			break
		}
		lines = append(lines, strings.TrimSpace(line))
		rest = tail
		if !more {
			rest = ""
			break
		}
	}
	summary = strings.Join(lines, " ")
	if summary == "" || strings.HasPrefix(summary, "#") || strings.HasPrefix(summary, ">") || strings.ContainsAny(summary, "`[]<>*") {
		return "", "", "", fmt.Errorf("%s: the title is not followed by a summary paragraph of plain text", key)
	}
	return strings.TrimSpace(title), summary, rest, nil
}
