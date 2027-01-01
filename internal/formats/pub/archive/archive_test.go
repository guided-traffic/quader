package archive

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/pub/pubspec"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// R-PUB-004: the archives `dart pub publish --to-archive` 3.14.4 wrote (testdata/README.md) are read: the pubspec as the JSON
// Dart's YAML reader and jsonEncode write of it, byte for byte; the identity; the digest and size of the bytes; README.md, CHANGELOG.md and
// the license file the client's validator takes.
func TestR_PUB_004_TheClientsArchivesAreRead(t *testing.T) {
	for _, c := range []struct {
		file, name, version, sdk, flutter, license string
	}{
		{"acme_core-1.2.3+4", "acme_core", "1.2.3+4", "^3.9.0", "", "LICENSE"},
		{"acme_plugin-0.3.0-dev.1", "acme_plugin", "0.3.0-dev.1", ">=3.9.0 <4.0.0", ">=3.35.0", "MIT-LICENSE.txt"},
	} {
		data, err := os.ReadFile("testdata/" + c.file + ".tar.gz")
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile("testdata/" + c.file + ".pubspec.json")
		if err != nil {
			t.Fatal(err)
		}
		a, err := Read(context.Background(), bytes.NewReader(data), untrusted.Limits{})
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		p := a.Pubspec
		if string(p.JSON) != string(want) {
			t.Errorf("%s:\n got %s\nwant %s", c.file, p.JSON, want)
		}
		if p.Name != c.name || p.Version != c.version || p.SDK != c.sdk || p.Flutter != c.flutter {
			t.Errorf("%s: %+v", c.file, p)
		}
		if a.SHA256 != sha256.Sum256(data) || a.Size != int64(len(data)) || a.Entries != 6 {
			t.Errorf("%s: %s, %d bytes, %d entries", c.file, a.Checksum(), a.Size, a.Entries)
		}
		if a.Readme == nil || !strings.HasPrefix(string(a.Readme.Text), "# "+c.name) || a.Changelog == nil ||
			!strings.HasPrefix(string(a.Changelog.Text), "## "+c.version) || a.License == nil || a.License.Name != c.license ||
			a.License.Cut || int64(len(a.License.Text)) != a.License.Size {
			t.Errorf("%s: %+v %+v %+v", c.file, a.Readme, a.Changelog, a.License)
		}
	}
}

// entry is one entry of an archive a test writes: a file of body and then size bytes more, zeros or noise, or a directory, a symbolic
// link or a hard link to link.
type entry struct {
	name  string
	body  string
	size  int64
	noise bool
	kind  byte
	link  string
}

const spec = "name: acme\nversion: 1.0.0\n"

func file(name, body string) entry { return entry{name: name, body: body, kind: tar.TypeReg} }
func dir(name string) entry        { return entry{name: name, kind: tar.TypeDir} }
func symlink(name, to string) entry {
	return entry{name: name, kind: tar.TypeSymlink, link: to}
}

// noise is n bytes of lower-case hexadecimal digits of a fixed sequence: text that compresses by about 2:1, far from R-ARCH-028's
// bound of a ratio.
func noise(n int) []byte {
	b, x := make([]byte, n), uint32(2463534242)
	for i := range b {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		b[i] = "0123456789abcdef"[x&0xF]
	}
	return b
}

// write writes a tar.gz of the entries to w at the given gzip level, with extra in the gzip header.
func write(w io.Writer, level int, extra []byte, entries ...entry) error {
	zw, err := gzip.NewWriterLevel(w, level)
	if err != nil {
		return err
	}
	zw.Extra = extra
	tw := tar.NewWriter(zw)
	zeros, hex := make([]byte, 32<<10), noise(32<<10)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.kind, Linkname: e.link, Mode: 0o644, Format: tar.FormatPAX}
		if e.kind == tar.TypeReg {
			h.Size = int64(len(e.body)) + e.size
		}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if _, err := io.WriteString(tw, e.body); err != nil {
			return err
		}
		fill := zeros
		if e.noise {
			fill = hex
		}
		for left := e.size; left > 0; left -= int64(len(fill)) {
			if _, err := tw.Write(fill[:min(left, int64(len(fill)))]); err != nil {
				return err
			}
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return zw.Close()
}

