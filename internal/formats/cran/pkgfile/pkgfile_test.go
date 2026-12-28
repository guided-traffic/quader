package pkgfile

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/md5" //nolint:gosec // R's MD5 file
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// member is one entry of an archive a test builds.
type member struct {
	name, body string
	dir        bool
	link       string // a symbolic link's target
	hard       bool   // link is a hard link's target
	size       int64  // a declared size other than the body's, for a tar header
	format     tar.Format
}

// pkg is a package file a test builds: its DESCRIPTION, its other files, and the sums files R writes over them.
type pkg struct {
	name, desc string
	files      [][2]string // path below the top directory, content
	sha256     bool
	md5        bool
	sig        string
}

// members lays the package out as R does: the top directory, DESCRIPTION, the files, then SHA256, SHA256.sig and MD5 in R's order
// (SHA256 first, MD5 last and over SHA256 and its signature).
func (p pkg) members() []member {
	type file struct{ path, body string }
	files := []file{{"DESCRIPTION", p.desc}}
	for _, f := range p.files {
		files = append(files, file{f[0], f[1]})
	}
	if p.sha256 {
		var b strings.Builder
		for _, f := range files {
			fmt.Fprintf(&b, "%x %d %s\n", sha256.Sum256([]byte(f.body)), len(f.body), f.path)
		}
		files = append(files, file{"SHA256", b.String()})
	}
	if p.sig != "" {
		files = append(files, file{"SHA256.sig", p.sig})
	}
	if p.md5 {
		var b strings.Builder
		for _, f := range files {
			fmt.Fprintf(&b, "%x *%s\n", md5.Sum([]byte(f.body)), f.path) //nolint:gosec // R's MD5 file
		}
		files = append(files, file{"MD5", b.String()})
	}
	ms := []member{{name: p.name + "/", dir: true}}
	for _, f := range files {
		ms = plus(ms, member{name: p.name + "/" + f.path, body: f.body})
	}
	return ms
}

