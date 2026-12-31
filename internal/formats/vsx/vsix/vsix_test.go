package vsix

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// readBytes reads data as a .vsix within the default limits.
func readBytes(data []byte, l untrusted.Limits) (Info, error) {
	return Read(context.Background(), bytes.NewReader(data), int64(len(data)), l)
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// R-VSX-014: the two .vsix files vsce 4.1.1 packaged (testdata/README.md) read as written: identity, engine, dependencies, pack,
// platform, the pre-release flag and the web flag, both members agreeing and equal to the identity asked for.
func TestR_VSX_014_ReadsWhatVscePackageWrote(t *testing.T) {
	for _, c := range []struct {
		file     string
		want     Info
		identity Identity
	}{
		{
			file: "acme.hello-1.0.0.vsix",
			want: Info{
				Package: Package{Publisher: "acme", Name: "hello", Version: "1.0.0", Engine: "^1.90.0", Dependencies: []string{"acme.base"}},
				Manifest: Manifest{
					Publisher: "acme", Name: "hello", Version: "1.0.0", Engine: "^1.90.0",
					Dependencies: []string{"acme.base"}, ExtensionKind: []string{"workspace"},
				},
			},
			identity: Identity{Publisher: "acme", Name: "hello", Version: "1.0.0", Platform: Universal},
		},
		{
			file: "acme.pack-2.1.0-beta.1-linux-x64.vsix",
			want: Info{
				Package: Package{
					Publisher: "acme", Name: "pack", Version: "2.1.0-beta.1", Engine: "^1.95.0",
					Pack: []string{"acme.hello", "Acme.Other"}, Browser: "./web.js",
				},
				Manifest: Manifest{
					Publisher: "acme", Name: "pack", Version: "2.1.0-beta.1", TargetPlatform: "linux-x64", Engine: "^1.95.0",
					Pack: []string{"acme.hello", "Acme.Other"}, ExtensionKind: []string{"web"}, PreRelease: true, Web: true,
				},
			},
			identity: Identity{Publisher: "Acme", Name: "PACK", Version: "2.1.0-beta.1", Platform: "linux-x64"},
		},
	} {
		got, err := readBytes(fixture(t, c.file), untrusted.DefaultLimits())
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		if !equalInfo(got, c.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.file, got, c.want)
		}
		if d := got.Disagreements(); len(d) != 0 {
			t.Errorf("%s: disagreements %+v", c.file, d)
		}
		if m := got.Against(c.identity); len(m) != 0 {
			t.Errorf("%s: mismatches %+v", c.file, m)
		}
	}
}

func equalInfo(a, b Info) bool {
	p, q := a.Package, b.Package
	m, n := a.Manifest, b.Manifest
	return p.Publisher == q.Publisher && p.Name == q.Name && p.Version == q.Version && p.Engine == q.Engine && p.Browser == q.Browser &&
		slices.Equal(p.Dependencies, q.Dependencies) && slices.Equal(p.Pack, q.Pack) &&
		m.Publisher == n.Publisher && m.Name == n.Name && m.Version == n.Version && m.TargetPlatform == n.TargetPlatform &&
		m.Engine == n.Engine && m.PreRelease == n.PreRelease && m.Web == n.Web &&
		slices.Equal(m.Dependencies, n.Dependencies) && slices.Equal(m.Pack, n.Pack) && slices.Equal(m.ExtensionKind, n.ExtensionKind)
}

// ext is one extension's facts, written into both members the way vsce 4.1.1 writes them unless a test sets the manifest apart.
type ext struct {
	publisher, name, version, engine string
	deps, pack                       string // package.json's arrays as JSON
	browser                          string
	// The manifest's side.
	mPublisher, mName, mVersion, mEngine, mDeps, mPack, mKind, mTags, mPlatform, mPreRelease string
}

func hello() ext {
	return ext{
		publisher: "acme", name: "hello", version: "1.0.0", engine: "^1.90.0", deps: `["acme.base"]`, pack: `[]`,
		mPublisher: "acme", mName: "hello", mVersion: "1.0.0", mEngine: "^1.90.0", mDeps: "acme.base", mKind: "workspace",
	}
}

