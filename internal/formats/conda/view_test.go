package conda

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
)

// TestR_CONDA_023_TheViewDataOfAVersion: a version is described by the facts of its files' about.json and, on its page, by its live
// files, each with its build, its digests and its depends and constrains as a name and a spec (R-CONDA-022, R-CONDA-023): the summary
// alone in a list, index.json's license before about.json's, the description as a README of plain text, a file a remote stored
// unverified marked. Literals, microseconds.
func TestR_CONDA_023_TheViewDataOfAVersion(t *testing.T) {
	rec := func(build, license string, depends, constrains []string) []byte {
		b, err := json.Marshal(map[string]any{
			"name": "acme-lib", "version": "1.0", "build": build, "build_number": 2, "subdir": "linux-64", "license": license,
			"depends": depends, "constrains": constrains, "md5": strings.Repeat("ab", 16), "sha256": strings.Repeat("cd", 32), "size": 42,
		})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	at := time.Date(2026, 12, 17, 9, 30, 0, 0, time.FixedZone("CET", 3600))
	files := []rows.ViewFile{
		{
			Subdir: "linux-64", File: "acme-lib-1.0-py312_2.conda", StoredAt: at,
			JSON: rec("py312_2", "MIT", []string{"python >=3.12,<3.13.0a0", "libzlib >=1.3 h0", "__glibc >=2.17"}, []string{"numpy <3"}),
		},
		{Subdir: "linux-64", File: "acme-lib-1.0-py313_2.tar.bz2", StoredAt: at, Unverified: true, JSON: rec("py313_2", "", nil, nil)},
		{Subdir: "linux-64", File: "broken.conda", JSON: []byte("{")},
	}
	a := attributes{Summary: "A library.", Description: "Long text.", License: "BSD-3-Clause", Home: "https://acme.example/"}

	if d := describe(a, files, formats.ViewSummary); d.Description != "A library." || d.Metadata != nil || d.Licenses != nil {
		t.Errorf("summary: %+v", d)
	}
	d := describe(a, files, formats.ViewSummary|formats.ViewDetails|formats.ViewFacts|formats.ViewReadme)
	if !reflect.DeepEqual(d.Licenses, []string{"BSD-3-Clause"}) || !d.HasReadme || d.Readme != "Long text." || !d.ReadmeText {
		t.Errorf("details: %+v", d)
	}
	fs, _ := d.Metadata[memberFiles].([]fileView)
	if d.Metadata[memberKind] != kindPackage || d.Metadata[memberHome] != "https://acme.example/" || len(fs) != 2 {
		t.Fatalf("metadata: %+v", d.Metadata)
	}
	want := fileView{
		Path: "linux-64/acme-lib-1.0-py312_2.conda", Subdir: "linux-64", File: "acme-lib-1.0-py312_2.conda", Build: "py312_2", BuildNumber: 2,
		Type: "conda", Size: 42, Published: "2026-12-17T08:30:00Z", MD5: strings.Repeat("ab", 16), SHA256: strings.Repeat("cd", 32),
		Depends: []dependsView{
			{Name: "python", Spec: ">=3.12,<3.13.0a0"}, {Name: "libzlib", Spec: ">=1.3 h0"}, {Name: "__glibc", Spec: ">=2.17"},
		},
		Constrains: []dependsView{{Name: "numpy", Spec: "<3"}},
	}
	if !reflect.DeepEqual(fs[0], want) {
		t.Errorf("file:\n%+v\nwant\n%+v", fs[0], want)
	}
	if fs[1].Type != "tar.bz2" || !fs[1].Unverified || len(fs[1].Depends) != 0 {
		t.Errorf("second file: %+v", fs[1])
	}

	// A version without about.json's license takes the first file's index.json's.
	if d := describe(attributes{}, files, formats.ViewDetails|formats.ViewFacts); !reflect.DeepEqual(d.Licenses, []string{"MIT"}) {
		t.Errorf("license of index.json: %v", d.Licenses)
	}
	// The attributes a commit writes prefer index.json's license; a file without about.json's facts writes none.
	r, err := condapkg.ParseRecord(files[0].JSON)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(attributesOf(r, condapkg.About{Summary: "A library.", License: "BSD-3-Clause"})); got != `{"summary":"A library.","license":"MIT"}` {
		t.Errorf("attributes: %s", got)
	}
	if got := attributesOf(r, condapkg.About{}); got != nil {
		t.Errorf("attributes of no facts: %s", got)
	}
}
