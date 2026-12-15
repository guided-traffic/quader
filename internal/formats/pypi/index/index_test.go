package index

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "write the golden pages of testdata/")

// The Accept headers pip 26.3.1, uv 0.13.15 and Poetry 2.5.3 send (R-PYPI-019): each prefers JSON.
const (
	acceptPip    = "application/vnd.pypi.simple.v1+json, application/vnd.pypi.simple.v1+html; q=0.1, text/html; q=0.01"
	acceptUV     = "application/vnd.pypi.simple.v1+json, application/vnd.pypi.simple.v1+html;q=0.2, text/html;q=0.01"
	acceptPoetry = "application/vnd.pypi.simple.v1+json, */*;q=0.1"
)

// TestR_PYPI_006_TheFormFollowsAccept is the negotiation table of R-PYPI-006 (Q-PYPI-4): JSON for pip, uv and Poetry, HTML for no Accept
// and */*, a latest type answered as version 1, and 406 for what accepts neither form.
func TestR_PYPI_006_TheFormFollowsAccept(t *testing.T) {
	for _, c := range []struct {
		accept      string
		form        Form
		contentType string
	}{
		{acceptPip, JSON, MediaJSON},
		{acceptUV, JSON, MediaJSON},
		{acceptPoetry, JSON, MediaJSON},
		{"*/*", HTML, "text/html; charset=utf-8"},
		{"", HTML, "text/html; charset=utf-8"},
		{"text/html", HTML, "text/html; charset=utf-8"},
		{"text/*", HTML, "text/html; charset=utf-8"},
		{MediaHTML, HTML, MediaHTML},
		{MediaLatestHTML, HTML, MediaHTML},
		{MediaLatestJSON, JSON, MediaJSON},
		{"application/*", HTML, MediaHTML},
		{"text/html;q=0.5, application/vnd.pypi.simple.v1+json;q=0.6", JSON, MediaJSON},
		{"text/html, application/vnd.pypi.simple.v1+json", HTML, "text/html; charset=utf-8"},
		{"*/*;q=0.1, application/vnd.pypi.simple.v1+json", JSON, MediaJSON},
		{"application/vnd.pypi.simple.v1+json;q=0, */*", HTML, "text/html; charset=utf-8"},
	} {
		form, ct, ok := Negotiate(c.accept)
		if !ok || form != c.form || ct != c.contentType {
			t.Errorf("Accept %q: %d %q %v, want %d %q", c.accept, form, ct, ok, c.form, c.contentType)
		}
	}
	for _, accept := range []string{"application/json", "image/png", "text/html;q=0, application/vnd.pypi.simple.v1+json;q=0", "*/*;q=0", "garbage"} {
		if form, ct, ok := Negotiate(accept); ok {
			t.Errorf("Accept %q is answered %d %q, want 406", accept, form, ct)
		}
	}
}

// sdistProvenance is the absolute URL of the sdist's provenance in page (R-PYPI-028).
const sdistProvenance = "https://quader.example.com/api/pypi/acme/py-local/packages/six/six-1.17.0.tar.gz.provenance"

// page is a model of three files: a wheel with every fact, a yanked wheel without a reason, and an sdist without core metadata whose
// Requires-Python needs escaping and that has a provenance.
func page() Page {
	at := time.Date(2026, 12, 12, 9, 30, 0, 123456000, time.UTC)
	return Page{
		Name: "six",
		Files: []File{
			{
				Filename: "six-1.16.0-py2.py3-none-any.whl", URL: FileURL("six", "six-1.16.0-py2.py3-none-any.whl"), SHA256: strings.Repeat("a", 64),
				Size: 11053, UploadTime: at, Yanked: true,
			},
			{
				Filename: "six-1.17.0+local-py3-none-any.whl", URL: FileURL("six", "six-1.17.0+local-py3-none-any.whl"), SHA256: strings.Repeat("b", 64),
				Size: 11050, UploadTime: at, RequiresPython: ">=3.9", CoreMetadata: strings.Repeat("c", 64), Yanked: true, YankReason: `broken "<build>"`,
			},
			{
				Filename: "six-1.17.0.tar.gz", URL: FileURL("six", "six-1.17.0.tar.gz"), SHA256: strings.Repeat("d", 64), Size: 34031,
				RequiresPython: ">=2.7, !=3.0.*, <4", Provenance: sdistProvenance,
			},
		},
		Versions: []string{"1.16.0", "1.17.0"},
	}
}

