package tarball

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/hex/etf"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
)

// The checksums of jason 1.4.4 as hex.pm's signed registry lists them (../registry/testdata/packages_jason holds both) and mix.lock
// records them: the inner checksum, then the outer one.
const (
	jasonInner = "B9226785A9AA77B6857CA22832CFFA5D5011A667207EB2A0AD56ADB5DB443B8A"
	jasonOuter = "c5eb0cab91f094599f94d55bc63409236a8ec69a21a67814529e8d5f6cc90b3b"
)

// member is one member of a tarball a test builds.
type member struct {
	name string
	data []byte
	typ  byte // tar.TypeReg when zero
}

// file is one entry of a contents.tar.gz a test builds.
type file struct {
	name, link string
	data       []byte
	typ        byte  // tar.TypeReg when zero
	size       int64 // the declared size when it is not len(data); then no data is written
}

func gzipTar(t testing.TB, files ...file) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, f := range files {
		typ := f.typ
		if typ == 0 {
			typ = tar.TypeReg
		}
		h := &tar.Header{Name: f.name, Linkname: f.link, Typeflag: typ, Mode: 0o644, Size: int64(len(f.data))}
		if typ != tar.TypeReg {
			h.Size = 0
		}
		if f.size > 0 {
			h.Size = f.size
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if f.size > 0 { // a header that declares more than follows: the archive ends with it
			if err := zw.Close(); err != nil {
				t.Fatal(err)
			}
			return buf.Bytes()
		}
		if _, err := tw.Write(f.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// longNames is a contents.tar.gz of n empty files whose names are 4,096 bytes each, the longest an entry may have: the fewest
// entries whose names pass a bound of the names together. One entry is written by archive/tar in the GNU form (a long-name record and
// the file's header) and copied n times with its number in the name, at the fastest compression: 23 MB of tar in 0.14 MB.
func longNames(t testing.TB, n int) []byte {
	t.Helper()
	const mark = "qqqqqq"
	var one bytes.Buffer
	tw := tar.NewWriter(&one)
	if err := tw.WriteHeader(&tar.Header{
		Name: mark + strings.Repeat("n", 4096-len(mark)), Typeflag: tar.TypeReg, Mode: 0o644,
		Format: tar.FormatGNU,
	}); err != nil {
		t.Fatal(err)
	}
	if err := tw.Flush(); err != nil {
		t.Fatal(err)
	}
	entry := one.Bytes()
	at := bytes.Index(entry, []byte(mark)) // the long-name record's data, which no header checksum covers
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	for i := range n {
		copy(entry[at:], fmt.Sprintf("%06d", i))
		if _, err := zw.Write(entry); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := zw.Write(make([]byte, 1024)); err != nil { // the end of the archive
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func plainTar(t testing.TB, members ...member) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, m := range members {
		typ := m.typ
		if typ == 0 {
			typ = tar.TypeReg
		}
		h := &tar.Header{Name: m.name, Typeflag: typ, Mode: 0o644}
		if typ == tar.TypeReg {
			h.Size = int64(len(m.data))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(m.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const tinyMetadata = `{<<"name">>,<<"acme_tiny">>}.
{<<"version">>,<<"0.1.0">>}.
{<<"app">>,<<"acme_tiny">>}.
{<<"files">>,[<<"lib/acme_tiny.ex">>,<<"rebar.config">>,<<"mix.exs">>,<<"README.md">>]}.
{<<"requirements">>,[]}.
`

// tarball builds a tarball as hex_core writes one, its CHECKSUM right, in the order of hex_core's writer.
func tarball(t testing.TB, metadata string, contents []byte) []byte {
	t.Helper()
	return plainTar(t, members(metadata, contents)...)
}

func members(metadata string, contents []byte) []member {
	sum := sha256.Sum256(append(append([]byte(FormatVersion), metadata...), contents...))
	return []member{
		{name: MemberVersion, data: []byte(FormatVersion)},
		{name: MemberChecksum, data: []byte(FormatChecksum(sum))},
		{name: MemberMetadata, data: []byte(metadata)},
		{name: MemberContents, data: contents},
	}
}

func tinyContents(t testing.TB) []byte {
	return gzipTar(t, file{name: "lib/acme_tiny.ex", data: []byte("defmodule AcmeTiny do\nend\n")},
		file{name: "mix.exs", data: []byte("defmodule AcmeTiny.MixProject do\nend\n")},
		file{name: "README.md", data: []byte("# acme_tiny\n")})
}

func read(t testing.TB, data []byte, lim Limits) (*Tarball, error) {
	t.Helper()
	return Read(context.Background(), bytes.NewReader(data), lim)
}

func TestR_HEX_005_HexPmsTarballGivesItsMetadataAndChecksums(t *testing.T) {
	data, err := os.ReadFile("testdata/jason-1.4.4.tar")
	if err != nil {
		t.Fatal(err)
	}
	tb, err := read(t, data, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if got := FormatChecksum(tb.InnerChecksum); got != jasonInner {
		t.Errorf("inner checksum %s, mix.lock has %s", got, jasonInner)
	}
	if got := hex.EncodeToString(tb.OuterChecksum[:]); got != jasonOuter {
		t.Errorf("outer checksum %s, mix.lock has %s", got, jasonOuter)
	}
	if tb.Size != 26_112 || len(tb.MetadataConfig) != 854 || tb.Files != 14 {
		t.Errorf("size %d, metadata.config %d bytes, %d files; want 26112, 854, 14", tb.Size, len(tb.MetadataConfig), tb.Files)
	}
	want := Metadata{
		Name: "jason", Version: "1.4.4", App: "jason", Description: "A blazing fast JSON parser and generator in pure Elixir.",
		Elixir: "~> 1.4", Licenses: []string{"Apache-2.0"}, BuildTools: []string{"mix"},
		Links: []Link{{Name: "GitHub", URL: "https://github.com/michalmuskala/jason"}},
		Requirements: []Requirement{{
			Name: "decimal", App: "decimal", Requirement: "~> 1.0 or ~> 2.0", Optional: true, Repository: "hexpm",
		}},
	}
	got := tb.Metadata
	got.Files = nil
	if !reflect.DeepEqual(got, want) {
		t.Errorf("metadata\n got %+v\nwant %+v", got, want)
	}
	if len(tb.Metadata.Files) != 15 || tb.Metadata.Files[0] != "lib" {
		t.Errorf("files %q", tb.Metadata.Files)
	}
	if tb.Readme == nil || tb.Readme.Name != "README.md" || len(tb.Readme.Text) != 5244 || tb.Readme.Truncated ||
		!bytes.HasPrefix(tb.Readme.Text, []byte("# Jason")) {
		t.Errorf("readme %+v", tb.Readme)
	}
	if err := tb.Metadata.Check("jason", "1.4.4"); err != nil {
		t.Errorf("Check: %v", err)
	}
}

func TestR_HEX_005_BothRequirementFormsAreRead(t *testing.T) {
	// The newer form, as hex_core 0.22.0's hex_tarball:create/2 writes it (HEX-2's evidence), next to the legacy form of jason above.
	config, err := os.ReadFile("../erlterm/testdata/cases/hex_core-create.config")
	if err != nil {
		t.Fatal(err)
	}
	tb, err := read(t, tarball(t, string(config), tinyContents(t)), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	want := []Requirement{
		{Name: "decimal", App: "decimal", Requirement: "~> 1.0 or ~> 2.0", Optional: true, Repository: "hexpm"},
		{Name: "jason", App: "jason", Requirement: "~> 1.4", Repository: "hexpm"},
	}
	if !reflect.DeepEqual(tb.Metadata.Requirements, want) {
		t.Errorf("requirements %+v", tb.Metadata.Requirements)
	}
	if extra, ok := tb.Metadata.Extra.(etf.List); !ok || len(extra) != 2 {
		t.Errorf("extra %#v", tb.Metadata.Extra)
	}
	if err := tb.Metadata.Check("acme_hello", "1.0.0"); err != nil {
		t.Errorf("Check: %v", err)
	}

	// The map form of the requirements and links, and build tools guessed from the files at the root.
	md, err := readMetadata([]byte(tinyMetadata+`{<<"links">>,#{<<"Docs">>=><<"https://example.org">>}}.
{<<"extra">>,#{}}.
`), DefaultLimits(), false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(md.BuildTools, []string{"mix", "rebar3"}) || len(md.Requirements) != 0 ||
		!reflect.DeepEqual(md.Links, []Link{{Name: "Docs", URL: "https://example.org"}}) {
		t.Errorf("build tools %q, requirements %+v, links %+v", md.BuildTools, md.Requirements, md.Links)
	}
}

func TestR_HEX_005_MembersAreReadInAnyOrder(t *testing.T) {
	ms := members(tinyMetadata, tinyContents(t))
	inOrder, err := read(t, plainTar(t, ms...), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	reversed, err := read(t, plainTar(t, ms[3], ms[2], ms[1], ms[0]), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if inOrder.InnerChecksum != reversed.InnerChecksum || inOrder.Files != 3 || reversed.Files != 3 {
		t.Errorf("inner checksums %x and %x, files %d and %d", inOrder.InnerChecksum, reversed.InnerChecksum, inOrder.Files,
			reversed.Files)
	}
	// hex_core decodes CHECKSUM in either case.
	lower := members(tinyMetadata, tinyContents(t))
	lower[1].data = bytes.ToLower(lower[1].data)
	if _, err := read(t, plainTar(t, lower...), DefaultLimits()); err != nil {
		t.Errorf("a lower-case CHECKSUM: %v", err)
	}
}

func TestR_HEX_005_ATarballHexDoesNotReadIsRefused(t *testing.T) {
	contents := tinyContents(t)
	with := func(edit func([]member) []member) []byte {
		return plainTar(t, edit(members(tinyMetadata, contents))...)
	}
	withContents := func(files ...file) []byte { return tarball(t, tinyMetadata, gzipTar(t, files...)) }
	readme := file{name: "README.md", data: []byte("x")}
	cases := []struct {
		name string
		data []byte
		want error
	}{
		{"a fifth member", with(func(m []member) []member { return append(m, member{name: "README", data: []byte("x")}) }), ErrTarball},
		{"a member twice", with(func(m []member) []member { return append(m, m[0]) }), ErrTarball},
		{"a member missing", with(func(m []member) []member { return m[:3] }), ErrTarball},
		{"a member that is a directory", with(func(m []member) []member {
			return append(m[:3], member{name: MemberContents, typ: tar.TypeDir})
		}), ErrTarball},
		{"VERSION 2", with(func(m []member) []member { m[0].data = []byte("2"); return m }), ErrTarball},
		{"no tar", []byte("VERSION 3, honestly"), ErrTarball},
		{"a CHECKSUM that does not match", with(func(m []member) []member {
			m[1].data = []byte(strings.Repeat("0", 64))
			return m
		}), ErrChecksum},
		{"a CHECKSUM that is no hexadecimal", with(func(m []member) []member { m[1].data = []byte("xyz"); return m }), ErrChecksum},
		{"contents.tar.gz no gzip", tarball(t, tinyMetadata, []byte("not gzip")), ErrContents},
		{"an entry that leaves the directory", withContents(readme, file{name: "lib/../../x", data: []byte("x")}), ErrContents},
		{"a link that leaves the directory", withContents(readme, file{name: "lib/x", link: "../../x", typ: tar.TypeSymlink}), ErrContents},
		{"a hard link", withContents(readme, file{name: "lib/x", link: "README.md", typ: tar.TypeLink}), ErrContents},
		{"a device", withContents(readme, file{name: "lib/x", typ: tar.TypeChar}), ErrContents},
		{"metadata.config no terms", tarball(t, "name = acme_tiny", contents), ErrMetadata},
		{"metadata.config without a name", tarball(t, `{<<"version">>,<<"0.1.0">>}.`, contents), ErrMetadata},
		{"a name that is no binary", tarball(t, `{<<"name">>,acme}. {<<"version">>,<<"0.1.0">>}.`, contents), ErrMetadata},
		{"requirements in neither form", tarball(t, tinyMetadata[:strings.Index(tinyMetadata, `{<<"req`)]+
			`{<<"requirements">>,[<<"decimal">>]}.`, contents), ErrMetadata},
		{"an optional that is no boolean", tarball(t, tinyMetadata[:strings.Index(tinyMetadata, `{<<"req`)]+
			`{<<"requirements">>,[{<<"decimal">>,[{<<"requirement">>,<<"~> 1.0">>},{<<"optional">>,yes}]}]}.`, contents), ErrMetadata},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := read(t, c.data, DefaultLimits())
			if !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
			if e, ok := errs.As(err); !ok || e.Kind != errs.Unprocessable {
				t.Errorf("got %v, want a refusal (422)", err)
			}
		})
	}

	// hex_erl_tar strips a leading "/" from a name and keeps the entry; so does this reader.
	if _, err := read(t, withContents(file{name: "/lib/x.ex", data: []byte("x")}), DefaultLimits()); err != nil {
		t.Errorf("an entry with a leading slash: %v", err)
	}
}

// listing is a metadata.config with a list of n files as an icon package has them, 46 bytes a file.
func listing(n int) string {
	var b strings.Builder
	b.WriteString(`{<<"name">>,<<"acme_tiny">>}. {<<"version">>,<<"0.1.0">>}. {<<"files">>,[<<"mix.exs">>`)
	for i := range n - 1 {
		fmt.Fprintf(&b, ",\n  <<\"assets/regular/an-icon-of-%06d.svg\">>", i)
	}
	b.WriteString("]}.\n")
	return b.String()
}

// R-HEX-005, Q-HEX-600: a list of files takes metadata.config far past what its other fields may take: 9,000 files are read, as the
// largest list measured has them. What is kept per release, all but that list, has its own bound, and so has the whole.
func TestR_HEX_005_ALongListOfFilesIsRead(t *testing.T) {
	contents := tinyContents(t)
	long := listing(9000)
	if len(long) < 390_000 {
		t.Fatalf("a metadata.config of %d bytes", len(long))
	}
	tb, err := read(t, tarball(t, long, contents), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if md := tb.Metadata; md.Name != "acme_tiny" || len(md.Files) != 9000 || md.Check("acme_tiny", "0.1.0") != nil {
		t.Errorf("%q with %d files, %v", md.Name, len(md.Files), md.Check("acme_tiny", "0.1.0"))
	}
	describe := func(n int) string {
		return tinyMetadata + `{<<"description">>,<<"` + strings.Repeat("x", n) + `">>}.`
	}
	if _, err := read(t, tarball(t, describe(127<<10), contents), DefaultLimits()); err != nil {
		t.Errorf("a description of 127 KiB: %v", err)
	}
	for name, metadata := range map[string]string{
		"a description past 128 KiB": describe(128 << 10), "a list of files past 1 MiB": listing(25_000),
	} {
		_, err := read(t, tarball(t, metadata, contents), DefaultLimits())
		if b, ok := errs.BoundOf(err); !ok || b.Key != errs.BoundHexTarballMemberBytes {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestR_HEX_005_BoundsAreMarked: a tarball past a bound of the reader is 413 with the bound, and its detail is one sentence with its full
// stop, which the answer of a remote's fill goes on after (unreadTarball).
func TestR_HEX_005_BoundsAreMarked(t *testing.T) {
	contents := tinyContents(t)
	small := func(edit func(*Limits)) Limits {
		lim := DefaultLimits()
		edit(&lim)
		return lim
	}
	nested := `{<<"name">>,<<"acme_tiny">>}. {<<"version">>,<<"0.1.0">>}. {<<"extra">>,` + strings.Repeat("[", 33) +
		strings.Repeat("]", 33) + `}.`
	var zeros bytes.Buffer
	zeros.Grow(1 << 20)
	zeros.Write(make([]byte, 1<<20))
	var declaresMore bytes.Buffer // a header that declares 2 MiB, and no data
	if err := tar.NewWriter(&declaresMore).WriteHeader(&tar.Header{Name: MemberContents, Typeflag: tar.TypeReg, Size: 2 << 20}); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		data  []byte
		lim   Limits
		bound errs.BoundKey
	}{
		{
			"a tarball past its bytes", tarball(t, tinyMetadata, contents), small(func(l *Limits) { l.Bytes = 1024 }),
			errs.BoundHexTarballBytes,
		},
		{
			"a VERSION past 32 bytes", plainTar(t, member{name: MemberVersion, data: make([]byte, 33)}), DefaultLimits(),
			errs.BoundHexTarballMemberBytes,
		},
		{
			"a metadata.config past its bound", tarball(t, tinyMetadata, contents), small(func(l *Limits) { l.Metadata.MaxBytes = 64 }),
			errs.BoundHexTarballMemberBytes,
		},
		{
			"a term nested past 32 levels", tarball(t, nested, contents), DefaultLimits(),
			errs.BoundHexMetadataLevels,
		},
		{
			"contents.tar.gz past 128 MiB declared, no data", tarball(t, tinyMetadata, gzipTar(t, file{name: "big", size: 129 << 20})),
			DefaultLimits(), errs.BoundHexContentsBytes,
		},
		{
			"contents.tar.gz past its entries", tarball(t, tinyMetadata, contents), small(func(l *Limits) { l.ContentsEntries = 2 }),
			errs.BoundHexContentsEntries,
		},
		{
			"contents.tar.gz past the ratio", tarball(t, tinyMetadata, gzipTar(t, file{name: "zeros", data: zeros.Bytes()})),
			small(func(l *Limits) { l.RatioAllowance = 64 << 10 }), errs.BoundHexContentsRatio,
		},
		{
			// The names the reader keeps are bound at 16 MiB: 4,097 empty files of 4,096-byte names, which compress past any ratio
			// a package of code has, so the ratio is lifted here.
			"contents.tar.gz past 16 MiB of entry names", tarball(t, tinyMetadata, longNames(t, maxNames/4096+1)),
			small(func(l *Limits) { l.Ratio = 1 << 20 }), errs.BoundHexContentsNameBytes,
		},
		{
			"a metadata.config past what is kept of it", tarball(t, tinyMetadata, contents), small(func(l *Limits) { l.MetadataKept = 16 }),
			errs.BoundHexTarballMemberBytes,
		},
		{
			"members that declare more than the tarball may hold", declaresMore.Bytes(), small(func(l *Limits) { l.Bytes = 1 << 20 }),
			errs.BoundHexTarballDeclaredBytes,
		},
		{
			"a tarball past its time", tarball(t, tinyMetadata, contents), small(func(l *Limits) { l.Deadline = time.Nanosecond }),
			errs.BoundReadSeconds,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := read(t, c.data, c.lim)
			b, ok := errs.BoundOf(err)
			if !ok || b.Key != c.bound || b.Value <= b.Limit && c.bound != errs.BoundReadSeconds {
				t.Fatalf("got %v (bound %+v), want the bound %s", err, b, c.bound)
			}
			e, ok := errs.As(err)
			if !ok || e.Kind != errs.TooLarge {
				t.Fatalf("got %v, want 413", err)
			}
			if !strings.HasSuffix(e.Detail, ".") || strings.HasSuffix(e.Detail, "..") {
				t.Errorf("the detail %q is no sentence with its full stop", e.Detail)
			}
		})
	}
}

func TestR_HEX_005_TheReadmeIsFoundAndCut(t *testing.T) {
	readmeOf := func(lim Limits, files ...file) *Readme {
		t.Helper()
		tb, err := read(t, tarball(t, tinyMetadata, gzipTar(t, files...)), lim)
		if err != nil {
			t.Fatal(err)
		}
		return tb.Readme
	}
	x := []byte("x")
	if r := readmeOf(DefaultLimits(), file{name: "lib/README.md", data: x}, file{name: "readme.txt", data: x},
		file{name: "README", data: x}, file{name: "README.markdown", data: x}, file{name: "Readme.md", data: []byte("# it")},
		file{name: "README.rst", data: x}); r == nil || r.Name != "Readme.md" || string(r.Text) != "# it" {
		t.Errorf("readme %+v, want Readme.md", r)
	}
	if r := readmeOf(DefaultLimits(), file{name: "lib/README.md", data: x}, file{name: "READ_ME", data: x}); r != nil {
		t.Errorf("readme %+v, want none", r)
	}
	// Cut at 7 bytes, inside the "ß" of its 7th and 8th: the text ends before it.
	lim := DefaultLimits()
	lim.ReadmeBytes = 7
	if r := readmeOf(lim, file{name: "README.md", data: []byte("# Grüße and more")}); r == nil || string(r.Text) != "# Grü" ||
		!r.Truncated {
		t.Errorf("readme %+v, want %q cut", r, "# Grü")
	}
}

func TestR_HEX_005_MetadataIsHeldToItsPathAndToHexsRules(t *testing.T) {
	base := Metadata{Name: "acme_tiny", Version: "0.1.0", Requirements: []Requirement{{Name: "decimal", Requirement: "~> 2.0"}}}
	cases := []struct {
		name     string
		edit     func(*Metadata)
		want     error // nil: accepted
		basePath bool  // checked against the path of base, not its own name and version
	}{
		{"as it is", func(*Metadata) {}, nil, false},
		{"a legacy name", func(m *Metadata) { m.Name = "addressBook" }, nil, false},
		{"another name than its path", func(m *Metadata) { m.Name = "acme_other" }, ErrMetadata, true},
		{"another version than its path", func(m *Metadata) { m.Version = "0.1.1" }, ErrMetadata, true},
		{"a version with build metadata", func(m *Metadata) { m.Version = "0.1.0+build" }, hexver.ErrVersion, false},
		{"a name hex.pm never read", func(m *Metadata) { m.Name = "Acme" }, hexver.ErrName, false},
		{"a dependency with no valid name", func(m *Metadata) { m.Requirements[0].Name = "d" }, hexver.ErrName, false},
		{"a requirement Hex does not read", func(m *Metadata) { m.Requirements[0].Requirement = "!= 2.0.0" }, hexver.ErrRequirement, false},
		{"an application of another name", func(m *Metadata) { m.App, m.Requirements[0].App = "TinyApp", "decimal-core" }, nil, false},
		{"an app that is no application's name", func(m *Metadata) { m.App = "acme tiny" }, hexver.ErrApp, false},
		{"a dependency's app that is no application's name", func(m *Metadata) { m.Requirements[0].App = "decimal core" }, hexver.ErrApp, false},
		{"a dependency twice", func(m *Metadata) { m.Requirements = append(m.Requirements, m.Requirements[0]) }, ErrMetadata, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			md := base
			md.Requirements = append([]Requirement(nil), base.Requirements...)
			c.edit(&md)
			name, version := md.Name, md.Version
			if c.basePath {
				name, version = base.Name, base.Version
			}
			err := md.Check(name, version)
			if c.want == nil {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if !errors.Is(err, c.want) || !errors.Is(err, ErrMetadata) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}

// TestR_HEX_017_APublishedTarballWithOlderMetadataIsRead reads what 11 of 85 tarballs of hex.pm held (Q-HEX-73): a metadata.config without
// a name, an optional that is nil, a requirement that is no map. A publish refuses each; a remote reads the rest of the file. A file that
// does not read as terms is refused by both.
func TestR_HEX_017_APublishedTarballWithOlderMetadataIsRead(t *testing.T) {
	published := func(metadata string) (*Tarball, error) {
		return ReadPublished(context.Background(), bytes.NewReader(tarball(t, metadata, tinyContents(t))), DefaultLimits())
	}
	rest := strings.TrimPrefix(tinyMetadata, "{<<\"name\">>,<<\"acme_tiny\">>}.\n")
	named := strings.Replace(tinyMetadata, "{<<\"requirements\">>,[]}.\n", "", 1)
	for name, c := range map[string]struct{ metadata, wantName string }{
		"no name":                  {rest, ""},
		"an optional of nil":       {named + `{<<"requirements">>,[{<<"tiny">>,[{<<"requirement">>,<<"~> 1.0">>},{<<"optional">>,nil}]}]}.`, "acme_tiny"},
		"a requirement of a text":  {named + `{<<"requirements">>,[{<<"tiny">>,<<"~> 1.0">>}]}.`, "acme_tiny"},
		"licenses that are a text": {tinyMetadata + `{<<"licenses">>,<<"MIT">>}.`, "acme_tiny"},
	} {
		if _, err := read(t, tarball(t, c.metadata, tinyContents(t)), DefaultLimits()); !errors.Is(err, ErrMetadata) {
			t.Errorf("%s: a publish: %v", name, err)
		}
		tb, err := published(c.metadata)
		if err != nil || tb.Metadata.Name != c.wantName || tb.Metadata.Version != "0.1.0" || tb.Metadata.App != "acme_tiny" || tb.Readme == nil {
			t.Errorf("%s: a remote: %v, %+v", name, err, tb)
		}
	}
	if _, err := published("{<<\"name\">>"); !errors.Is(err, ErrMetadata) {
		t.Errorf("no terms: %v", err)
	}
}

func FuzzR_HEX_005_Read(f *testing.F) {
	jason, err := os.ReadFile("testdata/jason-1.4.4.tar")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(jason)
	f.Add(tarball(f, tinyMetadata, tinyContents(f)))
	f.Add([]byte{})
	lim := DefaultLimits()
	lim.Bytes, lim.ContentsBytes = 1<<20, 4<<20
	f.Fuzz(func(t *testing.T, data []byte) {
		tb, err := Read(context.Background(), bytes.NewReader(data), lim)
		if err != nil {
			if _, ok := errs.As(err); !ok {
				t.Fatalf("an error that is no errs.Error: %v", err)
			}
			return
		}
		if tb.Size != int64(len(data)) || tb.OuterChecksum != sha256.Sum256(data) {
			t.Fatalf("size %d of %d bytes, outer checksum %x", tb.Size, len(data), tb.OuterChecksum)
		}
		if tb.Metadata.Name == "" || tb.Metadata.Version == "" {
			t.Fatalf("metadata without a name or a version: %+v", tb.Metadata)
		}
	})
}

// TestR_HEX_013_TheDocumentationsBoundsAreMarked: a documentation past its bytes, its unpacked bytes (declared, no data), its entries
// and its ratio is 413 with its own bound; one of two files is read. No data beyond 1 MiB of zeros.
func TestR_HEX_013_TheDocumentationsBoundsAreMarked(t *testing.T) {
	page := file{name: "index.html", data: []byte("<h1>docs</h1>")}
	docs := gzipTar(t, page, file{name: "api.html", data: []byte("<h1>api</h1>")})
	if n, err := CheckDocs(context.Background(), bytes.NewReader(docs), DefaultLimits()); err != nil || n != 2 {
		t.Fatalf("%d files, %v", n, err)
	}
	small := func(edit func(*Limits)) Limits {
		lim := DefaultLimits()
		edit(&lim)
		return lim
	}
	cases := []struct {
		name  string
		data  []byte
		lim   Limits
		bound errs.BoundKey
	}{
		{"past its bytes", docs, small(func(l *Limits) { l.Bytes = 64 }), errs.BoundHexDocsBytes},
		{"past 128 MiB declared", gzipTar(t, file{name: "big", size: 129 << 20}), DefaultLimits(), errs.BoundHexDocsUnpackedBytes},
		{"past its entries", docs, small(func(l *Limits) { l.ContentsEntries = 1 }), errs.BoundHexDocsEntries},
		{"past the ratio", gzipTar(t, file{name: "zeros", data: make([]byte, 1<<20)}), small(func(l *Limits) { l.RatioAllowance = 64 << 10 }), errs.BoundHexDocsRatio},
	}
	for _, c := range cases {
		_, err := CheckDocs(context.Background(), bytes.NewReader(c.data), c.lim)
		if b, ok := errs.BoundOf(err); !ok || b.Key != c.bound || b.Value <= b.Limit {
			t.Errorf("%s: got %v (bound %+v), want the bound %s", c.name, err, b, c.bound)
		}
	}
}
