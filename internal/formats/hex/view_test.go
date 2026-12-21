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
