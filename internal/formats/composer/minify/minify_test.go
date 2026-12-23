package minify

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The vectors of tests/MetadataMinifierTest.php of composer/metadata-minifier at the tag 1.0.1: testMinifyExpand, whose source entries
// are what Composer's ArrayDumper writes of its four packages, and testMinifyExpandWithNullValues.
var vectors = []struct {
	name             string
	source, minified string
	expanded         string // what the expansion gives where it is not source: PHP's own round trip
}{
	{
		"testMinifyExpand",
		`[{"name":"foo/bar","version":"2.0.0","version_normalized":"2.0.0.0","type":"library","scripts":{"foo":["bar"]},"license":["MIT"]},
		  {"name":"foo/bar","version":"1.2.0","version_normalized":"1.2.0.0","type":"library","license":["GPL"],"homepage":"https://example.org"},
		  {"name":"foo/bar","version":"1.0.0","version_normalized":"1.0.0.0","type":"library","license":["GPL"]},
		  {"name":"foo/bar","version":"0.1.0","version_normalized":"0.1.0.0","type":"library","license":["GPL"]}]`,
		`[{"name":"foo/bar","version":"2.0.0","version_normalized":"2.0.0.0","type":"library","scripts":{"foo":["bar"]},"license":["MIT"]},
		  {"version":"1.2.0","version_normalized":"1.2.0.0","license":["GPL"],"homepage":"https://example.org","scripts":"__unset"},
		  {"version":"1.0.0","version_normalized":"1.0.0.0","homepage":"__unset"},
		  {"version":"0.1.0","version_normalized":"0.1.0.0"}]`,
		"",
	},
	{
		"testMinifyExpandWithNullValues",
		`[{"name":"foo/bar","version":"2.0.0","dist":null},{"name":"foo/bar","version":"1.0.0","dist":null}]`,
		`[{"name":"foo/bar","version":"2.0.0","dist":null},{"version":"1.0.0"}]`,
		"",
	},
	// Quader's, each run through the library with PHP 8.5.8: PHP's falsy empty array makes the entry after an empty one whole in both
	// directions, and a key that comes back goes last; values that differ only in their spelling are one value, an integer and a float
	// are two, and the expansion keeps the first entry's spelling of a value the minifier left out.
	{
		"empty entries",
		`[[],{"name":"a/b","version":"2.0.0"},{"version":"1.0.0"},{"name":"a/b","version":"0.1.0"}]`,
		`[[],{"name":"a/b","version":"2.0.0"},{"version":"1.0.0","name":"__unset"},{"name":"a/b","version":"0.1.0"}]`,
		`[[],{"name":"a/b","version":"2.0.0"},{"version":"1.0.0"},{"version":"0.1.0","name":"a/b"}]`,
	},
	{
		"PHP's identity",
		`[{"n":1,"s":"a","o":{"0":"x","1":"y"},"f":1.0,"z":0.0},{"n":1.0,"s":"\u0061","o":["x","y"],"f":1e0,"z":-0.0}]`,
		`[{"n":1,"s":"a","o":{"0":"x","1":"y"},"f":1.0,"z":0.0},{"n":1.0}]`,
		`[{"n":1,"s":"a","o":{"0":"x","1":"y"},"f":1.0,"z":0.0},{"n":1.0,"s":"a","o":{"0":"x","1":"y"},"f":1.0,"z":0.0}]`,
	},
}

// bounds are a list's bounds by its versions and an entry's bytes, with room for what these tests expand to.
func bounds(versions, entryBytes int) Bounds {
	return Bounds{Versions: versions, EntryBytes: entryBytes, Members: 1_000_000, Bytes: 64 << 20}
}

func list(t testing.TB, doc string) []Entry {
	t.Helper()
	var out []Entry
	err := ReadList(json.NewDecoder(strings.NewReader(doc)), false, bounds(100, 1<<20), func(e Entry) error {
		out = append(out, e)
		return nil
	})
	if err != nil {
		t.Fatalf("%s: %v", doc, err)
	}
	return out
}

