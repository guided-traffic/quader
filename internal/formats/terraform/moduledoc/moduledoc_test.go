package moduledoc

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// file is one regular file of a crafted archive.
type file struct{ name, body string }

func tarGz(fs ...file) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, f := range fs {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(f.body))}); err != nil {
			panic(err)
		}
		_, _ = tw.Write([]byte(f.body))
	}
	_ = tw.Close()
	_ = zw.Close()
	return buf.Bytes()
}

func zipOf(fs ...file) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range fs {
		w, err := zw.Create(f.name)
		if err != nil {
			panic(err)
		}
		_, _ = w.Write([]byte(f.body))
	}
	_ = zw.Close()
	return buf.Bytes()
}

// bothAt reads what the module at root documents in the same files as a tar.gz and as a zip archive and fails when the two differ.
func bothAt(t *testing.T, root string, fs ...file) Module {
	t.Helper()
	ctx := context.Background()
	fromTar, err := FromTarGz(ctx, bytes.NewReader(tarGz(fs...)), Limits, root)
	if err != nil {
		t.Fatalf("tar.gz: %v", err)
	}
	z := zipOf(fs...)
	fromZip, err := FromZip(ctx, bytes.NewReader(z), int64(len(z)), Limits, root)
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	if !reflect.DeepEqual(fromTar, fromZip) {
		t.Fatalf("the tar.gz gives %+v, the zip %+v", fromTar, fromZip)
	}
	return fromTar
}

// both reads the README of the module at the archive's root.
func both(t *testing.T, fs ...file) rows.Readme {
	t.Helper()
	return bothAt(t, "", fs...).Readme
}

