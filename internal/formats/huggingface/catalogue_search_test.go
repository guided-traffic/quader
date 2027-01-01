package huggingface

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_HF_048_ASearchTakesTheHitsItAskedFor (Q-NUGET-66300): of a Hub that answers more models than were asked for the search takes those. Unit, two models,
// microseconds.
func TestR_HF_048_ASearchTakesTheHitsItAskedFor(t *testing.T) {
	u := formattest.SearchedUpstream(t, "https://huggingface.co/", nil, "https://huggingface.co/api/models?limit=1&search=kit", ``, `{"id":"acme/kit-%d"}`, 1, ``)
	formattest.CheckSearchAnswer(t, func(ctx context.Context) (discover.SearchPage, error) {
		return remoteAdapter{}.Search(ctx, u, discover.SearchQuery{Text: "kit", Limit: 1})
	}, "acme/kit-0")
}
