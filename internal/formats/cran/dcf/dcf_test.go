package dcf

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
)

// rAnswer is what R 4.6.2's read.dcf read from one case in one mode (testdata/answers.txt, written once by testdata/make.R).
type rAnswer struct {
	err     bool
	records []map[string]string
}

// quaderRefuses are the cases R reads and the reader refuses (Q-CRAN-3, Q-CRAN-38), with the reason it gives.
var quaderRefuses = map[string]string{
	"repeated-field":           "appears more than once",
	"name-with-space":          "field name holds white space",
	"name-not-ascii":           "byte outside ASCII",
	"escaped-blank-ends-field": "ends with an empty line",
	"control-character":        "control character U+0007",
}

func unescape(t *testing.T, s string) string {
	t.Helper()
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case '\\':
			b.WriteByte('\\')
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case 'x':
			v, err := strconv.ParseUint(s[i+1:i+3], 16, 8)
			if err != nil {
				t.Fatal(err)
			}
			b.WriteByte(byte(v))
			i += 2
		default:
			t.Fatalf("unknown escape in %q", s)
		}
	}
	return b.String()
}

func readAnswers(t *testing.T) map[string]*rAnswer {
	t.Helper()
	f, err := os.Open("testdata/answers.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]*rAnswer{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		key := cols[0] + "/" + cols[1]
		a := out[key]
		if a == nil {
			a = &rAnswer{}
			out[key] = a
		}
		switch cols[2] {
		case "error":
			a.err = true
		case "records":
			n, _ := strconv.Atoi(cols[3])
			a.records = make([]map[string]string, n)
			for i := range a.records {
				a.records[i] = map[string]string{}
			}
		default:
			i, _ := strconv.Atoi(cols[2])
			a.records[i-1][unescape(t, cols[3])] = unescape(t, cols[4])
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func readAll(data []byte, opts Options) ([]Record, error) {
	return readAllFrom(bytes.NewReader(data), opts)
}

func readAllFrom(src io.Reader, opts Options) ([]Record, error) {
	r := NewReader(src, opts)
	var recs []Record
	for {
		rec, err := r.Next()
		if errors.Is(err, io.EOF) {
			return recs, nil
		}
		if err != nil {
			return recs, err
		}
		recs = append(recs, rec)
	}
}

func asMap(rec Record) map[string]string {
	m := map[string]string{}
	for _, f := range rec.Fields {
		m[f.Name] = f.Value
	}
	return m
}

func caseNames(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("testdata/cases/*.dcf")
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, strings.TrimSuffix(filepath.Base(f), ".dcf"))
	}
	sort.Strings(names)
	return names
}

// TestR_CRAN_004_DCFAsRReadsIt holds the reader to R 4.6.2's read.dcf over every case of testdata/cases, folded as R reads an index and
// with DescriptionKeepWhite as R reads a DESCRIPTION: the same records with the same values, an error where R errs, and a refusal with
// its reason where R reads what a renderer could not say back.
func TestR_CRAN_004_DCFAsRReadsIt(t *testing.T) {
	answers := readAnswers(t)
	modes := map[string]Options{"folded": {}, "kept": {KeepWhite: DescriptionKeepWhite()}}
	for _, name := range caseNames(t) {
		data, err := os.ReadFile("testdata/cases/" + name + ".dcf")
		if err != nil {
			t.Fatal(err)
		}
		for mode, opts := range modes {
			want := answers[name+"/"+mode]
			if want == nil {
				t.Fatalf("%s/%s: no answer of R in testdata/answers.txt; run testdata/make.R", name, mode)
			}
			got, err := readAll(data, opts)
			// The same records whether the input arrives at once or a byte at a time (a CR at the end of a read).
			slow, slowErr := readAllFrom(iotest.OneByteReader(bytes.NewReader(data)), opts)
			if (err == nil) != (slowErr == nil) || len(slow) != len(got) {
				t.Errorf("%s/%s: read at once %v, %v; a byte at a time %v, %v", name, mode, got, err, slow, slowErr)
			}
			switch {
			case quaderRefuses[name] != "":
				if err == nil || !strings.Contains(err.Error(), quaderRefuses[name]) {
					t.Errorf("%s/%s: error %v, want a refusal containing %q (R reads %v)", name, mode, err, quaderRefuses[name], want.records)
				}
				var e *Error
				if !errors.As(err, &e) || e.Line == 0 {
					t.Errorf("%s/%s: error %#v names no line", name, mode, err)
				}
			case want.err:
				if err == nil {
					t.Errorf("%s/%s: R refuses, the reader read %v", name, mode, got)
				}
			default:
				if err != nil {
					t.Errorf("%s/%s: %v; R read %v", name, mode, err, want.records)
					continue
				}
				if len(got) != len(want.records) {
					t.Errorf("%s/%s: %d records, R read %d", name, mode, len(got), len(want.records))
					continue
				}
				for i := range got {
					if g := asMap(got[i]); !equalMaps(g, want.records[i]) {
						t.Errorf("%s/%s record %d:\n got %q\nwant %q", name, mode, i+1, g, want.records[i])
					}
				}
			}
		}
	}
}

func equalMaps(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// TestR_CRAN_004_DescriptionIsOneRecord: Parse takes exactly one record, as tools:::.read_description does, and keeps the fields in
// their order.
func TestR_CRAN_004_DescriptionIsOneRecord(t *testing.T) {
	data, err := os.ReadFile("testdata/cases/authors-at-r.dcf")
	if err != nil {
		t.Fatal(err)
	}
	rec, err := Parse(data, Options{KeepWhite: DescriptionKeepWhite()})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range rec.Fields {
		names = append(names, f.Name)
	}
	if got := strings.Join(names, ","); got != "Package,Version,Authors@R,Config/testthat/edition,Config/Needs/website" {
		t.Errorf("fields %s", got)
	}
	if v, ok := rec.Get("Config/testthat/edition"); !ok || v != "3" {
		t.Errorf("Config/testthat/edition = %q, %v", v, ok)
	}
	if _, ok := rec.Get("package"); ok {
		t.Error("names are compared without case")
	}
	if rec.Value("Missing") != "" {
		t.Error("a missing field has a value")
	}
	for _, c := range []struct{ in, want string }{
		{"testdata/cases/multi-record.dcf", "more than one record"},
		{"testdata/cases/cr-cr-lf.dcf", "more than one record"},
	} {
		data, err := os.ReadFile(c.in)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Parse(data, Options{}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.in, err, c.want)
		}
	}
	for _, in := range []string{"", "\n \n", "# only a comment\n"} {
		if _, err := Parse([]byte(in), Options{}); err == nil || !strings.Contains(err.Error(), "no field") {
			t.Errorf("%q: %v", in, err)
		}
	}
	if _, err := Parse([]byte("Package: a\n\nno colon\n"), Options{}); err == nil || !strings.Contains(err.Error(), "line 3: a line is neither") {
		t.Errorf("a malformed second record: %v", err)
	}
	if _, err := Parse([]byte("\n\nPackage: a\n\n\n"), Options{}); err != nil {
		t.Errorf("blank lines around the record: %v", err)
	}
}

// TestR_CRAN_004_DCFBounds holds the bounds by declared sizes: R-DEB-034's 512 fields and 1 MiB a field, as a first line and through
// continuation lines, per record; a line of 1 MiB; a name of 128 bytes; R-CRAN-004's 1 MiB for a whole DESCRIPTION.
func TestR_CRAN_004_DCFBounds(t *testing.T) {
	fields := func(n int) string {
		var b strings.Builder
		for i := range n {
			b.WriteString("F" + strconv.Itoa(i) + ": v\n")
		}
		return b.String()
	}
	mib := strings.Repeat("x", MaxFieldBytes)
	half := mib[:MaxFieldBytes/2]
	cases := []struct {
		name, in string
		want     string // "" accepted
	}{
		{"512 fields", fields(512), ""},
		{"513 fields", fields(513), "more than 512 fields"},
		{"a field of 1 MiB", "A: " + mib + "\n", ""},
		{"a field of 1 MiB and a byte", "A: " + mib + "x\n", "field is longer than 1 MiB"},
		{"a field of 1 MiB in continuation lines", "A: a\n " + half[:len(half)-3] + "\n " + half + "\n", ""},
		{"a field over 1 MiB in continuation lines", "A: a\n " + half + "\n " + half + "\n", "field is longer than 1 MiB"},
		{"a kept field over 1 MiB", "Description: a\n " + half + "\n .\n " + half + "\n", "field is longer than 1 MiB"},
		{"two fields of 1 MiB", "A: " + mib + "\nB: " + mib + "\n", ""},
		// 300,000 continuation lines of one field: each line costs its own bytes, not a copy of the value before it.
		{"a field of 300,000 lines", "A: a\n" + strings.Repeat(" x\n", 300_000), ""},
		{"a kept field of 300,000 lines", "Description: a\n" + strings.Repeat(" x\n .\n", 150_000) + " x\n", ""},
		{"a line over the bound", "A: " + mib + strings.Repeat("y", 2*MaxNameBytes) + "\n", "line is longer than 1 MiB"},
		{"a name of 128 bytes", strings.Repeat("N", 128) + ": v\n", ""},
		{"a name of 129 bytes", strings.Repeat("N", 129) + ": v\n", "longer than 128 bytes"},
	}
	for _, c := range cases {
		_, err := readAll([]byte(c.in), Options{KeepWhite: DescriptionKeepWhite()})
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	// A DESCRIPTION is 1 MiB in all.
	desc := "Package: a\nDescription: " + mib[:MaxDescriptionBytes-len("Package: a\nDescription: \n")] + "\n"
	if _, err := Parse([]byte(desc), Options{}); err != nil {
		t.Errorf("a DESCRIPTION of 1 MiB: %v", err)
	}
	if _, err := Parse([]byte(desc+"\n"), Options{}); err == nil || !strings.Contains(err.Error(), "file is longer than 1 MiB") {
		t.Errorf("a DESCRIPTION of 1 MiB and a byte: %v", err)
	}
}

// TestR_CRAN_004_DCFRefusals names the field and the line of each refusal.
func TestR_CRAN_004_DCFRefusals(t *testing.T) {
	cases := []struct {
		in, field string
		line      int
		want      string
	}{
		{"Package: a\n  more\n\n  orphan\n", "", 4, "continuation line starts a record"},
		{"Package: a\nno colon here\n", "", 2, "neither a field nor a continuation line"},
		{"Package: a\n:value\n", "", 2, "neither a field nor a continuation line"},
		{"Package: a\nA\tB: v\n", "A\tB", 2, "white space"},
		{"Package: a\nTitle: x\x00y\n", "Title", 2, "U+0000"},
		{"Package: a\nTitle: x\n  y\x7fz\n", "Title", 3, "U+007F"},
		{"Package: a\nTitle: x\n .\n\nPackage: b\n", "Title", 3, "ends with an empty line"},
		{"Package: a\nTitle: x\n .", "Title", 3, "ends with an empty line"},
		{"Package: a\nVersion: 1\nPackage: b\n", "Package", 3, "more than once"},
	}
	for _, c := range cases {
		_, err := readAll([]byte(c.in), Options{})
		var e *Error
		if !errors.As(err, &e) {
			t.Errorf("%q: %v, want an *Error", c.in, err)
			continue
		}
		if e.Field != c.field || e.Line != c.line || !strings.Contains(e.Reason, c.want) {
			t.Errorf("%q: %+v, want field %q line %d %q", c.in, e, c.field, c.line, c.want)
		}
		if !strings.Contains(e.Error(), "line "+strconv.Itoa(c.line)) {
			t.Errorf("%q: message %q names no line", c.in, e.Error())
		}
	}
}

// failingReader returns its data, then an error that is not io.EOF.
type failingReader struct{ data []byte }

func (f *failingReader) Read(p []byte) (int, error) {
	if len(f.data) == 0 {
		return 0, errors.New("the stream broke")
	}
	n := copy(p, f.data)
	f.data = f.data[n:]
	return n, nil
}

// TestR_CRAN_004_DCFStreamError passes an error of the input through, also one that comes with the last bytes.
func TestR_CRAN_004_DCFStreamError(t *testing.T) {
	in := []byte("Package: a\r\nVersion: 1.0\r")
	for name, src := range map[string]io.Reader{
		"after the data": &failingReader{data: in},
		"with the data":  iotest.DataErrReader(&failingReader{data: in}),
	} {
		if _, err := readAllFrom(src, Options{}); err == nil || !strings.Contains(err.Error(), "the stream broke") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
