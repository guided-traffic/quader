package all

import (
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// wikiRows reads the table of R-AUTHZ-034 in docs/spec/authorization.md: whether each format's row names wiki content (any cell but one
// that starts with "none"), by the row's format name.
func wikiRows(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile("../../../docs/spec/authorization.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	from := strings.Index(text, "### R-AUTHZ-034 ·")
	through := strings.Index(text, "### R-AUTHZ-035 ·")
	if from < 0 || through < from {
		t.Fatal("the specification has no section R-AUTHZ-034")
	}
	rows := map[string]bool{}
	for _, line := range strings.Split(text[from:through], "\n") {
		cells := strings.Split(line, "|")
		if len(cells) != 5 || strings.TrimSpace(cells[1]) == "Format" || strings.HasPrefix(strings.TrimSpace(cells[1]), "---") {
			continue
		}
		rows[strings.TrimSpace(cells[1])] = !strings.HasPrefix(strings.TrimSpace(cells[2]), "none")
	}
	return rows
}

// TestR_AUTHZ_034_EveryFormatSaysWhetherItHasWikiContentAsItsRowOfTheSpecification: every registered format has a row in the table of
// R-AUTHZ-034, and its fact Wiki says what that row says. The core gates the README and hasReadme of every format by the wiki level
// whatever the fact says; the fact decides whether a repository's settings offer that level and whether kit check 15 holds the format's
// protocol answers to it, so a format whose README is wiki content and whose fact says no hides the level that decides who reads it.
// Unit, milliseconds.
func TestR_AUTHZ_034_EveryFormatSaysWhetherItHasWikiContentAsItsRowOfTheSpecification(t *testing.T) {
	rows := wikiRows(t)
	row := map[formats.ID]string{"oci": "OCI", "deb": "Debian", "clamav": "ClamAV", "generic": "Generic", "rpm": "RPM"}
	for _, f := range formats.List() {
		d := f.Descriptor()
		name, ok := row[d.ID]
		if !ok {
			name = d.DisplayName
		}
		want, ok := rows[name]
		if !ok {
			t.Errorf("%s has no row %q in the table of R-AUTHZ-034", d.ID, name)
			continue
		}
		if d.Wiki != want {
			t.Errorf("%s says Wiki %v, the specification's row says wiki content %v", d.ID, d.Wiki, want)
		}
	}
}
