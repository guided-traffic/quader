package ansible

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_ANS_047_ASearchTakesTheHitsItAskedFor (Q-NUGET-66300): of a Galaxy that answers more collections than were asked for the search takes those, and the
// next page begins behind them. Unit, three collections, microseconds.
func TestR_ANS_047_ASearchTakesTheHitsItAskedFor(t *testing.T) {
	u := formattest.SearchedUpstream(t, "https://galaxy.ansible.com/api/", map[string][]byte{RootDocument + "\x00" + documentVariant: recordedGalaxy(t, "gal-root.json")},
		"https://galaxy.ansible.com/api/v3/plugin/ansible/search/collection-versions/?is_highest=true&keywords=kit&limit=2&offset=0",
		`{"meta":{"count":9},"data":`, `{"collection_version":{"namespace":"acme","name":"kit%d","version":"1.0.0"}}`, 2, `}`)
	p := formattest.CheckSearchAnswer(t, func(ctx context.Context) (discover.SearchPage, error) {
		return remoteAdapter{}.Search(ctx, u, discover.SearchQuery{Text: "kit", Limit: 2})
	}, "acme.kit0", "acme.kit1")
	if p.Done || discover.Offset(p.Cursor) != 2 || p.Total != 9 {
		t.Errorf("the page is %+v, want the next one behind the two", p)
	}
}
