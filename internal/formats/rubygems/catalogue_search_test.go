package rubygems

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_GEMS_018_ASearchReadsAPageWithinItsWindow (Q-NUGET-66300): of a page of more gems than the window of a search the first are read and what is behind
// them is passed. Unit, 31 gems of some 20 bytes, microseconds.
func TestR_GEMS_018_ASearchReadsAPageWithinItsWindow(t *testing.T) {
	u := formattest.SearchedUpstream(t, kitUpstream, nil, kitUpstream+pathSearch+"?page=1&query=tools", ``, `{"name":"kit-%d","version":"1.0.0"}`, searchWindow, ``)
	p := formattest.CheckSearchAnswer(t, func(ctx context.Context) (discover.SearchPage, error) {
		return remoteAdapter{}.Search(ctx, u, discover.SearchQuery{Text: "tools", Limit: 2})
	}, "kit-0", "kit-1")
	if p.Done || p.Total != -1 {
		t.Errorf("the page is %+v, want no total and a next one", p)
	}
}
