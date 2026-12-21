package vsx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/platform"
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
// that may not ask its upstream finds nothing (H-4440). A local searches its rows (localsearch.go).
func (f *Format) handleSearch(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	params, tp, all, err := restSearchParams(rq.URL.Query())
	if err != nil {
		return err
	}
	if !served(rq) {
		return notFound("extension of the search")
	}
	st, err := portOf(rq.Host.FormatData(ID))
	if err != nil {
		return err
	}
	if rq.RepoRef().Class == formats.Local {
		return f.answerLocalSearch(ctx, rq, w, st, params, tp, all)
	}
	offset, _ := strconv.Atoi(params.Get("offset"))
	empty := restPage[restSearchEntry]{Offset: offset, Extensions: []restSearchEntry{}}
	res, err := rq.Host.Remote().Query(ctx, rq, formats.Query{Path: formats.Path{Path: pathSearch}, Params: params})
	switch {
	case errors.Is(err, formats.ErrOffline), errs.KindOf(err) == errs.NotFound:
		return writeJSON(rq, w, empty)
	case err != nil:
		return err
	}
	var a searchAnswer
	if err := json.Unmarshal(res.Body, &a); err != nil || a.TotalSize < 0 || a.Offset < 0 {
		return notADocument("search", err)
	}
	var order []extension
	seen := map[extension]bool{}
	for _, h := range a.Extensions {
		if e, ok := extensionOf(h.Namespace, h.Name); ok && !seen[e] {
			seen[e] = true
			order = append(order, e)
		}
	}
	hits, err := searchHits(ctx, rq, st, order, tp, all)
	if err != nil {
		return err
	}
	return writeJSON(rq, w, restPage[restSearchEntry]{Offset: a.Offset, TotalSize: max(a.TotalSize, len(hits)), Extensions: hits})
}

// restSearchParams are the parameters of the upstream's search for a client's: the text, the category, the platform, the page within
// maxSearchSize and the sort, checked as Open VSX checks them; the upstream is asked for no versions. tp and all are the platform and
// the includeAllVersions the hits are rendered with.
func restSearchParams(q url.Values) (params url.Values, tp string, all bool, err error) {
	size, err := bounded(q, "size", searchSize, maxQuerySize)
	if err != nil {
		return nil, "", false, err
	}
	offset, err := bounded(q, "offset", 0, -1)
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
			params.Set(k, s)
		}
	}
	return params, tp, all, nil
}

// searchHits renders the hits of a search in their order: those the caller may read and the view lists, each read through the engine,
// then from one read of the rows. A hit the upstream no longer has, or whose documents cannot be read, is left out; where none is
// rendered and one failed, the failure is the answer.
func searchHits(ctx context.Context, rq *formats.Request, st Store, order []extension, tp string, all bool) ([]restSearchEntry, error) {
	out := []restSearchEntry{}
	order, err := readableExtensions(ctx, rq, order)
	if err != nil || len(order) == 0 {
		return out, err
	}
	found := make([]bool, len(order))
	failed := atOnce(ctx, len(order), func(i int) error {
		var err error
		found[i], err = readExtension(ctx, rq, order[i])
		return err
	})
	var ids []string
	var firstErr error
	for i, e := range order {
		switch {
		case failed[i] != nil:
			firstErr = cmpErr(firstErr, failed[i])
		case found[i]:
			ids = append(ids, e.id())
		}
	}
	if len(ids) == 0 {
		return out, firstErr
	}
	ls, err := st.Extensions(ctx, nil, rq.RepoRef().ID, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]rows.Listed, len(ls))
	kept := make(map[string][]rows.Version, len(ls))
	var icons []selection
	for _, l := range ls {
		byID[l.Folded] = l
		kept[l.Folded] = keptVersions(rq, l)
		if vs := scope(kept[l.Folded], tp); len(vs) > 0 {
			icons = append(icons, selection{Listed: l, versions: vs[:1]})
		}
	}
	docs, err := listedDocuments(ctx, rq, st, icons, []fileKind{fileIcon})
	if err != nil {
		return nil, err
	}
	r := restRenderer{repo: rq.Host.Links(rq).Repository(), mapped: docs}
	for _, id := range ids {
		if l, ok := byID[id]; ok {
			if e, ok := r.searchEntry(l, kept[id], tp, all); ok {
				out = append(out, e)
			}
		}
	}
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}
