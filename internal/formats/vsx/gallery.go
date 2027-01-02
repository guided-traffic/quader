package vsx

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/query"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The gallery API the editors speak (R-VSX-007, R-VSX-008): the query, an extension's newest version and its page in Quader. Every answer
// is rendered from the rows (render.go); what an answer names is read through a remote's engine first, so the rows are those of the
// upstream's documents within their metadata period. A local's rows are its publishes', and its search is localsearch.go's:
//
//	POST extensionquery ─┬▶ a lookup (ExtensionName 7, ExtensionId 4): each named extension once, in the order named
//	                     │     ExtensionId ─▶ ids.go: Quader's UUID from the rows' IDs, another through the upstream once
//	                     │     each extension's document and pages through the engine, at most `ensureAtOnce` at a time: a fresh one
//	                     │     asks nothing of the upstream ─▶ one read of the rows ─▶ the answer, unpaged as Open VSX answers a lookup
//	                     └▶ a search (anything else) ─▶ the upstream's api/-/search, passed through and kept nowhere (Volatile)
//	                           ─▶ the hits' documents and pages as above ─▶ the answer in the hits' order, the upstream's total
//	GET gallery/<ns>/<ext>/latest ─▶ the extension with the newest version of each platform, as the install query's flags ask
//	GET item?itemName=<id>        ─▶ 302 to the extension's page in Quader's UI

// targetVSCode is the one Target (8) an answer names extensions for (R-VSX-007).
const targetVSCode = "Microsoft.VisualStudio.Code"

// latestFlags are the flags of the install query code-server and VSCodium send (950), which the latest route answers with (R-VSX-008).
const latestFlags = query.IncludeFiles | query.IncludeCategoryAndTags | query.IncludeVersionProperties | query.ExcludeNonValidated |
	query.IncludeAssetURI | query.IncludeStatistics | query.IncludeLatestVersionOnly

// ensureAtOnce bounds the extensions whose documents one answer reads through the engine at once.
const ensureAtOnce = 8

// maxSearchSize bounds the page of a search: Open VSX's largest page of a search [V-doc].
const maxSearchSize = 100

// handleQuery is POST vscode/gallery/extensionquery: one result per filter, a lookup or a search (R-VSX-007).
func (f *Format) handleQuery(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	q, err := query.Read(rq.Body)
	if err != nil {
		return err
	}
	filters := q.Filters
	if len(filters) == 0 {
		filters = []query.Filter{{PageNumber: 1, PageSize: query.DefaultPageSize}}
	}
	answer := galleryAnswer{Results: make([]galleryResult, 0, len(filters))}
	partial := false
	for _, flt := range filters {
		res, err := f.answerFilter(ctx, rq, flt, q.Flags)
		if err != nil {
			return err
		}
		answer.Results = append(answer.Results, res)
		partial = partial || res.partial
	}
	markPartial(w, partial)
	return writeJSON(rq, w, answer)
}

// markPartial says that a member of a virtual repository could not be asked for the answer (R-REPO-020).
func markPartial(w http.ResponseWriter, partial bool) {
	if partial {
		w.Header().Set("Cache-Status", "quader; detail=partial")
	}
}

// answerFilter answers one filter: nothing for a Target other than VS Code's and for Featured.
func (f *Format) answerFilter(ctx context.Context, rq *formats.Request, flt query.Filter, flags query.Flags) (galleryResult, error) {
	if !forVSCode(flt) || flt.Has(query.Featured) && !flt.Lookup() {
		return result(nil, 0), nil
	}
	if flt.Lookup() {
		return f.lookup(ctx, rq, flt, flags)
	}
	switch rq.RepoRef().Class {
	case formats.Local:
		return f.searchLocal(ctx, rq, flt, flags)
	case formats.Virtual:
		return f.searchVirtual(ctx, rq, flt, flags)
	}
	return f.search(ctx, rq, flt, flags)
}

