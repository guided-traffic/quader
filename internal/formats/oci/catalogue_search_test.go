package oci

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_OCI_038_ASearchTakesTheHitsItAskedFor (Q-NUGET-66300): of an operator that answers more images than were asked for the search takes
// those; Docker Hub's next page is the one it names, Quay's begins behind them. Unit, three images each, microseconds.
func TestR_OCI_038_ASearchTakesTheHitsItAskedFor(t *testing.T) {
	for name, c := range map[string]struct{ base, address, before, entry, after string }{
		"Docker Hub": {
			"https://registry-1.docker.io/", "https://hub.docker.com/v2/search/repositories/?page=1&page_size=2&query=kit",
			`{"count":9,"next":"https://hub.docker.com/2","results":`, `{"repo_name":"acme/kit%d"}`, `}`,
		},
		"Quay": {
			"https://quay.io/", "https://quay.io/api/v1/find/repositories?page=1&query=kit",
			`{"has_additional":false,"results":`, `{"kind":"repository","name":"kit%d","namespace":{"name":"acme"}}`, `}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			u := formattest.SearchedUpstream(t, c.base, nil, c.address, c.before, c.entry, 2, c.after)
			p := formattest.CheckSearchAnswer(t, func(ctx context.Context) (discover.SearchPage, error) {
				return remoteAdapter{}.Search(ctx, u, discover.SearchQuery{Text: "kit", Limit: 2})
			}, "acme/kit0", "acme/kit1")
			if p.Done || discover.Offset(p.Cursor) != 2 {
				t.Errorf("the page is %+v, want the next one at 2", p)
			}
		})
	}
}
