package gemfile

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The gems of testdata were built by gem build of RubyGems 4.0.20 (testdata/README.md); what the tests expect of them is what their
// gemspecs in testdata/make.rb say.

type entry struct {
	name, link string
	body       []byte
	dir        bool
}

// pack writes a plain tar of entries, as gem build does.
func pack(t testing.TB, entries ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o444, Size: int64(len(e.body)), Typeflag: tar.TypeReg}
		switch {
		case e.dir:
			h.Typeflag, h.Size = tar.TypeDir, 0
		case e.link != "":
			h.Typeflag, h.Linkname, h.Size = tar.TypeSymlink, e.link, 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			if _, err := tw.Write(e.body); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func gz(t testing.TB, s string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	if _, err := zw.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// minimal is the smallest specification a gem may hold.
const minimal = `--- !ruby/object:Gem::Specification
name: acme
version: !ruby/object:Gem::Version
  version: '1.0'
`

var data = []byte("not unpacked")

// gem packs a gem of the specification doc and data.
func gem(t testing.TB, doc string) []byte {
	return pack(t, entry{name: Metadata, body: gz(t, doc)}, entry{name: Data, body: data})
}

func read(t testing.TB, b []byte) (Gem, error) {
	t.Helper()
	return Read(context.Background(), bytes.NewReader(b), untrusted.DefaultLimits())
}

func code(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func testdata(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestR_GEMS_004_TheGemsOfTestdataRead(t *testing.T) {
	type want struct {
		full, summary, email, deps, metadata, licenses string
		requiredRuby                                   string
		signatures, certs                              int
	}
	for file, w := range map[string]want{
		"quaderdemo-0.1.0.gem": {
			full: "quaderdemo-0.1.0", summary: "A gem of one line for Quader's tests", email: "[dev@example.com]",
			deps:     "rack runtime ~> 3.0; json runtime >= 2.0, < 3; rake development >= 0",
			metadata: "source_code_uri=https://example.com/quaderdemo/src rubygems_mfa_required=true", licenses: "MIT",
			requiredRuby: ">= 3.2",
		},
		"quaderdemo-0.2.0.rc1-x86_64-linux.gem": {
			full: "quaderdemo-0.2.0.rc1-x86_64-linux", summary: "A platform gem of one line", email: "dev@example.com",
			deps: "quaderdemo-core runtime = 0.2.0.rc1", requiredRuby: ">= 0",
		},
		"quaderdemo-0.3.0.gem": {
			full: "quaderdemo-0.3.0", summary: "A gem whose first author has no address", email: "[nil dev@example.com]", requiredRuby: ">= 0",
		},
		"Acme_Tools-1.0.gem": {
			full: "Acme_Tools-1.0", summary: "Signed, with a dependency on quaderdemo 0.1.0",
			deps:     "quaderdemo runtime = 0.1.0; quaderdemo-core runtime ~> 1.0, != 1.0.3",
			licenses: "MIT Apache-2.0", requiredRuby: ">= 0", signatures: 3, certs: 1,
		},
	} {
		t.Run(file, func(t *testing.T) {
			b := testdata(t, file)
			g, err := read(t, b)
			if err != nil {
				t.Fatal(err)
			}
			s := g.Spec
			sum := sha256.Sum256(b)
			var deps, meta []string
			for _, d := range s.Dependencies {
				deps = append(deps, d.Name+" "+d.Type+" "+d.Requirement.String())
			}
			for _, p := range s.Metadata {
				meta = append(meta, p.Key+"="+p.Value)
			}
			addresses := make([]string, 0, len(s.Email.Values))
			for _, v := range s.Email.Values {
				if v == nil {
					addresses = append(addresses, "nil")
				} else {
					addresses = append(addresses, *v)
				}
			}
			email := strings.Join(addresses, " ")
			if s.Email.List {
				email = "[" + email + "]"
			}
			for _, c := range []struct{ name, got, want string }{
				{"file name", g.FileName(), w.full + ".gem"},
				{"file name", g.FileName(), file},
				{"summary", *s.Summary, w.summary},
				{"email", email, w.email},
				{"dependencies", strings.Join(deps, "; "), w.deps},
				{"metadata", strings.Join(meta, " "), w.metadata},
				{"licenses", strings.Join(s.Licenses, " "), w.licenses},
				{"required_ruby_version", s.RequiredRuby.String(), w.requiredRuby},
				{"required_rubygems_version", s.RequiredRubyGems.String(), ">= 0"},
				{"date", s.Date, "1980-01-02"},
				{"rubygems_version", s.RubyGemsVersion, "4.0.20"},
				{"original_platform", s.OriginalPlatform, s.Platform},
				{"checksum", g.Checksum(), hex.EncodeToString(sum[:])},
			} {
				if c.got != c.want {
					t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
				}
			}
			if g.Size != int64(len(b)) || !g.Checksummed || s.SpecificationVersion != 4 {
				t.Errorf("size %d of %d, checksummed %v, specification_version %d", g.Size, len(b), g.Checksummed, s.SpecificationVersion)
			}
			if len(g.Signatures) != w.signatures || len(s.CertChain) != w.certs {
				t.Errorf("%d signatures and %d certificates, want %d and %d", len(g.Signatures), len(s.CertChain), w.signatures, w.certs)
			}
			if len(g.Entries) != 3 || g.Entries[1].Name != Data || len(g.Entries[1].Digests[SHA512]) != 128 {
				t.Errorf("entries %+v", g.Entries)
			}
		})
	}
}

// An old specification: Psych's aliases for a requirement used twice, Gem::Version::Requirement, a dependency with only
// version_requirements and a symbol tagged !ruby/symbol, a Gem::Platform, a timestamp date and !binary text.
const old = `--- !ruby/object:Gem::Specification
name: oldgem
version: !ruby/object:Gem::Version
  version: 0.9.1
platform: !ruby/object:Gem::Platform
  cpu: x86
  os: mswin32
  version: '60'
summary: !binary |-
  w7xiZXI=
description: 1e3
date: 2009-03-04 00:00:00 +00:00
email:
dependencies:
- !ruby/object:Gem::Dependency
  name: rake
  type: !ruby/symbol runtime
  version_requirements: &1 !ruby/object:Gem::Version::Requirement
    requirements:
    - - ">="
      - !ruby/object:Gem::Version
        version: 0.8.1
    version:
- !ruby/object:Gem::Dependency
  name: hoe
  type: :development
  version_requirements: *1
required_ruby_version: *1
specification_version: 2
`

func TestR_GEMS_004_AnOldSpecificationReads(t *testing.T) {
	g, err := read(t, gem(t, old))
	if err != nil {
		t.Fatal(err)
	}
	s := g.Spec
	got := []string{
		s.Full().String(), *s.Summary, s.Date, s.RequiredRuby.String(), s.Dependencies[0].Requirement.String(),
		s.Dependencies[1].Type, s.Dependencies[0].Type,
	}
	want := []string{"oldgem-0.9.1-x86-mswin32-60", "über", "2009-03-04", ">= 0.8.1", ">= 0.8.1", Development, Runtime}
	if s.Description == nil || *s.Description != "1e3" {
		t.Errorf("description %v, want the text of a plain scalar the module reads as a number", s.Description)
	}
	if strings.Join(got, "|") != strings.Join(want, "|") || !s.Email.IsNil() || g.Checksummed || s.SpecificationVersion != 2 {
		t.Fatalf("got %q, want %q; email %+v, checksummed %v", got, want, s.Email, g.Checksummed)
	}
	for raw, want := range map[string]string{"mswin32": "x86-mswin32", "i686-darwin8": "x86-darwin-8", "universal-java-11": "universal-java-11"} {
		g, err := read(t, gem(t, minimal+"platform: "+raw+"\n"))
		if err != nil || g.Spec.Platform != want || g.Spec.OriginalPlatform != raw {
			t.Errorf("platform %s: %q, %q, %v; want %q", raw, g.Spec.Platform, g.Spec.OriginalPlatform, err, want)
		}
	}
	if g, err := read(t, gem(t, minimal)); err != nil || g.Spec.Platform != "ruby" || g.Spec.Date != "1980-01-02" ||
		g.Spec.SpecificationVersion != -1 || g.Spec.RequiredRubyGems.String() != ">= 0" {
		t.Fatalf("minimal: %+v, %v", g.Spec, err)
	}
}

// The original platform is kept where it is a platform RubyGems maps to the gem's, for the .rz alone; anything else written there is not
// kept, and no gem is refused for it.
func TestR_GEMS_004_TheOriginalPlatformIsKeptWhereItMapsToTheGems(t *testing.T) {
	for _, c := range []struct{ name, doc, platform, original string }{
		{"a platform RubyGems renamed", "platform: i686-linux\n", "x86-linux", "i686-linux"},
		{"a legacy constant", "platform: mswin32\n", "x86-mswin32", "mswin32"},
		{"the member as gem build writes it", "platform: x86-linux\noriginal_platform: i686-linux\n", "x86-linux", "i686-linux"},
		{"another platform's member", "platform: ruby\noriginal_platform: x86_64-linux\n", "ruby", "ruby"},
		{"a member with a slash", "platform: x86-linux\noriginal_platform: x86-/../linux\n", "x86-linux", "x86-linux"},
		{"a member of other bytes", "platform: x86-linux\noriginal_platform: !binary aTY4Ni1saW51eAo=\n", "x86-linux", "x86-linux"},
		{"a member that is no string", "platform: x86-linux\noriginal_platform: [i686-linux]\n", "x86-linux", "x86-linux"},
		{"the platform of any machine as the member", "platform: ruby\noriginal_platform: current\n", "ruby", "ruby"},
		{"a platform written with a slash", "platform: x86-/../linux\n", "x86-linux", "x86-linux"},
		{"a member too long", "platform: x86-linux\noriginal_platform: i686-linux" + strings.Repeat("-", 70) + "\n", "x86-linux", "x86-linux"},
	} {
		g, err := read(t, gem(t, minimal+c.doc))
		if err != nil || g.Spec.Platform != c.platform || g.Spec.OriginalPlatform != c.original {
			t.Errorf("%s: %q, original %q, %v; want %q, %q", c.name, g.Spec.Platform, g.Spec.OriginalPlatform, err, c.platform, c.original)
		}
	}
}

// R-GEMS-004, Q-GEMS-8430: the paths of extensions are kept as written, none as an empty list; a field that is no list of strings is not
// known and refuses no gem. Gems of a few hundred bytes, milliseconds.
func TestR_GEMS_004_TheExtensionsOfASpecificationAreKept(t *testing.T) {
	for _, c := range []struct {
		name, field string
		want        []string
	}{
		{"two paths", "extensions:\n- ext/acme/extconf.rb\n- ext/other/Rakefile\n", []string{"ext/acme/extconf.rb", "ext/other/Rakefile"}},
		{"an empty list", "extensions: []\n", []string{}},
		{"no field", "", []string{}},
		{"nil", "extensions:\n", []string{}},
		{"one string", "extensions: ext/acme/extconf.rb\n", nil},
		{"a mapping", "extensions:\n  ext: acme\n", nil},
		{"a nil among the paths", "extensions:\n- ext/acme/extconf.rb\n-\n", nil},
		{"a list among the paths", "extensions:\n- - ext/acme/extconf.rb\n", nil},
	} {
		g, err := read(t, gem(t, minimal+c.field))
		if err != nil || !reflect.DeepEqual(g.Spec.Extensions, c.want) {
			t.Errorf("%s: %#v, %v, want %#v", c.name, g.Spec.Extensions, err, c.want)
		}
	}
}

func TestR_GEMS_004_AHostileGemIsRefused(t *testing.T) {
	sum := sha256.Sum256(data)
	bomb := minimal + "a: &a [x, x, x, x, x, x, x, x, x]\n"
	for _, l := range "bcdefg" {
		prev := string(l - 1)
		bomb += string(l) + ": &" + string(l) + " [" + strings.Repeat("*"+prev+", ", 8) + "*" + prev + "]\n"
	}
	cases := []struct {
		name string
		gem  func(t *testing.T) []byte
		code string
		says string
	}{
		{
			"a foreign tag", yamlGem(minimal + "summary: !ruby/object:ERB\n  src: system('id')\n"), errs.CodeRubyGemsInvalidGem,
			`the tag "!ruby/object:ERB"`,
		},
		{
			"a hash with ivars", yamlGem(minimal + "metadata: !ruby/hash-with-ivars\n  elements: {}\n"), errs.CodeRubyGemsInvalidGem,
			`the tag "!ruby/hash-with-ivars"`,
		},
		{
			"an anchor used 65 times", yamlGem(minimal + "a: &a x\nb: [" + strings.Repeat("*a, ", 64) + "*a]\n"),
			errs.CodeRubyGemsInvalidGem, `uses the anchor "a" more than 64 times`,
		},
		{"an alias bomb", yamlGem(bomb), errs.CodeRubyGemsInvalidGem, `uses the anchor "a" more than 64 times`},
		{"aliases past the node bound", yamlGem(minimal + "a: &a [" + strings.Repeat("x, ", 2000) + "x]\nb: [" +
			strings.Repeat("*a, ", 59) + "*a]\n"), errs.CodeRubyGemsInvalidGem, "more than 100000 YAML nodes"},
		{
			"a depth of 40", yamlGem(minimal + "summary: " + strings.Repeat("[", 40) + strings.Repeat("]", 40) + "\n"),
			errs.CodeRubyGemsInvalidGem, "nests deeper than 32",
		},
		{
			"more indicators than nodes", yamlGem(minimal + "# " + strings.Repeat(",", MaxNodes+1) + "\n"), errs.CodeRubyGemsInvalidGem,
			"more than 100000 YAML nodes",
		},
		{
			"a scalar of 64 KiB and one", yamlGem(minimal + "summary: " + strings.Repeat("x", MaxScalarBytes+1) + "\n"),
			errs.CodeRubyGemsInvalidGem, "a scalar longer than 65536 bytes",
		},
		{"a merge key", yamlGem(minimal + "a: &a {x: 1}\nmetadata:\n  <<: *a\n"), errs.CodeRubyGemsInvalidGem, "a merge key"},
		{"a key given twice", yamlGem(minimal + "name: other\n"), errs.CodeRubyGemsInvalidGem, `names "name" twice`},
		{"a key that is no string", yamlGem(minimal + "metadata: {1: x}\n"), errs.CodeRubyGemsInvalidGem, "a key that is not a string"},
		{"no specification", yamlGem("--- {name: acme}\n"), errs.CodeRubyGemsInvalidGem, "is not a Gem::Specification"},
		{"no version", yamlGem("--- !ruby/object:Gem::Specification\nname: acme\n"), errs.CodeRubyGemsInvalidGem, "names no version"},
		{"not YAML", yamlGem("--- [\n"), errs.CodeRubyGemsInvalidGem, "is not YAML"},
		{
			"a dependency of another type", yamlGem(minimal + depOf("type: :optional")), errs.CodeRubyGemsInvalidGem,
			"neither :runtime nor :development",
		},
		{"a quoted type", yamlGem(minimal + depOf(`type: ":runtime"`)), errs.CodeRubyGemsInvalidGem, "neither :runtime nor :development"},
		{"a metadata value that is no string", yamlGem(minimal + "metadata: {a: [1]}\n"), errs.CodeRubyGemsInvalidGem, "is not a string"},
		{
			"too many metadata", yamlGem(minimal + "metadata: {" + manyPairs(MaxMetadataPairs+1) + "}\n"),
			errs.CodeRubyGemsInvalidGem, "more than 64 entries",
		},
		{"a bad date", yamlGem(minimal + "date: yesterday\n"), errs.CodeRubyGemsInvalidGem, "the date is not a date"},
		{"a day the calendar lacks", yamlGem(minimal + "date: 2026-02-31\n"), errs.CodeRubyGemsInvalidGem, "the date is not a date"},
		{"a date before 1900", yamlGem(minimal + "date: 1899-12-31 00:00:00 Z\n"), errs.CodeRubyGemsInvalidGem, "the date is not a date"},
		{"an invalid name", yamlGem(strings.Replace(minimal, "acme", "-acme", 1)), errs.CodeRubyGemsInvalidName, ""},
		{"an invalid version", yamlGem(strings.Replace(minimal, "'1.0'", "'1.0 beta'", 1)), errs.CodeRubyGemsInvalidVersion, ""},
		{"an invalid platform", yamlGem(minimal + "platform: x8ä-linux\n"), errs.CodeRubyGemsInvalidPlatform, ""},
		{"the platform current", yamlGem(minimal + "platform: current\n"), errs.CodeRubyGemsInvalidGem, `"current"`},
		{"an invalid operator", yamlGem(minimal + depOf("type: :runtime", "=~")), errs.CodeRubyGemsInvalidRequirement, ""},
		{"metadata.gz of 4 MiB and more unpacked", func(t *testing.T) []byte {
			return pack(t, entry{name: Metadata, body: gz(t, strings.Repeat(" ", 5<<20))}, entry{name: Data, body: data})
		}, errs.CodeRubyGemsInvalidGem, "metadata.gz unpacks to more than 4194304 bytes"},
		{"metadata.gz of more than 1 MiB", func(t *testing.T) []byte {
			// The header alone: the reader refuses the declared size before it reads a byte.
			var b bytes.Buffer
			tw := tar.NewWriter(&b)
			if err := tw.WriteHeader(&tar.Header{Name: Metadata, Mode: 0o444, Size: MaxMetadataBytes + 1}); err != nil {
				t.Fatal(err)
			}
			if err := tw.Flush(); err != nil && !strings.Contains(err.Error(), "missed writing") {
				t.Fatal(err)
			}
			return b.Bytes()
		}, errs.CodeRubyGemsInvalidGem, "larger than 1048576 bytes"},
		{"a link", tarGem(entry{name: Metadata, link: "data.tar.gz"}), errs.CodeRubyGemsInvalidGem, "is a link"},
		{"a PAX header", paxGem, errs.CodeRubyGemsInvalidGem, noExtension},
		{"a directory", tarGem(entry{name: "lib", dir: true}), errs.CodeRubyGemsInvalidGem, "not a file at the root of the tar"},
		{
			"a path", tarGem(entry{name: "x/metadata.gz", body: []byte("x")}), errs.CodeRubyGemsInvalidGem,
			"not a file at the root of the tar",
		},
		{"another entry", tarGem(entry{name: "evil.rb", body: []byte("x")}), errs.CodeRubyGemsInvalidGem, `"evil.rb" is none of`},
		{
			"a signature of nothing", tarGem(entry{name: Checksums + ".sig", body: []byte("x")}), errs.CodeRubyGemsInvalidGem,
			"holds checksums.yaml.gz.sig but no checksums.yaml.gz",
		},
		{"metadata.gz twice", func(t *testing.T) []byte {
			return pack(t, entry{name: Metadata, body: gz(t, minimal)}, entry{name: Metadata, body: gz(t, minimal)},
				entry{name: Data, body: data})
		}, errs.CodeRubyGemsInvalidGem, "used by two entries"},
		{
			"no data.tar.gz", func(t *testing.T) []byte { return pack(t, entry{name: Metadata, body: gz(t, minimal)}) },
			errs.CodeRubyGemsInvalidGem, "holds no data.tar.gz",
		},
		{
			"no metadata.gz", func(t *testing.T) []byte { return pack(t, entry{name: Data, body: data}) }, errs.CodeRubyGemsInvalidGem,
			"holds no metadata.gz",
		},
		{
			"a wrong SHA256", sumGem("SHA256:\n  data.tar.gz: " + strings.Repeat("0", 64) + "\n"), errs.CodeRubyGemsInvalidGem,
			"the SHA256 of data.tar.gz is not the one checksums.yaml.gz names",
		},
		{"another algorithm", sumGem("MD5:\n  data.tar.gz: x\n"), errs.CodeRubyGemsInvalidGem, `the algorithm "MD5"`},
		{
			"a digest of an entry it lacks", sumGem("SHA256:\n  metadata: " + hex.EncodeToString(sum[:]) + "\n"),
			errs.CodeRubyGemsInvalidGem, `names "metadata", which the gem does not hold`,
		},
		{"metadata.gz that is no gzip", func(t *testing.T) []byte {
			return pack(t, entry{name: Metadata, body: []byte(minimal)}, entry{name: Data, body: data})
		}, errs.CodeRubyGemsInvalidGem, "metadata.gz is not gzip"},
		{"no tar", func(*testing.T) []byte { return []byte("not a gem") }, errs.CodeRubyGemsInvalidGem, "not a valid tar archive"},
		{
			"data after the tar", func(t *testing.T) []byte { return append(gem(t, minimal), 'x') }, errs.CodeRubyGemsInvalidGem,
			"data after its end",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := read(t, c.gem(t))
			if code(err) != c.code || !strings.Contains(errString(err), c.says) {
				t.Fatalf("got %v, want %s saying %q", err, c.code, c.says)
			}
		})
	}
	t.Run("a PAX header, where the signatures are read", func(t *testing.T) {
		_, err := ReadSignatures(context.Background(), bytes.NewReader(paxGem(t)), untrusted.Limits{})
		if code(err) != errs.CodeRubyGemsInvalidGem || !strings.Contains(errString(err), noExtension) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("a right SHA256 and SHA512", func(t *testing.T) {
		d := newDigests()
		d.write(data)
		h := d.hex()
		if _, err := read(t, sumGem("SHA256:\n  data.tar.gz: "+strings.ToUpper(h[SHA256])+"\nSHA512:\n  data.tar.gz: "+h[SHA512]+"\n")(t)); err != nil {
			t.Fatal(err)
		}
	})
}

const noExtension = `entry "metadata.gz" has a PAX header, and an archive of this format holds none`

// paxGem is the start of a gem whose first entry has a PAX header that renames nothing.
func paxGem(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := tar.NewWriter(&b).WriteHeader(&tar.Header{Name: Metadata, Mode: 0o444, PAXRecords: map[string]string{"comment": "x"}}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func yamlGem(doc string) func(*testing.T) []byte {
	return func(t *testing.T) []byte { return gem(t, doc) }
}

func tarGem(e entry) func(*testing.T) []byte {
	return func(t *testing.T) []byte {
		return pack(t, entry{name: Metadata, body: gz(t, minimal)}, entry{name: Data, body: data}, e)
	}
}

func sumGem(doc string) func(*testing.T) []byte {
	return func(t *testing.T) []byte {
		return pack(t, entry{name: Metadata, body: gz(t, minimal)}, entry{name: Data, body: data},
			entry{name: Checksums, body: gz(t, doc)})
	}
}

func depOf(typ string, op ...string) string {
	o := ">="
	if len(op) > 0 {
		o = op[0]
	}
	return "dependencies:\n- !ruby/object:Gem::Dependency\n  name: rake\n  " + typ + "\n  requirement: !ruby/object:Gem::Requirement\n" +
		"    requirements:\n    - - \"" + o + "\"\n      - !ruby/object:Gem::Version\n        version: '1'\n"
}

func manyPairs(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString("k")
		b.WriteString(strings.Repeat("x", i))
		b.WriteString(": v, ")
	}
	return strings.TrimSuffix(b.String(), ", ")
}

func FuzzR_GEMS_004_Read(f *testing.F) {
	for _, name := range []string{"quaderdemo-0.1.0.gem", "Acme_Tools-1.0.gem"} {
		f.Add(testdata(f, name))
	}
	f.Add(gem(f, old))
	f.Add(gem(f, minimal))
	f.Fuzz(func(t *testing.T, b []byte) {
		if _, err := read(t, b); err != nil && code(err) == "" {
			t.Fatalf("an error without a code: %v", err)
		}
	})
}

func FuzzR_GEMS_004_ParseSpec(f *testing.F) {
	f.Add(minimal)
	f.Add(old)
	f.Add(minimal + depOf("type: :runtime"))
	f.Add(minimal + "a: &a [x]\nb: [*a, *a]\n")
	f.Fuzz(func(t *testing.T, doc string) {
		if _, err := parseSpec(context.Background(), []byte(doc)); err != nil && code(err) == "" {
			t.Fatalf("an error without a code: %v", err)
		}
	})
}
