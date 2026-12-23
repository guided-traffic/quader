package untrusted_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

func wantBound(t *testing.T, err error, key errs.BoundKey, limit, value int64) {
	t.Helper()
	if b, ok := errs.BoundOf(err); !untrusted.IsTooLarge(err) || !ok || b != (errs.Bound{Key: key, Limit: limit, Value: value}) {
		t.Errorf("%v with the bound %+v, want too large with %s, %d of at most %d", err, b, key, value, limit)
	}
}

// R-ARCH-028: a text is counted before its first piece is handed over, and at its bound every piece is the one bytes.Split returns, in
// order, without a copy. Microseconds; the refused text is 1 MB of line feeds made here.
func TestR_ARCH_028_ATextIsCountedBeforeItIsWalked(t *testing.T) {
	walk := func(doc, sep string, max int, opts ...untrusted.TextOption) (got []string, err error) {
		err = untrusted.WalkText([]byte(doc), sep, max, func(p []byte) error {
			got = append(got, string(p))
			return nil
		}, opts...)
		return got, err
	}
	for _, c := range []struct {
		name, doc, sep string
		pieces         int
	}{
		{"lines", "a\nb\n\nc", "\n", 4},
		{"a last line feed ends an empty piece", "a\n", "\n", 2},
		{"an empty text is one piece", "", "\n", 1},
		{"paragraphs", "P:a\nV:1\n\nP:b\n\n", "\n\n", 3},
	} {
		got, err := walk(c.doc, c.sep, c.pieces)
		if err != nil || len(got) != c.pieces || !slices.Equal(got, strings.Split(c.doc, c.sep)) {
			t.Errorf("%s: %q, %v", c.name, got, err)
		}
		got, err = walk(c.doc, c.sep, c.pieces-1)
		if len(got) != 0 {
			t.Errorf("%s above its bound: %q were handed over", c.name, got)
		}
		wantBound(t, err, errs.BoundUpstreamDocumentLines, int64(c.pieces-1), int64(c.pieces))
	}

	if got, err := walk("ab\nabc\na", "\n", 9, untrusted.PieceBytes(3)); err != nil || len(got) != 3 {
		t.Errorf("a piece at the bound of its length: %q, %v", got, err)
	}
	if got, err := walk("ab\nabc\na", "\n", 9, untrusted.PieceBytes(2)); !untrusted.IsTooLarge(err) || !slices.Equal(got, []string{"ab"}) {
		t.Errorf("a piece past the bound of its length: %q, %v", got, err)
	}
	stop := errors.New("stop")
	if err := untrusted.WalkText([]byte("a\nb"), "\n", 2, func([]byte) error { return stop }); err != stop { //nolint:errorlint // returned as it is
		t.Errorf("an error of the callback: %v", err)
	}

	doc := bytes.Repeat([]byte("\n"), 1_000_000)
	var err error
	used := crafted.Allocated(func() {
		err = untrusted.WalkText(doc, "\n", 1000, func([]byte) error { return nil })
	})
	wantBound(t, err, errs.BoundUpstreamDocumentLines, 1000, 1_000_001)
	if used > uint64(len(doc))/10 {
		t.Errorf("the refusal allocated %d bytes for a text of %d", used, len(doc))
	}
}

