package pub

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_PUB_017_ASearchReadsAPageWithinItsWindow (Q-NUGET-66300): of a page of more packages than the window of a search the first are read, and the search says
// that there are more. Unit, eleven names, microseconds.
func TestR_PUB_017_ASearchReadsAPageWithinItsWindow(t *testing.T) {
	u := formattest.SearchedUpstream(t, kitUpstream, nil, kitUpstream+pathSearch+"?q=the+tools", `{"packages":`, `{"package":"kit_%d"}`, searchWindow, `}`)
	p := formattest.CheckSearchAnswer(t, func(ctx context.Context) (discover.SearchPage, error) {
		return remoteAdapter{}.Search(ctx, u, discover.SearchQuery{Text: "the tools", Limit: 2})
	}, "kit_0", "kit_1")
	if p.Done || p.Total != -1 {
		t.Errorf("the page is %+v, want no total and a next one", p)
	}
}
