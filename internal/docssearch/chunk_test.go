package docssearch

import (
	"strings"
	"testing"
	"testing/fstest"

	docsmanual "github.com/guided-traffic/quader/docs/manual"
	"github.com/guided-traffic/quader/internal/manual"
)

const testNav = `sections:
  - id: use
    title: Use
    icon: inventory_2
    summary: Using it.
    pages:
      - { id: tokens, kind: task }
`

const tokensPage = "# Tokens\n\nA token signs a client in.\n\nThe text above the first heading.\n\n" +
	"## Create a token\n\nOpen the page and click Create.\n\n" +
	"```sh\nquader token create\n```\n\n" +
	"### With `quader token create`\n\nRun it.\n\n#### A detail\n\nDeep.\n\n" +
	"## Revoke a token\n\n| Field | Meaning |\n|---|---|\n| `expires_at` | the end |\n"

func loadOne(t *testing.T, body string) (*manual.Manual, fstest.MapFS) {
	t.Helper()
	files := fstest.MapFS{"nav.yaml": {Data: []byte(testNav)}, "use/tokens.md": {Data: []byte(body)}}
	m, err := manual.Load(files, "/")
	if err != nil {
		t.Fatal(err)
	}
	return m, files
}

// TestR_AGENT_016_APageSplitsAtItsHeadings: a page with three sections (two `##`, one `###` below the first) splits into the chunk of
// its summary and the text above its first heading and one chunk per section, each with its heading path and the site's anchor; a
// `####` heading stays in its section, a code block stays as it stands, a table's cells are joined by " | ", and each heading's section
// is the byte range of the page up to the next heading of its level or above.
func TestR_AGENT_016_APageSplitsAtItsHeadings(t *testing.T) {
	m, files := loadOne(t, tokensPage)
	pages, chunks, err := Split(m, files)
	if err != nil {
		t.Fatal(err)
	}
	want := []Chunk{
		{Page: "use/tokens", Title: "Tokens", Heading: "", Anchor: "", Body: "A token signs a client in.\nThe text above the first heading."},
		{Page: "use/tokens", Title: "Tokens", Heading: "Create a token", Anchor: "create-a-token", Body: "Open the page and click Create.\nquader token create"},
		{
			Page: "use/tokens", Title: "Tokens", Heading: "Create a token › With quader token create", Anchor: "with-quader-token-create",
			Body: "Run it.\nA detail\nDeep.",
		},
		{Page: "use/tokens", Title: "Tokens", Heading: "Revoke a token", Anchor: "revoke-a-token", Body: "Field | Meaning\nexpires_at | the end"},
	}
	if len(chunks) != len(want) {
		t.Fatalf("%d chunks, want %d: %+v", len(chunks), len(want), chunks)
	}
	for i := range want {
		if chunks[i] != want[i] {
			t.Errorf("chunk %d\n got %+v\nwant %+v", i, chunks[i], want[i])
		}
	}
	if got := chunks[2].EmbedText(); got != "Tokens › Create a token › With quader token create\n\nRun it.\nA detail\nDeep." {
		t.Errorf("embedded text %q", got)
	}
	p := pages[0]
	if p.Key != "use/tokens" || p.Title != "Tokens" || p.Section != "Use" || p.Markdown != tokensPage || len(p.Sections) != 4 {
		t.Fatalf("page %+v", p)
	}
	section := func(anchor string) string {
		for _, s := range p.Sections {
			if s.Anchor == anchor {
				return p.Markdown[s.Start:s.End]
			}
		}
		t.Fatalf("no section %s", anchor)
		return ""
	}
	if got := section("create-a-token"); !strings.HasPrefix(got, "## Create a token\n") || !strings.HasSuffix(got, "Deep.\n\n") {
		t.Errorf("the section create-a-token is %q", got)
	}
	if got := section("with-quader-token-create"); !strings.HasPrefix(got, "### With") || strings.Contains(got, "Revoke") {
		t.Errorf("the section with-quader-token-create is %q", got)
	}
	if got := section("revoke-a-token"); !strings.HasPrefix(got, "## Revoke a token\n") || !strings.HasSuffix(got, "the end |\n") {
		t.Errorf("the section revoke-a-token is %q", got)
	}
}

// TestR_AGENT_016_ALongSectionSplitsBetweenItsBlocks: a section longer than MaxChunkWords is split between its paragraphs, and a
// table longer than that between its rows; every part keeps the section's heading and anchor.
func TestR_AGENT_016_ALongSectionSplitsBetweenItsBlocks(t *testing.T) {
	para := strings.TrimSpace(strings.Repeat("word ", 120))
	var rows strings.Builder
	rows.WriteString("| Key | Meaning |\n|---|---|\n")
	for range 60 {
		rows.WriteString("| `a_key` | one two three four five |\n")
	}
	m, files := loadOne(t, "# Tokens\n\nA token signs a client in.\n\n## Long\n\n"+para+"\n\n"+para+"\n\n"+para+"\n\n## Table\n\n"+rows.String())
	_, chunks, err := Split(m, files)
	if err != nil {
		t.Fatal(err)
	}
	var long, table int
	for _, c := range chunks {
		if n := len(strings.Fields(c.Body)); n > MaxChunkWords {
			t.Errorf("a chunk of %d words under %q", n, c.Heading)
		}
		switch c.Anchor {
		case "long":
			long++
		case "table":
			table++
		}
	}
	if long != 3 || table < 2 {
		t.Errorf("the long section gave %d chunks, the table %d: %+v", long, table, chunks)
	}
}

// TestR_AGENT_016_TheReleasesManualSplits: the manual the binary embeds splits page by page, every heading's anchor is the site's,
// no chunk is empty, and no chunk holds the source of one of its Mermaid diagrams.
func TestR_AGENT_016_TheReleasesManualSplits(t *testing.T) {
	m, err := manual.Load(docsmanual.Files, "/")
	if err != nil {
		t.Fatal(err)
	}
	pages, chunks, err := Split(m, docsmanual.Files)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != len(m.Pages()) || len(chunks) < len(pages) {
		t.Fatalf("%d pages, %d chunks of a manual of %d pages", len(pages), len(chunks), len(m.Pages()))
	}
	for _, c := range chunks {
		if strings.TrimSpace(c.Body) == "" || c.Title == "" {
			t.Errorf("an empty chunk of %s under %q", c.Page, c.Heading)
		}
		for _, l := range strings.Split(c.Body, "\n") {
			if strings.HasPrefix(l, "flowchart ") || strings.HasPrefix(l, "sequenceDiagram") || strings.HasPrefix(l, "accTitle:") {
				t.Errorf("%s under %q holds a Mermaid source: %q", c.Page, c.Heading, l)
			}
		}
	}
	for _, p := range pages {
		for _, s := range p.Sections {
			if s.Start >= s.End || s.End > len(p.Markdown) || !strings.HasPrefix(p.Markdown[s.Start:], "#") {
				t.Errorf("%s#%s: the section %d..%d does not start at its heading", p.Key, s.Anchor, s.Start, s.End)
			}
		}
	}
}