// R-ARCH-028: a list and an object are read entry by entry; the one above the bound is refused before it is decoded, which its broken
// text shows, and before the callback sees it. Microseconds, a few bytes each.
func TestR_ARCH_028_AListIsReadEntryByEntry(t *testing.T) {
	type entry struct{ V int }
	array := func(doc string, max int) (got []int, err error) {
		dec := json.NewDecoder(strings.NewReader(doc))
		err = untrusted.WalkArray(dec, max, func() error {
			var e entry
			err := dec.Decode(&e)
			got = append(got, e.V)
			return err
		})
		return got, err
	}
	if got, err := array(`[{"V":1}, {"V":2} ,{"V":3}]`, 3); err != nil || !slices.Equal(got, []int{1, 2, 3}) {
		t.Errorf("at the bound: %v, %v", got, err)
	}
	if got, err := array(`[]`, 0); err != nil || got != nil {
		t.Errorf("an empty list at a bound of none: %v, %v", got, err)
	}
	got, err := array(`[{"V":1},{"V":2},{"V":broken`, 2)
	if !slices.Equal(got, []int{1, 2}) {
		t.Errorf("above the bound the callback saw %v", got)
	}
	wantBound(t, err, errs.BoundUpstreamListEntries, 2, 3)

	object := func(doc string, max int) (keys []string, versions []int, err error) {
		dec := json.NewDecoder(strings.NewReader(doc))
		err = untrusted.WalkObject(dec, max, func(key string) error {
			keys = append(keys, key)
			if key != "versions" {
				return nil // nothing read: the walk passes the value
			}
			return untrusted.WalkArray(dec, 2, func() error {
				var v int
				err := dec.Decode(&v)
				versions = append(versions, v)
				return err
			})
		})
		return keys, versions, err
	}
	const doc = `{"a" : {"versions":[9,[9]]}, "versions" : [1,2], "b":1e999, "a": "x"}`
	keys, versions, err := object(doc, 4)
	if err != nil || !slices.Equal(keys, []string{"a", "versions", "b", "a"}) || !slices.Equal(versions, []int{1, 2}) {
		t.Errorf("an object at its bound: %q, %v, %v", keys, versions, err)
	}
	keys, _, err = object(doc, 3)
	if len(keys) != 3 {
		t.Errorf("above the bound the callback saw %q", keys)
	}
	wantBound(t, err, errs.BoundUpstreamListEntries, 3, 4)

	stop := errors.New("stop")
	dec := json.NewDecoder(strings.NewReader(`[1]`))
	if err := untrusted.WalkArray(dec, 1, func() error { return stop }); err != stop { //nolint:errorlint // returned as it is
		t.Errorf("an error of the callback: %v", err)
	}
	for _, doc := range []string{``, `null`, `{}`, `7`, `[1`, `[1 2]`, `[1}`, `[1,]`, `[tru]`} {
		dec := json.NewDecoder(strings.NewReader(doc))
		if err := untrusted.WalkArray(dec, 9, func() error { return nil }); !untrusted.IsRefused(err) {
			t.Errorf("%q as a list: %v, want refused", doc, err)
		}
	}
	for _, doc := range []string{``, `null`, `[]`, `{"a"`, `{"a":1`, `{"a" 1}`, `{1:1}`, `{"a":1]`} {
		dec := json.NewDecoder(strings.NewReader(doc))
		if err := untrusted.WalkObject(dec, 9, func(string) error { return nil }); !untrusted.IsRefused(err) {
			t.Errorf("%q as an object: %v, want refused", doc, err)
		}
	}
	// A failure of the reader under the decoder is no fault of the document.
	broken := errors.New("the store broke off")
	dec = json.NewDecoder(io.MultiReader(strings.NewReader(`[1,`), failingReader{broken}))
	if err := untrusted.WalkArray(dec, 9, func() error { return nil }); !errors.Is(err, broken) || untrusted.IsRefused(err) {
		t.Errorf("a broken source: %v", err)
	}
	dec = json.NewDecoder(untrusted.Limit(strings.NewReader(`[1,2,3]`), 3))
	if err := untrusted.WalkArray(dec, 9, func() error { return nil }); !untrusted.IsTooLarge(err) {
		t.Errorf("a document past its bytes: %v", err)
	}
}

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

// R-ARCH-028: a value nobody reads is passed without being held: while 1 MiB of it goes by, less than a tenth of it is live, and the
// decoder stands behind it. About 5 ms; the value is made here as it is read.
func TestR_ARCH_028_ASkippedValueIsNotHeld(t *testing.T) {
	const entry = `{"name":"requests","files":[1,true,null,"a"]},`
	const entries = 1<<20/len(entry) + 1
	src := &liveReader{chunk: strings.Repeat(entry, 100), left: entries / 100}
	dec := json.NewDecoder(io.MultiReader(strings.NewReader("["), src, strings.NewReader(`0] "next"`)))
	src.start()
	if err := untrusted.SkipValue(dec); err != nil {
		t.Fatal(err)
	}
	if src.samples < 4 || src.peak > 1<<20/10 {
		t.Errorf("%d bytes were live at one of %d moments of the walk", src.peak, src.samples)
	}
	var next string
	if err := dec.Decode(&next); err != nil || next != "next" {
		t.Errorf("behind the value: %q, %v", next, err)
	}
	for _, doc := range []string{`"a"`, `null`, `1e999`, `[]`, `{"a":{"b":[]}}`} {
		dec := json.NewDecoder(strings.NewReader(doc))
		if err := untrusted.SkipValue(dec); err != nil || dec.InputOffset() != int64(len(doc)) {
			t.Errorf("%s: %v at byte %d", doc, err, dec.InputOffset())
		}
	}
	for _, doc := range []string{``, `[1`, `[}`, `{"a":}`} {
		if err := untrusted.SkipValue(json.NewDecoder(strings.NewReader(doc))); !untrusted.IsRefused(err) {
			t.Errorf("%q: %v, want refused", doc, err)
		}
	}
}

// liveReader hands out its chunk left times and notes, every fifty chunks, how many bytes are live beyond those of its start.
type liveReader struct {
	chunk         string
	left, samples int
	rest          string
	base, peak    uint64
}

func (r *liveReader) start() { r.base = live() }

func (r *liveReader) Read(p []byte) (int, error) {
	if r.rest == "" {
		if r.left == 0 {
			return 0, io.EOF
		}
		if r.left--; r.left%50 == 0 {
			r.samples++
			if n := live(); n > r.base {
				r.peak = max(r.peak, n-r.base)
			}
		}
		r.rest = r.chunk
	}
	n := copy(p, r.rest)
	r.rest = r.rest[n:]
	return n, nil
}

func live() uint64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// R-ARCH-028, R-CUR-034: a document of more values than the bound names the bound as Quader's own.
func TestR_ARCH_028_TheBoundOfValuesNamesItself(t *testing.T) {
	err := untrusted.CheckJSON([]byte(`[1,2,3]`), untrusted.Limits{JSONMembers: 3})
	wantBound(t, err, errs.BoundUpstreamDocumentValues, 3, 4)
}