func tarOf(t testing.TB, ms []member) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, m := range ms {
		h := &tar.Header{Name: m.name, Mode: 0o644, ModTime: time.Unix(1766275879, 0), Typeflag: tar.TypeReg, Size: int64(len(m.body)), Format: m.format}
		switch {
		case m.dir:
			h.Typeflag, h.Mode, h.Size = tar.TypeDir, 0o755, 0
		case m.hard:
			h.Typeflag, h.Linkname, h.Size = tar.TypeLink, m.link, 0
		case m.link != "":
			h.Typeflag, h.Linkname, h.Size = tar.TypeSymlink, m.link, 0
		case m.size > 0:
			h.Size = m.size
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		body := []byte(m.body)
		if m.size > 0 {
			body = make([]byte, m.size)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := tw.Write(body); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gzOf(t testing.TB, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if _, err := zw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func xzOf(t testing.TB, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	xw, err := xz.WriterConfig{DictCap: 1 << 16}.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := xw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := xw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zstOf(t testing.TB, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw, err := zstd.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipOf(t testing.TB, ms []member) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, m := range ms {
		h := &zip.FileHeader{Name: m.name, Method: zip.Deflate}
		if m.dir {
			h.Method = zip.Store
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(m.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// build writes the members as the archive a.
func build(t testing.TB, a Archive, ms []member) []byte {
	t.Helper()
	switch a {
	case Zip:
		return zipOf(t, ms)
	case TarXz:
		return xzOf(t, tarOf(t, ms))
	case TarZstd:
		return zstOf(t, tarOf(t, ms))
	}
	return gzOf(t, tarOf(t, ms))
}

func read(a Archive, data []byte) (*Package, error) {
	return Read(context.Background(), bytes.NewReader(data), int64(len(data)), a, untrusted.Limits{})
}

const acmeDesc = "Package: acmehello\nVersion: 1.0-2\nTitle: Says Hello\nDescription: Says hello.\n" +
	"Authors@R: person(\"Ada\", \"Example\", role = c(\"aut\", \"cre\"))\nAuthor: Ada Example [aut, cre]\n" +
	"Maintainer: Ada Example <ada@example.com>\nLicense: MIT\nNeedsCompilation: no\n"

// R-CRAN-004: a source package, a Windows zip, a macOS tgz and R 4.6's .tar.xz and .tar.zst, each built here under 2 KB, are read in a
// stream: the top directory, the DESCRIPTION, Built for a binary, the sums held to the members and the signature kept.
func TestR_CRAN_004_EachKind(t *testing.T) {
	hello := [2]string{"R/hello.R", "hello <- function() \"hello\"\n"}
	cases := []struct {
		name    string
		archive Archive
		pkg     pkg
		built   *Built
	}{
		{"source package", TarGz, pkg{name: "acmehello", desc: acmeDesc, files: [][2]string{hello, {"NAMESPACE", "export(hello)\n"}}, md5: true}, nil},
		{"Windows binary", Zip, pkg{
			name: "acmehello", desc: acmeDesc + "Built: R 4.6.2; x86_64-w64-mingw32; 2026-12-20 10:00:00 UTC; windows\n",
			files: [][2]string{{"R/acmehello", "x"}}, md5: true,
		}, &Built{
			R: "4.6.2", Platform: "x86_64-w64-mingw32", DateText: "2026-12-20 10:00:00 UTC", OSType: "windows",
			Date: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC),
		}},
		{"macOS binary", Tgz, pkg{
			name: "acmehello", desc: acmeDesc + "Built: R 4.6.1; aarch64-apple-darwin20; 2026-11-02 08:15:00 UTC; unix\n",
			files: [][2]string{{"R/acmehello", "x"}, {"libs/acmehello.so", "\x7fELF"}}, sha256: true, md5: true, sig: "-----BEGIN PGP SIGNATURE-----\n",
		}, &Built{
			R: "4.6.1", Platform: "aarch64-apple-darwin20", DateText: "2026-11-02 08:15:00 UTC", OSType: "unix",
			Date: time.Date(2026, 11, 2, 8, 15, 0, 0, time.UTC),
		}},
		{"R 4.6 binary, xz", TarXz, pkg{
			name: "acmehello", desc: acmeDesc + "Built: R 4.6.2; ; 2026-12-20 23:51:19 UTC; unix\n",
			files: [][2]string{{"R/acmehello", "x"}, {"help/AnIndex", ""}}, sha256: true,
		}, &Built{R: "4.6.2", DateText: "2026-12-20 23:51:19 UTC", OSType: "unix", Date: time.Date(2026, 12, 20, 23, 51, 19, 0, time.UTC)}},
		{"R 4.6 binary, Zstandard", TarZstd, pkg{
			name: "acmehello", desc: acmeDesc + "Built: R 4.6.2; ; 2026-12-20 23:51:19 UTC; unix\n", sha256: true,
		}, &Built{R: "4.6.2", DateText: "2026-12-20 23:51:19 UTC", OSType: "unix", Date: time.Date(2026, 12, 20, 23, 51, 19, 0, time.UTC)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data := build(t, c.archive, c.pkg.members())
			if len(data) >= 2048 {
				t.Fatalf("the package file is %d bytes, not under 2 KB", len(data))
			}
			p, err := read(c.archive, data)
			if err != nil {
				t.Fatal(err)
			}
			if p.Name != "acmehello" || p.Version.String() != "1.0-2" || p.Version.Canonical() != "1.0.2" || p.Archive != c.archive {
				t.Errorf("name %q, version %q, archive %v", p.Name, p.Version, p.Archive)
			}
			if got := p.Description.Value("Authors@R"); got != `person("Ada", "Example", role = c("aut", "cre"))` {
				t.Errorf("Authors@R = %q, want it as written", got)
			}
			switch {
			case c.built == nil && p.Built != nil:
				t.Errorf("Built = %+v, want none", *p.Built)
			case c.built != nil && (p.Built == nil || *p.Built != *c.built):
				t.Errorf("Built = %+v, want %+v", p.Built, *c.built)
			}
			if (p.SHA256 != nil) != c.pkg.sha256 || p.MD5 != c.pkg.md5 || string(p.Signature) != c.pkg.sig {
				t.Errorf("SHA256 %t, MD5 %t, signature %q", p.SHA256 != nil, p.MD5, p.Signature)
			}
			if want := len(c.pkg.members()) - 1; p.Files != want {
				t.Errorf("Files = %d, want %d", p.Files, want)
			}
		})
	}
}

// R-CRAN-004 with the files R's own tools made (testdata/make.sh, r-base 4.6.2 by digest, no network): tinydep's source package of
// R CMD build --md5 --sha256, its binary of R CMD INSTALL --build, and the same with R 4.6's custom type, xz-compressed.
func TestR_CRAN_004_FilesOfRsOwnTools(t *testing.T) {
	cases := []struct {
		file   string
		built  bool
		md5    bool
		files  int
		minors string
	}{
		{"tinydep_1.0.0.tar.gz", false, true, 6, ""},
		{"tinydep_1.0.0_R_aarch64-unknown-linux-gnu.tar.gz", true, false, 20, "4.6"},
		{"tinydep_1.0.0_R_linux-trixie-arm64.tar.xz", true, false, 20, "4.6"},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", "real", c.file))
			if err != nil {
				t.Fatal(err)
			}
			a, ok := ArchiveOf(c.file)
			if !ok {
				t.Fatalf("ArchiveOf(%q) found no archive", c.file)
			}
			p, err := read(a, data)
			if err != nil {
				t.Fatal(err)
			}
			d := p.Description
			if p.Name != "tinydep" || p.Version.String() != "1.0.0" || p.Encoding != "UTF-8" || p.SHA256 == nil || p.MD5 != c.md5 || p.Files != c.files {
				t.Errorf("name %q, version %q, encoding %q, SHA256 %t, MD5 %t, files %d", p.Name, p.Version, p.Encoding, p.SHA256 != nil, p.MD5, p.Files)
			}
			for field, want := range map[string]string{
				"Authors@R":               `person("Ada", "Example", email = "ada@example.com", role = c("aut", "cre"))`,
				"Config/testthat/edition": "3",
				"Author":                  "Ada Example [aut, cre]",
				"Maintainer":              "Ada Example <ada@example.com>",
				"Imports":                 "tinyhello (>= 1.0.0)",
				"Description":             "Says hello. It exists to test a repository\n    with a description of two lines.",
			} {
				if got := d.Value(field); got != want {
					t.Errorf("%s = %q, want %q", field, got, want)
				}
			}
			if !c.built {
				if p.Built != nil {
					t.Errorf("a source package has Built %+v", *p.Built)
				}
				return
			}
			b := p.Built
			if b == nil || b.R != "4.6.2" || b.Minor() != c.minors || b.Platform != "" || b.OSType != "unix" || b.Date.IsZero() ||
				b.String() != d.Value("Built") {
				t.Errorf("Built = %+v from %q", b, d.Value("Built"))
			}
		})
	}
}

// R-CRAN-004, Q-CRAN-17, Q-CRAN-47: the DESCRIPTION's Encoding is converted to UTF-8, or the file is refused naming the field.
func TestR_CRAN_004_Encodings(t *testing.T) {
	desc := func(enc, title string) string {
		d := "Package: acmehello\nVersion: 1.0.0\nTitle: " + title + "\nLicense: MIT\n"
		if enc != "" {
			d += "Encoding: " + enc + "\n"
		}
		return d
	}
	ok := []struct{ name, enc, title, want string }{
		{"latin1", "latin1", "Caf\xe9 \x92s Pr\xfcfung", "Café ’s Prüfung"},
		{"latin1 by its ISO name", "ISO-8859-1", "Caf\xe9", "Café"},
		{"latin2", "latin2", "\xa3\xf3d\xbc", "Łódź"},
		{"UTF-8", "UTF-8", "Café ’s", "Café ’s"},
		{"utf8, any case", "utf8", "Café", "Café"},
		{"no Encoding, ASCII", "", "Plain", "Plain"},
		{"no Encoding, UTF-8 bytes", "", "Café", "Café"},
	}
	for _, c := range ok {
		t.Run(c.name, func(t *testing.T) {
			p, err := read(TarGz, build(t, TarGz, pkg{name: "acmehello", desc: desc(c.enc, c.title)}.members()))
			if err != nil {
				t.Fatal(err)
			}
			if got := p.Description.Value("Title"); got != c.want || p.Encoding != c.enc {
				t.Errorf("Title = %q with Encoding %q, want %q", got, p.Encoding, c.want)
			}
		})
	}
	refused := []struct{ name, enc, title, reason string }{
		{"an encoding Quader does not read", "CP1251", "x", `the Encoding "CP1251" is not one Quader reads`},
		{"UTF-8 that is not", "UTF-8", "Caf\xe9", "field Title: the value is not valid UTF-8"},
		{"no Encoding, latin1 bytes", "", "Caf\xe9", "a DESCRIPTION that is not UTF-8 names its Encoding"},
		{"latin1's undefined byte", "latin1", "a\x81b", "field Title: the byte 0x81 is no character in latin1"},
		{"latin2's control character", "latin2", "a\x85b", "field Title: the byte 0x85 is no character in latin2"},
		{"a C1 control character in UTF-8", "UTF-8", "a\u0085b", "control character U+0085"},
	}
	for _, c := range refused {
		t.Run(c.name, func(t *testing.T) {
			_, err := read(TarGz, build(t, TarGz, pkg{name: "acmehello", desc: desc(c.enc, c.title)}.members()))
			wantRefusal(t, err, RuleEncoding, "acmehello/DESCRIPTION", c.reason)
		})
	}
}

func wantRefusal(t *testing.T, err error, rule Rule, member, reason string) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if e.Rule != rule || e.Member != member || !strings.Contains(e.Reason, reason) {
		t.Fatalf("refusal = rule %d, member %q, %q; want rule %d, member %q, %q", e.Rule, e.Member, e.Reason, rule, member, reason)
	}
	if !strings.Contains(e.Error(), e.Reason) || (member != "" && !strings.Contains(e.Error(), strconv.Quote(member))) {
		t.Errorf("Error() = %q does not name the member and the reason", e.Error())
	}
}

// with rewrites the named file of a package's members.
func with(ms []member, name, body string) []member {
	out := append([]member(nil), ms...)
	for i := range out {
		if out[i].name == name {
			out[i].body = body
			return out
		}
	}
	return append(out, member{name: name, body: body})
}

// plus returns ms with more members, never sharing ms's array with another case.
func plus(ms []member, more ...member) []member {
	return append(append([]member(nil), ms...), more...)
}

func without(ms []member, name string) []member {
	var out []member
	for _, m := range ms {
		if m.name != name {
			out = append(out, m)
		}
	}
	return out
}

// R-CRAN-004, R-CRAN-027, Q-CRAN-46: each refusal names its rule and the member, so the upload's sentence can name both.
func TestR_CRAN_004_Refusals(t *testing.T) {
	src := pkg{name: "acmehello", desc: acmeDesc, files: [][2]string{{"R/hello.R", "hello\n"}}, sha256: true, md5: true}
	ms := src.members()
	sha := func(body string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(body))) }
	built := "Built: R 4.6.2; ; 2026-12-20 23:51:19 UTC; unix\n"
	long := "acmehello/R/" + strings.Repeat("n", 120) // too long for a plain header
	cases := []struct {
		name    string
		archive Archive
		members []member
		rule    Rule
		member  string
		reason  string
	}{
		{"a second top directory", TarGz, plus(ms, member{name: "other/x", body: "x"}), RuleLayout, "other/x", "outside the top directory acmehello/"},
		{"a file beside the top directory", TarGz, plus(ms, member{name: "README", body: "x"}), RuleLayout, "README", "outside the top directory"},
		{"the top directory as a file", TarGz, []member{{name: "acmehello", body: "x"}}, RuleLayout, "acmehello", "the top directory is a file"},
		{"a name that is not clean", TarGz, plus(ms, member{name: "acmehello/R/../x", body: "x"}), RuleLayout, "acmehello/R/../x", "not a clean relative path"},
		{"a leading ./", TarGz, []member{{name: "./acmehello/DESCRIPTION", body: acmeDesc}}, RuleLayout, "./acmehello/DESCRIPTION", "not a clean relative path"},
		{"a backslash", Zip, plus(ms, member{name: `acmehello/R\x`, body: "x"}), RuleLayout, `acmehello/R\x`, "backslash"},
		{"no DESCRIPTION", TarGz, without(pkg{name: "acmehello", desc: acmeDesc}.members(), "acmehello/DESCRIPTION"), RuleLayout, "acmehello/DESCRIPTION", "holds no DESCRIPTION"},
		{"DESCRIPTION below another folder only", TarGz, []member{{name: "acmehello/inst/DESCRIPTION", body: acmeDesc}}, RuleLayout, "acmehello/DESCRIPTION", "holds no DESCRIPTION"},
		{"an empty archive", TarGz, nil, RuleLayout, "", "holds no member"},
		{"Package is not the top directory", TarGz, pkg{name: "acme", desc: acmeDesc}.members(), RuleLayout, "acme/DESCRIPTION", "(acmehello) is not the top directory (acme/)"},
		{"no Package", TarGz, pkg{name: "acmehello", desc: "Version: 1.0.0\n"}.members(), RuleDescription, "acmehello/DESCRIPTION", "Package is missing"},
		{"a Package that is no name", TarGz, pkg{name: "acmehello", desc: "Package: 1acme\nVersion: 1.0.0\n"}.members(), RuleDescription, "acmehello/DESCRIPTION", "is not an R package name"},
		{"no Version", TarGz, pkg{name: "acmehello", desc: "Package: acmehello\n"}.members(), RuleDescription, "acmehello/DESCRIPTION", "Version is missing"},
		{"a Version of one part", TarGz, pkg{name: "acmehello", desc: "Package: acmehello\nVersion: 1\n"}.members(), RuleDescription, "acmehello/DESCRIPTION", "not an R version"},
		{"a field repeated", TarGz, pkg{name: "acmehello", desc: acmeDesc + "Title: Again\n"}.members(), RuleDescription, "acmehello/DESCRIPTION", "line 10: field Title: the field appears more than once"},
		{"a DESCRIPTION of two records", TarGz, pkg{name: "acmehello", desc: acmeDesc + "\nPackage: other\n"}.members(), RuleDescription, "acmehello/DESCRIPTION", "more than one record"},
		{"a zip without Built", Zip, ms, RuleBuilt, "acmehello/DESCRIPTION", "a .zip file is a binary package"},
		{"a tgz without Built", Tgz, ms, RuleBuilt, "acmehello/DESCRIPTION", "a .tgz file is a binary package"},
		{"Built of three parts", TarXz, pkg{name: "acmehello", desc: acmeDesc + "Built: R 4.6.2; ; unix\n"}.members(), RuleBuilt, "acmehello/DESCRIPTION", "is not \"R <version>; <platform>; <date>; <OS type>\""},
		{"Built for another OS type", TarXz, pkg{name: "acmehello", desc: acmeDesc + "Built: R 4.6.2; ; 2026-12-20; macos\n"}.members(), RuleBuilt, "acmehello/DESCRIPTION", `OS type "macos"`},
		{"a signature without SHA256", TarGz, pkg{name: "acmehello", desc: acmeDesc, sig: "sig"}.members(), RuleSums, "acmehello/SHA256.sig", "no SHA256 it signs"},
		{"a wrong SHA-256", TarGz, with(ms, "acmehello/R/hello.R", "hellO\n"), RuleSums, "acmehello/R/hello.R", "SHA256 sum is not the one SHA256 names"},
		{"another size in SHA256", TarGz, with(ms, "acmehello/SHA256", sha(acmeDesc)+fmt.Sprintf(" %d DESCRIPTION\n", len(acmeDesc)+1)), RuleSums, "acmehello/DESCRIPTION", fmt.Sprintf("has %d bytes, and SHA256 says %d", len(acmeDesc), len(acmeDesc)+1)},
		{"a member SHA256 names is missing", TarGz, without(ms, "acmehello/R/hello.R"), RuleSums, "acmehello/R/hello.R", "named in SHA256 but the archive does not hold it"},
		{"a file SHA256 does not name", TarGz, plus(ms, member{name: "acmehello/R/extra.R", body: "x"}), RuleSums, "acmehello/R/extra.R", "not named in SHA256"},
		{"a line that is not R's", TarGz, with(ms, "acmehello/SHA256", "abc 1 DESCRIPTION\n"), RuleSums, "acmehello/SHA256", "line 1 of SHA256 is not"},
		{"a path twice", TarGz, with(ms, "acmehello/SHA256", strings.Repeat(sha(acmeDesc)+fmt.Sprintf(" %d DESCRIPTION\n", len(acmeDesc)), 2)), RuleSums, "acmehello/SHA256", "line 2 of SHA256 names DESCRIPTION a second time"},
		{"SHA256 names MD5", TarGz, with(ms, "acmehello/SHA256", sha("")+" 0 MD5\n"), RuleSums, "acmehello/SHA256", "names MD5, which R never sums in SHA256"},
		{"an empty SHA256", TarGz, with(ms, "acmehello/SHA256", ""), RuleSums, "acmehello/SHA256", "SHA256 is empty"},
		{"a wrong MD5", TarGz, with(pkg{name: "acmehello", desc: acmeDesc, files: [][2]string{{"R/hello.R", "hello\n"}}, md5: true}.members(), "acmehello/R/hello.R", "x"), RuleSums, "acmehello/R/hello.R", "MD5 sum is not the one MD5 names"},
		{"a member MD5 names is missing", TarGz, without(pkg{name: "acmehello", desc: acmeDesc, files: [][2]string{{"R/hello.R", "hello\n"}}, md5: true}.members(), "acmehello/R/hello.R"), RuleSums, "acmehello/R/hello.R", "named in MD5 but the archive does not hold it"},
		{"a symbolic link", TarGz, plus(ms, member{name: "acmehello/R/link", link: "hello.R"}), RuleArchive, "", `entry "acmehello/R/link" is a link`},
		{"a hard link", TarGz, plus(ms, member{name: "acmehello/R/link", link: "acmehello/R/hello.R", hard: true}), RuleArchive, "", "is a hard link"},
		{"a name used twice", TarGz, plus(ms, member{name: "acmehello/R/hello.R", body: "hello\n"}), RuleArchive, "", "is used by two entries"},
		{"a PAX header", TarGz, plus(ms, member{name: long, body: "x", format: tar.FormatPAX}), RuleArchive, "", "has a PAX header, and an archive of this format holds none"},
		{"a GNU long name", TarGz, plus(ms, member{name: long, body: "x", format: tar.FormatGNU}), RuleArchive, "", "has a GNU long name, and an archive of this format holds none"},
		{"a DESCRIPTION in two letter cases", TarGz, plus(pkg{name: "acmehello", desc: acmeDesc}.members(), member{name: "acmehello/Description", body: acmeDesc}), RuleArchive, "", `entry "acmehello/Description" is another spelling of */DESCRIPTION`},
		{"a DESCRIPTION in two letter cases, a zip", Zip, plus(pkg{name: "acmehello", desc: acmeDesc + built}.members(), member{name: "acmehello/Description", body: acmeDesc}), RuleArchive, "", `entry "acmehello/Description" is another spelling of */DESCRIPTION`},
		{"a DESCRIPTION above 1 MiB", TarGz, []member{{name: "acmehello/DESCRIPTION", size: 1<<20 + 1}}, RuleBound, "acmehello/DESCRIPTION", "is larger than 1048576 bytes"},
		{"a signature above 64 KiB", TarGz, plus(ms, member{name: "acmehello/SHA256.sig", size: 64<<10 + 1}), RuleBound, "acmehello/SHA256.sig", "is larger than 65536 bytes"},
		{"an R 4.6 binary whose SHA256 fails", TarXz, with(pkg{name: "acmehello", desc: acmeDesc + built, files: [][2]string{{"R/x", "x"}}, sha256: true}.members(), "acmehello/R/x", "y"), RuleSums, "acmehello/R/x", "SHA256 sum is not the one"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := read(c.archive, build(t, c.archive, c.members))
			wantRefusal(t, err, c.rule, c.member, c.reason)
		})
	}
	t.Run("bytes that are no archive", func(t *testing.T) {
		for _, a := range []Archive{TarGz, TarXz, TarBz2, TarZstd, Zip} {
			_, err := read(a, []byte("not an archive at all"))
			var e *Error
			if !errors.As(err, &e) || e.Rule != RuleArchive || !untrusted.IsRefused(err) {
				t.Errorf("%v: err = %v, want a refusal of the archive under the untrusted reader's", a, err)
			}
		}
	})
	t.Run("more members than the pass admits", func(t *testing.T) {
		defer func(m int) { bounds.members = m }(bounds.members)
		bounds.members = 3
		for _, a := range []Archive{TarGz, Zip} {
			_, err := read(a, build(t, a, ms))
			var e *Error
			if !errors.As(err, &e) || e.Rule != RuleBound || !untrusted.IsTooLarge(err) {
				t.Errorf("%v: err = %v, want a bound crossed", a, err)
			}
		}
	})
	t.Run("an archive given as no tar", func(t *testing.T) {
		_, err := ReadTar(context.Background(), bytes.NewReader(nil), Zip, untrusted.Limits{})
		wantRefusal(t, err, RuleArchive, "", ".zip is not a tar archive")
	})
}

// R-CRAN-004: a hidden file is outside R's sums, as dir(recursive = TRUE) lists none: SHA256 need not name it, and may not.
func TestR_CRAN_004_HiddenFilesAreOutsideTheSums(t *testing.T) {
	ms := pkg{name: "acmehello", desc: acmeDesc, sha256: true}.members()
	p, err := read(TarGz, build(t, TarGz, plus(ms, member{name: "acmehello/.Rinstignore", body: "x"}, member{name: "acmehello/.git/HEAD", body: "y"})))
	if err != nil || p.Files != 4 {
		t.Fatalf("Files = %v, err = %v; want a hidden file passed", p, err)
	}
	named := with(ms, "acmehello/SHA256", fmt.Sprintf("%x %d DESCRIPTION\n%x 1 .Rinstignore\n", sha256.Sum256([]byte(acmeDesc)), len(acmeDesc), sha256.Sum256([]byte("x"))))
	_, err = read(TarGz, build(t, TarGz, plus(named, member{name: "acmehello/.Rinstignore", body: "x"})))
	wantRefusal(t, err, RuleSums, "acmehello/.Rinstignore", "named in SHA256 but the archive does not hold it")
}

// R-CRAN-004: the end of the caller's context and a failure of the source are not refusals of the package.
func TestR_CRAN_004_FailuresPassThrough(t *testing.T) {
	data := build(t, TarGz, pkg{name: "acmehello", desc: acmeDesc}.members())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ReadTar(ctx, bytes.NewReader(data), TarGz, untrusted.Limits{}); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled read: err = %v", err)
	}
	broken := errors.New("the store broke off")
	_, err := ReadTar(context.Background(), &failing{data: data[:len(data)/2], err: broken}, TarGz, untrusted.Limits{})
	var e *Error
	if errors.As(err, &e) || err == nil || !strings.Contains(err.Error(), broken.Error()) {
		t.Errorf("a broken source: err = %v, want the source's failure", err)
	}
}

type failing struct {
	data []byte
	err  error
}

func (f *failing) Read(p []byte) (int, error) {
	if len(f.data) == 0 {
		return 0, f.err
	}
	n := copy(p, f.data)
	f.data = f.data[n:]
	return n, nil
}

// R-CRAN-004, Q-CRAN-14: Built read as R writes and reads it.
func TestR_CRAN_004_Built(t *testing.T) {
	ok := []struct {
		in    string
		want  Built
		minor string
	}{
		{
			"R 4.6.2; aarch64-apple-darwin20; 2026-12-20 23:51:19 UTC; unix",
			Built{R: "4.6.2", Platform: "aarch64-apple-darwin20", Date: time.Date(2026, 12, 20, 23, 51, 19, 0, time.UTC), DateText: "2026-12-20 23:51:19 UTC", OSType: "unix"},
			"4.6",
		},
		{
			"R 4.5.0; ; 2025/04/11 12:00; windows",
			Built{R: "4.5.0", Date: time.Date(2025, 4, 11, 12, 0, 0, 0, time.UTC), DateText: "2025/04/11 12:00", OSType: "windows"},
			"4.5",
		},
		{
			"R 4.7; x86_64-pc-linux-gnu; 2027-01-02; unix",
			Built{R: "4.7", Platform: "x86_64-pc-linux-gnu", Date: time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC), DateText: "2027-01-02", OSType: "unix"},
			"4.7",
		},
		{"R 3.6.3; ; Thu Mar  5 10:00:00 2020; unix", Built{R: "3.6.3", DateText: "Thu Mar  5 10:00:00 2020", OSType: "unix"}, "3.6"},
	}
	for _, c := range ok {
		b, err := ParseBuilt(c.in)
		if err != nil || b != c.want || b.Minor() != c.minor || b.String() != c.in {
			t.Errorf("ParseBuilt(%q) = %+v, %v; minor %q", c.in, b, err, b.Minor())
		}
	}
	for in, reason := range map[string]string{
		"R 4.6.2; ; 2026-12-20":                              "is not \"R <version>",
		"R 4.6.2; ; 2026-12-20; unix; more":                  "is not \"R <version>",
		"4.6.2; ; 2026-12-20; unix":                          "not as \"R <x.y.z>\"",
		"R 4; ; 2026-12-20; unix":                            "not as \"R <x.y.z>\"",
		"R 4.6.2.1; ; 2026-12-20; unix":                      "not as \"R <x.y.z>\"",
		"R 4.x; ; 2026-12-20; unix":                          "not as \"R <x.y.z>\"",
		"R 4.6.2; x86 64; 2026-12-20; unix":                  "not a platform triplet",
		"R 4.6.2; ; 2026-12-20; Unix":                        `OS type "Unix"`,
		"R 4.6.2; ; 2026-12-20;\n unix":                      "longer than one line",
		"R 4.6.2; " + strings.Repeat("a", 200) + "; d; unix": "not a platform triplet",
	} {
		_, err := ParseBuilt(in)
		var e *Error
		if !errors.As(err, &e) || e.Rule != RuleBuilt || !strings.Contains(e.Reason, reason) {
			t.Errorf("ParseBuilt(%q) = %v, want %q", in, err, reason)
		}
	}
}

