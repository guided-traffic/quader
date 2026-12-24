package untrusted_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// unicodePath is an Info-ZIP Unicode Path field that gives an entry of the header's name the name given.
func unicodePath(header, name string) []byte {
	b := binary.LittleEndian.AppendUint16([]byte{0x75, 0x70}, uint16(5+len(name)))
	b = binary.LittleEndian.AppendUint32(append(b, 1), crc32.ChecksumIEEE([]byte(header)))
	return append(b, name...)
}

// namedZip is an archive of empty entries; a name written "header=>other" carries the other in a Unicode Path field.
func namedZip(t *testing.T, names ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, n := range names {
		header, other, field := strings.Cut(n, "=>")
		h := &zip.FileHeader{Name: header}
		if field {
			h.Extra = unicodePath(header, other)
		}
		if _, err := w.CreateHeader(h); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func openNamed(t *testing.T, data []byte) *untrusted.ZipReader {
	t.Helper()
	z, err := untrusted.NewZip(context.Background(), bytes.NewReader(data), int64(len(data)), untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return z
}

// R-ARCH-028: a name a format reserves has one spelling in an archive; every other two names may differ in letter case alone. Unit,
// archives of a few hundred bytes.
func TestR_ARCH_028_AReservedNameHasOneSpelling(t *testing.T) {
	reserved := untrusted.Reserve("extension/package.json", "*/PKG-INFO", "files.json", "extension/é.json")
	for _, c := range []struct {
		name    string
		entries []string
		refused bool
	}{
		{"the reserved names", []string{"extension/", "extension/package.json", "a-1/PKG-INFO", "files.json", "extension/é.json"}, false},
		{"two other names in two cases", []string{"extension/Makefile", "extension/makefile", "a/x", "A/y"}, false},
		{"the name in a folder of its own", []string{"extension/a/Package.json", "Package.json", "a/b/pkg-info", "pkg-info"}, false},
		{"a dot in front, as tar writes it", []string{"./extension/package.json"}, false},
		{"another name with a backslash", []string{`extension\readme.md`}, false},
		{"another name in a Unicode Path field", []string{"extension/bung.md=>extension/übung.md"}, false},
		{"the same name in a Unicode Path field", []string{"extension/package.json=>extension/package.json"}, false},

		{"another letter case", []string{"extension/Package.json"}, true},
		{"a folder above in another letter case", []string{"Extension/readme.md"}, true},
		{"a folder where the member stands, in another letter case", []string{"Files.json/x"}, true},
		{"a long s, one name on a Mac", []string{"extension/package.j\u017fon"}, true},
		{"a ligature, one name on a Mac", []string{"\ufb01les.json"}, true},
		{"a decomposed letter", []string{"extension/e\u0301.json"}, true},
		{"a dot at the end, dropped by Windows", []string{"extension/package.json."}, true},
		{"a stream of the file, on Windows", []string{"extension/package.json::$DATA"}, true},
		{"a slash in front", []string{"/extension/package.json"}, true},
		{"a backslash", []string{`extension\package.json`}, true},
		{"a backslash and a dot", []string{`extension\.\package.json`}, true},
		{"a Unicode Path field", []string{"notes=>extension/package.json"}, true},
		{"a Unicode Path field in another case", []string{"notes=>extension/PACKAGE.json"}, true},
		{"a reserved name that unpacks elsewhere", []string{"extension/package.json=>notes"}, true},
		{"a pattern met twice", []string{"a-1/PKG-INFO", "A-1/PKG-INFO"}, true},
		{"a pattern in another case", []string{"a-1/pkg-info"}, true},
	} {
		if err := openNamed(t, namedZip(t, c.entries...)).CheckNames(reserved); untrusted.IsRefused(err) != c.refused || !c.refused && err != nil {
			t.Errorf("%s: %v, want refused %v", c.name, err, c.refused)
		}
	}
}

// R-ARCH-028: a tar whose entry spells a reserved name another way is refused at that entry, whichever of the two comes first and
// whatever kind it is; a name taken from an archive is no pattern. Unit, archives of a few hundred bytes.
func TestR_ARCH_028_AReservedNameHasOneSpellingInATar(t *testing.T) {
	info := untrusted.Reserve("info/index.json", "*/PKG-INFO")
	for _, c := range []struct {
		name     string
		reserved untrusted.Reserved
		entries  []string // the last is refused where refused says so; one written "name=>target" is a link
		refused  bool
	}{
		{"the reserved names", info, []string{"./info/", "./info/index.json", "a-1/PKG-INFO"}, false},
		{"two other names in two cases", info, []string{"info/Makefile", "info/makefile", "a/b/pkg-info", "Index.json"}, false},
		{"another letter case, after it", info, []string{"info/index.json", "info/Index.json"}, true},
		{"another letter case, before it", info, []string{"info/Index.json"}, true},
		{"a folder above in another letter case", info, []string{"info/index.json", "INFO/"}, true},
		{"a link", info, []string{"info/index.json", "info/INDEX.json=>x"}, true},
		{"a backslash", info, []string{`info\index.json`}, true},
		{"a pattern in two folders of one name", info, []string{"a-1/PKG-INFO", "A-1/PKG-INFO"}, true},
		{"a name that looks like a pattern", untrusted.ReserveName("a[b]*/x"), []string{"a[b]*/x", "ab/X", "a[b]*/y"}, false},
		{"such a name in another letter case", untrusted.ReserveName("a[b]*/x"), []string{"a[b]*/x", "a[b]*/X"}, true},
	} {
		tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(tarGz(t, func(tw *tar.Writer) {
			for _, n := range c.entries {
				name, target, link := strings.Cut(n, "=>")
				switch {
				case link:
					symlink(t, tw, name, target, tar.TypeSymlink)
				case strings.HasSuffix(name, "/"):
					symlink(t, tw, name, "", tar.TypeDir)
				default:
					file(t, tw, name, "")
				}
			}
		})), untrusted.Limits{}, untrusted.ContainedSymlinks(), untrusted.ReservedNames(c.reserved))
		read, err := 0, error(nil)
		for ; err == nil; read++ {
			_, err = tr.Next()
		}
		switch {
		case !c.refused && (!errors.Is(err, io.EOF) || untrusted.IsRefused(err)):
			t.Errorf("%s: %v, want read", c.name, err)
		case c.refused && (!untrusted.IsRefused(err) || !strings.Contains(err.Error(), "another spelling") || read != len(c.entries)):
			t.Errorf("%s: %v at entry %d, want the last refused", c.name, err, read)
		}
	}
}

// R-ARCH-028: the name of a Unicode Path field counts wherever a client may read it, in the local header alone too; an entry has one such
// name, held to the bound of a name.
func TestR_ARCH_028_AUnicodePathOfEitherHeaderIsAName(t *testing.T) {
	data := namedZip(t, "notes=>extension/package.json")
	at := bytes.LastIndex(data, unicodePath("notes", "extension/package.json"))
	data[at] = 0x76 // the central header's field is one no reader knows
	if names := openNamed(t, data).Entries()[0].Names(); len(names) != 2 || names[1] != "extension/package.json" {
		t.Errorf("names %q, want the local header's too", names)
	}
	data = namedZip(t, "notes=>extension/package.json")
	data[at+9]++ // the central header's field names another file
	if _, err := untrusted.NewZip(context.Background(), bytes.NewReader(data), int64(len(data)), untrusted.Limits{}); !untrusted.IsRefused(err) {
		t.Errorf("two names of two headers: %v, want refused", err)
	}
	data = namedZip(t, "notes=>"+strings.Repeat("a", untrusted.MaxNameBytes+1))
	if _, err := untrusted.NewZip(context.Background(), bytes.NewReader(data), int64(len(data)), untrusted.Limits{}); !untrusted.IsRefused(err) {
		t.Errorf("a name above the bound: %v, want refused", err)
	}
}

// R-ARCH-028: JSONObject reads the names of an object exactly and refuses one used twice; what stands inside a member is the caller's.
// Unit, documents of bytes.
func TestR_ARCH_028_JSONObject(t *testing.T) {
	l := untrusted.DefaultLimits()
	for _, c := range []struct {
		name, doc string
		once      []string
		want      map[string]string // nil for a refusal
	}{
		{name: "exact names", doc: `{"Name":1,"name": {"a": [1, 2]} }`, want: map[string]string{"Name": "1", "name": `{"a": [1, 2]}`}},
		{name: "an empty object", doc: ` {} `, want: map[string]string{}},
		{name: "a name repeated below", doc: `{"a":{"b":1,"b":2}}`, want: map[string]string{"a": `{"b":1,"b":2}`}},
		{name: "a byte 0xFF and half a surrogate pair in a value", doc: "{\"a\":\"\xff\",\"b\":\"\\ud800\"}", want: map[string]string{"a": "\"\xff\"", "b": `"\ud800"`}},
		{name: "another name repeated", doc: `{"a":1,"b":1,"b":2}`, once: []string{"a"}, want: map[string]string{"a": "1", "b": "2"}},
		{name: "a name repeated", doc: `{"a":1,"a":1}`},
		{name: "a name repeated by escape", doc: `{"a":1,"\u0061":2}`},
		{name: "a name of once repeated", doc: `{"a":1,"b":1,"a":2}`, once: []string{"a"}},
		{name: "a list", doc: `[{}]`},
		{name: "null", doc: `null`},
		{name: "nothing", doc: ``},
		{name: "cut off", doc: `{"a":1`},
		{name: "cut off behind a name", doc: `{"a"`},
		{name: "data behind it", doc: `{} {}`},
	} {
		got, err := untrusted.JSONObject([]byte(c.doc), l, c.once...)
		if c.want == nil {
			if !untrusted.IsRefused(err) {
				t.Errorf("%s: %v, %v, want refused", c.name, got, err)
			}
			continue
		}
		if err != nil || len(got) != len(c.want) {
			t.Errorf("%s: %s, %v", c.name, got, err)
		}
		for name, v := range c.want {
			if string(got[name]) != v {
				t.Errorf("%s: %s is %s, want %s", c.name, name, got[name], v)
			}
		}
	}
	_, err := untrusted.JSONObject([]byte(`{"a":[[]]}`), untrusted.Limits{JSONDepth: 2})
	wantKind(t, err, errs.TooLarge)
}

// R-ARCH-028: CompactJSON returns a value without white space, its texts and numbers as written, and refuses, at every level, what two
// parsers read differently; the refusal says where. Unit, documents of bytes.
func TestR_ARCH_028_CompactJSON(t *testing.T) {
	for _, c := range []struct{ name, doc, want, says string }{
		{name: "white space", doc: " { \"b\" : [ 1.50 , -0, 1e999 ] ,\n\"a\" : \"x y\" } ", want: `{"b":[1.50,-0,1e999],"a":"x y"}`},
		{name: "names in two cases", doc: `{"a":1,"A":2}`, want: `{"a":1,"A":2}`},
		{name: "a whole surrogate pair and other escapes", doc: `"\ud83d\ude00\u0061<\/"`, want: `"\ud83d\ude00\u0061<\/"`},
		{name: "UTF-8", doc: `["ü 😀"]`, want: `["ü 😀"]`},
		{name: "null", doc: ` null`, want: `null`},
		{name: "a name twice", doc: `{"a":1,"a":1}`, says: `names "/a" twice`},
		{name: "a name twice below", doc: `{"a":[{"b":1,"c":2,"b":3}]}`, says: `names "/a/0/b" twice`},
		{name: "a name twice by escape", doc: `{"a":1,"\u0061":1}`, says: `names "/a" twice`},
		{name: "a byte 0xFF", doc: "{\"a\":{\"b\":\"\xff\"}}", says: `at "/a/b"`},
		{name: "a byte 0xFF in a name", doc: "{\"\xff\":1}", says: "no UTF-8"},
		{name: "half a surrogate pair", doc: `["a","\udc00"]`, says: `at "/1"`},
		{name: "half a surrogate pair before another escape", doc: `"\ud800\u0061"`, says: "half a surrogate pair"},
		{name: "no JSON", doc: `{"a":tru}`, says: "not valid JSON"},
		{name: "cut off", doc: `{"a":1`, says: "not valid JSON"},
		{name: "nothing", doc: ``, says: "not valid JSON"},
		{name: "data behind it", doc: `{} {}`, says: "not valid JSON"},
	} {
		in := []byte(c.doc)
		got, err := untrusted.CompactJSON(in, untrusted.Limits{})
		if string(got) != c.want || c.want != "" && err != nil || string(in) != c.doc {
			t.Errorf("%s: %q, %v, want %q", c.name, got, err, c.want)
		}
		if c.want == "" && (!untrusted.IsRefused(err) || !strings.Contains(err.Error(), c.says)) {
			t.Errorf("%s: %v, want a refusal that says %q", c.name, err, c.says)
		}
	}
	_, err := untrusted.CompactJSON([]byte(`[[[]]]`), untrusted.Limits{JSONDepth: 2})
	wantKind(t, err, errs.TooLarge)
}