// forVSCode reports a filter whose Target criteria, if any, all name VS Code.
func forVSCode(flt query.Filter) bool {
	for _, t := range flt.Values(query.Target) {
		if !strings.EqualFold(t, targetVSCode) {
			return false
		}
	}
	return true
}

// lookup answers a filter that names extensions (Q-VSX-10): every one named, by ExtensionName or by ExtensionId, once, in the order
// named; a name that is no extension ID and a UUID no extension has are left out, as Open VSX leaves out an extension it does not know,
// so one bad criterion never fails the update check of every other extension (Q-VSX-50). An update check names up to 1,024.
func (f *Format) lookup(ctx context.Context, rq *formats.Request, flt query.Filter, flags query.Flags) (galleryResult, error) {
	st, err := portOf(rq.Host.FormatData(ID))
	if err != nil {
		return galleryResult{}, err
	}
	var (
		order []extension
		asked = map[string]string{}
		seen  = map[extension]bool{}
	)
	add := func(e extension, uuid string) {
		if uuid != "" && asked[e.id()] == "" {
			asked[e.id()] = uuid
		}
		if !seen[e] {
			seen[e] = true
			order = append(order, e)
		}
	}
	byUUID, err := f.resolveUUIDs(ctx, rq, st, flt.Values(query.ExtensionID))
	if err != nil {
		return galleryResult{}, err
	}
	for _, c := range flt.Criteria {
		switch {
		case !c.HasValue:
		case c.Type == query.ExtensionName:
			if id, err := names.ParseID(c.Value); err == nil {
				add(extension{ns: names.Fold(id.Namespace), name: names.Fold(id.Name)}, "")
			}
		case c.Type == query.ExtensionID:
			if u, ok := canonicalUUID(c.Value); ok {
				if e, ok := byUUID[u]; ok {
					add(e, c.Value)
				}
			}
		}
	}
	exts, partial, err := f.answerOf(ctx, rq, st, order, flags, asked)
	if err != nil {
		return galleryResult{}, err
	}
	res := result(exts, len(exts))
	res.partial = partial
	return res, nil
}

// resolveUUIDs maps the UUIDs of ExtensionId criteria to their extensions (R-VSX-009): Quader's from the rows, every other through the
// upstream's stored answer; a local asks no upstream (R-VSX-030), a virtual its members (virtualUUIDs). A UUID that resolves to nothing,
// or whose answer cannot be read, is left out.
func (f *Format) resolveUUIDs(ctx context.Context, rq *formats.Request, st Store, values []string) (map[string]extension, error) {
	var uuids []string
	seen := map[string]bool{}
	for _, v := range values {
		if u, ok := canonicalUUID(v); ok && !seen[u] {
			seen[u] = true
			uuids = append(uuids, u)
		}
	}
	if rq.RepoRef().Class == formats.Virtual && len(uuids) > 0 {
		return f.virtualUUIDs(ctx, rq, st, uuids)
	}
	out, err := ownUUIDs(ctx, st, rq.RepoRef().ID, uuids)
	if err != nil || rq.RepoRef().Class == formats.Local {
		return out, err
	}
	var foreign []string
	for _, u := range uuids {
		if _, ok := out[u]; !ok {
			foreign = append(foreign, u)
		}
	}
	found := make([]extension, len(foreign))
	ok := make([]bool, len(foreign))
	failed := atOnce(ctx, len(foreign), func(i int) error {
		var err error
		found[i], ok[i], err = foreignUUID(ctx, rq, foreign[i])
		return err
	})
	for i, u := range foreign {
		if ok[i] && failed[i] == nil {
			out[u] = found[i]
		}
	}
	return out, nil
}

// searchHit is the part of a hit of Open VSX's search the answer reads; searchAnswer the search's answer.
type searchHit struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
}