// TestR_TF_022_TheReadmeAtTheModulesRoot: the README of a module is the file at the archive's root, README.md first, then README.markdown
// and README.txt, then README, the case of the name ignored and whatever the order of the entries; a file of the same name below the root
// (a submodule's, an example's) is never taken. The archives that bsdtar and Info-ZIP made (with "./" names and without, the root's README
// after the submodules') give the root's file; an archive without one gives none. Unit, milliseconds, archives of under 2 KB.
func TestR_TF_022_TheReadmeAtTheModulesRoot(t *testing.T) {
	ctx := context.Background()
	// The root's README of module-nested: 410 bytes with a usage block and two tables; its submodule's and its example's come first.
	const nested = "# network\n\nThe network of an AWS account: one VPC with its subnets.\n"
	for _, c := range []struct {
		fixture, file, text string
		size                int
	}{
		{"module.tar.gz", "README.md", "# network", 48},
		{"module.zip", "README.md", "# network", 48},
		{"module-nested.tar.gz", "README.md", nested, 410},
		{"module-nested.zip", "README.md", nested, 410},
		{"module-v2.tar.gz", "", "", 0},
	} {
		b, err := os.ReadFile("../testdata/" + c.fixture)
		if err != nil {
			t.Fatal(err)
		}
		var m Module
		if strings.HasSuffix(c.fixture, ".zip") {
			m, err = FromZip(ctx, bytes.NewReader(b), int64(len(b)), Limits, "")
		} else {
			m, err = FromTarGz(ctx, bytes.NewReader(b), Limits, "")
		}
		got := m.Readme
		if err != nil || got.File != c.file || !strings.HasPrefix(got.Text, c.text) || len(got.Text) != c.size {
			t.Errorf("%s: %+v, %v; want %s of %d bytes starting %q", c.fixture, got, err, c.file, c.size, c.text)
		}
	}

	for _, c := range []struct {
		name  string
		files []file
		want  rows.Readme
	}{
		{
			"README.md outranks the others in any order",
			[]file{{"README", "plain"}, {"README.txt", "text"}, {"Readme.MD", "md"}, {"README.markdown", "markdown"}},
			rows.Readme{File: "Readme.MD", Text: "md"},
		},
		{
			"README.markdown and README.txt rank alike: the first is kept",
			[]file{{"README", "plain"}, {"readme.txt", "text"}, {"README.markdown", "markdown"}},
			rows.Readme{File: "readme.txt", Text: "text"},
		},
		{"README alone", []file{{"main.tf", "x"}, {"README", "plain"}}, rows.Readme{File: "README", Text: "plain"}},
		{
			"a submodule's and an example's README are not the module's",
			[]file{{"main.tf", "x"}, {"modules/vpc/README.md", "vpc"}, {"examples/basic/README.md", "basic"}},
			rows.Readme{},
		},
		{
			"a README.md below the root does not outrank a README at the root",
			[]file{{"docs/README.md", "docs"}, {"README", "plain"}},
			rows.Readme{File: "README", Text: "plain"},
		},
		{"another file is no README", []file{{"README.rst", "rst"}, {"READMEmd", "x"}, {"CHANGELOG.md", "log"}}, rows.Readme{}},
		{"an empty README.md leaves a lower spelling", []file{{"README.md", " \n"}, {"README.txt", "text"}}, rows.Readme{File: "README.txt", Text: "text"}},
		{"no file at all", nil, rows.Readme{}},
	} {
		if got := both(t, c.files...); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestR_TF_022_TheReadmesBound: a README is cut at 64 KiB without splitting a rune, an invalid sequence becomes U+FFFD and the text
// stays within the bound, a NUL ends the text, a byte order mark is dropped, white space alone is none; the bytes past the bound still
// pass the bounded reader, so a README whose ratio crosses the bound refuses the archive. Unit, milliseconds, one README of 64 KiB.
func TestR_TF_022_TheReadmesBound(t *testing.T) {
	long := strings.Repeat("a", rows.MaxReadmeBytes-1) + "é and more"
	got := both(t, file{"README.md", long})
	if len(got.Text) != rows.MaxReadmeBytes-1 || !utf8.ValidString(got.Text) {
		t.Errorf("a README cut inside a rune: %d bytes, valid %v", len(got.Text), utf8.ValidString(got.Text))
	}
	for _, c := range []struct {
		name string
		in   []byte
		cut  bool
		want string
	}{
		{"valid UTF-8 as it is", []byte("# Netz\n\nÜber das Netz.\n"), false, "# Netz\n\nÜber das Netz.\n"},
		{"an invalid byte", []byte("a\xffb"), false, "a�b"},
		{"a NUL ends the text", []byte("text\x00binary"), false, "text"},
		{"a byte order mark", []byte("\xef\xbb\xbf# x"), false, "# x"},
		{"white space alone", []byte(" \n\t\n"), false, ""},
		{"a rune split by the cut", []byte("ab\xc3"), true, "ab"},
	} {
		if got := Text(c.in, c.cut); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if got := Text(bytes.Repeat([]byte{0xff}, rows.MaxReadmeBytes), true); len(got) > rows.MaxReadmeBytes || !utf8.ValidString(got) {
		t.Errorf("replacement characters past the bound: %d bytes", len(got))
	}
	// 4 MiB of one byte compress by far more than the format's ratio: the README is no way past the bound of the pass.
	bomb := tarGz(file{"README.md", strings.Repeat("x", 4<<20)})
	if _, err := FromTarGz(context.Background(), bytes.NewReader(bomb), Limits, ""); !untrusted.IsTooLarge(err) {
		t.Errorf("a README past the ratio: %v, want 413", err)
	}
}

// TestR_TF_022_AnArchiveStoredAsServedIsReadAgain: the reindex reads what a fill stored and a copy carried into a local repository: the PAX
// global header of `git archive` is passed over, and a link inside the archive is read as nothing (Q-TF-122). Unit, microseconds, one
// archive under 1 KiB.
func TestR_TF_022_AnArchiveStoredAsServedIsReadAgain(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, h := range []tar.Header{
		{Name: "pax_global_header", Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{"comment": strings.Repeat("0a", 20)}, Format: tar.FormatPAX},
		{Name: "README.md", Typeflag: tar.TypeSymlink, Linkname: "README.txt"},
		{Name: "README.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 6},
	} {
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = tw.Write([]byte("# net\n"))
	_ = tw.Close()
	_ = zw.Close()
	m, err := FromTarGz(context.Background(), &buf, Limits, "")
	if want := (rows.Readme{File: "README.txt", Text: "# net\n"}); err != nil || m.Readme != want {
		t.Errorf("%+v, %v; want the README %+v", m.Readme, err, want)
	}
}

// TestR_TF_022_TheViewsOfAModule: each submodule (modules/<name>) and example (examples/<name>) of a module is a view with the README of
// its directory, ranked as the root's; the archives that bsdtar and Info-ZIP made give the submodule's and the example's README beside the
// root's. A README below a view's directory, in a directory of another name or of a name outside the grammar is no view's; a view without
// a README is none; at most 64 views are kept, the first the archive names. With a root, a remote's module of a subdirectory, the views
// and the README are those below that root, and the repository's are none (Q-TF-88, Q-TF-89). Unit, milliseconds, archives under 2 KiB
// but the bound's of 65 small files.
func TestR_TF_022_TheViewsOfAModule(t *testing.T) {
	ctx := context.Background()
	want := []rows.ModuleView{
		{Path: "examples/basic", Readme: rows.Readme{File: "README.md", Text: "# basic\n\nThe smallest use of the module.\n"}},
		{Path: "modules/vpc", Readme: rows.Readme{File: "README.md", Text: "# vpc\n\nThe submodule of the VPC.\n"}},
	}
	for _, fixture := range []string{"module-nested.tar.gz", "module-nested.zip"} {
		b, err := os.ReadFile("../testdata/" + fixture)
		if err != nil {
			t.Fatal(err)
		}
		var m Module
		if strings.HasSuffix(fixture, ".zip") {
			m, err = FromZip(ctx, bytes.NewReader(b), int64(len(b)), Limits, "")
		} else {
			m, err = FromTarGz(ctx, bytes.NewReader(b), Limits, "")
		}
		if err != nil || m.Readme.File != "README.md" || !reflect.DeepEqual(withoutInterfaces(m.Views), want) {
			t.Errorf("%s: %+v, %v; want the views %+v", fixture, m, err, want)
		}
	}

	files := []file{
		{"README.md", "root"},
		{"main.tf", "x"},
		{"modules/vpc/README", "plain"},
		{"modules/vpc/readme.md", "vpc"},
		{"modules/vpc/docs/README.md", "below the view"},
		{"modules/dns/main.tf", "no README"},
		{"modules/bad name/README.md", "outside the grammar"},
		{"tests/unit/README.md", "another directory"},
		{"examples/complete/README.txt", "complete"},
		{"infra/network/README.md", "the subdirectory's"},
		{"infra/network/main.tf", "x"},
		{"infra/network/modules/subnet/README.md", "subnet"},
		{"infra/network/examples/one/README", "one"},
	}
	// modules/dns has no README but a .tf file: a view of its interface alone (Q-TF-90).
	if got := bothAt(t, "", files...); got.Readme.Text != "root" || !reflect.DeepEqual(withoutInterfaces(got.Views), []rows.ModuleView{
		{Path: "examples/complete", Readme: rows.Readme{File: "README.txt", Text: "complete"}},
		{Path: "modules/dns"},
		{Path: "modules/vpc", Readme: rows.Readme{File: "readme.md", Text: "vpc"}},
	}) {
		t.Errorf("the archive's root: %+v", got)
	}
	if got := bothAt(t, "infra/network", files...); got.Readme != (rows.Readme{File: "README.md", Text: "the subdirectory's"}) ||
		!reflect.DeepEqual(withoutInterfaces(got.Views), []rows.ModuleView{
			{Path: "examples/one", Readme: rows.Readme{File: "README", Text: "one"}},
			{Path: "modules/subnet", Readme: rows.Readme{File: "README.md", Text: "subnet"}},
		}) {
		t.Errorf("a subdirectory's module: %+v", got)
	}
	if got := bothAt(t, "infra/none", files...); got.Readme != (rows.Readme{}) || got.Views != nil || got.Interface != nil {
		t.Errorf("a root the archive lacks documents nothing: %+v", got)
	}

	many := []file{{"main.tf", "x"}}
	for i := range rows.MaxModuleViews + 1 {
		many = append(many, file{fmt.Sprintf("modules/m%02d/README.md", 64-i), "m"})
	}
	got := bothAt(t, "", many...)
	if len(got.Views) != rows.MaxModuleViews || got.Views[0].Path != "modules/m01" {
		t.Errorf("past the bound: %d views from %s, want 64 from modules/m01 (m00 is the 65th the archive names)", len(got.Views), got.Views[0].Path)
	}
}

// withoutInterfaces are the views without what their .tf files declare, which TestR_TF_022_TheInterfaceOfAModuleAndItsViews checks.
func withoutInterfaces(vs []rows.ModuleView) []rows.ModuleView {
	out := make([]rows.ModuleView, len(vs))
	for i, v := range vs {
		out[i] = rows.ModuleView{Path: v.Path, Readme: v.Readme}
	}
	return out
}

// TestR_TF_022_TheInterfaceOfAModuleAndItsViews: the .tf files directly in the root and in each view are read in the same pass, from a
// tar.gz and a zip alike: the archives bsdtar and Info-ZIP made give the root's input cidr and output vpc_id, the submodule's cidr and
// id, and the example's none; a .tf file below a view is no one's; a file that is no HCL is skipped with its reason; the version's
// total bound skips what comes past it (Q-TF-90). Unit, milliseconds, archives under 2 KiB.
func TestR_TF_022_TheInterfaceOfAModuleAndItsViews(t *testing.T) {
	ctx := context.Background()
	str := func(s string) *string { return &s }
	cidr := rows.Input{Name: "cidr", Type: "string", Nullable: true}
	for _, fixture := range []string{"module-nested.tar.gz", "module-nested.zip"} {
		b, err := os.ReadFile("../testdata/" + fixture)
		if err != nil {
			t.Fatal(err)
		}
		var m Module
		if strings.HasSuffix(fixture, ".zip") {
			m, err = FromZip(ctx, bytes.NewReader(b), int64(len(b)), Limits, "")
		} else {
			m, err = FromTarGz(ctx, bytes.NewReader(b), Limits, "")
		}
		if err != nil || len(m.Views) != 2 {
			t.Fatalf("%s: %+v, %v", fixture, m, err)
		}
		for _, c := range []struct {
			what string
			got  *rows.Interface
			want rows.Interface
		}{
			{"the root", m.Interface, rows.Interface{Inputs: []rows.Input{cidr}, Outputs: []rows.Output{{Name: "vpc_id"}}}},
			{"the example", m.Views[0].Interface, rows.Interface{Inputs: []rows.Input{}, Outputs: []rows.Output{}}},
			{"the submodule", m.Views[1].Interface, rows.Interface{Inputs: []rows.Input{cidr}, Outputs: []rows.Output{{Name: "id"}}}},
		} {
			if c.got == nil || !reflect.DeepEqual(*c.got, c.want) {
				t.Errorf("%s, %s: %+v, want %+v", fixture, c.what, c.got, c.want)
			}
		}
	}

	got := bothAt(t, "",
		file{"main.tf", "variable \"region\" {\n  default = \"eu-central-1\"\n}\n"},
		file{"broken.tf", "variable {"},
		file{"modules/vpc/main.tf", "output \"id\" {\n  value = 1\n}\n"},
		file{"modules/vpc/inner/main.tf", "output \"deep\" {\n  value = 1\n}\n"},
	)
	if got.Interface == nil || len(got.Interface.Inputs) != 1 || *got.Interface.Inputs[0].Default != *str(`"eu-central-1"`) ||
		len(got.Interface.Skipped) != 1 || got.Interface.Skipped[0].File != "broken.tf" {
		t.Errorf("the root: %+v", got.Interface)
	}
	if len(got.Views) != 1 || got.Views[0].Path != "modules/vpc" || len(got.Views[0].Interface.Outputs) != 1 {
		t.Errorf("the views: %+v", got.Views)
	}

	c := NewCollector("")
	c.Limits.TotalBytes = 40
	for _, f := range []file{{"a.tf", "output \"a\" {\n  value = 1\n}\n"}, {"b.tf", "output \"b\" {\n  value = 1\n}\n"}} {
		if !c.Wants(f.name) {
			t.Fatalf("Wants(%s)", f.name)
		}
		if err := c.Take(f.name, func(w io.Writer) error { _, err := io.WriteString(w, f.body); return err }); err != nil {
			t.Fatal(err)
		}
	}
	if i := c.Module().Interface; len(i.Outputs) != 1 || len(i.Skipped) != 1 || !strings.HasPrefix(i.Skipped[0].Reason, "the module's .tf files exceed") {
		t.Errorf("past the version's total: %+v", i)
	}
}
