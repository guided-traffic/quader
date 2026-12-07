package nuget

import (
	"context"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/search"
)

// handleAutocomplete serves GET <feed>/autocomplete (R-NUGET-011). Both forms run on the road of
// the search (R-NUGET-010): the q form is a search whose words match the ID alone
// (search.FieldName, Q-NUGET-172), the id form a search for that one ID whose hit lists the
// versions (Q-NUGET-173). The read scope, the include and exclude patterns, the exposure of the
// endpoint, the delivery rules of a remote, its forwarding to the upstream's autocomplete
// resource (R-NUGET-016) and the merge of a virtual repository's members (R-NUGET-018) therefore
// decide an autocomplete answer exactly as they decide a search.
func (f *Format) handleAutocomplete(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	cfg := f.replicaOf(rq.Host).cfg.Search
	p, err := search.ParseAutocomplete(rq.URL.Query(), search.Limits{DefaultTake: cfg.DefaultTake, MaxTake: cfg.MaxTake, MaxSkip: cfg.MaxSkip})
	if err != nil {
		return err
	}
	st, err := searchStoreOf(rq.Host)
	if err != nil {
		return err
	}
	var (
		hits  []rows.SearchHit
		total int
	)
	if !p.NoMatch {
		if hits, total, err = f.searchRunner(rq)(ctx, rq, st, p); err != nil {
			return err
		}
	}
	body, err := search.RenderAutocomplete(p, total, hits)
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", jsonContentType)
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err = w.Write(body)
	return err
}
