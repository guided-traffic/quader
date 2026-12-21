package cran

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
)

// TestR_CRAN_025_AVersionsFactsAreItsDescriptionAndItsFiles: what the screens show of a version is read from the file that speaks for it
// and from all of its files: the Title on one line as the description, the License, the DESCRIPTION's facts, R's conditions apart from
// the dependencies, the dependencies by kind with the base packages marked and a field Quader cannot read as its text, the source and
// each binary by platform and R version; a list reads the Title alone, and the content key names the files, so two copies that hold the
// same files share it and a copy with one more binary does not. Rows only, microseconds.
func TestR_CRAN_025_AVersionsFactsAreItsDescriptionAndItsFiles(t *testing.T) {
	desc, err := json.Marshal([][2]string{
		{"Package", "acmeplot"},
		{"Version", "1.0-2"},
		{"Title", "Plots\n    Roadrunners"},
		{"Description", "Plots them."},
		{"Author", "Ada Example [aut, cre]"},
		{"Maintainer", "Ada Example <ada@example.com>"},
		{"License", "GPL (>= 2)"},
		{"URL", "https://acme.example/acmeplot"},
		{"Depends", "R (>= 4.1), stats"},
		{"Imports", "Rcpp (>= 1.0.7), Rcpp (< 2.0)"},
		{"Suggests", "testthat (>> 3.0)"},
		{"SystemRequirements", "libpng"},
		{"NeedsCompilation", "yes"},
	})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	file := func(dir, name string, sum byte, built string) rows.ViewFile {
		f := rows.File{Dir: dir, File: name, Name: "acmeplot", Version: "1.0-2", Size: 512, Built: built, StoredAt: at}
		f.SHA256[0] = sum
		return rows.ViewFile{VersionID: 7, File: f}
	}
	lead := file(dirSources, "acmeplot_1.0-2.tar.gz", 1, "")
	lead.Description = desc
	files := []rows.ViewFile{
		file(dirSources, "acmeplot_1.0-2.tar.gz", 1, ""),
		file("bin/windows/contrib/4.6", "acmeplot_1.0-2.zip", 2, "R 4.6.2; x86_64-w64-mingw32; 2026-12-20 10:11:19 UTC; windows"),
		file("bin/macosx/big-sur-arm64/contrib/4.6", "acmeplot_1.0-2.tgz", 3, "R 4.6.2; aarch64-apple-darwin20; 2026-12-20; unix"),
		file("bin/linux/noble-x86_64/contrib/4.6", "acmeplot_1.0-2_R_x86_64-pc-linux-gnu.tar.xz", 4, "R 4.6.2; x86_64-pc-linux-gnu; 2026-12-20; unix"),
	}

	if d := describe(lead, nil, formats.ViewSummary); d.Description != "Plots Roadrunners" || d.Metadata != nil || d.ContentKey != "" {
		t.Errorf("a list's row: %+v", d)
	}
	d := describe(lead, files, formats.ViewSummary|formats.ViewDetails)
	if len(d.Licenses) != 1 || d.Licenses[0] != "GPL (>= 2)" {
		t.Errorf("licenses %v", d.Licenses)
	}
	b, err := json.Marshal(d.Metadata)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{
		`"kind":"cran-package"`,
		`"title":"Plots Roadrunners","description":"Plots them.","author":"Ada Example [aut, cre]"`,
		`"requires":{"r":"\u003e= 4.1","systemRequirements":"libpng","needsCompilation":true}`,
		`{"kind":"Depends","name":"stats","base":true}`,
		`{"kind":"Imports","name":"Rcpp","constraint":"\u003e= 1.0.7, \u003c 2.0"}`,
		`{"kind":"Suggests","text":"testthat (\u003e\u003e 3.0)"}`,
		`"source":{"path":"src/contrib/acmeplot_1.0-2.tar.gz","file":"acmeplot_1.0-2.tar.gz","size":512`,
		`"path":"bin/windows/contrib/4.6/acmeplot_1.0-2.zip","file":"acmeplot_1.0-2.zip","platform":"windows","rVersion":"4.6"`,
		`"platform":"macos","build":"big-sur-arm64","rVersion":"4.6"`,
		`"platform":"linux","build":"noble-x86_64","rVersion":"4.6"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the metadata lacks %s:\n%s", want, got)
		}
	}
	if strings.Contains(got, `"name":"R"`) {
		t.Errorf("R is named as a package: %s", got)
	}
	same := describe(lead, []rows.ViewFile{files[3], files[1], files[0], files[2]}, formats.ViewDetails)
	fewer := describe(lead, files[:3], formats.ViewDetails)
	if !strings.HasPrefix(d.ContentKey, "sha256 ") || same.ContentKey != d.ContentKey || fewer.ContentKey == d.ContentKey {
		t.Errorf("content keys %q, %q in another order, %q of three files", d.ContentKey, same.ContentKey, fewer.ContentKey)
	}
}
