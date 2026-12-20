package dcf

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
)

// rendered is the record testdata/cases/rendered.dcf holds as the renderer wrote it; R 4.6.2's answer for that file is in
// testdata/answers.txt like every other case's.
var rendered = Record{Fields: []Field{
	{"Package", "rendered"},
	{"Version", "1.0-2"},
	{"Description", "First paragraph.\n\nSecond, with\ta tab.\n#not a comment\n.x is a line\n\n\nEnd: of it."},
	{"Depends", "R (>= 4.1),\nmethods"},
	{"URL", ""},
	{"Authors@R", "person(\"Ada\", \"Lovelace\")"},
	{"Title", "Café über Ångström"},
}}

// TestR_CRAN_005_RendererReadsBack: the renderer's bytes for a record with paragraphs, an empty value, a tab, a line that starts with
// '#' and one that starts with '.' are the case file R 4.6.2 read back field for field (TestR_CRAN_004_DCFAsRReadsIt holds the reader
// to R's answer for it), and the reader gives the record back.
func TestR_CRAN_005_RendererReadsBack(t *testing.T) {
	got, err := rendered.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/cases/rendered.dcf")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("rendered:\n%s\nwant (testdata/cases/rendered.dcf):\n%s", got, want)
	}
	answers := readAnswers(t)
	if a := answers["rendered/folded"]; a == nil || len(a.records) != 1 || !equalMaps(a.records[0], asMap(rendered)) {
		t.Errorf("R read %v, want %v", a, asMap(rendered))
	}
	back, err := Parse(got, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !equalRecords(back, rendered) {
		t.Errorf("read back %q, want %q", back, rendered)
	}
}

func equalRecords(a, b Record) bool {
	if len(a.Fields) != len(b.Fields) {
		return false
	}
	for i := range a.Fields {
		if a.Fields[i] != b.Fields[i] {
			return false
		}
	}
	return true
}

// TestR_CRAN_005_RendererReadsBackEveryCase renders every record the reader read from the cases, folded, and reads it back unchanged.
func TestR_CRAN_005_RendererReadsBackEveryCase(t *testing.T) {
	for _, name := range caseNames(t) {
		data, err := os.ReadFile("testdata/cases/" + name + ".dcf")
		if err != nil {
			t.Fatal(err)
		}
		recs, err := readAll(data, Options{})
		if err != nil {
			continue // a refused input; TestR_CRAN_004_DCFAsRReadsIt holds why
		}
		for _, rec := range recs {
			out, err := rec.Bytes()
			if err != nil {
				if name == "latin1-value" && strings.Contains(err.Error(), "not valid UTF-8") {
					continue // the bytes of a latin1 DESCRIPTION are converted before they are rendered (R-CRAN-004)
				}
				t.Errorf("%s: %v", name, err)
				continue
			}
			back, err := Parse(out, Options{})
			if err != nil || !equalRecords(back, rec) {
				t.Errorf("%s: read back %q, %v; want %q", name, back, err, rec)
			}
		}
	}
}

// TestR_CRAN_005_RendererRefuses: what would not read back is refused with the field's name and nothing is written.
func TestR_CRAN_005_RendererRefuses(t *testing.T) {
	one := func(name, value string) Record { return Record{Fields: []Field{{"Package", "a"}, {name, value}}} }
	cases := []struct {
		name  string
		rec   Record
		field string
		want  string
	}{
		{"no field", Record{}, "", "has no field"},
		{"513 fields", Record{Fields: make([]Field, 513)}, "", "more than 512 fields"},
		{"an empty name", one("", "v"), "", "empty or longer than 128 bytes"},
		{"a name of 129 bytes", one(strings.Repeat("N", 129), "v"), strings.Repeat("N", 32) + "...", "empty or longer than 128 bytes"},
		{"a name with a space", one("A B", "v"), "A B", "white space"},
		{"a name with a colon", one("A:B", "v"), "A:B", "':'"},
		{"a name starting with '#'", one("#A", "v"), "#A", "starts a comment"},
		{"a name outside ASCII", one("Tïtle", "v"), "Tïtle", "outside ASCII"},
		{"a repeated name", one("Package", "b"), "Package", "more than once"},
		{"a field over 1 MiB", one("A", strings.Repeat("x", MaxFieldBytes+1)), "A", "longer than 1 MiB"},
		{"invalid UTF-8", one("A", "Caf\xe9"), "A", "not valid UTF-8"},
		{"a carriage return", one("A", "a\rb"), "A", "U+000D"},
		{"a NUL", one("A", "a\x00b"), "A", "U+0000"},
		{"a C1 control", one("A", "a\u0085b"), "A", "U+0085"},
		{"a DEL", one("A", "a\x7fb"), "A", "U+007F"},
		{"a trailing line break", one("A", "a\n"), "A", "ends with a line break"},
		{"a line break alone", one("A", "\n"), "A", "ends with a line break"},
		{"a leading blank", one("A", " a"), "A", "white space"},
		{"a trailing tab", one("A", "a\t"), "A", "white space"},
		{"an indented line", one("A", "a\n  b"), "A", "white space"},
		{"a lone dot", one("A", "a\n.\nb"), "A", "lone dot"},
	}
	for _, c := range cases {
		out, err := c.rec.Append([]byte("kept"))
		var e *Error
		if !errors.As(err, &e) || e.Field != c.field || !strings.Contains(e.Reason, c.want) {
			t.Errorf("%s: %v (%+v), want field %q %q", c.name, err, e, c.field, c.want)
		}
		if string(out) != "kept" {
			t.Errorf("%s: wrote %q", c.name, out)
		}
	}
	// A first line that is a lone dot is a value R reads as written; an empty first line takes one " ." more, as R 4.6.2 read the case
	// escaped-blank-leading.
	if _, err := one("A", ".").Bytes(); err != nil {
		t.Errorf("a first line '.': %v", err)
	}
	if out, err := one("Description", "\nText after an empty first line.").Bytes(); err != nil ||
		string(out) != "Package: a\nDescription:\n .\n Text after an empty first line.\n" {
		t.Errorf("an empty first line: %q, %v", out, err)
	}
}

// TestR_CRAN_005_WriterSeparatesRecords: an index's records with a blank line between them, read back as they were; a refused record
// leaves the stream as it was.
func TestR_CRAN_005_WriterSeparatesRecords(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriter(&buf)
	recs := []Record{
		{Fields: []Field{{"Package", "one"}, {"Version", "1.0"}}},
		{Fields: []Field{{"Package", "two"}, {"Version", "2.0"}, {"Depends", "R (>= 4.1),\nmethods"}}},
	}
	for _, r := range recs {
		if err := w.Write(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Write(Record{Fields: []Field{{"Package", "bad\n"}}}); err == nil {
		t.Error("a refused record was written")
	}
	want := "Package: one\nVersion: 1.0\n\nPackage: two\nVersion: 2.0\nDepends: R (>= 4.1),\n methods\n"
	if buf.String() != want || w.Records() != 2 {
		t.Errorf("%d records:\n%q\nwant\n%q", w.Records(), buf.String(), want)
	}
	back, err := readAll(buf.Bytes(), Options{})
	if err != nil || len(back) != 2 || !equalRecords(back[0], recs[0]) || !equalRecords(back[1], recs[1]) {
		t.Errorf("read back %v, %v", back, err)
	}
	if err := NewWriter(failingWriter{}).Write(recs[0]); err == nil || !strings.Contains(err.Error(), "full") {
		t.Errorf("a failing stream: %v", err)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("the disk is full") }
