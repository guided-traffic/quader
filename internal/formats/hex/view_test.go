package hex

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

// TestR_HEX_024_AVersionsFactsAreItsRow: a list reads the description, the licenses and the retirement alone; a version's page the
// package's facts, its requirements in their order with an optional one marked and no field of an upstream's file Quader does not know, whether its documentation is stored and both checksums.
// Rows only, microseconds.
func TestR_HEX_024_AVersionsFactsAreItsRow(t *testing.T) {
	r := rows.ViewVersion{ID: 7, Name: "acme_tiny", Detail: rows.Detail{
		Version: "1.1.0", HasDocs: true, Retired: &rows.Retirement{Reason: 2, Message: "use 1.1.1"},
		Requirements: []rows.Requirement{{Name: "plug", Requirement: "~> 1.15", App: "plug", Unknown: []byte{0x78, 0x01}}, {Name: "jason", Requirement: ">= 1.0.0", Optional: true, App: "json"}},
		Meta: rows.Meta{
			App: "acme", Description: "A tiny package.", Licenses: []string{"MIT"}, BuildTools: []string{"mix"}, Elixir: "~> 1.18",
			Links: []rows.Link{{Name: "Source", URL: "https://git.acme.example/tiny"}},
		},
	}}
	r.OuterChecksum[0], r.InnerChecksum[0] = 0xaa, 0xbb

	d := describe(r, formats.ViewSummary)
	if d.Description != "A tiny package." || len(d.Licenses) != 1 || d.Yanked == nil || d.Yanked.Reason != "security: use 1.1.1" || d.Metadata != nil || d.ContentKey != "" {
		t.Errorf("a list's row: %+v", d)
	}
	d = describe(r, formats.ViewSummary|formats.ViewDetails)
	b, err := json.Marshal(d.Metadata)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"kind":"hex-package"`,
		`"package":{"name":"acme_tiny","version":"1.1.0","description":"A tiny package.","app":"acme","elixir":"~\u003e 1.18","buildTools":["mix"],"links":[{"name":"Source","url":"https://git.acme.example/tiny"}]}`,
		`"dependencies":[{"name":"plug","requirement":"~\u003e 1.15"},{"name":"jason","requirement":"\u003e= 1.0.0","optional":true,"app":"json"}]`,
		`"documentation":true`, `"outerChecksum":"aa00`, `"innerChecksum":"bb00`,
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the metadata lacks %s:\n%s", want, b)
		}
	}
	if !strings.HasPrefix(d.ContentKey, "sha256 aa00") || d.HasReadme {
		t.Errorf("content key %q, readme %v", d.ContentKey, d.HasReadme)
	}
	if b, _ := json.Marshal(describe(rows.ViewVersion{Name: "acme_tiny"}, formats.ViewDetails).Metadata); !strings.Contains(string(b), `"dependencies":[]`) {
		t.Errorf("a release without a requirement: %s", b)
	}
}

// TestR_HEX_023_AReleasesPageShowsItsReadme: a release that keeps a README says so with the details and gives its text with the README,
// Markdown by its name and any other as text, never with a list's summary (Q-HEX-55, Q-HEX-121). Rows only, microseconds.
func TestR_HEX_023_AReleasesPageShowsItsReadme(t *testing.T) {
	r := rows.ViewVersion{Name: "acme_tiny", Readme: rows.Readme{Name: "README.md", Text: []byte("# acme_tiny\n")}, Detail: rows.Detail{Version: "1.0.0"}}
	if d := describe(r, formats.ViewSummary); d.HasReadme || d.Readme != "" {
		t.Errorf("a list's row reads the README: %+v", d)
	}
	if d := describe(r, formats.ViewDetails); !d.HasReadme || d.Readme != "" {
		t.Errorf("the details: has %v, text %q", d.HasReadme, d.Readme)
	}
	d := describe(r, formats.ViewDetails|formats.ViewReadme)
	if d.Readme != "# acme_tiny\n" || d.ReadmeFile != "README.md" || d.ReadmeText {
		t.Errorf("the README: %q of %q, text %v", d.Readme, d.ReadmeFile, d.ReadmeText)
	}
	r.Readme = rows.Readme{Name: "README", Text: []byte("plain *words*\xff")}
	if d := describe(r, formats.ViewDetails|formats.ViewReadme); !d.ReadmeText || d.Readme != "plain *words*" {
		t.Errorf("a README without .md: %q, text %v", d.Readme, d.ReadmeText)
	}
	if d.Metadata[memberReadmeCut] != nil {
		t.Errorf("a whole README is marked cut: %v", d.Metadata)
	}
	r.Readme.Cut = true
	if d := describe(r, formats.ViewDetails); d.Metadata[memberReadmeCut] != nil {
		t.Errorf("the details without the README say it is cut: %v", d.Metadata)
	}
	if d := describe(r, formats.ViewDetails|formats.ViewReadme); d.Metadata[memberReadmeCut] != true {
		t.Errorf("a README kept in part is not marked cut: %v", d.Metadata)
	}
	if d := describe(rows.ViewVersion{Name: "acme_tiny"}, formats.ViewDetails|formats.ViewReadme); d.HasReadme {
		t.Errorf("a release without a README has one: %+v", d)
	}
}