func (e ext) packageJSON() string {
	s := `{"name":"` + e.name + `","version":"` + e.version + `","publisher":"` + e.publisher + `","engines":{"vscode":"` + e.engine + `"},` +
		`"extensionDependencies":` + e.deps + `,"extensionPack":` + e.pack
	if e.browser != "" {
		s += `,"browser":"` + e.browser + `"`
	}
	return s + "}"
}

// manifest follows the template of vsce 4.1.1 (out/package.js), trimmed to the elements that are read and their neighbours.
func (e ext) manifest() string {
	platform := ""
	if e.mPlatform != "" {
		platform = ` TargetPlatform="` + e.mPlatform + `"`
	}
	pre := ""
	if e.mPreRelease != "" {
		pre = `<Property Id="Microsoft.VisualStudio.Code.PreRelease" Value="` + e.mPreRelease + `" />`
	}
	return `<?xml version="1.0" encoding="utf-8"?>
	<PackageManifest Version="2.0.0" xmlns="http://schemas.microsoft.com/developer/vsx-schema/2011" xmlns:d="http://schemas.microsoft.com/developer/vsx-schema-design/2011">
		<Metadata>
			<Identity Language="en-US" Id="` + e.mName + `" Version="` + e.mVersion + `" Publisher="` + e.mPublisher + `"` + platform + `/>
			<DisplayName>x</DisplayName>
			<Tags>` + e.mTags + `</Tags>
			<Properties>
				<Property Id="Microsoft.VisualStudio.Code.Engine" Value="` + e.mEngine + `" />
				<Property Id="Microsoft.VisualStudio.Code.ExtensionDependencies" Value="` + e.mDeps + `" />
				<Property Id="Microsoft.VisualStudio.Code.ExtensionPack" Value="` + e.mPack + `" />
				<Property Id="Microsoft.VisualStudio.Code.ExtensionKind" Value="` + e.mKind + `" />
				` + pre + `
			</Properties>
		</Metadata>
		<Installation><InstallationTarget Id="Microsoft.VisualStudio.Code"/></Installation>
		<Dependencies/>
		<Assets><Asset Type="Microsoft.VisualStudio.Code.Manifest" Path="extension/package.json" Addressable="true" /></Assets>
	</PackageManifest>`
}

// vsix is the .vsix of e in vsce's order of members, deflated.
func (e ext) vsix(t testing.TB) []byte {
	return pack(t, []entry{
		{name: ManifestMember, body: e.manifest()},
		{name: "[Content_Types].xml", body: `<?xml version="1.0" encoding="utf-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`},
		{name: PackageMember, body: e.packageJSON()},
		{name: "extension/extension.js", body: "exports.activate = () => {};\n"},
	})
}

type entry struct {
	name, body string
	// unicodePath, when set, is the name of an Info-ZIP Unicode Path field in both headers.
	unicodePath string
	// raw, when set, writes the member undecompressed with these declared sizes and body as its compressed bytes.
	raw          bool
	declaredSize uint64
}

