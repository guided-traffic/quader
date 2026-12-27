package cargo

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
)

// TestR_CARGO_023_AVersionIsDescribedByItsPublishItsLineAndItsReadme: the summary is the description, the keywords and the yank; the
// details add the crate, every dependency as the line names it (a renamed one with its package, a target's, a dev one), the features of
// features and features2 by name, the checksum and a remote's yank; the README comes with its file's name. The details name the crate's
// content by its checksum, and a remote's copy whose .crate was not read, which its line alone describes, is incomplete (ADR-805).
func TestR_CARGO_023_AVersionIsDescribedByItsPublishItsLineAndItsReadme(t *testing.T) {
	facts, err := json.Marshal(rows.Facts{
		Name: "Acme-Core", Version: "1.2.0", Description: "Parts for coyotes", License: "MIT OR Apache-2.0", Keywords: []string{"parts"},
		RustVersion: "1.70", Repository: "https://code.example.test/acme", ReadmeFile: "docs/README.md",
	})
	if err != nil {
		t.Fatal(err)
	}
	line := []byte(`{"name":"Acme-Core","vers":"1.2.0","cksum":"` + "ab12" + `cd34","yanked":true,` +
		`"features":{"default":["std"],"std":[]},"features2":{"serde":["dep:serde_json"]},"deps":[` +
		`{"name":"json","package":"serde_json","req":"^1","features":["std"],"optional":true,"default_features":false,"target":null,"kind":null},` +
		`{"name":"winapi","req":"^0.3","features":[],"optional":false,"default_features":true,"target":"cfg(windows)","kind":"normal"},` +
		`{"name":"proptest","req":"^1","features":[],"optional":false,"default_features":true,"target":null,"kind":"dev"}]}`)
	r := rows.ViewVersion{
		Facts: facts, Yanked: true, YankReason: "broke the build", Line: line, HasReadme: true,
		Readme: rows.Readme{Text: []byte("# Acme"), Cut: true},
	}

	sum := describe(r, formats.Local, formats.ViewSummary)
	if sum.Description != "Parts for coyotes" || !slices.Equal(sum.Keywords, []string{"parts"}) || sum.Yanked == nil ||
		sum.Yanked.Reason != "broke the build" || sum.Metadata != nil {
		t.Fatalf("summary = %+v", sum)
	}

	d := describe(r, formats.Remote, formats.ViewSummary|formats.ViewDetails|formats.ViewReadme)
	if !slices.Equal(d.Licenses, []string{"MIT OR Apache-2.0"}) || d.Readme != "# Acme" || d.ReadmeFile != "docs/README.md" || !d.HasReadme {
		t.Fatalf("details = %+v", d)
	}
	got, err := json.Marshal(d.Metadata)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"checksum":"ab12cd34",` +
		`"crate":{"name":"Acme-Core","version":"1.2.0","rustVersion":"1.70","repository":"https://code.example.test/acme"},` +
		`"dependencies":[` +
		`{"name":"json","package":"serde_json","req":"^1","kind":"normal","optional":true,"defaultFeatures":false,"features":["std"]},` +
		`{"name":"winapi","req":"^0.3","kind":"normal","optional":false,"defaultFeatures":true,"features":[],"target":"cfg(windows)"},` +
		`{"name":"proptest","req":"^1","kind":"dev","optional":false,"defaultFeatures":true,"features":[]}],` +
		`"features":[{"name":"default","enables":["std"]},{"name":"serde","enables":["dep:serde_json"]},{"name":"std","enables":[]}],` +
		`"kind":"cargo-crate","readmeCut":true,"yankedUpstream":true}`
	if string(got) != want {
		t.Errorf("metadata =\n%s\nwant\n%s", got, want)
	}
	if d.ContentKey != "cksum ab12cd34" || d.Incomplete {
		t.Errorf("a remote's copy: content key %q, incomplete %v", d.ContentKey, d.Incomplete)
	}
	if u := describe(rows.ViewVersion{Facts: []byte(`{"name":"Acme-Core","unread":true}`), Line: line}, formats.Remote, formats.ViewDetails); u.ContentKey != d.ContentKey || !u.Incomplete {
		t.Errorf("a remote's .crate that was not read: content key %q, incomplete %v", u.ContentKey, u.Incomplete)
	}
	local := describe(r, formats.Local, formats.ViewDetails)
	if local.Metadata[memberYankedUpstream] != nil || local.Readme != "" {
		t.Errorf("a local's yank is no upstream's, and the README comes only when asked: %+v", local)
	}
	if local.ContentKey != d.ContentKey || local.Incomplete {
		t.Errorf("a local publish: content key %q, incomplete %v", local.ContentKey, local.Incomplete)
	}
	if sum.ContentKey != "" {
		t.Errorf("the summary names content %q: the key is read with the details", sum.ContentKey)
	}
}
