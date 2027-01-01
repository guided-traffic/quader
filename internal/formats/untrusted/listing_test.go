package untrusted_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// TestR_ARCH_028_AListingTakesItsFirstEntries: ReadListing decodes the first entries of a list and the members it is asked for, counts the
// others without regard to their shape, and tells no list from an empty one; a document that is not of the shape or goes on after its value
// is the caller's error. Unit, documents of a few dozen bytes, microseconds.
func TestR_ARCH_028_AListingTakesItsFirstEntries(t *testing.T) {
	unusable := errors.New("unusable")
	for _, c := range []struct {
		name, doc, list string
		rows            []int
		listed, total   int
		err             error
	}{
		{"fewer than asked for", `{"total":7,"rows":[1]}`, "rows", []int{1}, 1, 7, nil},
		{"more than asked for, of any shape", `{"rows":[1,2,"x",{"y":[3]}],"other":{"rows":[9]},"TOTAL":7}`, "rows", []int{1, 2}, 4, 7, nil},
		{"the document itself", ` [1,2,3]`, "", []int{1, 2}, 3, 0, nil},
		{"an empty list", `{"rows":[]}`, "rows", nil, 0, 0, nil},
		{"null", `{"rows" : null,"total":7}`, "rows", nil, -1, 7, nil},
		{"no list", `{"total":7}`, "rows", nil, -1, 7, nil},
		{"two lists", `{"rows":[1],"rows":[2,3]}`, "rows", []int{1, 2}, 3, 0, nil},
		{"another value for the list", `{"rows":{}}`, "rows", nil, 0, 0, unusable},
		{"an entry of another shape", `{"rows":[1,"x"]}`, "rows", nil, 0, 0, unusable},
		{"a member of another shape", `{"total":"x","rows":[]}`, "rows", nil, 0, 0, unusable},
		{"a document that goes on", `{"rows":[]}{}`, "rows", nil, 0, 0, unusable},
		{"a document that ends early", `{"rows":[1,2,3`, "rows", nil, 0, 0, unusable},
		{"a document nested too deep", `{"rows":[1,2,` + strings.Repeat("[", 1000) + strings.Repeat("]", 1000) + `]}`, "rows", nil, 0, 0, unusable},
	} {
		total := 0
		rows, listed, err := untrusted.ReadListing[int]([]byte(c.doc),
			untrusted.Listing{List: c.list, First: 2, Members: map[string]any{"total": &total}, Unusable: unusable}, workmem.NewMeter(t.Context(), 0))
		if !slices.Equal(rows, c.rows) || listed != c.listed || !errors.Is(err, c.err) || err == nil && total != c.total {
			t.Errorf("%s: %v of %d, total %d, %v; want %v of %d, total %d, %v", c.name, rows, listed, total, err, c.rows, c.listed, c.total, c.err)
		}
	}
	if _, _, err := untrusted.ReadListing[int]([]byte(`{}x`), untrusted.Listing{List: "rows"}, workmem.NewMeter(t.Context(), 0)); !untrusted.IsRefused(err) {
		t.Errorf("without an error of the caller's: %v, want the refusal", err)
	}
}

// TestR_ARCH_005_AListingIsChargedByTheEntry: the document is charged before it is read and each entry taken before it is decoded, none
// that is passed; the guard's refusal is returned as it is. Unit, documents of a few dozen bytes, microseconds.
func TestR_ARCH_005_AListingIsChargedByTheEntry(t *testing.T) {
	read := func(l *formattest.WorkLedger, doc string) error {
		m := workmem.NewMeter(l.In(t.Context()), 0)
		defer m.Release()
		_, _, err := untrusted.ReadListing[[]string]([]byte(doc), untrusted.Listing{First: 2, Unusable: errors.New("unusable")}, m)
		return err
	}
	entry := `["a","b"]`
	var l formattest.WorkLedger
	doc := "[" + entry + "," + entry + "," + entry + "]"
	if err := read(&l, doc); err != nil || l.Asked != 3 || l.Charged != int64(len(doc))+2*workmem.JSONCost([]byte(entry)) || l.Held != 0 {
		t.Errorf("%v, %d charges of %d bytes, %d left; want the document and two entries, none left", err, l.Asked, l.Charged, l.Held)
	}
	for grants := range l.Asked {
		err := read(&formattest.WorkLedger{Refuse: true, Grants: grants}, doc)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy {
			t.Errorf("without room after %d charges: %v, want server_busy", grants, err)
		}
	}
}
