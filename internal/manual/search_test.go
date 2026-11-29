package manual

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/webui"
)

// TestR_UI_050_TheSearchIndex: the index of the site (Q-UI-1675) has every page with its section, an entry for each page's title
// with its summary and the text above its first `##`, and one per `##` heading with its anchor and the plain text up to the next
// one (`###` sections, list items, table cells and code included, words apart); its name is hashed, and every document but the
// sign-in page names it in the header's search field.
func TestR_UI_050_TheSearchIndex(t *testing.T) {
	f := small()
	f["use/tokens.md"] = page("Tokens", "Above the first heading.\n\n## Create a token\n\n- one\n- two\n\n| Scope | Grants |\n|---|---|\n| `read` | Reading |\n\n"+
		"### Copy it\n\nCopy **the** token.\n\n```bash\nnpm config set\n```\n\n> [!NOTE]\n> Keep it.\n\n<details>\n<summary>Raw</summary>\n\nInside.\n\n</details>\n\n## Revoke\n\nGone.\n")
	m, err := Load(f, "/docs/")
	if err != nil {
		t.Fatal(err)
	}
	name, data := m.SearchIndex()
	if !webui.IsHashed(name) || !strings.HasPrefix(name, SearchIndexPrefix) || !strings.HasSuffix(name, ".json") || name != SearchIndexName(data) {
		t.Fatalf("the index's name %q", name)
	}
	var idx searchIndex
	if err := json.Unmarshal(data, &idx); err != nil {
		t.Fatal(err)
	}
	if idx.Base != "/docs/" || len(idx.Pages) != 3 || idx.Pages[1] != (searchPage{Key: "use/tokens", Title: "Tokens", Section: "Use"}) ||
		idx.Pages[2].Section != "Install and operate" {
		t.Fatalf("base %q, pages %+v", idx.Base, idx.Pages)
	}
	var tokens []searchEntry
	for _, e := range idx.Entries {
		if e.Page == 1 {
			tokens = append(tokens, e)
		}
	}
	want := []searchEntry{
		{Page: 1, Text: "What the page is for. Above the first heading."},
		{Page: 1, Heading: "Create a token", Anchor: "create-a-token", Text: "one two Scope Grants read Reading Copy it Copy the token. npm config set Keep it. Inside."},
		{Page: 1, Heading: "Revoke", Anchor: "revoke", Text: "Gone."},
	}
	if len(tokens) != len(want) {
		t.Fatalf("entries %+v", tokens)
	}
	for i := range want {
		if tokens[i] != want[i] {
			t.Errorf("entry %d:\n got %+v\nwant %+v", i, tokens[i], want[i])
		}
	}
	if setup := idx.Entries[len(idx.Entries)-1]; setup.Page != 2 || setup.Anchor != "install-1" {
		t.Errorf("the last entry %+v: a repeated heading keeps its own anchor", setup)
	}

	s, err := NewSite(m, Assets{})
	if err != nil {
		t.Fatal(err)
	}
	_, raw, gz := s.SearchIndex()
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(zr); err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("the compressed index does not hold the index: %v", err)
	}
	field := `data-index="/docs/_/` + name + `"`
	for _, p := range []string{"", "use/", "use/tokens"} {
		d, _ := s.Document(p)
		if !bytes.Contains(d.Body, []byte(field)) || !bytes.Contains(d.Body, []byte(`role="combobox"`)) {
			t.Errorf("the document %q has no search field naming the index", p)
		}
	}
	if !bytes.Contains(s.NotFound().Body, []byte(field)) || bytes.Contains(s.SignIn().Body, []byte("docs-search")) {
		t.Error("the 404 page lacks the search field, or the sign-in page has one")
	}
}

// TestR_UI_217_TheSearchSpinnerIsTheMark: while the index loads the field shows the spinner of every load, the mark's stones in the
// order of the first paint of the application's index.html, which spinner.spec.ts holds to the component's.
func TestR_UI_217_TheSearchSpinnerIsTheMark(t *testing.T) {
	app, err := os.ReadFile("../../web/src/index.html")
	if err != nil {
		t.Fatal(err)
	}
	rects := regexp.MustCompile(`<rect [^>]*></rect>`)
	spinner := regexp.MustCompile(`(?s)<span class="quader-spinner[^"]*" aria-hidden="true"><svg.*?</svg>`)
	want := rects.FindAllString(spinner.FindString(string(app)), -1)
	got := rects.FindAllString(spinner.FindString(layoutSource), -1)
	if len(want) != 6 || strings.Join(got, "") != strings.Join(want, "") {
		t.Errorf("the layout's spinner\n %v\nis not the first paint's\n %v", got, want)
	}
	if !strings.Contains(layoutSource, `<span class="quader-loading-text">Loading the search.</span>`) {
		t.Error("the spinner has no sentence")
	}
}
