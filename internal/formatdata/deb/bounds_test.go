package deb

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/membertag"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_DEB_009_ASuitesArchitecturesAreCountedOnce: a suite lists the configured architectures and those of its files, each once, and
// all is none of them.
func TestR_DEB_009_ASuitesArchitecturesAreCountedOnce(t *testing.T) {
	l := newListing()
	l.configure([]byte(`["amd64","ppc64el","arm64"]`))
	for _, k := range []indexKey{{"stable", "main", "amd64"}, {"stable", "main", "all"}, {"stable", "main", "riscv64"}, {"stable", "contrib", "riscv64"}, {"testing", "main", "s390x"}} {
		l.sums[k] = indexSum{Paragraphs: 1}
	}
	if a, c := l.architectures("stable"), l.components("stable"); a != 4 || c != 2 {
		t.Errorf("stable lists %d architectures in %d components, want 4 in 2", a, c)
	}
	if a, c := l.architectures("new"), l.components("new"); a != 3 || c != 0 {
		t.Errorf("a suite without files lists %d architectures in %d components, want the 3 configured in none", a, c)
	}
}

// TestR_DEB_009_AnIndexIsHeldWithTheFilesOfAll: an index is its architecture's files and those of all together. A file of an architecture
// is held to the bounds in its own index, a file of all in that of every architecture of its component, and the refusal names the one
// that is full.
func TestR_DEB_009_AnIndexIsHeldWithTheFilesOfAll(t *testing.T) {
	const most = 10
	bounds := indexSum{Paragraphs: most, Bytes: 100 * most}
	key := func(arch string) indexKey { return indexKey{"stable", "main", arch} }
	for _, c := range []struct {
		name  string
		sums  map[string]indexSum
		grew  string
		full  string
		bound string
	}{
		{"both at their bounds", map[string]indexSum{"amd64": {6, 600}, "all": {4, 400}}, "amd64", "", ""},
		{"one paragraph more", map[string]indexSum{"amd64": {7, 600}, "all": {4, 400}}, "amd64", "amd64", "paragraphs"},
		{"one byte more", map[string]indexSum{"amd64": {6, 601}, "all": {4, 400}}, "amd64", "amd64", "bytes"},
		{"another index that is full", map[string]indexSum{"amd64": {1, 1}, "arm64": {most + 1, 1}}, "amd64", "", ""},
		{"all beside a full architecture", map[string]indexSum{"amd64": {1, 1}, "arm64": {most, 1}, "all": {1, 1}}, "all", "arm64", "paragraphs"},
		{"all alone", map[string]indexSum{"all": {1, 100*most + 1}}, "all", "all", "bytes"},
	} {
		l := newListing()
		for a, s := range c.sums {
			l.sums[key(a)] = s
		}
		l.sums[indexKey{"stable", "contrib", "all"}] = indexSum{Paragraphs: 5 * most}
		err := l.indexesFit([]indexKey{key(c.grew)}, bounds)
		if c.full == "" {
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
			}
			continue
		}
		e, ok := errs.As(err)
		if !ok || e.Code != errs.CodeDebIndexFull || e.Extensions["architecture"] != c.full || e.Extensions["bound"] != c.bound {
			t.Errorf("%s: %v %+v, want %s full by its %s", c.name, err, e, c.full, c.bound)
		}
	}
}

// TestR_DEB_009_AFullIndexSaysWhatHelps: the refusal names the index, the limit and whose it is, and what helps.
func TestR_DEB_009_AFullIndexSaysWhatHelps(t *testing.T) {
	for want, has := range map[string]indexSum{
		"(500,000 packages)":                    {Paragraphs: 500_001},
		"(1,073,741,824 bytes of control data)": {Bytes: 1<<30 + 1},
	} {
		err := indexFull(indexKey{"stable", "main", "amd64"}, has, readerBounds)
		if err == nil {
			t.Fatalf("%+v is taken", has)
		}
		for _, part := range []string{want, "The index of stable/main for amd64 is full", "The limit is Quader's own", "Nothing was stored", "a file in the trash still counts", "another suite or component"} {
			if !strings.Contains(err.Error(), part) {
				t.Errorf("the refusal does not say %q: %v", part, err)
			}
		}
	}
	if err := indexFull(indexKey{}, readerBounds, readerBounds); err != nil {
		t.Errorf("an index at the bounds: %v", err)
	}
}

