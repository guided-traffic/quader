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

// localHits are the IDs of the extensions a search finds that the caller may read and the view lists, in order, and how many there are:
// the page at offset of size.
func localHits(ctx context.Context, rq *formats.Request, st Store, s rows.Search, by hitOrder, order query.SortOrder, offset, size int) (page []extension, total int, err error) {
	s.Text, s.Category, s.Tag = strings.TrimSpace(s.Text), strings.TrimSpace(s.Category), strings.TrimSpace(s.Tag)
	hits, err := st.Search(ctx, rq.RepoRef().ID, s)
	if err != nil {
		return nil, 0, err
	}
	orderHits(hits, s.Text, by, order)
	found := make([]extension, 0, len(hits))
	for _, h := range hits {
		ns, name, _ := strings.Cut(h.Folded, ".")
		found = append(found, extension{ns: ns, name: name})
	}
	if found, err = readableExtensions(ctx, rq, found); err != nil {
		return nil, 0, err
	}
	if found, err = listedInView(ctx, rq, st, found, s.Platform); err != nil {
		return nil, 0, err
	}
	total = len(found)
	return found[min(offset, total):min(offset+size, total)], total, nil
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
	var s rows.Search
	s.Text, _ = flt.Value(query.SearchText)
	s.Category, _ = flt.Value(query.Category)
	s.Tag, _ = flt.Value(query.Tag)
	by := byRelevance
	switch flt.SortBy {
	case query.LastUpdatedDate, query.PublishedDate:
		by = byDate
	case query.Title:
		by = byDisplayName
	case query.PublisherName:
		by = byPublisher
	}
	size := min(max(flt.PageSize, 1), maxSearchSize)
	page, total, err := localHits(ctx, rq, st, s, by, flt.SortOrder, (max(flt.PageNumber, 1)-1)*size, size)
	if err != nil || len(page) == 0 {
		return result(nil, total), err
	}
	exts, err := f.answerOf(ctx, rq, st, page, flags, nil)
	return result(exts, total), err
}

// answerLocalSearch answers GET api/-/search from the rows, with the parameters restSearchParams checked.
func (f *Format) answerLocalSearch(ctx context.Context, rq *formats.Request, w http.ResponseWriter, st Store, params url.Values, tp string, all bool) error {
	size, _ := strconv.Atoi(params.Get("size")) // restSearchParams wrote both
	offset, _ := strconv.Atoi(params.Get("offset"))
	by, order := byRelevance, query.Descending
	if params.Get("sortBy") == "timestamp" {
		by = byDate
	}
	if params.Get("sortOrder") == "asc" {
		order = query.Ascending
	}
	s := rows.Search{Text: params.Get("query"), Category: params.Get("category"), Platform: tp}
	page, total, err := localHits(ctx, rq, st, s, by, order, offset, size)
	if err != nil {
		return err
	}
	hits, err := searchHits(ctx, rq, st, page, tp, all)
	if err != nil {
		return err
	}
	return writeJSON(rq, w, restPage[restSearchEntry]{Offset: offset, TotalSize: total, Extensions: hits})
}
