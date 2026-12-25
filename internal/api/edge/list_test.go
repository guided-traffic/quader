package edge_test

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/edge/edgetest"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_API_011_AListHoldsItsFiltersToTheirBounds: a search text (q, keyword) holds at most 256 characters, counted as characters and
// not as bytes, and every filter is UTF-8 without a NUL; a filter that is no search text may be longer. The refusal names the parameter
// and comes before the cursor is read. Unit tier, at most 1,000 bytes a request, microseconds.
func TestR_API_011_AListHoldsItsFiltersToTheirBounds(t *testing.T) {
	spec := edge.ListSpec{Filters: []string{"q", "keyword", "path", "repository"}}
	for _, c := range []struct {
		name, param, value string
		status             int // 0: taken
	}{
		{"a text at the bound", "q", strings.Repeat("a", 256), 0},
		{"a text at the bound in two bytes a character", "q", strings.Repeat("ü", 256), 0},
		{"a text above the bound", "q", strings.Repeat("a", 257), 422},
		{"a keyword at the bound", "keyword", strings.Repeat("k", 256), 0},
		{"a keyword above the bound", "keyword", strings.Repeat("k", 257), 422},
		{"a long path", "path", strings.Repeat("p/", 500), 0},
		{"a long list of names", "repository", strings.Repeat("web/npm,", 40), 0},
		{"a text with a NUL", "q", "a\x00b", 400},
		{"a path with a NUL", "path", "a\x00b", 400},
		{"a text that is no UTF-8", "q", "a\xffb", 400},
		{"a name that is no UTF-8", "repository", "web/\xc3", 400},
	} {
		// The cursor belongs to no request, so a value that is taken fails on it: the filters are refused first.
		_, err := edge.ParseList(httptest.NewRequest("GET", "/x?cursor=e30&"+url.Values{c.param: {"x", c.value}}.Encode(), nil), spec,
			edgetest.Paging(config.API{PageSizeDefault: 50, PageSizeMax: 500}))
		e, ok := errs.As(err)
		if !ok {
			t.Fatalf("%s: %v", c.name, err)
		}
		if c.status == 0 {
			if e.Code != errs.CodeInvalidCursor {
				t.Errorf("%s: %v, want the value taken and the cursor refused", c.name, err)
			}
			continue
		}
		code := map[int]string{400: errs.CodeInvalid, 422: errs.CodeValidation}[c.status]
		p, _ := errs.ProblemOf(err, "id", "/x")
		if p.Status != c.status || p.Code != code || len(p.Errors) != 1 || p.Errors[0].Pointer != c.param {
			t.Errorf("%s: %d %s %+v, want %d %s at %s", c.name, p.Status, p.Code, p.Errors, c.status, code, c.param)
		}
		if c.status == 422 && !strings.Contains(p.Detail, "must be at most 256 characters") {
			t.Errorf("%s: %q names no bound", c.name, p.Detail)
		}
	}
}