// TestR_PYPI_006_PagesMatchTheirGoldenForms: the HTML and the JSON of a model of three files and of a project list match the golden
// pages of a few hundred bytes at api-version 1.3 (R-PYPI-006, R-PYPI-007, R-PYPI-028); the JSON carries PEP 691's, PEP 700's and
// PEP 740's keys and none other.
func TestR_PYPI_006_PagesMatchTheirGoldenForms(t *testing.T) {
	list := List{Projects: []string{"six", "zope-interface"}}
	for name, body := range map[string][]byte{
		"page.html": page().Render(HTML), "page.json": page().Render(JSON),
		"list.html": list.Render(HTML), "list.json": list.Render(JSON),
		"empty.json": Page{Name: "six"}.Render(JSON),
	} {
		golden(t, name, body)
	}
	var doc map[string]any
	if err := json.Unmarshal(page().Render(JSON), &doc); err != nil {
		t.Fatal(err)
	}
	if got := sortedKeys(doc); !slices.Equal(got, []string{"files", "meta", "name", "versions"}) {
		t.Errorf("the page's keys are %v", got)
	}
	allowed := []string{"core-metadata", "filename", "hashes", "provenance", "requires-python", "size", "upload-time", "url", "yanked"}
	for _, f := range doc["files"].([]any) {
		for _, k := range sortedKeys(f.(map[string]any)) {
			if !slices.Contains(allowed, k) {
				t.Errorf("a file carries the key %q, which PEP 691, PEP 700 and PEP 740 do not name", k)
			}
		}
	}
}

// TestR_PYPI_007_R_PYPI_022_AFilesEntry: an entry with every fact, one without core metadata, a yanked one without a reason and an escaped
// Requires-Python, each in both forms.
func TestR_PYPI_007_R_PYPI_022_AFilesEntry(t *testing.T) {
	h := string(page().Render(HTML))
	for _, want := range []string{
		`href="../../packages/six/six-1.17.0+local-py3-none-any.whl#sha256=` + strings.Repeat("b", 64) + `"`,
		`data-requires-python="&gt;=3.9"`,
		`data-core-metadata="sha256=` + strings.Repeat("c", 64) + `" data-dist-info-metadata="sha256=` + strings.Repeat("c", 64) + `"`,
		`data-yanked="broken &#34;&lt;build&gt;&#34;"`,
		`data-requires-python="&gt;=2.7, !=3.0.*, &lt;4" data-provenance="` + sdistProvenance + `">six-1.17.0.tar.gz</a>`,
		`#sha256=` + strings.Repeat("a", 64) + `" data-yanked="">six-1.16.0-py2.py3-none-any.whl</a>`,
	} {
		if !strings.Contains(h, want) {
			t.Errorf("the HTML lacks %s", want)
		}
	}
	var doc struct {
		Files []map[string]any `json:"files"`
	}
	if err := json.Unmarshal(page().Render(JSON), &doc); err != nil {
		t.Fatal(err)
	}
	if y := doc.Files[0]["yanked"]; y != true {
		t.Errorf("a yank without a reason is %v, want true", y)
	}
	if y := doc.Files[1]["yanked"]; y != `broken "<build>"` {
		t.Errorf("a yank's reason is %v", y)
	}
	if y, ok := doc.Files[2]["yanked"]; !ok || y != false {
		t.Errorf("a file that is not yanked carries yanked %v", y)
	}
	if _, ok := doc.Files[2]["core-metadata"]; ok {
		t.Error("an sdist names core metadata")
	}
	if _, ok := doc.Files[2]["upload-time"]; ok {
		t.Error("a file without an upload time names one")
	}
	if got := doc.Files[0]["upload-time"]; got != "2026-12-12T09:30:00.123456Z" {
		t.Errorf("upload-time %v", got)
	}
	if ETag(page().Render(HTML)) == ETag(page().Render(JSON)) || !strings.HasPrefix(ETag(nil), `"`) {
		t.Error("the two forms share a validator, or it is not strong")
	}
}

// TestR_PYPI_028_AFilesProvenance: a file with a provenance carries its absolute URL as data-provenance and provenance; a file without
// one carries no attribute and "provenance": null; both forms announce api-version 1.3 with or without a provenance on the page.
func TestR_PYPI_028_AFilesProvenance(t *testing.T) {
	h := string(page().Render(HTML))
	if n := strings.Count(h, "data-provenance="); n != 1 || !strings.Contains(h, `data-provenance="`+sdistProvenance+`">six-1.17.0.tar.gz<`) {
		t.Errorf("the HTML names %d provenances, want the sdist's alone:\n%s", n, h)
	}
	var doc struct {
		Meta  map[string]string `json:"meta"`
		Files []map[string]any  `json:"files"`
	}
	if err := json.Unmarshal(page().Render(JSON), &doc); err != nil {
		t.Fatal(err)
	}
	for i, want := range []any{nil, nil, sdistProvenance} {
		if got, ok := doc.Files[i]["provenance"]; !ok || got != want {
			t.Errorf("file %d: provenance %v (present %v), want %v", i, got, ok, want)
		}
	}
	bare := Page{Name: "six", Files: []File{{Filename: "six-1.17.0.tar.gz", URL: FileURL("six", "six-1.17.0.tar.gz"), SHA256: strings.Repeat("d", 64)}}}
	if !strings.Contains(string(bare.Render(HTML)), `<meta name="pypi:repository-version" content="1.3">`) ||
		!strings.Contains(string(bare.Render(JSON)), `{"meta":{"api-version":"1.3"}`) || doc.Meta["api-version"] != "1.3" {
		t.Error("a page does not announce api-version 1.3")
	}
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(p, got, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from its golden page:\n%s\nwant:\n%s", name, got, want)
	}
}