type searchAnswer struct {
	Offset     int         `json:"offset"`
	TotalSize  int         `json:"totalSize"`
	Extensions []searchHit `json:"extensions"`
}

// search answers a filter that names no extension through the upstream's search (R-VSX-007, R-VSX-012): the text (or the tag), the
// category, the page and the sort passed through, the answer kept nowhere. A remote that may not ask its upstream, or keeps a word of the
// search from it (keptAway), answers no extension: the search needs the upstream (H-4440).
func (f *Format) search(ctx context.Context, rq *formats.Request, flt query.Filter, flags query.Flags) (galleryResult, error) {
	st, err := portOf(rq.Host.FormatData(ID))
	if err != nil {
		return galleryResult{}, err
	}
	params := searchParams(flt)
	if away, err := keptAway(ctx, rq, rq.RepoRef(), params); err != nil || away {
		return result(nil, 0), err
	}
	res, err := rq.Host.Remote().Query(ctx, rq, formats.Query{Path: formats.Path{Path: pathSearch}, Params: params})
	switch {
	case errors.Is(err, formats.ErrOffline), errs.KindOf(err) == errs.NotFound:
		return result(nil, 0), nil
	case err != nil:
		return galleryResult{}, err
	}
	a, order, err := readSearch(res.Body)
	if err != nil {
		return galleryResult{}, err
	}
	exts, _, err := f.answerOf(ctx, rq, st, order, flags, nil)
	if err != nil {
		return galleryResult{}, err
	}
	return result(exts, max(a.TotalSize, len(exts))), nil
}

// readSearch reads the upstream's answer of a search and the extensions it names, each once, in its order.
func readSearch(body []byte) (searchAnswer, []extension, error) {
	var a searchAnswer
	if err := json.Unmarshal(body, &a); err != nil || a.TotalSize < 0 || a.Offset < 0 {
		return searchAnswer{}, nil, notADocument("search", err)
	}
	var order []extension
	seen := map[extension]bool{}
	for _, h := range a.Extensions {
		if e, ok := extensionOf(h.Namespace, h.Name); ok && !seen[e] {
			seen[e] = true
			order = append(order, e)
		}
	}
	return a, order, nil
}

// searchParams are the parameters of the upstream's search for a filter, as Open VSX's adapter maps the gallery's: the page from 1 and
// its size within maxSearchSize, the sort as the upstream names it.
func searchParams(flt query.Filter) url.Values {
	size := min(max(flt.PageSize, 1), maxSearchSize)
	p := url.Values{
		"size": {strconv.Itoa(size)}, "offset": {strconv.Itoa((max(flt.PageNumber, 1) - 1) * size)}, "includeAllVersions": {"false"},
	}
	if text, ok := flt.Value(query.SearchText); ok {
		p.Set("query", text)
	} else if tag, ok := flt.Value(query.Tag); ok {
		p.Set("query", tag)
	}
	if c, ok := flt.Value(query.Category); ok {
		p.Set("category", c)
	}
	switch flt.SortBy {
	case query.InstallCount:
		p.Set("sortBy", "downloadCount")
	case query.LastUpdatedDate, query.PublishedDate:
		p.Set("sortBy", "timestamp")
	case query.AverageRating, query.WeightedRating:
		p.Set("sortBy", "rating")
	default:
		p.Set("sortBy", "relevance")
	}
	if flt.SortOrder == query.Ascending {
		p.Set("sortOrder", "asc")
	} else {
		p.Set("sortOrder", "desc")
	}
	return p
}

// UpstreamQuery implements [formats.RemoteAdapter]: the upstream's search, the one request a remote passes through (R-VSX-012), with
// the parameters searchParams built.
func (remoteAdapter) UpstreamQuery(ctx context.Context, rc formats.RemoteContext, q formats.Query) (*http.Request, error) {
	if q.Path.Path != pathSearch {
		return nil, notUpstreamPath()
	}
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "vsx: the remote has no upstream URL")
	}
	u, err := upstreamurl.Path(rc.Upstream, pathSearch)
	if err != nil {
		return nil, err
	}
	u.RawQuery = q.Params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	req.Header.Set("Accept", mediaJSON)
	return req, nil
}

