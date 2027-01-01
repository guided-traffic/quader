package npm

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_NPM_049_ASearchTakesTheHitsItAskedFor (Q-NUGET-66300): of a registry that answers more packages than were asked for the search takes those, and the
// next page begins behind them. Unit, three packages, microseconds.
func TestR_NPM_049_ASearchTakesTheHitsItAskedFor(t *testing.T) {
	u := formattest.SearchedUpstream(t, publicRegistryUpstream, nil, "https://registry.npmjs.org/-/v1/search?text=kit&size=2&from=0",
		`{"total":9,"objects":`, `{"package":{"name":"kit-%d","version":"1.0.0","keywords":["a"]}}`, 2, `}`)
	p := formattest.CheckSearchAnswer(t, func(ctx context.Context) (discover.SearchPage, error) {
		return remoteAdapter{}.Search(ctx, u, discover.SearchQuery{Text: "kit", Limit: 2})
	}, "kit-0", "kit-1")
	if p.Done || discover.Offset(p.Cursor) != 2 || p.Total != 9 {
		t.Errorf("the page is %+v, want the next one behind the two", p)
	}
}
