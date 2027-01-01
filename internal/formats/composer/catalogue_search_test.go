package composer

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_COMPOSER_018_ASearchReadsAPageWithinItsWindow (Q-NUGET-66300): of a page of more packages than the window of a search the first are read, what is behind
// them is passed, and the next call goes on on the page. Unit, 101 results of some 20 bytes, under a millisecond.
func TestR_COMPOSER_018_ASearchReadsAPageWithinItsWindow(t *testing.T) {
	u := formattest.SearchedUpstream(t, kitUpstream, map[string][]byte{UpstreamDiscoveryPath: []byte(`{"metadata-url":"/p2/%package%.json","search":"/search.json?s=%query%"}`)},
		kitUpstream+"search.json?s=tools", `{"total":900,"results":`, `{"name":"kit/p%d"}`, searchWindow, `}`)
	p := formattest.CheckSearchAnswer(t, func(ctx context.Context) (discover.SearchPage, error) {
		return remoteAdapter{f: New()}.Search(ctx, u, discover.SearchQuery{Text: "tools", Limit: 2})
	}, "kit/p0", "kit/p1")
	if p.Done || p.Total != 900 {
		t.Errorf("the page is %+v, want 900 in all and a next one", p)
	}
}