// R-CRAN-004: the archive is named by the file's extension.
func TestR_CRAN_004_ArchiveOf(t *testing.T) {
	for file, want := range map[string]Archive{
		"acmehello_1.0.0.tar.gz": TarGz, "acmehello_1.0.0.tgz": Tgz, "acmehello_1.0.0.zip": Zip,
		"acmehello_1.0.0_R_linux-trixie-arm64.tar.xz": TarXz, "a_1.0.tar.bz2": TarBz2, "a_1.0.tar.zst": TarZstd, "a_1.0.tar.zstd": TarZstd,
	} {
		if a, ok := ArchiveOf(file); !ok || a != want || a.String() == "an unknown archive" {
			t.Errorf("ArchiveOf(%q) = %v, %t", file, a, ok)
		}
		if a, _ := ArchiveOf(file); a.BinaryOnly() != (want != TarGz) {
			t.Errorf("%v.BinaryOnly() = %t", a, a.BinaryOnly())
		}
	}
	for _, file := range []string{"acmehello_1.0.0.tar", ".tar.gz", "acmehello_1.0.0.tar.gz.sig", "a.rds"} {
		if a, ok := ArchiveOf(file); ok {
			t.Errorf("ArchiveOf(%q) = %v, want none", file, a)
		}
	}
}

