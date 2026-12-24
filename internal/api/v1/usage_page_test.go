package v1

import (
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/usage"
)

// R-LIM-034 under R-API-010: the usage list pages by the place of a page's last row in a total order (the sort field, the name,
// the subject's kind and ID), not by a position. Pages of one row over rows that tie on the sort field and on the name, read in
// another order each time as the store's map hands them, return every row once in one order; a row of the first page that goes
// away before the second moves no row that stays out of the walk; a cursor of another sort or direction is refused. Unit, six rows,
// under a millisecond.
func TestR_LIM_034_TheUsageListPagesEveryRowOnce(t *testing.T) {
	row := func(kind limits.SubjectKind, ref, name string, requests int64) usageRow {
		return usageRow{name: name, order: orderByShown("", name), u: usage.SubjectUsage{Kind: kind, Ref: ref, Requests: requests}}
	}
	rows := []usageRow{
		row(limits.KindUser, "u1", "ann", 5), row(limits.KindTechnicalToken, "t1", "ann", 5), row(limits.KindUser, "u2", "ann", 5),
		row(limits.KindUser, "u3", "bob", 5), row(limits.KindCI, "c1", "web/app", 9), row(limits.KindAnonymous, "a1", "10.0.0.1", 0),
	}
	refs := func(rs []usageRow) []string {
		out := make([]string, len(rs))
		for i, r := range rs {
			out[i] = r.u.Ref
		}
		return out
	}
	// walk reads the list one page of limit rows at a time, the rows in another order on every read; drop is called after the
	// first page and answers the rows of the reads after it.
	walk := func(uq usageQuery, rows []usageRow, drop func([]usageRow) []usageRow) []string {
		var seen []string
		for read := 0; read <= len(rows); read++ {
			shuffled := append(slices.Clone(rows[read%len(rows):]), rows[:read%len(rows)]...)
			slices.Reverse(shuffled[:len(shuffled)/2])
			page, cursor := usagePage(shuffled, uq)
			seen = append(seen, refs(page)...)
			if cursor == "" {
				return seen
			}
			after, err := decodeUsageCursor(cursor, uq)
			if err != nil {
				t.Fatal(err)
			}
			uq.after = after
			if read == 0 && drop != nil {
				rows = drop(rows)
			}
		}
		t.Fatalf("the walk did not end: %v", seen)
		return nil
	}

	for _, c := range []struct {
		sort string
		asc  bool
		want []string
	}{
		{"requests", false, []string{"c1", "t1", "u1", "u2", "u3", "a1"}},
		{"requests", true, []string{"a1", "t1", "u1", "u2", "u3", "c1"}},
		{"name", true, []string{"a1", "t1", "u1", "u2", "u3", "c1"}},
		{"name", false, []string{"c1", "u3", "t1", "u1", "u2", "a1"}},
	} {
		uq := usageQuery{sort: c.sort, asc: c.asc, limit: 1}
		if got := walk(uq, rows, nil); !slices.Equal(got, c.want) {
			t.Errorf("sort=%s asc=%v: pages of one row read %v, want %v", c.sort, c.asc, got, c.want)
		}
		uq.limit = 2
		if got := walk(uq, rows, nil); !slices.Equal(got, c.want) {
			t.Errorf("sort=%s asc=%v: pages of two rows read %v, want %v", c.sort, c.asc, got, c.want)
		}
	}

	t.Run("a row of a read page that goes away moves no other row out of the walk", func(t *testing.T) {
		uq := usageQuery{sort: "requests", limit: 2}
		got := walk(uq, rows, func(rs []usageRow) []usageRow {
			return slices.DeleteFunc(slices.Clone(rs), func(r usageRow) bool { return r.u.Ref == "c1" })
		})
		if want := []string{"c1", "t1", "u1", "u2", "u3", "a1"}; !slices.Equal(got, want) {
			t.Fatalf("read %v, want %v", got, want)
		}
	})

	t.Run("a cursor of another sort or direction is refused", func(t *testing.T) {
		_, cursor := usagePage(rows, usageQuery{sort: "requests", limit: 1})
		for _, query := range []string{"sort=name", "sort=requests&order=asc", "sort=refused"} {
			_, err := parseUsageQuery(httptest.NewRequest("GET", "/api/v1/usage?"+query+"&cursor="+cursor, nil))
			if e, ok := errs.As(err); !ok || e.Code != errs.CodeInvalidCursor {
				t.Errorf("%s with a cursor of sort=requests: %v, want invalid_cursor", query, err)
			}
		}
		if uq, err := parseUsageQuery(httptest.NewRequest("GET", "/api/v1/usage?sort=requests&cursor="+cursor, nil)); err != nil ||
			uq.after == nil || uq.after.Ref != "c1" {
			t.Fatalf("the cursor of its own sort: %+v, %v", uq.after, err)
		}
	})
}

// A person looks for the name the list shows: a user's display name where it has one, without regard to case (Q-UI-2608). The export
// keeps the username. Go unit, five rows.
func TestR_LIM_034_TheUsageListSortsByTheNameItShows(t *testing.T) {
	var rows []usageRow
	for _, rep := range []map[string]any{
		{"kind": "user", "id": "amy", "name": "amy", "displayName": "Zora Kern"},
		{"kind": "user", "id": "zed", "name": "zed", "displayName": "alice Kern"},
		{"kind": "user", "id": "bob", "name": "bob", "displayName": nil},
		{"kind": "technicalToken", "id": "t1", "name": "Build", "account": "sa:ci"},
		{"kind": "user", "id": "abe", "name": "abe", "displayName": "Alice Kern"},
	} {
		name, order, text := subjectNames(rep)
		rows = append(rows, usageRow{name: name, order: order, text: text, u: usage.SubjectUsage{Kind: limits.KindUser, Ref: name}})
	}
	for _, asc := range []bool{true, false} {
		want := []string{"abe", "zed", "bob", "Build", "amy"}
		if !asc {
			slices.Reverse(want)
		}
		var got []string
		page, _ := usagePage(slices.Clone(rows), usageQuery{sort: "name", asc: asc, limit: 10})
		for _, r := range page {
			got = append(got, r.name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("ascending %v: %v, want %v", asc, got, want)
		}
	}
}

// TestR_API_011_TheUsageListsBoundTheirSearch: the usage lists read q beside ParseList and hold it to the same rules. Go unit, a request of
// 300 bytes, microseconds.
func TestR_API_011_TheUsageListsBoundTheirSearch(t *testing.T) {
	for _, c := range []struct {
		q      string
		status int // 0: taken
	}{{strings.Repeat("ü", 256), 0}, {strings.Repeat("a", 257), 422}, {"a\x00", 400}, {"\xff", 400}} {
		_, err := parseUsageQuery(httptest.NewRequest("GET", "/api/v1/usage?"+url.Values{"q": {c.q}}.Encode(), nil))
		if c.status == 0 {
			if err != nil {
				t.Errorf("a text of 256 characters: %v", err)
			}
			continue
		}
		if st, _, f := problemOf(t, err); st != c.status || len(f) != 1 || f[0].Pointer != "q" {
			t.Errorf("q of %d bytes: %d %+v, want %d at q", len(c.q), st, f, c.status)
		}
	}
}
