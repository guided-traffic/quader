package cargo

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CARGO_018_ASearchTakesTheHitsItAskedFor (Q-NUGET-66300): of a registry that answers more crates than were asked for the search takes those, and the
// next page begins behind them. Unit, three crates, microseconds.
func TestR_CARGO_018_ASearchTakesTheHitsItAskedFor(t *testing.T) {
	u := formattest.SearchedUpstream(t, kitUpstream, map[string][]byte{UpstreamDiscoveryPath: []byte(`{"dl":"https://dl.kit.test/","api":"https://api.kit.test"}`)},
		"https://api.kit.test/api/v1/crates?per_page=2&q=kit", `{"meta":{"total":9},"crates":`, `{"name":"kit-%d","max_version":"1.0.0"}`, 2, `}`)
	p := formattest.CheckSearchAnswer(t, func(ctx context.Context) (discover.SearchPage, error) {
		return remoteAdapter{}.Search(ctx, u, discover.SearchQuery{Text: "kit", Limit: 2})
	}, "kit_0", "kit_1")
	if p.Done || discover.Offset(p.Cursor) != 2 || p.Total != 9 {
		t.Errorf("the page is %+v, want the next one behind the two", p)
	}
}
