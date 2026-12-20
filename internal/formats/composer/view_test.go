package composer

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/internal/formats/composer/entry"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// console is a version as symfony/console 7.2.1 declares itself in its composer.json, trimmed: dependencies of both kinds with platform
// packages among them, provide, conflict, suggest, support and an author, and a README in the archive.
var console = composertest.Spec{
	Name: "symfony/console", Description: "Eases the creation of beautiful and testable command line interfaces",
	Members: []composertest.Member{
		{Key: "type", Value: `"library"`},
		{Key: "keywords", Value: `["console", "cli", "command-line", "terminal"]`},
		{Key: "homepage", Value: `"https://symfony.com"`},
		{Key: "license", Value: `"MIT"`},
		{Key: "authors", Value: `[{"name": "Fabien Potencier", "email": "fabien@symfony.com"}]`},
		{Key: "require", Value: `{"php": ">=8.2", "ext-mbstring": "*", "symfony/polyfill-mbstring": "~1.0", "symfony/string": "^6.4|^7.0"}`},
		{Key: "require-dev", Value: `{"psr/log": "^1|^2|^3"}`},
		{Key: "provide", Value: `{"psr/log-implementation": "1.0|2.0|3.0"}`},
		{Key: "replace", Value: `{"symfony/legacy-console": "self.version"}`},
		{Key: "conflict", Value: `{"symfony/dotenv": "<6.4"}`},
		{Key: "suggest", Value: `{"psr/log": "For using the console logger"}`},
		{Key: "support", Value: `{"issues": "https://github.com/symfony/symfony/issues", "source": "https://github.com/symfony/console/tree/v7.2.1"}`},
	},
	Dir:    "symfony-console-1a2b3c4",
	Readme: "Console Component\n=================\n\nThe Console component eases the creation of command line interfaces.\n",
}

// describeOf uploads s as version v and describes it with the fields.
func describeOf(t *testing.T, s composertest.Spec, v string, want formats.ViewFields) formats.ViewData {
	t.Helper()
	h := formattest.NewHost(New(), hostOptions())
	if err := stored(s, v)(h); err != nil {
		t.Fatal(err)
	}
	_, row, ok := h.VersionRows(s.Name, v)
	if !ok {
		t.Fatalf("no version row of %s %s", s.Name, v)
	}
	vv := formats.ViewVersion{ID: row.ID, Repo: h.Ref(), Package: s.Name, Version: v}
	got, err := New().View().Describe(context.Background(), h, []formats.ViewVersion{vv}, want, nil)
	if err != nil {
		t.Fatal(err)
	}
	return got[row.ID]
}

