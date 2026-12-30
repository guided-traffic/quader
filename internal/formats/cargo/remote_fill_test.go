package cargo

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// spooled is a fetched file as the fill hook sees it.
type spooled struct{ b []byte }

func (s spooled) Digests() formats.Digests       { return formats.Digests{} }
func (s spooled) Size() int64                    { return int64(len(s.b)) }
func (s spooled) Open() (io.ReadCloser, error)   { return io.NopCloser(bytes.NewReader(s.b)), nil }
func (s spooled) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(s.b), nil }

// filledRow fills a remote with the .crate b of the crate at version v, whose index line is line, and returns the row and the .crate's
// properties.
func filledRow(t *testing.T, crate, v string, b, line []byte) (rows.Version, map[string]string) {
	t.Helper()
	o := hostOptions()
	o.Class, o.RemoteURL = formats.Remote, kitUpstream
	h, p := formattest.NewHost(New(), o), formats.Path{Path: names.CratePath(crate, v)}
	tw := h.FormatData(ID).(*twin)
	tw.storeIndex(h.Ref().ID, names.IndexPath(crate), line)
	ins, err := New().Remote().(formats.FillInspector).InspectFill(t.Context(), formats.RemoteContext{Repo: h.Repo(), Data: tw}, p, spooled{b})
	if err != nil {
		t.Fatalf("the hook refuses the .crate: %v", err)
	}
	ref, err := h.Fill(t.Context(), p, mediaCrate, b, ins)
	if err != nil {
		t.Fatal(err)
	}
	if len(tw.versions) != 1 {
		t.Fatalf("%d version rows, want one", len(tw.versions))
	}
	return tw.versions[0], h.ItemProperties(ref.Item.ID)
}

// TestR_CARGO_015_AFillReadsTheCratesCargoTomlAndItsReadme: a fetched .crate gives its version the description, the license, the links and
// the README its Cargo.toml and its files hold, and what of it runs at a build, while the rust-version and the links stay the index line's; a value of another type is left
// out alone; a .crate a publish would refuse is stored with its line's facts and marked with the refusal's code. In process, .crates of
// about 500 bytes, milliseconds.
func TestR_CARGO_015_AFillReadsTheCratesCargoTomlAndItsReadme(t *testing.T) {
	const name, v = "kit-core", "1.2.0"
	b := cargotest.Crate(cargotest.Spec{
		Name: name, Version: v, Links: "kit", RustVersion: "1.70", Description: "The kit.", Readme: "# Kit\n",
		Package: []string{
			`license = "MIT OR Apache-2.0"`, `license-file = "LICENSE"`, `keywords = ["parts", "kit"]`, `categories = ["finance"]`,
			`authors = ["Ada <ada@example.test>"]`, `homepage = "https://kit.test"`, `documentation = 7`,
			`repository = "https://code.example.test/kit"`,
		},
		Files: map[string]string{"build.rs": "fn main() {}\n"}, ProcMacro: true,
	})
	row, props := filledRow(t, name, v, b, cargotest.Line(name, v, b, false)) // a line of an old crate names no links and no rust_version
	var got rows.Facts
	if err := json.Unmarshal(row.Facts, &got); err != nil {
		t.Fatal(err)
	}
	want := rows.Facts{
		Name: name, Version: v, Description: "The kit.", License: "MIT OR Apache-2.0", LicenseFile: "LICENSE", Keywords: []string{"parts", "kit"},
		Categories: []string{"finance"}, Authors: []string{"Ada <ada@example.test>"}, Homepage: "https://kit.test",
		Repository: "https://code.example.test/kit", ReadmeFile: "README.md", BuildScripts: []string{"build.rs"}, ProcMacro: true,
	}
	if !reflect.DeepEqual(got, want) || string(row.Readme.Text) != "# Kit\n" || row.Readme.Cut {
		t.Errorf("the row's facts are\n%+v\nwant\n%+v\nREADME %q", got, want, row.Readme.Text)
	}
	if props[propUnread] != "" {
		t.Errorf("the .crate is marked %s", props[propUnread])
	}

	for _, c := range []struct {
		name string
		b    []byte
		code string
	}{
		{"no archive", []byte("not a .crate"), errs.CodeCargoInvalidCrate},
		{"another version's", cargotest.Crate(cargotest.Spec{Name: name, Version: v, Description: "x", Manifest: "[package]\nname = \"kit-core\"\nversion = \"9.9.9\"\n"}), errs.CodeCargoManifestMismatch},
	} {
		t.Run(c.name, func(t *testing.T) {
			row, props := filledRow(t, name, v, c.b, cargotest.Line(name, v, c.b, false))
			if string(row.Facts) != `{"name":"kit-core","version":"1.2.0","unread":true}` || len(row.Readme.Text) != 0 || props[propUnread] != c.code {
				t.Errorf("facts %s, README %q, mark %q, want the line's facts and the mark %s", row.Facts, row.Readme.Text, props[propUnread], c.code)
			}
		})
	}
}

