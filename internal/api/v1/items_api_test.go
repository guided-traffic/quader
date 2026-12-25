package v1

import (
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge/edgetest"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/items"
)

func TestR_STOR_017_MaxDepthIsBoundedAndNeverWraps(t *testing.T) {
	parse := func(query string) (int, int, error) {
		t.Helper()
		lq, err := ParseList(httptest.NewRequest("GET", "/children?"+query, nil), childrenListSpec(), edgetest.Paging(apiCfg()))
		if err != nil {
			t.Fatal(err)
		}
		cq, err := childrenQuery(lq)
		if err != nil {
			status, _, _ := problemOf(t, err)
			return 0, status, err
		}
		return cq.MaxDepth, 0, nil
	}
	for _, v := range []string{"0", "1", strconv.Itoa(items.MaxListDepth)} {
		if got, _, err := parse("recursive=true&maxDepth=" + v); err != nil || strconv.Itoa(got) != v {
			t.Errorf("maxDepth=%s: %d, %v", v, got, err)
		}
	}
	// 2^31 and 2^32 wrapped to a negative or zero int32 depth before the bound.
	for v, want := range map[string]int{"-1": 422, strconv.Itoa(items.MaxListDepth + 1): 422, "2147483648": 422, "4294967296": 422, "x": 400} {
		if _, status, err := parse("recursive=true&maxDepth=" + v); status != want {
			t.Errorf("maxDepth=%s: status %d, %v; want %d", v, status, err, want)
		}
	}
}

func TestR_STOR_017_FilesFalseListsTheFoldersAlone(t *testing.T) {
	parse := func(query string) (files.ChildrenQuery, error) {
		t.Helper()
		lq, err := ParseList(httptest.NewRequest("GET", "/children?"+query, nil), childrenListSpec(), edgetest.Paging(apiCfg()))
		if err != nil {
			t.Fatal(err)
		}
		return childrenQuery(lq)
	}
	if cq, err := parse(""); err != nil || cq.FoldersOnly || !cq.Folders {
		t.Errorf("default: %+v, %v", cq, err)
	}
	if cq, err := parse("files=false"); err != nil || !cq.FoldersOnly || !cq.Folders {
		t.Errorf("files=false: %+v, %v", cq, err)
	}
	for q, want := range map[string]int{"files=false&folders=false": 422, "files=no": 400} {
		if _, err := parse(q); err == nil {
			t.Errorf("%s: accepted", q)
		} else if status, _, _ := problemOf(t, err); status != want {
			t.Errorf("%s: status %d, want %d", q, status, want)
		}
	}
}
