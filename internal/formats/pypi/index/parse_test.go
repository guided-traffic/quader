package index

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The two files of six 1.17.0 as pypi.org's project page lists them (testdata/upstream-six.*, its last two entries as served on
// 2026-12-12, api-version 1.4).
const (
	sixWheel     = "six-1.17.0-py2.py3-none-any.whl"
	sixWheelURL  = "https://files.pythonhosted.org/packages/b7/ce/149a00dd41f10bc29e5921b496af8b574d8413afcd5e30dfa0ed46c2cc5e/" + sixWheel
	sixWheelHash = "4721f391ed90541fddacab5acf947aa0d3dc7d27b2e1e8eda2be8970586c3274"
	sixMetaHash  = "562042078c2752549f6d8a7c86dbc5dd708088a7be6d80672ec7b07100b72468"
	sixSdist     = "six-1.17.0.tar.gz"
	sixSdistHash = "ff70335d468e7eb6ec65b95b99d3a2836546063f63acc5171de367e834932a81"
	sixPython    = "!=3.0.*,!=3.1.*,!=3.2.*,>=2.7"
)

// TestR_PYPI_013_PyPIOrgsTwoFormsParseToOneModel: pypi.org's JSON and HTML page of six read to the same files, URLs, hashes,
// Requires-Python and core metadata; the JSON adds size and upload time, which the HTML does not carry (R-PYPI-013, Q-PYPI-11).
// Fixtures of about 1 KB each; milliseconds.
func TestR_PYPI_013_PyPIOrgsTwoFormsParseToOneModel(t *testing.T) {
	for _, c := range []struct {
		file string
		form Form
		name string
	}{{"upstream-six.json", JSON, "six"}, {"upstream-six.html", HTML, ""}} {
		body, err := os.ReadFile(filepath.Join("testdata", c.file))
		if err != nil {
			t.Fatal(err)
		}
		p, form, err := Parse(body)
		if err != nil || form != c.form || p.Name != c.name || len(p.Files) != 2 {
			t.Fatalf("%s: %+v %d %v", c.file, p, form, err)
		}
		w, s := p.Files[0], p.Files[1]
		if w.Filename != sixWheel || w.URL != sixWheelURL || w.SHA256 != sixWheelHash || w.CoreMetadata != sixMetaHash ||
			w.RequiresPython != sixPython || w.Yanked {
			t.Errorf("%s: the wheel reads %+v", c.file, w)
		}
		if s.Filename != sixSdist || s.SHA256 != sixSdistHash || s.CoreMetadata != "" || s.RequiresPython != sixPython {
			t.Errorf("%s: the sdist reads %+v", c.file, s)
		}
		if c.form == JSON {
			if w.Size != 11050 || !w.UploadTime.Equal(time.Date(2024, 12, 4, 17, 35, 26, 475808000, time.UTC)) {
				t.Errorf("the JSON's size and upload time read %d %v", w.Size, w.UploadTime)
			}
		}
	}
}

// TestR_PYPI_013_ThePageFactsAndWhatIsRefused: a yank with and without a reason in both forms, a relative link, a hash other than SHA-256
// read as none; a body that is no page and a major API version above 1 refused, a higher minor version read.
func TestR_PYPI_013_ThePageFactsAndWhatIsRefused(t *testing.T) {
	html := `<!DOCTYPE html><html><head><meta name="pypi:repository-version" content="1.9"></head><body>
<a href="../../packages/a/a-1.0.tar.gz#md5=00000000000000000000000000000000" data-yanked="">a-1.0.tar.gz</a>
<a href="a-1.1.tar.gz#sha256=` + sixSdistHash + `" data-yanked="broken &amp; bad">a-1.1.tar.gz</a>
<a>no href</a></body></html>`
	p, form, err := Parse([]byte(html))
	if err != nil || form != HTML || len(p.Files) != 2 {
		t.Fatalf("%+v %v", p, err)
	}
	if f := p.Files[0]; f.URL != "../../packages/a/a-1.0.tar.gz" || f.SHA256 != "" || !f.Yanked || f.YankReason != "" {
		t.Errorf("the first link reads %+v", f)
	}
	if f := p.Files[1]; f.SHA256 != sixSdistHash || !f.Yanked || f.YankReason != "broken & bad" {
		t.Errorf("the second link reads %+v", f)
	}
	js := `{"meta":{"api-version":"1.1"},"name":"a","files":[` +
		`{"filename":"a-1.0.tar.gz","url":"https://f.example/a-1.0.tar.gz","hashes":{},"yanked":true},` +
		`{"filename":"a-1.1.tar.gz","url":"https://f.example/a-1.1.tar.gz","hashes":{"sha256":"` + sixSdistHash + `"},"yanked":"why",` +
		`"dist-info-metadata":{"sha256":"` + sixMetaHash + `"}}]}`
	p, _, err = Parse([]byte(js))
	if err != nil || len(p.Files) != 2 || !p.Files[0].Yanked || p.Files[0].YankReason != "" || p.Files[1].YankReason != "why" ||
		p.Files[1].CoreMetadata != sixMetaHash {
		t.Fatalf("%+v %v", p, err)
	}
	for name, body := range map[string]string{
		"plain text":           "Not Found",
		"JSON of another kind": `{"projects":[]}`,
		"api-version 2 (JSON)": `{"meta":{"api-version":"2.0"},"name":"a","files":[]}`,
		"api-version 2 (HTML)": `<html><head><meta name="pypi:repository-version" content="2.0"></head><body></body></html>`,
		"broken JSON":          `{"meta":`,
	} {
		if _, _, err := Parse([]byte(body)); !errors.Is(err, ErrNotAPage) {
			t.Errorf("%s: %v, want ErrNotAPage", name, err)
		}
	}
}