func text(es []Entry) string {
	var b []byte
	for _, e := range es {
		b = append(e.AppendJSON(b), '\n')
	}
	return string(b)
}

// R-COMPOSER-005: a list minifies and expands as composer/metadata-minifier 1.0.1 minifies and expands it, keys in PHP's order.
func TestR_COMPOSER_005_MinifyAndExpandAsComposersMinifier(t *testing.T) {
	for _, v := range vectors {
		source, minified := list(t, v.source), list(t, v.minified)
		var m Minifier
		var got []Entry
		for _, e := range source {
			got = append(got, m.Next(e))
		}
		if text(got) != text(minified) {
			t.Errorf("%s: minify\n%s\nwant\n%s", v.name, text(got), text(minified))
		}
		var expanded []Entry
		err := ReadList(json.NewDecoder(strings.NewReader(v.minified)), true, bounds(100, 1<<20),
			func(e Entry) error { expanded = append(expanded, e); return nil })
		if err != nil {
			t.Fatal(err)
		}
		want := source
		if v.expanded != "" {
			want = list(t, v.expanded)
		}
		if text(expanded) != text(want) {
			t.Errorf("%s: expand\n%s\nwant\n%s", v.name, text(expanded), text(want))
		}
	}
}

// R-COMPOSER-005: the bounds: the count of versions, an entry as read, an entry as expanded; what is no list of entries is refused.
func TestR_COMPOSER_005_ReadListIsBounded(t *testing.T) {
	b := bounds(3, 64)
	read := func(doc string, minified bool) error {
		return ReadList(json.NewDecoder(strings.NewReader(doc)), minified, b, func(Entry) error { return nil })
	}
	if err := read(`[{"a":1},{"a":2},{"a":3}]`, true); err != nil {
		t.Errorf("three versions: %v", err)
	}
	if err := read(`[{"a":1},{"a":2},{"a":3},{"a":4}]`, true); !untrusted.IsTooLarge(err) {
		t.Errorf("four versions: %v", err)
	}
	long := strings.Repeat("x", 50)
	if err := read(`[{"a":"`+long+`x"}]`, false); err != nil {
		t.Errorf("an entry of 58 bytes: %v", err)
	}
	if err := read(`[{"a":"`+long+strings.Repeat("x", 10)+`"}]`, false); !untrusted.IsTooLarge(err) {
		t.Errorf("an entry of 67 bytes: %v", err)
	}
	// Each minified entry is small; the third expands to 69 bytes.
	if err := read(`[{"a":"`+long[:20]+`"},{"b":"`+long[:20]+`"},{"c":"`+long[:10]+`"}]`, true); !untrusted.IsTooLarge(err) {
		t.Errorf("an expansion past the bound: %v", err)
	}
	deep := `[{"a":` + strings.Repeat("[", 70) + strings.Repeat("]", 70) + `}]`
	if err := ReadList(json.NewDecoder(strings.NewReader(deep)), false, bounds(3, 1<<10), func(Entry) error { return nil }); !untrusted.IsTooLarge(err) {
		t.Errorf("an entry nested 71 deep: %v", err)
	}
	for _, doc := range []string{`{}`, `[1]`, `["a"]`, `[[1]]`, `[{"a":1}`, `[{"a":1},]`, "[{\"a\":\"\xff\"}]", `[{"a":1} x]`} {
		if err := read(doc, true); !untrusted.IsRefused(err) {
			t.Errorf("%q: %v, want refused", doc, err)
		}
	}
}