// R-ARCH-028, R-CRAN-004: no package file makes the reader panic, and every file it reads holds the rules of R-CRAN-004.
func FuzzR_CRAN_004_ReadTar(f *testing.F) {
	f.Add(gzOf(f, tarOf(f, pkg{name: "acmehello", desc: acmeDesc, files: [][2]string{{"R/a.R", "a"}}, sha256: true, md5: true}.members())))
	for _, file := range []string{"tinydep_1.0.0.tar.gz", "tinydep_1.0.0_R_aarch64-unknown-linux-gnu.tar.gz"} {
		if data, err := os.ReadFile(filepath.Join("testdata", "real", file)); err == nil {
			f.Add(data)
		}
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := ReadTar(context.Background(), bytes.NewReader(data), TarGz, untrusted.Limits{})
		if err != nil {
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("err = %v, want a refusal", err)
			}
			return
		}
		if p.Name == "" || p.Description.Value("Package") != p.Name || (p.Signature != nil && p.SHA256 == nil) {
			t.Fatalf("read %+v", p)
		}
	})
}

// R-ARCH-028, R-CRAN-004: no zip makes the reader panic.
func FuzzR_CRAN_004_ReadZip(f *testing.F) {
	f.Add(zipOf(f, pkg{name: "acmehello", desc: acmeDesc + "Built: R 4.6.2; ; 2026-12-20; windows\n", md5: true}.members()))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := ReadZip(context.Background(), bytes.NewReader(data), int64(len(data)), untrusted.Limits{})
		if err != nil {
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("err = %v, want a refusal", err)
			}
			return
		}
		if p.Name == "" || p.Built == nil {
			t.Fatalf("read %+v", p)
		}
	})
}

