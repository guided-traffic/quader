package index

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// frame builds a publish body as Cargo frames it (crates/crates-io/lib.rs of Cargo 0.101.0): the JSON's and the .crate's 32-bit
// little-endian lengths before each.
func frame(json, crate []byte) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(json)))
	b.Write(json)
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(crate)))
	b.Write(crate)
	return b.Bytes()
}

func code(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// readBody reads a body through the frame as a publish handler does: the head, then the .crate to its end.
func readBody(body []byte, total int64) (Head, []byte, error) {
	r := bytes.NewReader(body)
	h, err := ReadHead(r, total)
	if err != nil {
		return Head{}, nil, err
	}
	crate, err := io.ReadAll(h.Crate(r))
	return h, crate, err
}

// R-CARGO-010: the publish body is the Book's frame (registry-web-api.md, "Publish", tag rust-1.100.0): the lengths must add up to the
// body exactly and the JSON is at most 2 MiB; a frame that does not is 400 cargo_invalid_publish.
func TestR_CARGO_010_ThePublishFrame(t *testing.T) {
	json, crate := []byte(`{"name":"a"}`), []byte("crate bytes")
	body := frame(json, crate)
	for _, total := range []int64{int64(len(body)), -1} {
		h, got, err := readBody(body, total)
		if err != nil || !bytes.Equal(h.JSON, json) || !bytes.Equal(got, crate) || h.CrateSize != int64(len(crate)) {
			t.Errorf("total %d: %q %q %v", total, h.JSON, got, err)
		}
	}
	refused := map[string]struct {
		body  []byte
		total int64
	}{
		"a body one byte short":                 {body[:len(body)-1], int64(len(body) - 1)},
		"a body one byte short, length unknown": {body[:len(body)-1], -1},
		"a byte after the .crate":               {append(append([]byte{}, body...), 0), int64(len(body) + 1)},
		"a byte after the .crate, unknown":      {append(append([]byte{}, body...), 0), -1},
		"a body that ends in the first length":  {body[:3], 3},
		"a body that ends in the JSON":          {body[:8], -1},
		"a body that ends in the second length": {body[:4+len(json)+2], -1},
		"a JSON length past the body":           {frame(json, nil)[:4], 4},
		"a JSON of more than 2 MiB, declared":   {binary.LittleEndian.AppendUint32(nil, MaxJSONBytes+1), -1},
		"an empty body":                         {nil, 0},
	}
	for name, c := range refused {
		if _, _, err := readBody(c.body, c.total); code(err) != errs.CodeCargoInvalidPublish {
			t.Errorf("%s: %v", name, err)
		}
	}
	t.Run("R-CARGO-010 a failure of the body passes through", func(t *testing.T) {
		boom := errors.New("spool")
		r := io.MultiReader(bytes.NewReader(body[:10]), iotestErr{boom})
		if _, err := ReadHead(r, -1); !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
	})
}

type iotestErr struct{ err error }

func (e iotestErr) Read([]byte) (int, error) { return 0, e.err }

// publishJSON is a publish as Cargo 1.100 writes it (registry-web-api.md, "Publish"): a normal, a renamed, an optional target, a dev
// and a build dependency, one of crates.io and one naming the repository's own index.
const publishJSON = `{
  "name": "Acme_Core", "vers": "0.1.0+build.7",
  "deps": [
    {"optional": false, "default_features": true, "name": "serde", "features": ["derive"], "version_req": "^1.0",
     "target": null, "kind": "normal", "registry": "https://github.com/rust-lang/crates.io-index"},
    {"optional": true, "default_features": false, "name": "acme-util", "features": [], "version_req": "^0.2",
     "target": "cfg(windows)", "kind": "normal", "registry": "sparse+https://quader.example.com/api/cargo/acme/cargo-all/",
     "explicit_name_in_toml": "util"},
    {"optional": false, "default_features": true, "name": "chrono", "features": [], "version_req": ">=0.4, <0.5",
     "target": null, "kind": "dev"},
    {"optional": false, "default_features": true, "name": "cc", "features": [], "version_req": "1.*", "target": null, "kind": "build"}
  ],
  "features": {"default": ["dep:serde", "chrono?/serde"], "extra": ["util/<html>&"]},
  "authors": ["Alice <a@example.com>"], "description": "A crate", "documentation": null, "homepage": null,
  "readme": "# Acme", "readme_file": "README.md", "keywords": ["acme"], "categories": [], "license": "MIT",
  "license_file": null, "repository": null, "badges": {}, "links": "acme", "rust_version": "1.70"
}`

// R-CARGO-010: the publish JSON is read and checked: the name, the version, each dependency's name, requirement and kind, and the
// unstable artifact dependencies refused, each with its code.
func TestR_CARGO_010_ThePublishJSONIsChecked(t *testing.T) {
	p, err := ParsePublish([]byte(publishJSON))
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Acme_Core" || len(p.Deps) != 4 || *p.Readme != "# Acme" || *p.RustVersion != "1.70" {
		t.Errorf("publish %+v", p)
	}
	replace := func(old, new string) []byte {
		if !strings.Contains(publishJSON, old) {
			t.Fatalf("%q is not in the JSON", old)
		}
		return []byte(strings.Replace(publishJSON, old, new, 1))
	}
	for name, c := range map[string]struct {
		json []byte
		code string
	}{
		"a name outside the rules":    {replace(`"name": "Acme_Core"`, `"name": "1acme"`), errs.CodeCargoInvalidName},
		"no name":                     {replace(`"name": "Acme_Core",`, ``), errs.CodeCargoInvalidName},
		"a version outside SemVer":    {replace(`"0.1.0+build.7"`, `"v0.1.0"`), errs.CodeCargoInvalidVersion},
		"a requirement outside Cargo": {replace(`">=0.4, <0.5"`, `">=0.4 <0.5"`), errs.CodeCargoInvalidRequirement},
		"a dependency's name":         {replace(`"name": "cc"`, `"name": "c.c"`), errs.CodeCargoInvalidName},
		"a dependency's key":          {replace(`"explicit_name_in_toml": "util"`, `"explicit_name_in_toml": "u til"`), errs.CodeCargoInvalidName},
		"a dependency's kind":         {replace(`"kind": "build"`, `"kind": "proc"`), errs.CodeCargoInvalidPublish},
		"an artifact dependency":      {replace(`"kind": "build"`, `"kind": "build", "artifact": ["bin"]`), errs.CodeCargoUnsupportedDependency},
		"a bindep_target":             {replace(`"kind": "build"`, `"kind": "build", "bindep_target": "x86_64"`), errs.CodeCargoUnsupportedDependency},
		"lib":                         {replace(`"kind": "build"`, `"kind": "build", "lib": true`), errs.CodeCargoUnsupportedDependency},
		"a rust_version with an op":   {replace(`"rust_version": "1.70"`, `"rust_version": "^1.70"`), errs.CodeCargoInvalidPublish},
		"a field of another type":     {replace(`"optional": false`, `"optional": "no"`), errs.CodeCargoInvalidPublish},
		"no object":                   {[]byte(`["Acme_Core"]`), errs.CodeCargoInvalidPublish},
		"null":                        {[]byte(`null`), errs.CodeCargoInvalidPublish},
		"data after the object":       {[]byte(publishJSON + "{}"), errs.CodeCargoInvalidPublish},
		"nested past the bound":       {[]byte(`{"name":"a","vers":"1.0.0","x":` + strings.Repeat("[", 65) + strings.Repeat("]", 65) + `}`), errs.CodeCargoInvalidPublish},
		"more than 2 MiB":             {[]byte(`{"name":"a","vers":"1.0.0","readme":"` + strings.Repeat("x", MaxJSONBytes) + `"}`), errs.CodeCargoInvalidPublish},
	} {
		if _, err := ParsePublish(c.json); code(err) != c.code {
			t.Errorf("%s: %v, want %s", name, err, c.code)
		}
	}
	if _, err := ParsePublish(replace(`"kind": "build"`, `"kind": "build", "lib": false, "artifact": null`)); err != nil {
		t.Errorf("lib false and artifact null are no artifact dependency: %v", err)
	}
}

