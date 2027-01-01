package remote

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// free is a meter of work no guard counts.
func free() *workmem.Meter { return NewMeter(context.Background()) }

// listOf is head, n times entry separated by commas, and tail; a # in the entry is its number.
func listOf(head, entry string, n int, tail string) []byte {
	entries := make([]string, n)
	for i := range entries {
		entries[i] = strings.ReplaceAll(entry, "#", strconv.Itoa(i))
	}
	return []byte(head + strings.Join(entries, ",") + tail)
}

// foreignList is a list of an upstream's document: the most entries Quader reads of it, how the document starts, the least an entry
// says, how the document ends, and its reader.
type foreignList struct {
	bound             int
	head, entry, tail string
	read              func(doc []byte) error
}

func foreignLists() map[string]foreignList {
	const max = 64 << 20
	version := func(doc []byte) error { _, err := VersionListBounded(doc, max, MaxLeaves, free()); return err }
	index := func(doc []byte) error { _, err := ParseIndex(doc, max, free()); return err }
	page := func(doc []byte) error { _, err := ParsePage(doc, max, free()); return err }
	discovery := func(doc []byte) error { _, err := ParseDiscovery(doc); return err }
	vulns := func(doc []byte) error { _, err := ParseVulnIndex(doc, max, free()); return err }
	const pages = 1000 // for MaxCatalogPages, whose entries are many; the bounds of a page and of a search are the mirror's tests
	catalog := func(doc []byte) error {
		return CatalogIndex(doc, max, pages, free(), func(CatalogPageRef) error { return nil })
	}
	half := string(listOf(`{"items":[{"@id":"p","items":[`, `{}`, MaxLeaves/2, `]},{"items":[`))
	return map[string]foreignList{
		"versions":                    {MaxLeaves, `{"versions":[`, `""`, `]}`, version},
		"pages of an index":           {MaxPages, `{"items":[`, `{"@id":"p","lower":"1","upper":"2"}`, `]}`, index},
		"leaves of a page":            {MaxLeaves, `{"items":[`, `{}`, `]}`, page},
		"leaves over an index' pages": {MaxLeaves / 2, half, `{}`, `]}]}`, index},
		"resources":                   {MaxServiceResources, `{"resources":[`, `{}`, `]}`, discovery},
		"types of a resource":         {MaxServiceResources, `{"resources":[{"@type":[`, `""`, `]}]}`, discovery},
		"vulnerability pages":         {MaxVulnEntries, `[`, `{"@name":"v#","@id":"https://h.test/"}`, `]`, vulns},
		"pages of a catalog":          {pages, `{"items":[`, `{}`, `]}`, catalog},
	}
}

// TestR_NUGET_015_AnEntryPastAListsBoundIsNotDecoded (Q-NUGET-83, Q-NUGET-107, Q-NUGET-264, Q-NUGET-66300): a list is read entry by entry, and the entry after
// its bound is refused before it is decoded, which the broken JSON there shows; the refusal carries the bound as Quader's own, so a
// failed download names Quader and is not tried again (R-CUR-034). Before, each list was decoded whole and counted afterwards.
func TestR_NUGET_015_AnEntryPastAListsBoundIsNotDecoded(t *testing.T) {
	for name, l := range foreignLists() {
		if name == "types of a resource" {
			continue // the text of a resource is copied whole, then its types are read one by one: the next test
		}
		err := l.read(listOf(l.head, l.entry, l.bound, `,{broken`))
		e, ok := errs.As(err)
		b, bounded := errs.BoundOf(err)
		if !ok || e.Kind != errs.UpstreamFailed || !bounded || b.Key != errs.BoundUpstreamListEntries || b.Value != b.Limit+1 {
			t.Errorf("%s: %v (bound %+v), want the upstream's document refused at Quader's bound", name, err, b)
		}
		// One entry fewer and the reader gets to the broken one, which is the upstream's fault.
		err = l.read(listOf(l.head, l.entry, l.bound-1, `,{broken`))
		if _, bounded := errs.BoundOf(err); err == nil || bounded {
			t.Errorf("%s: a broken entry within the bound: %v", name, err)
		}
	}
}

// TestR_NUGET_015_AListOfAMillionBytesOfNothingCostsItsBound (Q-NUGET-263): 1 MB of empty entries costs what the entries up to the bound cost,
// not what all of them would. Before, a page of leaves cost 48 MB, an index of pages 130 MB and a service index 203 MB. The first bound
// compares two reads of one build, so it holds under the race detector as it does without it; the second is what a read may cost in a
// production build, with what the race detector adds per entry (race_on_test.go).
func TestR_NUGET_015_AListOfAMillionBytesOfNothingCostsItsBound(t *testing.T) {
	const text = 8 << 20 // copies of a text of 1 MB: the types of a resource are cut out of the document before they are counted
	for name, l := range foreignLists() {
		cost := func(entries int) uint64 {
			doc := listOf(l.head, l.entry, entries, l.tail)
			var err error
			used := crafted.Allocated(func() { err = l.read(doc) })
			if _, bounded := errs.BoundOf(err); !bounded {
				t.Errorf("%s: %d entries: %v", name, entries, err)
			}
			return used
		}
		atBound, million := cost(l.bound+1), cost(1<<20/(len(l.entry)+1))
		if million > atBound+text {
			t.Errorf("%s: 1 MB of entries allocates %d bytes, the entries up to the bound %d", name, million, atBound)
		}
		perEntry := raceObjectBytes
		if l.entry == `""` {
			perEntry = raceStringBytes
		}
		if limit := uint64(20<<20 + l.bound*perEntry); million > limit {
			t.Errorf("%s: %d bytes allocated, want at most %d (race detector: %v)", name, million, limit, raceEnabled)
		}
	}
}