// R-CRAN-004, R-CUR-034: a sums file of 2 MB of line feeds is refused by the count of its lines, before anything is allocated per line,
// and a remote's download names the bound as Quader's own. At the bound it is read.
// Milliseconds; the 2 MB are made here.
func TestR_CRAN_004_TooManySumsAreCountedBeforeTheyAreTakenApart(t *testing.T) {
	data := bytes.Repeat([]byte("\n"), 2_000_000)
	c := newCollector(TarGz)
	c.top = "acmehello"
	var err error
	used := crafted.Allocated(func() { err = c.holdSHA256(data) })
	wantRefusal(t, err, RuleSums, "acmehello/SHA256", "SHA256 has more lines than the archive may hold members")
	if used > 2*uint64(len(data)) {
		t.Errorf("holdSHA256 allocated %d bytes to refuse %d", used, len(data))
	}

	defer func(m int) { bounds.members = m }(bounds.members)
	bounds.members = 2
	line := func(name string) string { return strings.Repeat("a", 32) + " *" + name + "\n" }
	if ls, err := parseSums([]byte(line("a")+line("b")), md5File, parseMD5Line); err != nil || len(ls) != 2 || ls[1].line != 2 || ls[1].path != "b" {
		t.Errorf("two lines at a bound of two: %+v, %v", ls, err)
	}
	err = c.holdMD5([]byte(line("a") + line("b") + line("c")))
	wantRefusal(t, err, RuleSums, "acmehello/MD5", "MD5 has more lines than the archive may hold members")
	if b, ok := errs.BoundOf(err); !ok || b != (errs.Bound{Key: errs.BoundUpstreamDocumentLines, Limit: 2, Value: 3}) {
		t.Errorf("the bound %+v (%t)", b, ok)
	}
}