func pack(t testing.TB, members []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, m := range members {
		if m.raw {
			f, err := w.CreateRaw(&zip.FileHeader{
				Name: m.name, Method: zip.Deflate,
				CompressedSize64: uint64(len(m.body)), UncompressedSize64: m.declaredSize,
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.Write([]byte(m.body)); err != nil {
				t.Fatal(err)
			}
			continue
		}
		h := &zip.FileHeader{Name: m.name, Method: zip.Deflate}
		if m.unicodePath != "" {
			field := binary.LittleEndian.AppendUint32([]byte{1}, crc32.ChecksumIEEE([]byte(m.name)))
			field = append(field, m.unicodePath...)
			h.Extra = binary.LittleEndian.AppendUint16([]byte{0x75, 0x70}, uint16(len(field)))
			h.Extra = append(h.Extra, field...)
		}
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(m.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// R-VSX-014, R-VSX-028: a fact the two members state differently is reported with both values and nothing is resolved; publisher and
// name are compared without case, the lists as sets of IDs without case, the web flag one way.
func TestR_VSX_014_DisagreementsAreReportedNotResolved(t *testing.T) {
	for _, c := range []struct {
		name  string
		edit  func(*ext)
		want  []Disagreement
		check func(Info) bool
	}{
		{"agreeing", func(*ext) {}, nil, nil},
		{
			"publisher", func(e *ext) { e.mPublisher = "evil" },
			[]Disagreement{{FieldPublisher, "acme", "evil"}},
			func(i Info) bool { return i.Package.Publisher == "acme" && i.Manifest.Publisher == "evil" },
		},
		{"publisher in another case", func(e *ext) { e.mPublisher = "ACME" }, nil, nil},
		{"name", func(e *ext) { e.mName = "hallo" }, []Disagreement{{FieldName, "hello", "hallo"}}, nil},
		{"version", func(e *ext) { e.mVersion = "1.0.1" }, []Disagreement{{FieldVersion, "1.0.0", "1.0.1"}}, nil},
		{"engine", func(e *ext) { e.mEngine = "^1.0.0" }, []Disagreement{{FieldEngine, "^1.90.0", "^1.0.0"}}, nil},
		{
			"dependencies", func(e *ext) { e.mDeps = "acme.base,evil.loader" },
			[]Disagreement{{FieldDependencies, "acme.base", "acme.base,evil.loader"}},
			nil,
		},
		{"dependencies in another order, case and with a repeat", func(e *ext) {
			e.deps, e.mDeps = `["acme.base","Acme.Two","acme.base"]`, "acme.two, ACME.base"
		}, nil, nil},
		{"pack", func(e *ext) { e.pack = `["acme.one"]` }, []Disagreement{{FieldPack, "acme.one", ""}}, nil},
		{
			"a browser entry point without the web flag", func(e *ext) { e.browser = "./web.js" },
			[]Disagreement{{FieldWeb, "browser ./web.js", "not web"}},
			nil,
		},
		{
			"the web tag without a browser entry point", func(e *ext) { e.mTags = "theme," + webTag }, nil,
			func(i Info) bool { return i.Manifest.Web },
		},
		{
			"two facts at once", func(e *ext) { e.mVersion, e.mEngine = "9.9.9", "*" },
			[]Disagreement{{FieldVersion, "1.0.0", "9.9.9"}, {FieldEngine, "^1.90.0", "*"}},
			nil,
		},
	} {
		e := hello()
		c.edit(&e)
		info, err := readBytes(e.vsix(t), untrusted.DefaultLimits())
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := info.Disagreements(); !slices.Equal(got, c.want) {
			t.Errorf("%s: disagreements %+v, want %+v", c.name, got, c.want)
		}
		if c.check != nil && !c.check(info) {
			t.Errorf("%s: read %+v", c.name, info)
		}
	}
}

// R-VSX-014: each fact of either member that differs from the identity asked for is named with its member; publisher and name are
// compared without case, version and platform as written, and a manifest without a platform is universal.
func TestR_VSX_014_EachMismatchWithTheRequest(t *testing.T) {
	info, err := readBytes(hello().vsix(t), untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	asked := Identity{Publisher: "acme", Name: "hello", Version: "1.0.0", Platform: Universal}
	for _, c := range []struct {
		name string
		edit func(*Identity)
		want []Mismatch
	}{
		{"the same in another case", func(w *Identity) { w.Publisher, w.Name = "ACME", "Hello" }, nil},
		{"publisher", func(w *Identity) { w.Publisher = "other" }, []Mismatch{
			{PackageMember, FieldPublisher, "other", "acme"}, {ManifestMember, FieldPublisher, "other", "acme"},
		}},
		{"name", func(w *Identity) { w.Name = "hallo" }, []Mismatch{
			{PackageMember, FieldName, "hallo", "hello"}, {ManifestMember, FieldName, "hallo", "hello"},
		}},
		{"version", func(w *Identity) { w.Version = "1.0.0-rc.1" }, []Mismatch{
			{PackageMember, FieldVersion, "1.0.0-rc.1", "1.0.0"}, {ManifestMember, FieldVersion, "1.0.0-rc.1", "1.0.0"},
		}},
		{"platform", func(w *Identity) { w.Platform = "linux-x64" }, []Mismatch{
			{ManifestMember, FieldPlatform, "linux-x64", Universal},
		}},
	} {
		want := asked
		c.edit(&want)
		if got := info.Against(want); !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	e := hello()
	e.mVersion, e.mPlatform = "1.0.1", "darwin-arm64"
	info, err = readBytes(e.vsix(t), untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	want := []Mismatch{{ManifestMember, FieldVersion, "1.0.0", "1.0.1"}, {ManifestMember, FieldPlatform, Universal, "darwin-arm64"}}
	if got := info.Against(asked); !slices.Equal(got, want) {
		t.Errorf("one member apart: %+v, want %+v", got, want)
	}
}

// R-VSX-014: the pre-release flag is the manifest's property read as Open VSX reads it ("true" after trimming), and an optional member
// of package.json of another type reads as none instead of refusing the archive.
func TestR_VSX_014_OptionalFactsReadLeniently(t *testing.T) {
	for _, c := range []struct {
		value string
		want  bool
	}{{"true", true}, {" true ", true}, {"True", false}, {"false", false}, {"", false}} {
		e := hello()
		e.mPreRelease = c.value
		info, err := readBytes(e.vsix(t), untrusted.DefaultLimits())
		if err != nil || info.Manifest.PreRelease != c.want {
			t.Errorf("PreRelease %q: %v, %v", c.value, info.Manifest.PreRelease, err)
		}
	}
	data := pack(t, []entry{
		{name: ManifestMember, body: hello().manifest()},
		{name: PackageMember, body: `{"name":"hello","version":"1.0.0","publisher":"acme","engines":{"vscode":190},` +
			`"extensionDependencies":{"a":1},"extensionPack":"acme.one","browser":["x"]}`},
	})
	info, err := readBytes(data, untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if p := info.Package; p.Engine != "" || p.Dependencies != nil || p.Pack != nil || p.Browser != "" || p.Name != "hello" {
		t.Errorf("lenient read: %+v", p)
	}
}

// R-VSX-014: the bounds of the untrusted readers hold: a package.json above 4 MiB, a manifest above 1 MiB and a ratio bomb of declared size are refused before a
// byte is inflated, a member count above the limit, a missing member, a body that is no zip, a declaration in the manifest, a JSON
// document nested too deep and one that is no JSON are refused.
func TestR_VSX_014_BoundsOfTheUntrustedReader(t *testing.T) {
	man := hello().manifest()
	pkg := hello().packageJSON()
	junk := strings.Repeat("\x00", 64) // never inflated: the bound is crossed by the declaration
	for _, c := range []struct {
		name   string
		data   []byte
		limits untrusted.Limits
		large  string // the detail of a TooLarge, empty for a Refused
		cause  error
	}{
		{name: "a package.json above 4 MiB", data: pack(t, []entry{
			{name: ManifestMember, body: man},
			{name: PackageMember, body: junk, raw: true, declaredSize: 4<<20 + 1},
		}), large: "larger than 4194304 bytes"},
		{name: "a manifest above 1 MiB", data: pack(t, []entry{
			{name: ManifestMember, body: junk, raw: true, declaredSize: 1<<20 + 1},
			{name: PackageMember, body: pkg},
		}), large: "larger than 1048576 bytes"},
		{name: "a ratio bomb of declared size", data: pack(t, []entry{
			{name: ManifestMember, body: man},
			{name: PackageMember, body: junk, raw: true, declaredSize: MaxMember},
		}), large: "compresses by more than 100:1"},
		{
			name: "more members than the limit", data: fixture(t, "acme.hello-1.0.0.vsix"), limits: untrusted.Limits{Entries: 4},
			large: "more than 4 entries",
		},
		{name: "no package.json", data: pack(t, []entry{{name: ManifestMember, body: man}}), cause: ErrMissingMember},
		{name: "no manifest", data: pack(t, []entry{{name: PackageMember, body: pkg}}), cause: ErrMissingMember},
		{name: "package.json in another case alone", data: pack(t, []entry{
			{name: ManifestMember, body: man},
			{name: "extension/Package.json", body: pkg},
		})},
		{name: "no zip", data: []byte(pkg)},
		{name: "a declaration in the manifest", data: pack(t, []entry{
			{name: ManifestMember, body: `<?xml version="1.0"?><!DOCTYPE x [<!ENTITY a "b">]><PackageManifest/>`},
			{name: PackageMember, body: pkg},
		})},
		{name: "JSON nested too deep", data: pack(t, []entry{
			{name: ManifestMember, body: man},
			{name: PackageMember, body: strings.Repeat("[", 65) + strings.Repeat("]", 65)},
		}), large: "nested deeper than 64"},
		{name: "no JSON", data: pack(t, []entry{{name: ManifestMember, body: man}, {name: PackageMember, body: "{"}})},
		{name: "a manifest in another encoding", data: pack(t, []entry{
			{name: ManifestMember, body: `<?xml version="1.0" encoding="utf-16"?><PackageManifest/>`}, {name: PackageMember, body: pkg},
		})},
	} {
		limits := untrusted.DefaultLimits().Tighten(c.limits)
		_, err := readBytes(c.data, limits)
		var e *errs.Error
		switch {
		case c.large != "":
			if !untrusted.IsTooLarge(err) || !errors.As(err, &e) || !strings.Contains(e.Detail, c.large) {
				t.Errorf("%s: %v, want too large: %s", c.name, err, c.large)
			}
		case !untrusted.IsRefused(err):
			t.Errorf("%s: %v, want refused", c.name, err)
		case c.cause != nil && !errors.Is(err, c.cause):
			t.Errorf("%s: %v, want under %v", c.name, err, c.cause)
		}
	}
}

// R-VSX-014, R-VSX-028: an entry an editor could write over one of the two members under another name refuses the archive, and what
// vsce and the packers of Windows write does not. The first four were installed with code-server
// 4.151.0, which ended with the later entry (formats/vsx.md, Client behaviour).
func TestR_VSX_014_AMemberHasOneSpellingInTheArchive(t *testing.T) {
	other := strings.Replace(hello().packageJSON(), `"publisher":"acme"`, `"publisher":"evil"`, 1)
	with := func(e entry) *bytes.Reader {
		return bytes.NewReader(pack(t, []entry{
			{name: ManifestMember, body: hello().manifest()}, {name: PackageMember, body: hello().packageJSON()}, e,
		}))
	}
	for _, c := range []struct {
		name    string
		entry   entry
		refused bool
	}{
		{"no slash behind extension", entry{name: "extensionpackage.json"}, true},
		{"a backslash", entry{name: `extension\package.json`}, true},
		{"a Unicode Path field", entry{name: "extension/notes.json", unicodePath: PackageMember}, true},
		{"another letter case", entry{name: "extension/Package.json"}, true},
		{"the folder in another letter case", entry{name: "Extension/package.json"}, true},
		{"the manifest in another letter case", entry{name: "Extension.vsixmanifest"}, true},
		{"the manifest where the editor writes it", entry{name: "extension/.vsixmanifest"}, true},
		{"a Unicode Path field without the slash", entry{name: "notes.json", unicodePath: "extensionpackage.json"}, true},
		{"a file named extension", entry{name: "extension"}, true},
		{"a folder beside extension", entry{name: "extension2/package.json"}, true},

		{"the folder itself", entry{name: "extension/"}, false},
		{"package.json of a folder below", entry{name: "extension/node_modules/a/Package.json"}, false},
		{"another file with a backslash", entry{name: `extension\readme.md`}, false},
		{"another file with a Unicode Path field", entry{name: "extension/bung.md", unicodePath: "extension/übung.md"}, false},
		{"another top-level name", entry{name: "[Content_Types].xml"}, false},
	} {
		if !strings.HasSuffix(c.entry.name, "/") {
			c.entry.body = other
		}
		archive := with(c.entry)
		info, err := Read(context.Background(), archive, archive.Size(), untrusted.DefaultLimits())
		switch {
		case c.refused && !untrusted.IsRefused(err):
			t.Errorf("%s: %v, want refused", c.name, err)
		case !c.refused && (err != nil || info.Package.Publisher != "acme"):
			t.Errorf("%s: %v (publisher %q), want read", c.name, err, info.Package.Publisher)
		}
		if _, err := readAssets(archive, nil); untrusted.IsRefused(err) != c.refused {
			t.Errorf("%s: ReadAssets answers %v", c.name, err)
		}
	}
	elsewhere := pack(t, []entry{
		{name: ManifestMember, body: hello().manifest()}, {name: PackageMember, body: other, unicodePath: "extension/x"},
	})
	if got, err := readBytes(elsewhere, untrusted.DefaultLimits()); !untrusted.IsRefused(err) {
		t.Errorf("package.json that unpacks elsewhere: %+v, %v, want refused", got.Package, err)
	}
}

// R-VSX-014, R-VSX-028: package.json is read as the editor reads it, by exact names, and what says who the extension is stands once in
// each of the two members.
func TestR_VSX_014_TheIdentityIsReadAsTheEditorReadsIt(t *testing.T) {
	read := func(pkg, man string) (Info, error) {
		return readBytes(pack(t, []entry{{name: ManifestMember, body: man}, {name: PackageMember, body: pkg}}), untrusted.DefaultLimits())
	}
	e := hello()
	pkg, man := e.packageJSON(), e.manifest()
	also := func(members string) string { return strings.TrimSuffix(pkg, "}") + "," + members + "}" }

	info, err := read(also(`"Publisher":"evil","Name":"loader","Version":"9.9.9","Engines":{"vscode":"*"},"keywords":["a"],"keywords":["b"]`), man)
	if err != nil {
		t.Fatal(err)
	}
	if p := info.Package; p.Publisher != "acme" || p.Name != "hello" || p.Version != "1.0.0" || p.Engine != "^1.90.0" {
		t.Errorf("read %+v, want the members named exactly", p)
	}
	metadata := man[strings.Index(man, "<Metadata>") : strings.Index(man, "</Metadata>")+len("</Metadata>")]
	identity := `<Identity Id="loader" Version="9.9.9" Publisher="evil"/>`
	for name, c := range map[string][2]string{
		"publisher twice":       {also(`"publisher":"evil"`), man},
		"name twice":            {also(`"name":"loader"`), man},
		"version twice":         {also(`"version":"9.9.9"`), man},
		"engines twice":         {also(`"engines":{"vscode":"*"}`), man},
		"publisher by escape":   {also(`"\u0070ublisher":"evil"`), man},
		"publisher is a number": {strings.Replace(pkg, `"publisher":"acme"`, `"publisher":1`, 1), man},
		"a list":                {"[" + pkg + "]", man},
		"two Identity elements": {pkg, strings.Replace(man, "<DisplayName>", identity+"<DisplayName>", 1)},
		"two Metadata elements": {pkg, strings.Replace(man, "<Installation>", metadata+"<Installation>", 1)},
	} {
		if info, err := read(c[0], c[1]); !untrusted.IsRefused(err) {
			t.Errorf("%s: %+v, %v, want refused", name, info, err)
		}
	}
}

// R-VSX-014, Q-VSX-4430: a package.json of more than 1 MiB, as an extension with many commands and settings ships it, is read, its
// identity and its engine with it. What reading it costs is charged to the memory guard first and given back, and a guard without room
// ends the read with its own refusal. Unit, 1 MiB of commands in an archive of 100 KB.
func TestR_VSX_014_AnExtensionWithManyCommandsIsRead(t *testing.T) {
	var commands strings.Builder
	for i := 0; commands.Len() <= 1<<20; i++ {
		fmt.Fprintf(&commands, `{"command":"hello.command%d","title":"Command %d","category":"Hello"},`, i, i*7919)
	}
	e := hello()
	pkg := strings.TrimSuffix(e.packageJSON(), "}") + `,"contributes":{"commands":[` + strings.TrimSuffix(commands.String(), ",") + `]}}`
	data := pack(t, []entry{{name: ManifestMember, body: e.manifest()}, {name: PackageMember, body: pkg}})
	read := func(guard *formattest.WorkLedger) (Info, error) {
		return Read(guard.In(t.Context()), bytes.NewReader(data), int64(len(data)), untrusted.DefaultLimits())
	}
	guard := &formattest.WorkLedger{}
	info, err := read(guard)
	if err != nil {
		t.Fatalf("a package.json of %d bytes: %v", len(pkg), err)
	}
	if names := guard.Charged - 20*int64(len(pkg)); names <= 0 || names > 2*64<<10 || guard.Held != 0 { // the names of the entries besides
		t.Errorf("charged %d and still held %d for %d bytes", guard.Charged, guard.Held, len(pkg))
	}
	if _, err := read(&formattest.WorkLedger{Refuse: true}); errs.KindOf(err) != errs.Unavailable {
		t.Errorf("with the memory taken: %v, want the guard's refusal", err)
	}
	if p := info.Package; p.Publisher != "acme" || p.Name != "hello" || p.Version != "1.0.0" || p.Engine != "^1.90.0" {
		t.Errorf("read %+v", p)
	}
}

// R-VSX-014, R-CUR-034: a member declared above its bound, 4 MiB for package.json and 1 MiB for the manifest, is refused with the bound
// marked, what was counted, the bound and the member's declared size, so that a remote's download names the refusal as Quader's. Unit,
// archives of under a kilobyte.
func TestR_VSX_014_AMemberAboveItsBoundCarriesTheBound(t *testing.T) {
	junk := strings.Repeat("\x00", 64)
	for _, c := range []struct {
		member string
		limit  int64
		other  entry
	}{
		{PackageMember, 4 << 20, entry{name: ManifestMember, body: hello().manifest()}},
		{ManifestMember, 1 << 20, entry{name: PackageMember, body: hello().packageJSON()}},
	} {
		data := pack(t, []entry{c.other, {name: c.member, body: junk, raw: true, declaredSize: uint64(c.limit) + 1}})
		_, err := readBytes(data, untrusted.DefaultLimits())
		b, ok := errs.BoundOf(err)
		if !untrusted.IsTooLarge(err) || !ok || b.Limit != c.limit || b.Value != c.limit+1 || b.Key != errs.BoundVsixMemberBytes {
			t.Errorf("%s: %v (bound %+v, %v), want too large with the bound %d", c.member, err, b, ok, c.limit)
		}
	}
}

// R-VSX-014: the end of the context passes through.
func TestR_VSX_014_TheEndOfTheContextPassesThrough(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	data := hello().vsix(t)
	if _, err := Read(ctx, bytes.NewReader(data), int64(len(data)), untrusted.DefaultLimits()); !errors.Is(err, context.Canceled) {
		t.Fatalf("%v, want context.Canceled", err)
	}
}

// R-VSX-014: whatever the bytes, Read answers what a .vsix says or a refusal of the untrusted readers, and never panics.
func FuzzR_VSX_014_Read(f *testing.F) {
	for _, name := range []string{"acme.hello-1.0.0.vsix", "acme.pack-2.1.0-beta.1-linux-x64.vsix"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
		f.Add(data[:len(data)/2])
	}
	f.Add(hello().vsix(f))
	f.Add([]byte("PK\x05\x06"))
	f.Fuzz(func(t *testing.T, data []byte) {
		info, err := readBytes(data, untrusted.DefaultLimits())
		if err != nil {
			if !untrusted.IsRefused(err) && !untrusted.IsTooLarge(err) {
				t.Fatalf("%v", err)
			}
			return
		}
		if info.Manifest.Platform() == "" {
			t.Fatal("no platform")
		}
		_ = info.Disagreements()
	})
}
