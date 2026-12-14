package v1

import (
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/items"
)

func TestR_STOR_017_MaxDepthIsBoundedAndNeverWraps(t *testing.T) {
	parse := func(query string) (int, int, error) {
		t.Helper()
		lq, err := ParseList(httptest.NewRequest("GET", "/children?"+query, nil), childrenListSpec(), apiCfg())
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
	for _, v := range []string{"-1", strconv.Itoa(items.MaxListDepth + 1), "2147483648", "4294967296", "x"} {
		if _, status, err := parse("recursive=true&maxDepth=" + v); status != 400 {
			t.Errorf("maxDepth=%s: status %d, %v; want 400", v, status, err)
		}
	}
}

func TestR_STOR_017_FilesFalseListsTheFoldersAlone(t *testing.T) {
	parse := func(query string) (files.ChildrenQuery, error) {
		t.Helper()
		lq, err := ParseList(httptest.NewRequest("GET", "/children?"+query, nil), childrenListSpec(), apiCfg())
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
	for _, q := range []string{"files=false&folders=false", "files=no"} {
		if _, err := parse(q); err == nil {
			t.Errorf("%s: accepted", q)
		} else if status, _, _ := problemOf(t, err); status != 400 {
			t.Errorf("%s: status %d", q, status)
		}
	}
}