// TestR_DEB_009_WhatIsCountedIsWhatTheReadersRead: the sizes of an index's files are the bytes of its Packages, so an index at the bound is
// read whole, one file more is not, and two members at half of the packages a merge keeps go into one index. Bounds of a few files.
func TestR_DEB_009_WhatIsCountedIsWhatTheReadersRead(t *testing.T) {
	const files = 4
	member := func(name string) ([]byte, int64) {
		var listed index.Plain
		var sum int64
		for i := range files {
			b := rows.Binary{
				Package: fmt.Sprintf("%s%d", name, i), Version: "1.0-1", Architecture: "amd64", Size: int64(10 * (i + 1)), Path: fmt.Sprintf("pool/p/%s%d_1.0-1_amd64.deb", name, i),
				Control: fmt.Sprintf("Package: %s%d\nVersion: 1.0-1\nArchitecture: amd64\nDescription: a\n longer line\n .\n end\n", name, i),
			}
			n, err := indexBytes(b)
			if err != nil {
				t.Fatal(err)
			}
			sum += n
			p, err := index.Paragraph(rows.IndexEntry{
				Package: b.Package, Version: b.Version, Architecture: b.Architecture, Control: b.Control, Filename: b.Path, Size: b.Size,
				MD5: strings.Repeat("a", 32), SHA256: strings.Repeat("b", 64),
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := listed.Paragraph(p); err != nil {
				t.Fatal(err)
			}
		}
		plain := listed.Bytes()
		if int64(len(plain)) != sum-1 { // the last paragraph has no line after it
			t.Fatalf("the files count %d bytes, their index has %d", sum, len(plain))
		}
		return plain, sum
	}
	seen := index.NewSeen(2 * files)
	merge := func(plain []byte, most int64) error {
		w, err := index.NewPackagesWriter(io.Discard, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = index.MergeMember(context.Background(), w, seen, membertag.Of(1), untrusted.Limit(bytes.NewReader(plain), most), func(string, string) bool { return true }, nil)
		return err
	}
	for _, name := range []string{"a", "b"} {
		plain, sum := member(name)
		if err := merge(plain, sum); err != nil {
			t.Errorf("a member at its bounds does not merge: %v", err)
		}
	}
	plain, sum := member("c")
	if err := merge(plain, sum); err == nil {
		t.Error("a third member at half of a merge's packages goes in")
	}
	if _, err := io.ReadAll(untrusted.Limit(bytes.NewReader(plain), sum-2)); err == nil {
		t.Error("an index past the bound is read")
	}
}

type sumsTx struct{ meta.TxState }

// TestR_DEB_009_ARefusedUnitCountsNothing: what a unit of a copy listed is forgotten with its savepoint, and what came before stays.
func TestR_DEB_009_ARefusedUnitCountsNothing(t *testing.T) {
	g, tx := &group{}, &sumsTx{}
	at := []rows.Coordinate{{Suite: "stable", Component: "main"}}
	k := indexKey{"stable", "main", "amd64"}
	first := tx.Mark()
	g.count(tx, 1, "amd64", 100, at, false)
	mark := tx.Mark()
	g.count(tx, 1, "amd64", 50, at, false)
	g.count(tx, 2, "amd64", 50, at, false)
	tx.Discard(mark)
	if got := pendingOf(tx, 1)[k]; got != (indexSum{1, 100}) || pendingOf(tx, 2) != nil {
		t.Errorf("after the refused unit the transaction counts %+v and %v", got, pendingOf(tx, 2))
	}
	g.count(tx, 1, "amd64", 100, at, true)
	if add, take, grew := splitChanges(pendingOf(tx, 1)); len(add)+len(take)+len(grew) != 0 {
		t.Errorf("a file that came and went changes %v %v %v", add, take, grew)
	}
	tx.Discard(first)
	if pendingOf(tx, 1) != nil {
		t.Error("the first unit is counted after its savepoint went")
	}
}

// TestR_DEB_009_ChangesAreAddedAndTaken: an index that loses anything has its row and is updated, the others are added, and only one that
// holds more afterwards is held to the bounds.
func TestR_DEB_009_ChangesAreAddedAndTaken(t *testing.T) {
	k := func(arch string) indexKey { return indexKey{"stable", "main", arch} }
	add, take, grew := splitChanges(map[indexKey]indexSum{k("a"): {1, 10}, k("b"): {-1, -10}, k("c"): {0, 5}, k("d"): {0, -5}, k("e"): {-1, 5}, k("f"): {}})
	if !slices.Equal(add, []indexKey{k("a"), k("c")}) || !slices.Equal(take, []indexKey{k("b"), k("d"), k("e")}) || !slices.Equal(grew, []indexKey{k("a"), k("c"), k("e")}) {
		t.Errorf("added %v, taken %v, grew %v", add, take, grew)
	}
}