// TestR_CARGO_023_ACratesReadmeIsTheFileItsManifestNames: the README is the file package.readme names, wherever it stands in the .crate,
// Cargo's own names where the manifest names none, and none where it says false or names a file outside the package; one longer than
// 64 KiB is cut on a character's boundary, and text that is no UTF-8 is kept readable. In process, milliseconds.
func TestR_CARGO_023_ACratesReadmeIsTheFileItsManifestNames(t *testing.T) {
	const name, v = "kit-core", "1.2.0"
	long := strings.Repeat("a", maxReadme-1) + "€uro"
	for _, c := range []struct {
		name, readme string // the manifest's line, "" for none
		files        map[string]string
		file, text   string
		cut          bool
	}{
		{name: "the named file", readme: `readme = "./docs/CRATE.md"`, files: map[string]string{"docs/CRATE.md": "crate", "README.md": "no"}, file: "docs/CRATE.md", text: "crate"},
		{name: "none named", files: map[string]string{"README": "third", "README.txt": "second"}, file: "README.txt", text: "second"},
		{name: "true", readme: "readme = true", files: map[string]string{"README.md": "md"}, file: "README.md", text: "md"},
		{name: "false", readme: "readme = false", files: map[string]string{"README.md": "md"}},
		{name: "outside the package", readme: `readme = "../README.md"`, files: map[string]string{"README.md": "md"}},
		{name: "a file that is not there", readme: `readme = "GUIDE.md"`, files: map[string]string{"README.md": "md"}},
		{name: "cut", files: map[string]string{"README.md": long}, file: "README.md", text: long[:maxReadme-1], cut: true},
		{name: "no UTF-8", files: map[string]string{"README.md": "caf\xe9"}, file: "README.md", text: "caf\uFFFD"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := cargotest.Spec{Name: name, Version: v, Files: c.files}
			if c.readme != "" {
				s.Package = []string{c.readme}
			}
			b := cargotest.Crate(s)
			row, _ := filledRow(t, name, v, b, cargotest.Line(name, v, b, false))
			var fx rows.Facts
			if err := json.Unmarshal(row.Facts, &fx); err != nil {
				t.Fatal(err)
			}
			if string(row.Readme.Text) != c.text || fx.ReadmeFile != c.file || row.Readme.Cut != c.cut {
				t.Errorf("README %.40q (%d bytes) of %q, cut %v; want %.40q of %q, cut %v",
					row.Readme.Text, len(row.Readme.Text), fx.ReadmeFile, row.Readme.Cut, c.text, c.file, c.cut)
			}
		})
	}
}

// TestR_ARCH_019_ACratesLineIsTheOneStoredAtItsCommit: a .crate whose index file was replaced between its inspection and its commit, as
// by a yank, is recorded with the new line. In process, one .crate, milliseconds.
func TestR_ARCH_019_ACratesLineIsTheOneStoredAtItsCommit(t *testing.T) {
	const name, v = "kit-core", "1.2.0"
	b := cargotest.Crate(cargotest.Spec{Name: name, Version: v})
	o := hostOptions()
	o.Class, o.RemoteURL = formats.Remote, kitUpstream
	h := formattest.NewHost(New(), o)
	tw := h.FormatData(ID).(*twin)
	tw.storeIndex(h.Ref().ID, names.IndexPath(name), cargotest.Line(name, v, b, false))
	formattest.FillAcrossAReplacement(t, h, formats.Path{Path: names.CratePath(name, v)}, mediaCrate, b, nil, func() {
		tw.storeIndex(h.Ref().ID, names.IndexPath(name), cargotest.Line(name, v, b, true))
	})
	if len(tw.versions) != 1 || !tw.versions[0].Yanked {
		t.Errorf("the rows %+v, want one yanked", tw.versions)
	}
}

// TestR_CARGO_017_ACratesLineNamesTheStoredBytes: a .crate whose index file names other bytes for the version by the time it is inspected is
// refused, and nothing is recorded: a row never names another file than the stored one. In process, one .crate, milliseconds.
func TestR_CARGO_017_ACratesLineNamesTheStoredBytes(t *testing.T) {
	const name, v = "kit-core", "1.2.0"
	b := cargotest.Crate(cargotest.Spec{Name: name, Version: v})
	o := hostOptions()
	o.Class, o.RemoteURL = formats.Remote, kitUpstream
	h := formattest.NewHost(New(), o)
	tw := h.FormatData(ID).(*twin)
	tw.storeIndex(h.Ref().ID, names.IndexPath(name), cargotest.Line(name, v, []byte("other bytes"), false))
	sum := sha256.Sum256(b) // of the line the request read
	_, err := h.FillHeld(t.Context(), formats.Path{Path: names.CratePath(name, v)}, mediaCrate, b, nil, formats.Digests{SHA256: sum[:]})
	if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed || len(tw.versions) != 0 {
		t.Errorf("the fill: %v with the rows %+v, want it refused as the upstream's and no row", err, tw.versions)
	}
}