func build(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := write(&b, gzip.BestCompression, nil, entries...); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// stream reads an archive a goroutine writes, so that an archive at a size bound is never held.
func stream(level int, extra []byte, entries ...entry) (Archive, error) {
	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(write(pw, level, extra, entries...)) }()
	defer pr.Close()
	return Read(context.Background(), pr, untrusted.Limits{})
}

func read(t *testing.T, data []byte) (Archive, error) {
	t.Helper()
	if len(data) > 2048 {
		t.Fatalf("an archive of %d bytes", len(data))
	}
	return Read(context.Background(), bytes.NewReader(data), untrusted.Limits{})
}

func code(err error) (string, int, string) {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code, e.Status(), e.Detail
	}
	return "", 0, ""
}

// R-PUB-004: what the client's extraction refuses is refused at the read, so that a stored archive extracts for every client: a path
// used twice, a path outside the package, a link whose target leaves it; and what the client reads as another path on Windows.
func TestR_PUB_004_PathsAndLinksAsTheClientExtracts(t *testing.T) {
	for name, c := range map[string]struct {
		entries []entry
		want    string // "" when the archive is read
	}{
		"the client's layout":       {[]entry{dir("lib"), file("lib/a.dart", "x"), file(PubspecFile, spec)}, ""},
		"the root folder":           {[]entry{dir("./"), file("./pubspec.yaml", spec)}, ""},
		"a path through ..":         {[]entry{file("lib/../pubspec.yaml", spec)}, ""},
		"a link inside":             {[]entry{file(PubspecFile, spec), file("lib/a.dart", "x"), symlink("lib/b.dart", "a.dart")}, ""},
		"a link to a folder above":  {[]entry{file(PubspecFile, spec), dir("lib/src"), symlink("lib/src/up", "../")}, ""},
		"a path twice":              {[]entry{file(PubspecFile, spec), file(PubspecFile, spec)}, `the name "pubspec.yaml" is used by two entries`},
		"a path twice, spelt twice": {[]entry{file(PubspecFile, spec), file("lib/a", "x"), file("lib/./a", "y")}, `"lib/./a" is used by two entries`},
		"a path above":              {[]entry{file(PubspecFile, spec), file("../x", "x")}, `the path "../x" leaves the package`},
		"a path above, deeper":      {[]entry{file(PubspecFile, spec), file("lib/../../x", "x")}, `"lib/../../x" leaves the package`},
		"an absolute path":          {[]entry{file(PubspecFile, spec), file("/etc/passwd", "x")}, `the path "/etc/passwd" is absolute`},
		"a file as the root":        {[]entry{file(PubspecFile, spec), file(".", "x")}, `the entry "." is the package's own folder`},
		"a backslash":               {[]entry{file(PubspecFile, spec), file(`lib\..\..\x`, "x")}, `holds \ or :`},
		"a drive":                   {[]entry{file(PubspecFile, spec), file("C:x", "x")}, `holds \ or :`},
		"a link to /etc":            {[]entry{file(PubspecFile, spec), symlink("lib/etc", "/etc")}, `is a link to the absolute path "/etc"`},
		"a link above":              {[]entry{file(PubspecFile, spec), symlink("lib/x", "../../y")}, `is a link to "../../y", which leaves the archive`},
		"a link below a link":       {[]entry{file(PubspecFile, spec), symlink("alias", "lib"), symlink("alias/b.dart", "a.dart")}, `entry "alias/b.dart" lies below the link "alias"`},
		"a link to the root":        {[]entry{file(PubspecFile, spec), symlink("lib/x", "..")}, `points at the package's own folder`},
		"a hard link":               {[]entry{file(PubspecFile, spec), {name: "lib/x", kind: tar.TypeLink, link: PubspecFile}}, "is a hard link"},
		"a device":                  {[]entry{file(PubspecFile, spec), {name: "lib/x", kind: tar.TypeChar}}, "has an unsupported type"},
		"the pubspec a link":        {[]entry{file("lib/p.yaml", spec), symlink(PubspecFile, "lib/p.yaml")}, "pubspec.yaml is a link"},
		"no pubspec":                {[]entry{file("README.md", "x")}, "it holds no pubspec.yaml at its root"},
		"the pubspec in a folder":   {[]entry{dir("pkg"), file("pkg/pubspec.yaml", spec)}, "it holds no pubspec.yaml at its root"},
		"the pubspec in two cases":  {[]entry{file(PubspecFile, spec), file("Pubspec.yaml", spec)}, `"Pubspec.yaml" is another spelling of pubspec.yaml`},
		"a link in another case":    {[]entry{file(PubspecFile, spec), file("lib/a", "x"), symlink("pubspec.YAML", "lib/a")}, `"pubspec.YAML" is another spelling of pubspec.yaml`},
		"the pubspec a folder":      {[]entry{dir(PubspecFile), file("pubspec.yaml/x", spec)}, "it holds no pubspec.yaml at its root"},
	} {
		_, err := read(t, build(t, c.entries...))
		if c.want == "" {
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if got, status, detail := code(err); got != errs.CodePubInvalidArchive || status != 422 || !strings.Contains(detail, c.want) {
			t.Errorf("%s: %v, want pub_invalid_archive 422 with %q", name, err, c.want)
		}
		if errors.Is(err, ErrPubspec) {
			t.Errorf("%s: refused for its pubspec's content: %v", name, err)
		}
	}
}

// R-PUB-004: an archive read to its end whose pubspec.yaml alone Quader does not take is refused with the cause ErrPubspec, by which a
// remote stores it (R-PUB-016). A rule broken after that pubspec is the refusal, without the cause.
func TestR_PUB_004_OnlyThePubspecIsRefusedByItsCause(t *testing.T) {
	hard := entry{name: "lib/x", kind: tar.TypeLink, link: PubspecFile}
	long := spec // numbered lines: one line repeated would cross the ratio first
	for i := 0; len(long) <= pubspec.MaxBytes; i++ {
		long += fmt.Sprintf("# line %d of a comment that says nothing of the package\n", i)
	}
	refused := func(entries ...entry) error {
		_, err := Read(context.Background(), bytes.NewReader(build(t, entries...)), untrusted.Limits{})
		return err
	}
	for name, c := range map[string]struct {
		pubspec, want string
	}{
		"no name": {"version: 1.0.0\n", "pubspec.yaml names no name"},
		"an alias bomb": {
			spec + "a: &a [x]\nl: [" + strings.Repeat("*a,", 65) + "]\n", `uses the anchor "a" more than 64 times`,
		},
		"past its bound": {long, `entry "pubspec.yaml" is larger than 262144 bytes`},
	} {
		err := refused(file(PubspecFile, c.pubspec), file("lib/a", "x"))
		if got, status, detail := code(err); got != errs.CodePubInvalidArchive || status != 422 || !strings.Contains(detail, c.want) || !errors.Is(err, ErrPubspec) {
			t.Errorf("%s: %v, want pub_invalid_archive 422 with %q and the cause", name, err, c.want)
		}
		err = refused(file(PubspecFile, c.pubspec), hard)
		if got, _, detail := code(err); got != errs.CodePubInvalidArchive || !strings.Contains(detail, "is a hard link") || errors.Is(err, ErrPubspec) {
			t.Errorf("%s, then a hard link: %v, want the hard link's refusal without the cause", name, err)
		}
	}
}

// R-PUB-004: what is not a tar.gz the reader takes is refused, the caller's limits apply, and the end of the context passes through.
func TestR_PUB_004_TheArchiveIsUntrusted(t *testing.T) {
	good := build(t, file(PubspecFile, spec))
	for name, data := range map[string][]byte{
		"not gzip":               []byte("PK\x03\x04 not a tar.gz"),
		"nothing":                nil,
		"data after the archive": append(append([]byte{}, good...), 'x'),
	} {
		if c, status, _ := code(func() error {
			_, err := Read(context.Background(), bytes.NewReader(data), untrusted.Limits{})
			return err
		}()); c != errs.CodePubInvalidArchive || status != 422 {
			t.Errorf("%s: %s %d", name, c, status)
		}
	}
	padded := append(append([]byte{}, good...), make([]byte, 7445)...) // as html_unescape 2.0.0 on pub.dev
	if a, err := Read(context.Background(), bytes.NewReader(padded), untrusted.Limits{}); err != nil || a.SHA256 != sha256.Sum256(padded) || a.Size != int64(len(padded)) {
		t.Errorf("zero padding after the archive: %v, a digest of %d bytes of %d", err, a.Size, len(padded))
	}
	three := build(t, file(PubspecFile, spec), file("a", "x"), file("b", "x"), file("c", "x"))
	if _, err := Read(context.Background(), bytes.NewReader(three), untrusted.Limits{Entries: 3}); !strings.Contains(err.Error(), "more than 3 entries") {
		t.Errorf("four entries within three: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Read(ctx, bytes.NewReader(good), untrusted.Limits{}); !errors.Is(err, context.Canceled) {
		t.Errorf("an ended context: %v", err)
	}
}

// R-PUB-004: pubspec.yaml is read to 256 KiB; a larger one is passed over and refused.
func TestR_PUB_004_ThePubspecIsBounded(t *testing.T) {
	padded := func(n int) entry {
		return file(PubspecFile, spec+"#"+string(noise(n-len(spec)-2))+"\n")
	}
	a, err := stream(gzip.BestSpeed, nil, padded(pubspec.MaxBytes))
	if err != nil || a.Pubspec.Name != "acme" {
		t.Errorf("a pubspec of 256 KiB: %v", err)
	}
	_, err = stream(gzip.BestSpeed, nil, padded(pubspec.MaxBytes+1))
	if c, status, detail := code(err); c != errs.CodePubInvalidArchive || status != 422 ||
		!strings.Contains(detail, `entry "pubspec.yaml" is larger than 262144 bytes`) {
		t.Errorf("a pubspec of 256 KiB and a byte: %v", err)
	}
}

// R-PUB-004: README.md, CHANGELOG.md and the license file are kept at the root, each cut at 512 KiB; LICENSE is the license file
// where the root holds it, else the first name the client's validator takes.
func TestR_PUB_004_TheTextsAreKept(t *testing.T) {
	a, err := stream(gzip.BestSpeed, nil,
		file(PubspecFile, spec), entry{name: ReadmeFile, kind: tar.TypeReg, size: MaxTextBytes, noise: true},
		entry{name: ChangelogFile, kind: tar.TypeReg, body: "#", size: MaxTextBytes, noise: true}, file("COPYING", "c"), file("LICENSE", "l"))
	switch {
	case err != nil:
		t.Fatal(err)
	case a.Readme.Cut || len(a.Readme.Text) != MaxTextBytes || a.Readme.Size != MaxTextBytes:
		t.Errorf("a README of 512 KiB: %v %d", a.Readme.Cut, len(a.Readme.Text))
	case !a.Changelog.Cut || len(a.Changelog.Text) != MaxTextBytes || a.Changelog.Size != MaxTextBytes+1 || a.Changelog.Text[0] != '#':
		t.Errorf("a CHANGELOG of 512 KiB and a byte: %v %d", a.Changelog.Cut, len(a.Changelog.Text))
	case a.License.Name != "LICENSE" || string(a.License.Text) != "l":
		t.Errorf("LICENSE after COPYING: %+v", a.License)
	}
	for _, c := range []struct {
		names []string
		want  string
	}{
		{[]string{"COPYING", "MIT-LICENSE.md"}, "COPYING"},
		{[]string{"license", "doc/LICENSE", "LICENSE.d/x", "UNLICENSE"}, "UNLICENSE"},
		{[]string{"Apache_2-LICENSE"}, ""},
		{[]string{"apache2_LICENSE.txt"}, "apache2_LICENSE.txt"},
		{[]string{"LICENSES"}, ""},
		{[]string{"README", "readme.md", "doc/README.md"}, ""},
	} {
		entries := []entry{file(PubspecFile, spec)}
		for _, n := range c.names {
			entries = append(entries, file(n, n))
		}
		a, err := read(t, build(t, entries...))
		got := ""
		if a.License != nil {
			got = a.License.Name
		}
		if err != nil || got != c.want || a.Readme != nil {
			t.Errorf("%v: %q %v %v, want %q", c.names, got, a.Readme, err, c.want)
		}
	}
}

// zeros is an archive of a pubspec and a file of zeros, stored without compression so that its size is the zeros' and the
// framing's, whatever the gzip header holds.
var zeros = []entry{file(PubspecFile, spec), {name: "lib/zeros", kind: tar.TypeReg, size: MaxArchiveBytes - 16<<10}}

// exactly reads the archive of zeros with a gzip header whose extra field makes it size bytes long, base being its size without one.
func exactly(t *testing.T, base, size int64) (Archive, error) {
	t.Helper()
	extra := size - base - 2 // the field and its length
	if extra <= 0 || extra >= 32<<10 {
		t.Fatalf("an extra field of %d bytes", extra)
	}
	return stream(gzip.NoCompression, make([]byte, extra), zeros...)
}

type counted struct{ n int64 }

func (c *counted) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	return len(p), nil
}

// R-PUB-004: an archive is read to 100 MiB; a larger one is 413 and read no further. Both are streamed, never held.
func TestR_PUB_004_TheArchiveIsBounded(t *testing.T) {
	var base counted
	if err := write(&base, gzip.NoCompression, nil, zeros...); err != nil {
		t.Fatal(err)
	}
	t.Run("100 MiB", func(t *testing.T) {
		t.Parallel()
		a, err := exactly(t, base.n, MaxArchiveBytes)
		if err != nil || a.Size != MaxArchiveBytes {
			t.Errorf("%d bytes: %v", a.Size, err)
		}
	})
	t.Run("100 MiB and a byte", func(t *testing.T) {
		t.Parallel()
		_, err := exactly(t, base.n, MaxArchiveBytes+1)
		if c, status, _ := code(err); c != errs.CodeTooLarge || status != 413 || !errors.Is(err, ErrTooLarge) {
			t.Errorf("%v", err)
		}
	})
}

// R-PUB-004: the files of an archive are bounded by pub.dev's 256 MiB (Q-PUB-50); one that a header declares past it is refused at
// that header, before a byte of it is inflated.
func TestR_PUB_004_TheFilesAreBounded(t *testing.T) {
	_, err := stream(gzip.BestSpeed, nil, file(PubspecFile, spec),
		entry{name: "lib/zeros", kind: tar.TypeReg, size: MaxUnpackedBytes - int64(len(spec)) + 1})
	if c, status, detail := code(err); c != errs.CodePubInvalidArchive || status != 422 ||
		!strings.Contains(detail, "unpacks to more than 268435456 bytes") {
		t.Errorf("files of 256 MiB and a byte: %v", err)
	}
}

// R-PUB-004: the ratio of 100:1 is held over the archive as it is read, not over a file: a file that compresses far better behind other
// content is read, many small files of zeros that cross it together are refused. What is kept in memory keeps the ratio of an entry. The
// allowance of the archive's ratio is lowered to 64 KiB.
func TestR_PUB_004_TheRatioIsTheArchives(t *testing.T) {
	small := []entry{file(PubspecFile, spec)}
	for i := range 40 {
		small = append(small, entry{name: fmt.Sprintf("test/%d.bin", i), kind: tar.TypeReg, size: 127 << 10})
	}
	for name, c := range map[string]struct {
		entries []entry
		want    string // "" when the archive is read
	}{
		"a file of zeros behind other content": {
			[]entry{file(PubspecFile, spec), file("lib/a.dart", string(noise(64<<10))), {name: "test/a.pdf", kind: tar.TypeReg, size: 1 << 20}}, "",
		},
		"many small files of zeros": {small, `the archive unpacks to more than 100 times its packed bytes and 64 KiB at entry "test/`},
		"a README of zeros behind other content": {
			[]entry{file(PubspecFile, spec), file("lib/a.dart", string(noise(64<<10))), {name: ReadmeFile, kind: tar.TypeReg, size: 400 << 10}},
			`entry "README.md" compresses by more than 100:1`,
		},
	} {
		data := build(t, c.entries...)
		if len(data) > 48<<10 {
			t.Errorf("%s: an archive of %d bytes", name, len(data))
		}
		_, err := Read(context.Background(), bytes.NewReader(data), untrusted.Limits{RatioAllowance: 64 << 10})
		if c.want == "" {
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if got, status, detail := code(err); got != errs.CodePubInvalidArchive || status != 422 || !strings.Contains(detail, c.want) {
			t.Errorf("%s: %v, want pub_invalid_archive 422 with %q", name, err, c.want)
		}
	}
}

// R-PUB-004: whatever the bytes, Read answers an archive or pub_invalid_archive, and never panics.
func FuzzR_PUB_004_Read(f *testing.F) {
	for _, name := range []string{"acme_core-1.2.3+4", "acme_plugin-0.3.0-dev.1"} {
		data, err := os.ReadFile("testdata/" + name + ".tar.gz")
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		a, err := Read(context.Background(), bytes.NewReader(data), untrusted.Limits{})
		if err != nil {
			if c, _, _ := code(err); c != errs.CodePubInvalidArchive {
				t.Fatalf("%v", err)
			}
			return
		}
		if a.Pubspec.Name == "" || a.Size != int64(len(data)) {
			t.Fatalf("%+v", a)
		}
	})
}

// R-PUB-004: an archive names its build hooks, in one order whichever the archive has them in; a folder of that name, another file of the
// folder and one deeper are none. Archives of a few hundred bytes.
func TestR_PUB_004_TheBuildHooksAreNamed(t *testing.T) {
	const buildHook, link = "hook/build.dart", "hook/link.dart"
	for name, c := range map[string]struct {
		entries []entry
		want    []string
	}{
		"one":                   {[]entry{file(buildHook, "void main() {}")}, []string{buildHook}},
		"the other":             {[]entry{file(link, "void main() {}")}, []string{link}},
		"both":                  {[]entry{file(link, ""), file(buildHook, "")}, []string{buildHook, link}},
		"a folder of that name": {[]entry{dir(buildHook + "/"), file(buildHook+"/a.dart", "")}, nil},
		"none":                  {[]entry{file("hook/README.md", ""), file("example/hook/build.dart", ""), file("lib/a.dart", "")}, nil},
	} {
		a, err := read(t, build(t, append([]entry{file(PubspecFile, spec)}, c.entries...)...))
		if err != nil || !slices.Equal(a.Hooks, c.want) {
			t.Errorf("%s: %v %v, want %v", name, a.Hooks, err, c.want)
		}
	}
}
