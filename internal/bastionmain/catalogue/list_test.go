package catalogue

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// pagedList answers a list of total rows in the pages it is asked for. before runs as the page that begins at a row is asked for.
type pagedList struct {
	total  int
	before func(from int)
}

func (l pagedList) Get(_ context.Context, _, _, target string) (Answer, error) {
	u, err := url.Parse(target)
	if err != nil {
		return Answer{}, err
	}
	from, _ := strconv.Atoi(u.Query().Get("cursor")) // the first page has none
	limit, err := strconv.Atoi(u.Query().Get("limit"))
	if err != nil {
		return Answer{}, err
	}
	l.before(from)
	to, next := min(from+limit, l.total), "null"
	if to < l.total {
		next = `"` + strconv.Itoa(to) + `"`
	}
	rows := make([]string, 0, to-from)
	for i := from; i < to; i++ {
		rows = append(rows, l.row(i))
	}
	return Answer{Status: http.StatusOK, ContentType: "application/json", Body: []byte(`{"items":[` + strings.Join(rows, ",") + `],"nextCursor":` + next + `}`)}, nil
}

func (pagedList) row(i int) string { return fmt.Sprintf(`{"version":"1.0.%d"}`, i) }

// TestR_BAS_105_AListIsHeldWithinTheBoundOfADocument: the rows of a page are handed on before the next page is asked for; what is held of
// them stays within the bound of a document, and nothing of them once the list is above it. A list within the bound is one document of all
// its rows in their order, one above it is left out and counted, with every row handed on. Unit, milliseconds, bytes.
func TestR_BAS_105_AListIsHeldWithinTheBoundOfADocument(t *testing.T) {
	const bound = 1 << 10
	for _, c := range []struct {
		total   int
		leftOut bool
	}{{0, false}, {5, false}, {40, false}, {200, true}} {
		handed := 0
		b := New(Options{DocumentBytes: bound, Renderer: pagedList{total: c.total, before: func(from int) {
			if handed != from {
				t.Errorf("%d rows: the page from row %d is asked for with %d rows handed on", c.total, from, handed)
			}
		}}})
		r := &run{b: b, rd: reader{r: b.o.Renderer}, rep: &Report{}}
		w := &pieces{r: r, old: map[string]string{}, seen: map[string]bool{}, refs: map[string]bool{}}
		path := iface.CataloguePath{Kind: iface.CatalogueVersions, Package: "pkg_7Hd3kP8sV2"}
		doc := r.listDoc(w, path)
		found, err := r.rd.list(t.Context(), "/list", 10, func(rows []json.RawMessage) error {
			handed += len(rows)
			if err := doc.add(rows); err != nil {
				return err
			}
			held := 0
			for _, p := range doc.pages {
				held += len(p)
			}
			if held > bound || doc.above() && held > 0 {
				t.Errorf("%d rows: %d bytes are held after row %d, above the bound: %v", c.total, held, handed, doc.above())
			}
			return nil
		})
		if err == nil {
			err = doc.close()
		}
		if err != nil || !found || handed != c.total {
			t.Fatalf("%d rows: found %v, %d handed on: %v", c.total, found, handed, err)
		}
		if c.leftOut {
			if len(w.held) != 0 || r.rep.ListsLeftOut != 1 || r.leftOut != 1 {
				t.Errorf("%d rows: %d documents, %d lists left out", c.total, len(w.held), r.rep.ListsLeftOut)
			}
			continue
		}
		rows := make([]string, c.total)
		for i := range rows {
			rows[i] = pagedList{}.row(i)
		}
		want, err := NewDoc(path.String(), []byte(`{"items":[`+strings.Join(rows, ",")+`]}`))
		if err != nil {
			t.Fatal(err)
		}
		if len(w.held) != 1 || w.held[0].SHA256 != want.SHA256 || w.held[0].Size != want.Size || r.rep.ListsLeftOut != 0 {
			t.Errorf("%d rows: %d documents, want one of %d bytes", c.total, len(w.held), want.Size)
		}
	}
}
