package vsx

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

// TestR_VSX_012_APageHoldsAtMostTheEntriesItWasAskedFor: a page of pageSize entries is read whole; one of an entry more is a 502 that
// carries Quader's own bound (remote-curation.md R-CUR-034), whatever the entry is. Unit, 100 objects of a few hundred bytes.
func TestR_VSX_012_APageHoldsAtMostTheEntriesItWasAskedFor(t *testing.T) {
	e := extension{ns: kitNamespace, name: kitName}
	full := slices.Repeat([]map[string]any{vsxtest.Object(kitUpstream, kitSpec(kitKept, ""), nil, kitPublished)}, pageSize)
	pg, err := readPage(e, 0, vsxtest.Page(0, pageSize+1, full...))
	if err != nil || len(pg.Extensions) != pageSize || pg.TotalSize != pageSize+1 {
		t.Fatalf("a full page: %d entries of %d, %v", len(pg.Extensions), pg.TotalSize, err)
	}
	_, err = readPage(e, 0, vsxtest.Page(0, pageSize+1, append(full, map[string]any{})...))
	want := errs.Bound{Key: errs.BoundUpstreamListEntries, Limit: pageSize, Value: pageSize + 1}
	if b, ok := errs.BoundOf(err); codeOf(err) != errs.CodeUpstreamError || !ok || b != want {
		t.Errorf("a page of an entry more: %v (bound %+v, %v)", err, b, ok)
	}
}

// TestR_VSX_012_APageIsReadByItsMembersNames: a page is one JSON object, each member read named once; members nobody reads are passed,
// and a page without a list is an empty one. Unit, documents of bytes.
func TestR_VSX_012_APageIsReadByItsMembersNames(t *testing.T) {
	e := extension{ns: kitNamespace, name: kitName}
	for _, c := range []struct {
		name, doc string
		ok        bool
	}{
		{"members nobody reads", `{"success":"","x":{"extensions":[{}]},"offset":0,"totalSize":0,"extensions":[],"y":[1,[2]]}`, true},
		{"no list", `{"offset":0,"totalSize":0}`, true},
		{"a list that is null", `{"offset":0,"totalSize":0,"extensions": null}`, true},
		{"the list twice", `{"offset":0,"totalSize":0,"extensions":[],"extensions":[]}`, false},
		{"a list of another type", `{"offset":0,"totalSize":0,"extensions":"none"}`, false},
		{"an offset of another type", `{"offset":"0","totalSize":0,"extensions":[]}`, false},
		{"an entry of another type", `{"offset":0,"totalSize":1,"extensions":["a"]}`, false},
		{"content after the page", `{"offset":0,"totalSize":0,"extensions":[]}{}`, false},
		{"a page cut short", `{"offset":0,"totalSize":0,"extensions":[`, false},
		{"no object", `[]`, false},
	} {
		pg, err := readPage(e, 0, []byte(c.doc))
		if c.ok != (err == nil) || !c.ok && codeOf(err) != errs.CodeUpstreamError || len(pg.Extensions) != 0 {
			t.Errorf("%s: %+v, %v; want it read: %v", c.name, pg, err, c.ok)
		}
	}
}

// TestR_VSX_012_APageOfCountlessEntriesIsRefusedBeforeItIsBuilt: an entry of three bytes is an object of about 500 in memory, so the
// count is refused before the entries past it are decoded. Unit, a page of 1 MB, which is what is tested.
func TestR_VSX_012_APageOfCountlessEntriesIsRefusedBeforeItIsBuilt(t *testing.T) {
	const entries = 350_000
	doc := []byte(`{"offset":0,"totalSize":1,"extensions":[` + strings.Repeat("{},", entries) + `{}]}`)
	var err error
	used := crafted.Allocated(func() { _, err = readPage(extension{ns: kitNamespace, name: kitName}, 0, doc) })
	if b, ok := errs.BoundOf(err); !ok || b.Limit != pageSize {
		t.Fatalf("a page of %d entries: %v (bound %+v, %v)", entries+1, err, b, ok)
	}
	t.Logf("%d bytes allocated for a page of %d", used, len(doc))
	if used > 4<<20 { // every entry built is over 170 MB
		t.Errorf("%d bytes allocated for a page of %d", used, len(doc))
	}
}