// TestR_ARCH_028_ADocumentOfTooManyValuesIsRefusedBeforeItIsRead: the members no list counts are bounded with the document.
func TestR_ARCH_028_ADocumentOfTooManyValuesIsRefusedBeforeItIsRead(t *testing.T) {
	doc := listOf(`{"items":[{"x":[`, `0`, 2_000_001, `]}]}`)
	for name, l := range foreignLists() {
		err := l.read(doc)
		if b, ok := errs.BoundOf(err); !ok || b.Key != errs.BoundUpstreamDocumentValues {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// guard is a memory guard of limit bytes.
type guard struct{ limit, held, most int64 }

var errNoRoom = errors.New("no room")

func (g *guard) ChargeWork(_ context.Context, n int64) (func(), error) {
	if g.held+n > g.limit {
		return nil, errNoRoom
	}
	g.held += n
	g.most = max(g.most, g.held)
	return func() { g.held -= n }, nil
}

// TestR_ARCH_005_WhatIsReadOfARegistrationIsCharged (Q-NUGET-265): the inflated text and what is built from it are charged while they are
// read, a replica without room refuses the read with the guard's own error, and Release gives everything back, a kept member's part and a
// left-out one's alike.
func TestR_ARCH_005_WhatIsReadOfARegistrationIsCharged(t *testing.T) {
	entry := `{"catalogEntry":{"version":"1.0.0","description":"` + strings.Repeat("d", 1000) + `"}}`
	doc := listOf(`{"items":[`, entry, 1000, `]}`) // 1 MB, a few KB gzip-coded
	read := func(g *guard) (*Budget, error) {
		ctx := workmem.With(context.Background(), g)
		b := NewBudget(ctx, 64<<20)
		part := b.Part(ctx)
		leaves, err := part.Page(gz(t, doc))
		if err == nil {
			err = NewCollector("a", part.Meter()).Add(leaves)
		}
		if err != nil {
			part.Release()
			return b, err
		}
		b.Keep(part)
		return b, nil
	}
	g := &guard{limit: 1 << 30}
	b, err := read(g)
	if err != nil {
		t.Fatal(err)
	}
	if text := int64(len(doc)); g.held < 3*text || g.held > 6*text {
		t.Errorf("%d bytes are charged for a text of %d", g.held, text)
	}
	b.Release()
	if g.held != 0 {
		t.Errorf("%d bytes stay charged", g.held)
	}
	for _, limit := range []int64{1 << 20, g.most - 1} { // while it inflates; while the leaves are converted
		small := &guard{limit: limit}
		b, err := read(small)
		b.Release()
		if !errors.Is(err, errNoRoom) || small.held != 0 {
			t.Errorf("a replica with room for %d bytes: %v, %d stay charged", limit, err, small.held)
		}
	}
}

// TestR_NUGET_047_AStoredFeedIsToldFromAListByItsFirstBytes: what a remote member handed over is told apart without inflating it.
func TestR_NUGET_047_AStoredFeedIsToldFromAListByItsFirstBytes(t *testing.T) {
	feed, list := []byte("\n<?xml version=\"1.0\"?><feed/>"), []byte(` {"versions":[]}`)
	for name, tc := range map[string]struct {
		doc  []byte
		want bool
	}{"feed": {feed, true}, "feed, gzip": {gz(t, feed), true}, "list": {list, false}, "list, gzip": {gz(t, list), false}, "broken gzip": {gz(t, feed)[:8], false}} {
		if StoredXML(tc.doc) != tc.want {
			t.Errorf("%s: want %v", name, tc.want)
		}
	}
}

// TestR_CUR_034_ADocumentNestedTooDeepIsNoListTooLong: a reader that says how many entries it reads says so of the entries alone: a
// document of one entry nested deeper than Quader reads names the levels, with the mark a failed download takes. Microseconds, 200 bytes.
func TestR_CUR_034_ADocumentNestedTooDeepIsNoListTooLong(t *testing.T) {
	deep := strings.Repeat("[", 65) + strings.Repeat("]", 65)
	m := NewMeter(t.Context())
	for what, read := range map[string]func() error{
		"registration index":  func() error { _, err := ParseIndex([]byte(`{"items":`+deep+`}`), 1<<20, m); return err },
		"registration page":   func() error { _, err := ParsePage([]byte(`{"items":`+deep+`}`), 1<<20, m); return err },
		"version list":        func() error { _, err := VersionListBounded([]byte(`{"versions":`+deep+`}`), 1<<20, 9, m); return err },
		"vulnerability index": func() error { _, err := ParseVulnIndex([]byte(deep), 1<<20, m); return err },
		"service index": func() error {
			_, err := ParseDiscovery([]byte(`{"version":"3.0.0","resources":` + deep + `}`))
			return err
		},
	} {
		err := read()
		e, _ := errs.As(err)
		if _, ok := errs.BoundIs(err, errs.BoundUpstreamDocumentDepth); !ok || e == nil || strings.Contains(e.Detail, "more than") || !strings.Contains(e.Detail, "nested deeper than 64 levels") {
			t.Errorf("R-CUR-034 the %s nested too deep is refused with %v", what, err)
		}
	}
}