// R-COMPOSER-005, Q-COMPOSER-56: the versions of a list are bounded together, by their members and by their text, each counted as expanded
// and refused before it is built: Grow hears of the entries within the bounds alone, before visit has them. The text counted is the text
// AppendJSON writes, over keys that are escaped, dropped and set again. Unit, about 10 ms; a list of 40 versions, 2 KB.
func TestR_COMPOSER_005_TheVersionsOfAListAreBoundedTogether(t *testing.T) {
	const versions, members = 40, 50
	var b strings.Builder
	b.WriteString(`[{"version":"0"`)
	for i := range members - 1 {
		fmt.Fprintf(&b, `,"<k%d>\"":%d`, i, i)
	}
	b.WriteString("}")
	for i := 1; i < versions; i++ {
		if i%2 == 1 {
			fmt.Fprintf(&b, `,{"version":"%d","<k7>\"":"__unset"}`, i)
		} else {
			fmt.Fprintf(&b, `,{"version":"%d","<k7>\"":"back"}`, i)
		}
	}
	doc := b.String() + "]"
	read := func(minified bool, doc string, b Bounds) (visited, grown, text int, err error) {
		b.Grow = func(n int) error { grown += n; return nil }
		err = ReadList(json.NewDecoder(strings.NewReader(doc)), minified, b, func(e Entry) error {
			visited++
			text += len(e.AppendJSON(nil))
			return nil
		})
		return visited, grown, text, err
	}
	const all = versions*members - versions/2 // every second version lacks a member
	free := bounds(versions, 1<<20)
	visited, grown, size, err := read(true, doc, free)
	if err != nil || visited != versions || grown != all {
		t.Fatalf("%d versions of %d members, %v; want %d of %d", visited, grown, err, versions, all)
	}
	// The same list written whole is held to the same sums.
	var whole []Entry
	if err := ReadList(json.NewDecoder(strings.NewReader(doc)), true, free, func(e Entry) error { whole = append(whole, e); return nil }); err != nil {
		t.Fatal(err)
	}
	full := "[" + strings.TrimSuffix(strings.ReplaceAll(text(whole), "\n", ","), ",") + "]"
	for _, form := range []struct {
		name     string
		minified bool
		doc      string
	}{{"minified", true, doc}, {"whole", false, full}} {
		for _, c := range []struct {
			name           string
			members, bytes int
			key            errs.BoundKey
			visited        int
		}{
			{"the bounds just reached", all, size, errs.BoundKey{}, versions},
			{"a member too many", all - 1, size, errs.BoundUpstreamDocumentValues, versions - 1},
			{"a byte too many", all, size - 1, errs.BoundUpstreamDocumentBytes, versions - 1},
			{"a small bound of members", 5*members - 2, size, errs.BoundUpstreamDocumentValues, 5},
		} {
			b := free
			b.Members, b.Bytes = c.members, c.bytes
			visited, _, _, err := read(form.minified, form.doc, b)
			got, over := errs.BoundOf(err)
			if visited != c.visited || over != (c.visited < versions) || got.Key != c.key || over && !untrusted.IsTooLarge(err) {
				t.Errorf("%s, %s: %d versions, then %v (%s); want %d", form.name, c.name, visited, err, got.Key, c.visited)
			}
		}
	}
	stop := errors.New("no room")
	stopped := free
	stopped.Grow = func(int) error { return stop }
	if err := ReadList(json.NewDecoder(strings.NewReader(doc)), true, stopped, func(Entry) error { t.Error("an entry past Grow's refusal"); return nil }); err != stop { //nolint:errorlint // returned as it is
		t.Errorf("Grow's refusal came back as %v", err)
	}
}

