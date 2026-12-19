package nuget

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_NUGET_049_AChocolateyPackagesDescriptionIsItsReadme: a stored Chocolatey package's description is Markdown (Q-NUGET-254): the
// version's README where the package embeds none, and its heading and a list's row show the summary, else the description's first
// paragraph; a README the package embeds stays its README. A package of another kind keeps its description as written
// (TestR_API_029_NuGetDescribesSummaryAndDetails). Metadata of a few hundred bytes in memory; microseconds.
func TestR_NUGET_049_AChocolateyPackagesDescriptionIsItsReadme(t *testing.T) {
	const description = "Git for Windows focuses on offering a lightweight,\nnative set of tools.\n\n## Features\n\n- **Git BASH**: a shell"
	const lead = "Git for Windows focuses on offering a lightweight, native set of tools."
	meta := func(extra map[string]any) string {
		m := map[string]any{"description": description, "packageSourceUrl": "https://github.com/chocolatey-community/chocolatey-packages"}
		for k, v := range extra {
			m[k] = v
		}
		b, _ := json.Marshal(m)
		return string(b)
	}
	vs := []formats.ViewVersion{{ID: 100, Package: "acme.widgets", Version: "1.0.0"}}
	for _, c := range []struct {
		name, meta, line, readme string
	}{
		{"with a summary", meta(map[string]any{"summary": "Git (for Windows)"}), "Git (for Windows)", description},
		{"without a summary", meta(nil), lead, description},
		{"with an embedded README", meta(map[string]any{"readme": "README.md"}), lead, "# Embedded"},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := seeded(t, c.meta, "1.0.0")
			st.SetReadme(100, "# Embedded")
			a, p := New().View(), ports{st}
			list, err := a.Describe(context.Background(), p, vs, formats.ViewSummary, nil)
			if err != nil || list[100].Description != c.line {
				t.Errorf("the list's row %q, %v, want %q", list[100].Description, err, c.line)
			}
			det, err := a.Describe(context.Background(), p, vs, formats.ViewDetails|formats.ViewReadme, nil)
			if d := det[100]; err != nil || d.Description != c.line || !d.HasReadme || d.Readme != c.readme || d.ReadmeText || d.ReadmeHTML {
				t.Errorf("the details: %q %v %q, %v", d.Description, d.HasReadme, d.Readme, err)
			}
		})
	}
}

// TestR_NUGET_049_TheFirstParagraphOfAChocolateyDescription: the line of a description without a summary is its first paragraph of prose,
// its lines joined; a heading, a list, a quote, a fence, a table, HTML, a rule and indented code are not prose, and a block that
// follows the paragraph without a blank line ends it. Microseconds.
func TestR_NUGET_049_TheFirstParagraphOfAChocolateyDescription(t *testing.T) {
	for in, want := range map[string]string{
		"":                                    "",
		"One line.":                           "One line.",
		"Two\r\nlines.\r\n\r\nMore.":          "Two lines.",
		"# Title\n\nThe prose.":               "The prose.",
		"## Features\n- a\n- b\n\nAfter.":     "After.",
		"*NIX users feel at home.\n\nMore.":   "*NIX users feel at home.",
		"**Bold** start.":                     "**Bold** start.",
		"> quoted\n\n1. one\n2) two\n\nText.": "Text.",
		"```\ncode\n```\n\nText.":             "Text.",
		"    indented\n\nText.":               "Text.",
		"| a | b |\n<div>x</div>\n\nText.":    "Text.",
		"Title\n=====\n\nText.":               "Title",
		"Prose\n- a list\n":                   "Prose",
		"---\n\n2026 was a year.":             "2026 was a year.",
		"## Only headings\n### More":          "",
	} {
		if got := firstParagraph(in); got != want {
			t.Errorf("firstParagraph(%q) = %q, want %q", in, got, want)
		}
	}
	if got := chocolateyLine("  The summary ", "The description."); got != "The summary" {
		t.Errorf("the summary is the line: %q", got)
	}
}