// R-CARGO-010: the line is the JSON as the Book maps it (registry-index.md, "JSON schema" and its note on the Publish API, tag
// rust-1.100.0): version_req as req, a renamed dependency's key as name and its package as package, the repository's own index URL as
// no registry, features as sent, cksum and pubtime Quader's.
func TestR_CARGO_010_ThePublishTranslatesIntoTheLine(t *testing.T) {
	p, err := ParsePublish([]byte(publishJSON))
	if err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 12, 17, 14, 3, 9, 123456789, time.FixedZone("CET", 3600))
	cksum := strings.Repeat("ab", 32)
	for _, own := range []string{
		"sparse+https://quader.example.com/api/cargo/acme/cargo-all/",
		"https://quader.example.com/api/cargo/acme/cargo-all",
	} {
		l := p.Line(cksum, when, func(u string) bool { return u == BareIndexURL(own) })
		got, err := l.Encode()
		if err != nil {
			t.Fatal(err)
		}
		want := `{"name":"Acme_Core","vers":"0.1.0+build.7","deps":[` +
			`{"name":"serde","req":"^1.0","features":["derive"],"optional":false,"default_features":true,"target":null,"kind":"normal",` +
			`"registry":"https://github.com/rust-lang/crates.io-index"},` +
			`{"name":"util","req":"^0.2","features":[],"optional":true,"default_features":false,"target":"cfg(windows)","kind":"normal",` +
			`"package":"acme-util"},` +
			`{"name":"chrono","req":">=0.4, <0.5","features":[],"optional":false,"default_features":true,"target":null,"kind":"dev"},` +
			`{"name":"cc","req":"1.*","features":[],"optional":false,"default_features":true,"target":null,"kind":"build"}],` +
			`"cksum":"` + cksum + `","features":{"default":["dep:serde","chrono?/serde"],"extra":["util/<html>&"]},"yanked":false,` +
			`"links":"acme","rust_version":"1.70","pubtime":"2026-12-17T13:03:09Z"}` + "\n"
		if string(got) != want {
			t.Errorf("own index %q:\n got %s\nwant %s", own, got, want)
		}
	}
	bare, err := ParsePublish([]byte(`{"name":"a","vers":"1.0.0","deps":[{"name":"b","version_req":"*","kind":"normal"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := bare.Line(cksum, when, nil).Encode()
	want := `{"name":"a","vers":"1.0.0","deps":[{"name":"b","req":"*","features":[],"optional":false,"default_features":false,` +
		`"target":null,"kind":"normal"}],"cksum":"` + cksum + `","features":{},"yanked":false,"pubtime":"2026-12-17T13:03:09Z"}` + "\n"
	if string(got) != want {
		t.Errorf("a bare publish:\n got %s\nwant %s", got, want)
	}
}

// R-CARGO-006: a line of every field is encoded and read back unchanged, a features map with dep: and chrono?/serde included; a line
// of crates.io with v and features2 reads too.
func TestR_CARGO_006_ALineIsEncodedAndReadBack(t *testing.T) {
	target := "cfg(unix)"
	l := Line{
		Name: "Acme_Core", Vers: "1.0.0-rc.1+b", Cksum: strings.Repeat("0f", 32), Yanked: true, Links: "acme", RustVersion: "1.70",
		Pubtime:  "2026-12-17T13:03:09Z",
		Features: map[string][]string{"serde": {"dep:serde", "chrono?/serde"}},
		Deps: []LineDependency{{
			Name: "util", Req: "^0.2", Features: []string{"std"}, Optional: true, DefaultFeatures: true,
			Target: &target, Kind: "build", Registry: "https://github.com/rust-lang/crates.io-index", Package: "acme-util",
		}},
	}
	data, err := l.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseLine(data)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := back.Encode()
	if !bytes.Equal(again, data) || *back.Deps[0].Target != target || back.Features["serde"][1] != "chrono?/serde" {
		t.Errorf("read back:\n%s\n%s", data, again)
	}
	upstream := `{"name":"log","vers":"0.4.35","deps":[],"cksum":"` + strings.Repeat("1", 64) +
		`","features":{},"features2":{"kv":["dep:value-bag"]},"yanked":false,"v":2,"rust_version":"1.61","pubtime":"2026-01-02T03:04:05Z"}`
	u, err := ParseLine([]byte(upstream))
	if err != nil || u.V != 2 || u.Features2["kv"][0] != "dep:value-bag" || u.RustVersion != "1.61" {
		t.Errorf("an upstream line: %+v %v", u, err)
	}
	for name, s := range map[string]string{
		"no JSON":   "{",
		"no name":   `{"vers":"1.0.0"}`,
		"two lines": upstream + "\n" + upstream,
	} {
		if _, err := ParseLine([]byte(s)); !untrusted.IsRefused(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := ParseLine(make([]byte, MaxLineBytes+1)); !untrusted.IsTooLarge(err) {
		t.Errorf("past the bound: %v", err)
	}
}

// R-CARGO-010: whatever the body, the frame and the JSON's reader return a publish or an error and never panic; a publish they accept
// has a valid name and version and translates into a line that reads back.
func FuzzR_CARGO_010_ReadPublish(f *testing.F) {
	f.Add(frame([]byte(publishJSON), []byte("crate")))
	f.Add(frame([]byte(`{"name":"a","vers":"1.0.0"}`), nil))
	f.Add([]byte{1, 0, 0, 0})
	f.Fuzz(func(t *testing.T, body []byte) {
		h, _, err := readBody(body, int64(len(body)))
		if err != nil {
			return
		}
		p, err := ParsePublish(h.JSON)
		if err != nil {
			return
		}
		data, err := p.Line("", time.Unix(0, 0), nil).Encode()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ParseLine(data); err != nil {
			t.Fatalf("the line of an accepted publish does not read back: %v\n%s", err, data)
		}
	})
}