// R-COMPOSER-005: Identical is PHP's === over json_decode's values.
func TestR_COMPOSER_005_ValuesCompareAsPHPComparesThem(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{`1`, `1`, true},
		{`1`, `1.0`, false},
		{`1.0`, `1e0`, true},
		{`-0`, `0`, true},
		{`-0.0`, `0.0`, true},
		{`9223372036854775807`, `9.223372036854775807e18`, false},
		{`9223372036854775808`, `9.223372036854775808e18`, true},
		{`"a"`, `"\u0061"`, true},
		{`"a"`, `"A"`, false},
		{`[1,2]`, `{"0":1,"1":2}`, true},
		{`[1,2]`, `{"1":2,"0":1}`, false},
		{`{"a":1,"b":2}`, `{"b":2,"a":1}`, false},
		{`{"a":1,"a":2}`, `{"a":2}`, true},
		{`{"05":1}`, `{"5":1}`, false},
		{`{"-0":1}`, `{"0":1}`, false},
		{`{"-1":1}`, `{"-1":1}`, true},
		{`null`, `false`, false},
		{`[]`, `{}`, true},
		{`true`, ` true `, true},
		{`{`, `{`, true},
		{`{`, `}`, false},
	} {
		if got := Identical(json.RawMessage(c.a), json.RawMessage(c.b)); got != c.want {
			t.Errorf("%s === %s = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

// R-COMPOSER-005: whatever the document, ReadList answers or refuses within its bounds and never panics; a list it reads minifies and
// expands back to its members (the library's own round trip can move a key that comes back to the end).
func FuzzR_COMPOSER_005_ReadList(f *testing.F) {
	for _, v := range vectors {
		f.Add(v.source, false)
		f.Add(v.minified, true)
	}
	f.Add(`[{"a":"__unset"},[],{"b":{"0":1}}]`, true)
	f.Fuzz(func(t *testing.T, doc string, minified bool) {
		var es []Entry
		err := ReadList(json.NewDecoder(strings.NewReader(doc)), minified, bounds(50, 4<<10),
			func(e Entry) error {
				if e.Size() > 4<<10 || e.Size() != len(e.AppendJSON(nil)) {
					t.Fatalf("an entry of %d bytes, %d written", e.Size(), len(e.AppendJSON(nil)))
				}
				es = append(es, e)
				return nil
			})
		if err != nil {
			if !untrusted.IsRefused(err) && !untrusted.IsTooLarge(err) {
				t.Fatalf("%v", err)
			}
			return
		}
		var m Minifier
		x := NewExpander(bounds(50, 1<<20))
		for i, e := range es {
			if hasUnsetValue(e) {
				return // the library's own limit: a value "__unset" is removed by the expansion
			}
			got, err := x.Next(m.Next(e))
			if err != nil || !sameEntry(got, e) {
				t.Fatalf("entry %d: %s became %s (%v)", i, e.AppendJSON(nil), got.AppendJSON(nil), err)
			}
		}
	})
}

func hasUnsetValue(e Entry) bool {
	for _, m := range e {
		if isUnset(m.Value) {
			return true
		}
	}
	return false
}

// sameEntry compares two entries as PHP's == compares the arrays: the same keys with identical values.
func sameEntry(a, b Entry) bool {
	if len(a) != len(b) {
		return false
	}
	for _, m := range a {
		if v, ok := b.Get(m.Key); !ok || !Identical(m.Value, v) {
			return false
		}
	}
	return true
}

// R-COMPOSER-005: a package of 20,000 versions is read and expanded one entry at a time; the expander holds one entry whatever the count.
func TestR_COMPOSER_005_TheExpanderHoldsOneEntry(t *testing.T) {
	var doc bytes.Buffer
	doc.WriteString(`[{"name":"a/b","version":"0.0.0","type":"library","license":["MIT"]}`)
	for i := 1; i < 20_000; i++ {
		fmt.Fprintf(&doc, `,{"version":"0.0.%d"}`, i)
	}
	doc.WriteString("]")
	n := 0
	err := ReadList(json.NewDecoder(&doc), true, bounds(20_000, 1<<20), func(e Entry) error {
		if v, _ := e.Get("version"); string(v) != fmt.Sprintf(`"0.0.%d"`, n) || len(e) != 4 {
			t.Fatalf("entry %d: %s", n, e.AppendJSON(nil))
		}
		n++
		return nil
	})
	if err != nil || n != 20_000 {
		t.Fatalf("%d entries, %v", n, err)
	}
}
