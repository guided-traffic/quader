package all

import (
	"os"
	"regexp"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/formats"
)

// manualPageOf names the manual's page of a format whose page is not named by the format's ID (docs/manual/formats/<page>.md). A format
// whose page is its ID needs no line here.
var manualPageOf = map[formats.ID]string{
	"generic":     "files",
	"oci":         "container-images",
	"deb":         "apt-packages",
	"ansible":     "ansible-collections",
	"huggingface": "hugging-face",
	"helm":        "helm-charts",
	"go":          "go-modules",
	"apk":         "apk-packages",
}

// TestR_UI_050_EveryFormatHasAPageInTheManual: every format a person can create a repository of has its page of the kind format in the
// section Formats of docs/manual/nav.yaml, one page per format (api-and-ui.md R-UI-050, Q-UI-1677), so that no format lands without its
// page; a page of the kind format that names no such format fails too. A format only the product declares (SystemOnly, ClamAV's
// definitions) has none. Milliseconds, nav.yaml only.
func TestR_UI_050_EveryFormatHasAPageInTheManual(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/manual/nav.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var nav struct {
		Sections []struct {
			ID    string `yaml:"id"`
			Pages []struct {
				ID   string `yaml:"id"`
				Kind string `yaml:"kind"`
			} `yaml:"pages"`
		} `yaml:"sections"`
	}
	if err := yaml.Unmarshal(raw, &nav); err != nil {
		t.Fatal(err)
	}
	var pages []string
	for _, s := range nav.Sections {
		for _, p := range s.Pages {
			if s.ID == "formats" && p.Kind == "format" {
				pages = append(pages, p.ID)
			}
		}
	}
	if len(pages) == 0 {
		t.Fatal("nav.yaml has no page of the kind format in the section formats")
	}
	named := map[string]bool{}
	for _, f := range formats.List() {
		d := f.Descriptor()
		if d.SystemOnly {
			continue
		}
		page := string(d.ID)
		if p, ok := manualPageOf[d.ID]; ok {
			page = p
		}
		named[page] = true
		if !slices.Contains(pages, page) {
			t.Errorf("%s has no page in the manual: write docs/manual/formats/%s.md and list it in nav.yaml with the kind format", d.ID, page)
		}
	}
	for _, p := range pages {
		if !named[p] {
			t.Errorf("the page formats/%s has the kind format and names no format a person can create a repository of", p)
		}
	}
	for id := range manualPageOf {
		if _, ok := formats.Lookup(string(id)); !ok {
			t.Errorf("manualPageOf names %s, which is no registered format", id)
		}
	}
}

// guideLine is a line of HELP_TOPICS that opens a format's page from the format's guide.
var guideLine = regexp.MustCompile(`\['/guides/([a-z0-9-]+)', 'formats/([a-z0-9-]+)'\]`)

// TestR_UI_050_EveryFormatsGuideOpensItsPage: the guide of every format a person can create a repository of (`/guides/<id>`, R-UI-124)
// has its line in HELP_TOPICS of web/src/app/core/help-topics.ts, which opens the format's page of the manual, so that the top bar's
// Documentation on a format's guide never lands on the page of every client instead (Q-UI-2430); a line for a format that is not
// registered, or one twice, fails too. Milliseconds, one source file.
func TestR_UI_050_EveryFormatsGuideOpensItsPage(t *testing.T) {
	raw, err := os.ReadFile("../../../web/src/app/core/help-topics.ts")
	if err != nil {
		t.Fatal(err)
	}
	lines := map[string]string{}
	for _, m := range guideLine.FindAllStringSubmatch(string(raw), -1) {
		if _, twice := lines[m[1]]; twice {
			t.Errorf("HELP_TOPICS has the guide of %s twice", m[1])
		}
		lines[m[1]] = m[2]
	}
	for _, f := range formats.List() {
		d := f.Descriptor()
		if d.SystemOnly {
			continue
		}
		page := string(d.ID)
		if p, ok := manualPageOf[d.ID]; ok {
			page = p
		}
		switch got, ok := lines[string(d.ID)]; {
		case !ok:
			t.Errorf("HELP_TOPICS has no line for the guide of %s: add ['/guides/%s', 'formats/%s']", d.ID, d.ID, page)
		case got != page:
			t.Errorf("HELP_TOPICS opens formats/%s from the guide of %s, whose page is formats/%s", got, d.ID, page)
		}
		delete(lines, string(d.ID))
	}
	for id := range lines {
		t.Errorf("HELP_TOPICS has a line for the guide of %s, which is no format a person can create a repository of", id)
	}
}
