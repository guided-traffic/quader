package conan

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CONAN_020_ASearchReadsReferencesUpToItsBound (Q-CONAN-34970): the recipe search takes no number of hits, so the catalogue reads
// the references of its answer up to the bound, each charged before it is read, ranks those and says that there are more; a lookup by name
// reads the same way and is refused past the bound, as a part of the versions is no list of them. The bound is lowered to three references. Unit, answers below a kilobyte.
func TestR_CONAN_020_ASearchReadsReferencesUpToItsBound(t *testing.T) {
	lowered(t, &maxAnswerEntries, 3)
	const base = "https://conan.example.com/"
	u := formattest.SearchedUpstream(t, base, nil, base+"v2/conans/search?q=%2Akit%2A", `{"results":`, `"acme-kit%d/1.%d.0"`, 3, `}`)
	p := formattest.CheckSearchAnswer(t, func(ctx context.Context) (discover.SearchPage, error) {
		return remoteAdapter{}.Search(ctx, u, discover.SearchQuery{Text: "kit", Limit: 2})
	}, "acme-kit0", "acme-kit1")
	if p.Done || p.Total != 3 {
		t.Errorf("the page is %+v, want three names and a next page", p)
	}
	last, err := (remoteAdapter{}).Search(t.Context(), u, discover.SearchQuery{Text: "kit", Limit: 2, Cursor: p.Cursor})
	if err != nil || len(last.Hits) != 1 || !last.Done || !last.Truncated {
		t.Errorf("the last page is %+v, %v; want one name, the end, and that the upstream has more", last, err)
	}

	lookup := func(n int) (info discover.PackageInfo, charged, left int64, err error) {
		names := make([]string, n)
		for i := range names {
			names[i] = fmt.Sprintf("acme-kit/1.%d.0", i)
		}
		u := &cannedUpstream{base: u.Base(), answers: map[string]*discover.Response{
			base + "v2/conans/search?q=acme-kit%2F%2A": {Status: http.StatusOK, Body: conantest.ResultsJSON(names...)},
		}}
		var l formattest.WorkLedger
		info, err = (remoteAdapter{}).Package(l.In(t.Context()), u, "acme-kit", discover.VersionsRequest{Limit: 10})
		return info, l.Charged, l.Held, err
	}
	if info, charged, left, err := lookup(3); err != nil || info.Total != 3 || charged == 0 || left != 0 {
		t.Errorf("the lookup: %+v, %v, %d bytes charged and %d left", info, err, charged, left)
	}
	if _, _, left, err := lookup(4); upstreamCode(err) != errs.CodeUpstreamError || left != 0 {
		t.Errorf("a lookup past the bound: %v, %d bytes left, want it refused", err, left)
	}
}
