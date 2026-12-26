package docgen_test

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/ansible/docgen"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// TestR_ARCH_028_WhatAGeneratedDocumentationSaysIsStorable: U+0000 becomes U+FFFD in every text the generator takes, as a byte of a file, as
// an escape of a YAML value and as an escape of a Python literal, and the README, the files, the entries and the changelog stay. A changelog
// is cleaned before it is cut, since its column counts bytes. A name longer than its column is no item. Unit, bytes, about a millisecond.
func TestR_ARCH_028_WhatAGeneratedDocumentationSaysIsStorable(t *testing.T) {
	long := strings.Repeat("a", 257)
	set := build(t, docgen.DefaultLimits(), "", map[string]string{
		"README.md":                       "# to\x00ols\n",
		"docs/guide.md":                   "gui\x00de",
		"docs/" + long + ".md":            "x",
		"roles/web/README.md":             "ro\x00le",
		"roles/" + long + "/x":            "",
		"plugins/modules/ping.py":         "DOCUMENTATION = r'''\nmodule: ping\nshort_description: Pings\ndescription: \"pro\\0be\"\noptions:\n  \"ho\\0st\": {}\n'''\nEXAMPLES = '- pi\\0ng'\n",
		"plugins/doc_fragments/conn.py":   "class ModuleDocFragment:\n    DOCUMENTATION = r'''\noptions: {url: {description: \"fra\\0gment\"}}\n'''\n",
		"plugins/modules/side.py":         "",
		"plugins/modules/side.yml":        "DOCUMENTATION:\n  module: side\n  description: \"si\\x00de\"\n",
		"plugins/modules/" + long + ".py": "",
		"changelogs/changelog.yaml":       "releases:\n  1.0.0:\n    changes:\n      release_summary: \"fir\\u0000st\"\n",
	})
	storable(t, set)
	if set.Readme == nil || set.Readme.Body != "# to\uFFFDols\n" || len(set.Files) != 1 || set.Files[0].Body != "gui\uFFFDde" {
		t.Errorf("README %+v, files %+v", set.Readme, set.Files)
	}
	if e := entry(t, set, "role", "web"); e.ReadmeMD != "ro\uFFFDle" {
		t.Errorf("role = %+v", e)
	}
	for name, want := range map[string]string{"ping": `pro\ufffdbe`, "side": `si\ufffdde`} {
		if e := entry(t, set, "module", name); !strings.Contains(strings.ReplaceAll(string(e.Doc), "\uFFFD", `\ufffd`), want) {
			t.Errorf("%s = %s", name, e.Doc)
		}
	}
	if set.Changelog == nil || !strings.Contains(set.Changelog.Body, "fir\uFFFDst") {
		t.Errorf("changelog = %+v", set.Changelog)
	}
	if f := set.Fragments; len(f) != 1 || !storedtext.Storable(f[0].Doc) || !strings.Contains(strings.ReplaceAll(string(f[0].Doc), "\uFFFD", `\ufffd`), `fra\ufffdgment`) {
		t.Errorf("fragments = %+v", f)
	}
	if len(set.Entries) != 4 {
		t.Errorf("entries = %+v", set.Entries)
	}

	defer docgen.SetChangelogBounds(2048, 600)()
	for name, body := range map[string]string{
		"CHANGELOG.md":              strings.Repeat("a\x00\n", 199),
		"changelogs/changelog.yaml": `releases: {1.0.0: {changes: {release_summary: "` + strings.Repeat(`\0`, 400) + `"}}}`,
	} {
		c := build(t, docgen.DefaultLimits(), "", map[string]string{name: body}).Changelog
		if c == nil || !c.Truncated || len(c.Body) > 600 || storedtext.Clean(c.Body) != c.Body {
			t.Errorf("%s at its bound = %+v", name, c)
		}
	}
}

// storable fails for a text of set the database refuses or that is longer than its column.
func storable(t *testing.T, set rows.DocSet) {
	t.Helper()
	texts := map[string]string{}
	if set.Readme != nil {
		texts["README"] = set.Readme.Body
	}
	for _, f := range set.Files {
		texts["file "+f.Name] = f.Name + f.Body
	}
	for _, e := range set.Entries {
		texts[e.Type+" "+e.Name] = e.ShortDescription + e.ReadmeMD + e.SearchText
		if e.HasDocs && !storedtext.Storable(e.Doc) {
			t.Errorf("the documentation of %s is refused by jsonb: %s", e.Name, e.Doc)
		}
		if utf8.RuneCountInString(e.Name) > 256 || utf8.RuneCountInString(e.SearchText) > rows.MaxDocSearchText {
			t.Errorf("the name or the search text of %.20s is longer than its column", e.Name)
		}
	}
	for i, w := range set.Warnings {
		texts[fmt.Sprint("warning ", i)] = w.Path + w.Message
	}
	for what, s := range texts {
		if storedtext.Clean(s) != s {
			t.Errorf("%s is refused by the database: %q", what, s)
		}
	}
}
