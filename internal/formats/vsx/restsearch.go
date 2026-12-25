package vsx

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/platform"
	"github.com/guided-traffic/quader/internal/formats/vsx/query"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

// searchSize is the size of a search's page where none is asked, Open VSX's own.
const searchSize = 18

// searchSort reports a sort Open VSX's search takes.
func searchSort(s string) bool {
	switch s {
	case "relevance", "timestamp", "rating", "downloadCount":
		return true
	}
	return false
}

// handleSearch is GET api/-/search: Open VSX's search, passed to the upstream (R-VSX-010, R-VSX-012) and its hits rendered from the rows
// through the caller's view, as the gallery's search renders them (R-VSX-007): each hit read through the engine, the caller's right
// and the view decided once for all of them before the upstream is asked for any, a hit left out that the caller may not read, the view
// hides or the upstream no longer has. allVersions are rendered from the rows where asked, the upstream is asked without them. A remote
// that may not ask its upstream, or keeps a word of the search from it (keptAway), finds nothing (H-4440). A local searches its rows
// (localsearch.go), a virtual its members (virtualsearch.go).
func (f *Format) handleSearch(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	params, tp, all, err := restSearchParams(rq.URL.Query())
	if err != nil {
		return err
	}
	st, err := portOf(rq.Host.FormatData(ID))
	if err != nil {
		return err
	}
	switch rq.RepoRef().Class {
	case formats.Local:
		return f.answerLocalSearch(ctx, rq, w, st, params, tp, all)
	case formats.Virtual:
		return f.answerVirtualSearch(ctx, rq, w, st, params, tp, all)
	}
	offset, _ := strconv.Atoi(params.Get("offset"))
	empty := restPage[restSearchEntry]{Offset: offset, Extensions: []restSearchEntry{}}
	if away, err := keptAway(ctx, rq, rq.RepoRef(), params); err != nil {
		return err
	} else if away {
		return writeJSON(rq, w, empty)
	}
	res, err := rq.Host.Remote().Query(ctx, rq, formats.Query{Path: formats.Path{Path: pathSearch}, Params: params})
	switch {
	case errors.Is(err, formats.ErrOffline), errs.KindOf(err) == errs.NotFound:
		return writeJSON(rq, w, empty)
	case err != nil:
		return err
	}
	a, order, err := readSearch(res.Body)
	if err != nil {
		return err
	}
	hits, _, err := searchHits(ctx, rq, st, order, tp, all)
	if err != nil {
		return err
	}
	return writeJSON(rq, w, restPage[restSearchEntry]{Offset: a.Offset, TotalSize: max(a.TotalSize, len(hits)), Extensions: hits})
}

// keptAway reports whether the search guard keeps a search from the member's upstream (R-CUR-002): a word of the text or the category the
// parameters carry is an extension ID the configuration keeps away from the member. Any other word is no name and keeps nothing away.
func keptAway(ctx context.Context, rq *formats.Request, member formats.RepoRef, params url.Values) (bool, error) {
	return searchguard.KeepsAway(ctx, rq, member, searchguard.Words(params.Get("query")+" "+params.Get("category"), names.IDRune, "._-+$~"))
}

// restSearchParams are the parameters of the upstream's search for a client's: the text, the category, the platform, the page within
// maxSearchSize and the sort, checked as Open VSX checks them, the text and the category at most as long as a value of the gallery's query
// (query.MaxValue); the upstream is asked for no versions. tp and all are the platform and
// the includeAllVersions the hits are rendered with.
func restSearchParams(q url.Values) (params url.Values, tp string, all bool, err error) {
	size, err := bounded(q, "size", searchSize, maxQuerySize)
	if err != nil {
		return nil, "", false, err
	}
	offset, err := bounded(q, "offset", 0, maxOffset)
	if err != nil {
		return nil, "", false, err
	}
	if s := q.Get("includeAllVersions"); s != "" {
		if all, err = strconv.ParseBool(s); err != nil {
			return nil, "", false, invalidQuery("includeAllVersions: parameter must be a boolean")
		}
	}
	params = url.Values{
		"size": {strconv.Itoa(min(size, maxSearchSize))}, "offset": {strconv.Itoa(offset)}, "includeAllVersions": {"false"},
		"sortBy": {"relevance"}, "sortOrder": {"desc"},
	}
	if s := q.Get("sortBy"); s != "" {
		if !searchSort(s) {
			return nil, "", false, invalidQuery("sortBy parameter must be 'relevance', 'timestamp', 'rating' or 'downloadCount'.")
		}
		params.Set("sortBy", s)
	}
	if s := q.Get("sortOrder"); s != "" {
		if s != "asc" && s != "desc" {
			return nil, "", false, invalidQuery("sortOrder parameter must be either 'asc' or 'desc'.")
		}
		params.Set("sortOrder", s)
	}
	if tp = q.Get("targetPlatform"); tp != "" {
		if _, err := platform.Parse(tp); err != nil {
			return nil, "", false, err
		}
		params.Set("targetPlatform", tp)
	}
	for _, k := range []string{"query", "category"} {
		if s := q.Get(k); s != "" {
			if utf8.RuneCountInString(s) > query.MaxValue {
				return nil, "", false, invalidQuery(k + ": parameter must not exceed " + strconv.Itoa(query.MaxValue) + " characters")
			}
			params.Set(k, s)
		}
	}
	return params, tp, all, nil
}

// searchHits renders the hits of a search in their order: those the caller may read and the view lists (readListings). Where none is
// rendered and one could not be read, the failure is the answer; partial says that a member of a virtual repository could not be asked.
func searchHits(ctx context.Context, rq *formats.Request, st Store, order []extension, tp string, all bool) (out []restSearchEntry, partial bool, err error) {
	ls, err := readListings(ctx, rq, st, order)
	if err != nil {
		return nil, false, err
	}
	var icons []selection
	kept := make([][]rows.Version, len(ls.found))
	for i, l := range ls.found {
		kept[i] = keptVersions(rq, l.Listed)
		if vs := scope(kept[i], tp); len(vs) > 0 {
			icons = append(icons, selection{listing: l, versions: vs[:1]})
		}
	}
	docs, err := listedDocuments(ctx, rq, st, icons, []fileKind{fileIcon})
	if err != nil {
		return nil, false, err
	}
	r := restRenderer{repo: rq.Host.Links(rq).Repository(), mapped: docs}
	out = []restSearchEntry{}
	for i, l := range ls.found {
		if e, ok := r.searchEntry(l.Listed, kept[i], tp, all); ok {
			out = append(out, e)
		}
	}
	return out, ls.partial, ls.orFailure(len(out))
}