// TestR_COMPOSER_025_AVersionIsDescribedByItsEntryAndItsArchivesReadme: the summary is the description and the keywords; the details add
// the license, the package's facts with the PHP it needs, every dependency of require and require-dev with its constraint and the platform
// packages marked, provide, replace, conflict, suggest, and the reference and shasum; the facts say whether the archive has a README and
// the README comes with its file's name.
func TestR_COMPOSER_025_AVersionIsDescribedByItsEntryAndItsArchivesReadme(t *testing.T) {
	sum := describeOf(t, console, "v7.2.1", formats.ViewSummary)
	if sum.Description != console.Description || !slices.Equal(sum.Keywords, []string{"console", "cli", "command-line", "terminal"}) ||
		sum.Metadata != nil || sum.HasReadme {
		t.Fatalf("summary = %+v", sum)
	}

	d := describeOf(t, console, "v7.2.1", formats.ViewSummary|formats.ViewDetails|formats.ViewFacts)
	if !slices.Equal(d.Licenses, []string{"MIT"}) || !d.HasReadme || d.Readme != "" {
		t.Fatalf("details = %+v", d)
	}
	got, err := json.Marshal(d.Metadata)
	if err != nil {
		t.Fatal(err)
	}
	shasum, _ := d.Metadata[memberShasum].(string)
	if len(shasum) != 40 || d.Metadata[memberReference] != shasum {
		t.Errorf("a local's reference is its archive's SHA-1: reference %v, shasum %v", d.Metadata[memberReference], shasum)
	}
	want := `{"conflicts":[{"name":"symfony/dotenv","constraint":"\u003c6.4"}],` +
		`"dependencies":[` +
		`{"name":"php","constraint":"\u003e=8.2","kind":"require","platform":true},` +
		`{"name":"ext-mbstring","constraint":"*","kind":"require","platform":true},` +
		`{"name":"symfony/polyfill-mbstring","constraint":"~1.0","kind":"require","platform":false},` +
		`{"name":"symfony/string","constraint":"^6.4|^7.0","kind":"require","platform":false},` +
		`{"name":"psr/log","constraint":"^1|^2|^3","kind":"require-dev","platform":false}],` +
		`"kind":"composer-package",` +
		`"package":{"name":"symfony/console","version":"v7.2.1","type":"library","php":"\u003e=8.2","homepage":"https://symfony.com",` +
		`"support":[{"channel":"issues","url":"https://github.com/symfony/symfony/issues"},` +
		`{"channel":"source","url":"https://github.com/symfony/console/tree/v7.2.1"}],` +
		`"authors":[{"name":"Fabien Potencier","email":"fabien@symfony.com"}]},` +
		`"provides":[{"name":"psr/log-implementation","constraint":"1.0|2.0|3.0"}],` +
		`"reference":"` + shasum + `",` +
		`"replaces":[{"name":"symfony/legacy-console","constraint":"self.version"}],` +
		`"shasum":"` + shasum + `",` +
		`"suggests":[{"name":"psr/log","reason":"For using the console logger"}]}`
	if string(got) != want {
		t.Errorf("metadata =\n%s\nwant\n%s", got, want)
	}

	rd := describeOf(t, console, "v7.2.1", formats.ViewDetails|formats.ViewReadme)
	if rd.Readme != console.Readme || rd.ReadmeFile != "README.md" || rd.ReadmeText || !rd.HasReadme {
		t.Errorf("README = %q from %q (text %v)", rd.Readme, rd.ReadmeFile, rd.ReadmeText)
	}

	named := console
	named.Readme = ""
	named.Members = append(slices.Clip(named.Members), composertest.Member{Key: "readme", Value: `"README.txt"`})
	if d := describeOf(t, named, "1.0.0", formats.ViewDetails|formats.ViewReadme); d.HasReadme || d.Readme != "" {
		t.Errorf("an archive without the README its composer.json names has none: %+v", d)
	}
	// A remote's dev version names its branch (a local holds tagged versions only, R-COMPOSER-009).
	for v, branch := range map[string]string{"dev-main": "main", "2.x-dev": "2.x", "v7.2.1": ""} {
		md := metadataOf(formats.ViewVersion{Package: console.Name, Version: v}, rows.ViewVersion{}, entry.Facts{})
		if p, _ := md[memberPackage].(packageView); p.Branch != branch {
			t.Errorf("%s names the branch %q, want %q", v, p.Branch, branch)
		}
	}
}

// TestR_COMPOSER_025_TheSearchAttributesHoldNoNUL: a description or a keyword of an entry may carry a NUL character (the JSON escape
// \u0000), which a JSON text in the database may not hold; the attributes the search reads leave it out, so the version's insert does not
// fail. Bytes in the test, microseconds.
func TestR_COMPOSER_025_TheSearchAttributesHoldNoNUL(t *testing.T) {
	got := string(versionAttributes([]byte(`{"name":"acme/a","description":"Fast\u0000 HTTP","keywords":["http","\u0000","net\u0000"]}`)))
	if want := `{"description":"Fast HTTP","keywords":["http","net"]}`; got != want {
		t.Errorf("attributes %s, want %s", got, want)
	}
	if b := versionAttributes([]byte(`{"name":"acme/a","description":"\u0000"}`)); b != nil {
		t.Errorf("an entry whose description is a NUL alone has attributes %s", b)
	}
}
