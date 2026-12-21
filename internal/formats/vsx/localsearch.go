package vsx

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/query"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

// The search of a local repository over its rows (R-VSX-030), which the gallery's query and Open VSX's search answer alike:
//
//	the store finds the extensions the words match ─▶ the order (orderHits) ─▶ those the caller may read and the view lists
//	─▶ the count and the page ─▶ the page's rows ─▶ the answer
//
// Quader counts no installs and takes no ratings (Q-VSX-22), so a sort by either is by relevance.

// hitOrder is what a search's hits are ordered by.
type hitOrder int

const (
	byRelevance hitOrder = iota
	byDate
	byDisplayName
	byPublisher
)

// orderHits orders the hits of a search. By relevance: the extension whose ID is the text, then those whose ID begins with it, then the
// rest, each group by ID. By date: the newest first unless ascending; by name and by publisher: A first unless descending. The ID decides
// between equals.
func orderHits(hits []rows.Hit, text string, by hitOrder, order query.SortOrder) {
	text = names.Fold(strings.TrimSpace(text))
	rank := func(h rows.Hit) int {
		switch {
		case text == "":
			return 0
		case h.Folded == text:
			return 0
		case strings.HasPrefix(h.Folded, text):
			return 1
		}
		return 2
	}
	slices.SortFunc(hits, func(a, b rows.Hit) int {
		c := 0
		switch by {
		case byDate:
			if c = b.PublishedAt.Compare(a.PublishedAt); order == query.Ascending {
				c = -c
			}
		case byDisplayName:
			c = strings.Compare(names.Fold(cmp.Or(a.DisplayName, a.Folded)), names.Fold(cmp.Or(b.DisplayName, b.Folded)))
			if order == query.Descending {
				c = -c
			}
		case byPublisher:
			an, _, _ := strings.Cut(a.Folded, ".")
			bn, _, _ := strings.Cut(b.Folded, ".")
			if c = strings.Compare(an, bn); order == query.Descending {
				c = -c
			}
		default:
			c = cmp.Compare(rank(a), rank(b))
		}
		return cmp.Or(c, strings.Compare(a.Folded, b.Folded))
	})
}

// extensionsOf are the extensions the hits name, in their order.
func extensionsOf(hits []rows.Hit) []extension {
	out := make([]extension, 0, len(hits))
	for _, h := range hits {
		ns, name, _ := strings.Cut(h.Folded, ".")
		out = append(out, extension{ns: ns, name: name})
	}
	return out
}

// localHits are the extensions of a local repository a search finds that the caller may read and the view lists, in no order.
func localHits(ctx context.Context, rq *formats.Request, st Store, s rows.Search) ([]rows.Hit, error) {
	hits, err := st.Search(ctx, rq.RepoRef().ID, s)
	if err != nil {
		return nil, err
	}
	es, err := readableExtensions(ctx, rq, extensionsOf(hits))
	if err != nil {
		return nil, err
	}
	if es, err = listedInView(ctx, rq, st, es, s.Platform); err != nil {
		return nil, err
	}
	kept := make(map[string]bool, len(es))
	for _, e := range es {
		kept[e.id()] = true
	}
	return slices.DeleteFunc(hits, func(h rows.Hit) bool { return !kept[h.Folded] }), nil
}

// localSearch is a search of rows: what it asks, and the order and the page of its hits.
type localSearch struct {
	rows.Search
	by           hitOrder
	order        query.SortOrder
	offset, size int
}

// gallerySearch reads a gallery's filter that names no extension.
func gallerySearch(flt query.Filter) localSearch {
	size := min(max(flt.PageSize, 1), maxSearchSize)
	s := localSearch{order: flt.SortOrder, offset: (max(flt.PageNumber, 1) - 1) * size, size: size}
	value := func(t query.FilterType) string {
		v, _ := flt.Value(t)
		return strings.TrimSpace(v)
	}
	s.Text, s.Category, s.Tag = value(query.SearchText), value(query.Category), value(query.Tag)
	switch flt.SortBy {
	case query.LastUpdatedDate, query.PublishedDate:
		s.by = byDate
	case query.Title:
		s.by = byDisplayName
	case query.PublisherName:
		s.by = byPublisher
	}
	return s
}

// restSearch reads the parameters of GET api/-/search that restSearchParams checked.
func restSearch(params url.Values, tp string) localSearch {
	s := localSearch{order: query.Descending}
	s.size, _ = strconv.Atoi(params.Get("size")) // restSearchParams wrote both
	s.offset, _ = strconv.Atoi(params.Get("offset"))
	if params.Get("sortBy") == "timestamp" {
		s.by = byDate
	}
	if params.Get("sortOrder") == "asc" {
		s.order = query.Ascending
	}
	s.Text, s.Category, s.Platform = strings.TrimSpace(params.Get("query")), strings.TrimSpace(params.Get("category")), tp
	return s
}

// page is the page of the hits in the search's order, and how many hits there are.
func (s localSearch) page(hits []rows.Hit) ([]extension, int) {
	orderHits(hits, s.Text, s.by, s.order)
	total := len(hits)
	return extensionsOf(hits[min(s.offset, total):min(s.offset+s.size, total)]), total
}

// listedInView keeps the extensions of which an endpoint's view lists a version (of the platform given), so that the count and the pages
// tell nothing of the others (R-EP-018). Without a view every one the search found has a live version.
func listedInView(ctx context.Context, rq *formats.Request, st Store, es []extension, tp string) ([]extension, error) {
	if formats.DocumentView(rq) == nil || len(es) == 0 {
		return es, nil
	}
	ids := make([]string, len(es))
	for i, e := range es {
		ids[i] = e.id()
	}
	ls, err := st.Extensions(ctx, nil, rq.RepoRef().ID, ids)
	if err != nil {
		return nil, err
	}
	listed := map[string]bool{}
	for _, l := range ls {
		listed[l.Folded] = len(scope(keptVersions(rq, l), tp)) > 0
	}
	return slices.DeleteFunc(slices.Clone(es), func(e extension) bool { return !listed[e.id()] }), nil
}

// searchLocal answers a gallery's filter that names no extension from the rows.
func (f *Format) searchLocal(ctx context.Context, rq *formats.Request, flt query.Filter, flags query.Flags) (galleryResult, error) {
	st, err := portOf(rq.Host.FormatData(ID))
	if err != nil {
		return galleryResult{}, err
	}
	s := gallerySearch(flt)
	hits, err := localHits(ctx, rq, st, s.Search)
	if err != nil {
		return galleryResult{}, err
	}
	page, total := s.page(hits)
	exts, _, err := f.answerOf(ctx, rq, st, page, flags, nil)
	return result(exts, total), err
}

// answerLocalSearch answers GET api/-/search from the rows, with the parameters restSearchParams checked.
func (f *Format) answerLocalSearch(ctx context.Context, rq *formats.Request, w http.ResponseWriter, st Store, params url.Values, tp string, all bool) error {
	s := restSearch(params, tp)
	hits, err := localHits(ctx, rq, st, s.Search)
	if err != nil {
		return err
	}
	page, total := s.page(hits)
	entries, _, err := searchHits(ctx, rq, st, page, tp, all)
	if err != nil {
		return err
	}
	return writeJSON(rq, w, restPage[restSearchEntry]{Offset: s.offset, TotalSize: total, Extensions: entries})
}
