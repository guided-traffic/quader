package conan

import (
	"context"
	"net/http"
	"sort"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
)

// The bounds of the recipe search (Q-CONAN-18): the references of one answer, and the references a statement reads.
const (
	maxReferences  = 10_000
	referencesPage = 2_000
)

// The parameters of the recipe search.
const (
	queryPattern    = "q"
	queryIgnoreCase = "ignorecase"
)

// handleSearch is GET v2/conans/search?q=<pattern>[&ignorecase=False] (R-CONAN-006): the references that match the pattern (R-CONAN-003)
// and that the caller may read, a remote's its upstream's (query.go), a virtual's every member's (virtual_read.go). A range of a recipe's
// requires is resolved by the client from q=<name>/*, so the answer is whole or a refusal; one made without an upstream is marked partial.
func (f *Format) handleSearch(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	q := rq.URL.Query()
	p := refs.CompilePattern(q.Get(queryPattern), refs.IgnoreCase(q.Get(queryIgnoreCase), q.Has(queryIgnoreCase)))
	var found []refs.Ref
	partial := false
	switch rq.RepoRef().Class {
	case formats.Virtual:
		found, partial, err = virtualSearch(ctx, rq, st, p)
	case formats.Remote:
		var all, away bool
		if all, err = readAccess(ctx, rq); err == nil {
			away, err = keptAway(ctx, rq, rq.RepoRef(), p)
		}
		if err == nil {
			found, partial, err = searchUpstream(ctx, rq, st, p, all, away)
		}
	default:
		var all bool
		if all, err = readAccess(ctx, rq); err == nil {
			found, err = searchRows(ctx, rq, st, p, all)
		}
	}
	if err != nil {
		return err
	}
	if partial {
		w.Header().Set("Cache-Status", cacheStatusPartial)
	}
	body, err := renderReferences(found)
	if err != nil {
		return err
	}
	return writeJSON(w, rq, body)
}

// searchRows are the references of the repository's rows the pattern matches and the caller may read, read page by page and no further than
// the first past the bound.
func searchRows(ctx context.Context, rq *formats.Request, st Store, p refs.Pattern, all bool) ([]refs.Ref, error) {
	from, to := p.Names()
	if from == to {
		return nil, nil
	}
	var out []refs.Ref
	for after := (rows.Reference{Name: from}); ; {
		page, err := st.References(ctx, rq.RepoRef().ID, after, to, referencesPage)
		if err != nil {
			return nil, err
		}
		hits := make([]refs.Ref, 0, len(page))
		for _, x := range page {
			if r, err := refs.ParseVersionText(x.Name, x.Version); err == nil && p.Match(r) {
				hits = append(hits, r)
			}
		}
		ok, err := readable(ctx, rq, hits, all)
		if err != nil {
			return nil, err
		}
		for i, r := range hits {
			if ok[i] {
				out = append(out, r)
			}
		}
		if len(out) > maxReferences {
			return nil, searchTooLarge()
		}
		if len(page) < referencesPage {
			return out, nil
		}
		after = page[len(page)-1]
	}
}

// renderReferences is the body of the recipe search: the references as Conan writes them, by name and then in Conan's order of versions
// (Q-CONAN-47).
func renderReferences(list []refs.Ref) ([]byte, error) {
	type keyed struct {
		ref refs.Ref
		key string
	}
	ks := make([]keyed, len(list))
	for i, r := range list {
		ks[i] = keyed{r, string(refs.VersionKey(r.VersionText()))}
	}
	sort.Slice(ks, func(i, j int) bool {
		if ks[i].ref.Name != ks[j].ref.Name {
			return ks[i].ref.Name < ks[j].ref.Name
		}
		return ks[i].key < ks[j].key
	})
	out := make([]string, len(ks))
	for i, k := range ks {
		out[i] = k.ref.String()
	}
	return encode(map[string]any{"results": out})
}

// searchTooLarge is the refusal of a pattern that matches more references than an answer holds.
func searchTooLarge() error {
	return errs.E(errs.Invalid, errs.CodeConanSearchTooLarge,
		"The pattern matches more than 10000 references; name more of the reference.")
}
