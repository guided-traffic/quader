package vsx

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_VSX_018_ASearchReadsAPageWithinItsWindow (Q-NUGET-66300): of a page of more extensions than were asked for the first are read and what is behind them is
// passed. Unit, 51 extensions of some 40 bytes, microseconds.
func TestR_VSX_018_ASearchReadsAPageWithinItsWindow(t *testing.T) {
	u := formattest.SearchedUpstream(t, catalogueBase, nil, catalogueBase+"api/-/search?includeAllVersions=false&offset=0&query=tools&size=50",
		`{"totalSize":900,"extensions":`, `{"namespace":"acme","name":"kit-%d","version":"1.0.0"}`, searchWindow, `}`)
	p := formattest.CheckSearchAnswer(t, func(ctx context.Context) (discover.SearchPage, error) {
		return remoteAdapter{}.Search(ctx, u, discover.SearchQuery{Text: "tools", Limit: 2})
	}, "acme.kit-0", "acme.kit-1")
	if p.Done || p.Total != 900 {
		t.Errorf("the page is %+v, want 900 in all and a next one", p)
	}
}