// answerOf renders the extensions given, in order: those the caller may read and the view lists (readListings). Where none is answered
// and one could not be read, the failure is the answer; partial says that a member of a virtual repository could not be asked.
func (f *Format) answerOf(ctx context.Context, rq *formats.Request, st Store, order []extension, flags query.Flags, asked map[string]string) (out []galleryExtension, partial bool, err error) {
	ls, err := readListings(ctx, rq, st, order)
	if err != nil {
		return nil, false, err
	}
	r, cs, err := f.chosen(ctx, rq, st, ls.found, flags, asked)
	if err != nil {
		return nil, false, err
	}
	for _, c := range cs {
		out = append(out, r.render(c))
	}
	return out, ls.partial, ls.orFailure(len(out))
}

// chosen chooses what the answer names of each extension, in the order given, with the renderer that renders them: the URL map read once
// for the documents their versions list.
func (f *Format) chosen(ctx context.Context, rq *formats.Request, st Store, ls []listing, flags query.Flags, asked map[string]string) (renderer, []chosen, error) {
	view, aged := formats.DocumentView(rq), versionFilter(rq)
	r := renderer{
		flags: flags, repo: rq.Host.Links(rq).Repository(), asked: asked,
		keep: func(id string, v rows.Version) bool {
			return (view == nil || view.Version(id, v.Version)) && aged(id, v)
		},
	}
	var cs []chosen
	var sel []selection
	for _, l := range ls {
		if c, ok := r.choose(l.Listed); ok {
			cs = append(cs, c)
			sel = append(sel, selection{listing: l, versions: c.sel})
		}
	}
	if !flags.Has(query.IncludeFiles) {
		return r, cs, nil
	}
	var err error
	r.mapped, err = listedDocuments(ctx, rq, st, sel, listedKinds())
	return r, cs, err
}

// readableExtensions keeps the extensions the caller may read and the view lists, in order: one decision for all of them, before the
// upstream is asked for any (R-AUTHZ-008, R-CUR-004).
func readableExtensions(ctx context.Context, rq *formats.Request, es []extension) ([]extension, error) {
	if len(es) == 0 {
		return nil, nil
	}
	paths := make([]string, len(es))
	for i, e := range es {
		paths[i] = e.document()
	}
	allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
	if err != nil {
		return nil, err
	}
	view := formats.DocumentView(rq)
	var out []extension
	for i, e := range es {
		if i < len(allowed) && allowed[i] && (view == nil || view.Package(e.id())) {
			out = append(out, e)
		}
	}
	return out, nil
}

// readExtension reads an extension's document and every page of its versions through the engine, so that its rows are those of the
// upstream's documents within their metadata period; a fresh document asks the upstream nothing. found is false where the upstream has no
// such extension. A local's rows are its own, so there is nothing to read first: they say whether it holds the extension. missing is the
// answer where the rows name no version: the refusal of the first of these documents the object store did not take, nil for none.
func readExtension(ctx context.Context, rq *formats.Request, e extension) (found bool, missing, err error) {
	if rq.RepoRef().Class == formats.Local {
		return true, nil, nil
	}
	read := func(p string) ([]byte, bool, error) {
		doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: p}, "")
		if err != nil {
			return nil, false, err
		}
		missing = cmp.Or(missing, doc.RowsMissing())
		return bytesOf(ctx, doc)
	}
	_, found, err = read(e.document())
	if errs.KindOf(err) == errs.NotFound {
		return false, nil, nil
	}
	if err != nil || !found {
		return false, nil, err
	}
	err = eachPage(e, read, func(upstreamObject) bool { return false })
	return err == nil, missing, err
}

// atOnce runs fn for 0..n-1, at most ensureAtOnce at a time, and returns each one's error; a panic of one is contained, logged and its
// error (R-ARCH-028).
func atOnce(ctx context.Context, n int, fn func(i int) error) []error {
	out := make([]error, n)
	sem := make(chan struct{}, ensureAtOnce)
	log := observability.LoggerFrom(ctx)
	var wg sync.WaitGroup
	for i := range n {
		sem <- struct{}{}
		wg.Add(1)
		panics.Go(log, "a read of an extension for a VS Code gallery's answer", func() { out[i] = fn(i) }, func(err error) {
			if err != nil {
				out[i] = err
			}
			<-sem
			wg.Done()
		})
	}
	wg.Wait()
	return out
}

// markStatus hands on the Cache-Status of a virtual repository's merge.
func markStatus(w http.ResponseWriter, l listing) {
	if l.status != "" {
		w.Header().Set("Cache-Status", l.status)
	}
}

// handleGalleryLatest is GET vscode/gallery/<ns>/<ext>/latest: the extension with the newest delivered version of each platform, in the
// shape of the query's answer for flags 950, as one object (R-VSX-008).
func (f *Format) handleGalleryLatest(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	e, ok := extensionOf(rq.Params.Get(paramNS), rq.Params.Get(paramExt))
	if !ok {
		return notFound("extension " + short(rq.Params.Get(paramID)))
	}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: e.id(), Path: e.document(), Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	if err := formats.Undelivered(rq, e.id(), "", rules.KindDocument); err != nil {
		return err
	}
	if view := formats.DocumentView(rq); view != nil && !view.Package(e.id()) {
		return notFound("extension " + e.id())
	}
	st, err := portOf(rq.Host.FormatData(ID))
	if err != nil {
		return err
	}
	l, err := readListed(ctx, rq, st, e)
	if err != nil {
		return err
	}
	r, cs, err := f.chosen(ctx, rq, st, []listing{l}, latestFlags, nil)
	if err != nil {
		return err
	}
	if len(cs) == 0 {
		return l.missing(rq, "", rules.KindDocument, "extension "+e.id())
	}
	markStatus(w, l)
	return writeJSON(rq, w, r.render(cs[0]))
}

// handleItem is GET vscode/item?itemName=<id>: 302 to the extension's page in Quader's UI, so that an editor's link to the marketplace
// stays in Quader (R-VSX-008, Q-VSX-12). The page says whether the repository holds the extension; the redirect says nothing of it.
func (f *Format) handleItem(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	id, err := names.ParseID(rq.URL.Query().Get("itemName"))
	if err != nil {
		return err
	}
	e := extension{ns: names.Fold(id.Namespace), name: names.Fold(id.Name)}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: e.id(), Path: e.document(), Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	page := extensionPage(rq, e)
	if page == "" {
		return notFound("page of " + e.id() + " this address can link to")
	}
	w.Header().Set("Location", page)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusFound)
	return nil
}

// writeJSON writes an answer of the gallery: JSON, never cached by a shared cache, as what it names follows the caller's rights, with
// the digest of its body as the ETag, which a GET revalidates with If-None-Match.
func writeJSON(rq *formats.Request, w http.ResponseWriter, v any) error {
	return writeAnswer(rq, w, v, "private, no-cache")
}

// etagOf is the ETag of a body: its digest.
func etagOf(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

// writeAnswer writes a JSON answer with its Cache-Control and the digest of its body as the ETag.
func writeAnswer(rq *formats.Request, w http.ResponseWriter, v any, cacheControl string) error {
	body, err := json.Marshal(v)
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	etag := etagOf(body)
	h := w.Header()
	h.Set("Cache-Control", cacheControl)
	h.Set("ETag", etag)
	if rq.Method != http.MethodPost && ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Type", mediaJSON)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err = w.Write(body)
	return err
}
