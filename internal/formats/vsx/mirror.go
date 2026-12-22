package vsx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The mirror's discovery (formats/vsx.md R-VSX-018, Q-VSX-68, Q-VSX-69; repositories-and-proxy.md R-REPO-050 to R-REPO-052). The remote
// adapter implements discover.Lister, so that the catalog fact Mirror is true and a remote may run in mode mirror. A pass discovers by
// `names`: the IDs the include patterns name literally, then the IDs the upstream's api/-/search finds for the literal prefix of each
// pattern with a wildcard, at most maxMirrorSearched hits a pass; the engine adds the extensions the repository holds and checks every ID
// with the scope. An extension's plan is its newest version the delivery rules and the release age let through (the n newest with
// maxVersionsPerPackage n), with the .vsix of every platform the version lists. Nothing here keeps state between calls.
//
//	names ─▶ the literal IDs, sorted ─▶ per wildcard pattern: api/-/search?query=<prefix>&size=<limit>&offset=<n> ─▶ the admitted IDs
//	plan  ─▶ api/<ns>/<ext> and its pages ─▶ the kept versions, newest first ─▶ the .vsix of each platform

var _ discover.Lister = remoteAdapter{}

const (
	// mirrorDefaultLimit is the page size of a request that names none.
	mirrorDefaultLimit = 1000
	// maxMirrorSearched bounds the hits of the upstream's search a pass reads for its patterns with a wildcard (R-VSX-018).
	maxMirrorSearched = 1000
)

// MirrorHosts is empty: the pass asks only the remote's own host; a .vsix the upstream redirects to its content host is fetched by the
// remote engine under the extra host's rules.
func (remoteAdapter) MirrorHosts(*url.URL) []string { return nil }

// MirrorMethods offers names alone: Open VSX has no feed and no listing of every extension but its search.
func (remoteAdapter) MirrorMethods(context.Context, discover.Upstream) ([]discover.Method, error) {
	return []discover.Method{discover.MethodNames}, nil
}

// MirrorReach is ReachSearch: a wildcard is looked up in api/-/search by the text before it.
func (remoteAdapter) MirrorReach() discover.Reach { return discover.ReachSearch }

// mirrorCursor is the position of a pass: the literal IDs already returned (Skip), then the wildcard pattern being expanded (Pattern, an
// index of the include), the offset of the upstream's search for it, and the hits read for every pattern so far.
type mirrorCursor struct {
	Searching bool `json:"searching,omitempty"`
	Skip      int  `json:"skip,omitempty"`
	Pattern   int  `json:"pattern,omitempty"`
	Offset    int  `json:"offset,omitempty"`
	Searched  int  `json:"searched,omitempty"`
}

// MirrorNames returns the next page of the include's IDs: the literal ones first, then a page of the upstream's search for one pattern
// with a wildcard. Any other method is unavailable. A rate limit is returned as the engine's error; an upstream that answers no search
// ends the pass's patterns, the page truncated with a note.
func (remoteAdapter) MirrorNames(ctx context.Context, u discover.Upstream, rq discover.PageRequest) (discover.Page, error) {
	if rq.Method != discover.MethodNames {
		return discover.Page{}, discover.ErrMethodUnavailable
	}
	var cur mirrorCursor
	if len(rq.Cursor) > 0 {
		if err := json.Unmarshal(rq.Cursor, &cur); err != nil || cur.Skip < 0 || cur.Pattern < 0 || cur.Offset < 0 || cur.Searched < 0 {
			return discover.Page{}, errs.E(errs.Invalid, errs.CodeInvalidCursor, "The mirror cursor is not one this format wrote.")
		}
	}
	limit := rq.Limit
	if limit <= 0 {
		limit = mirrorDefaultLimit
	}
	if !cur.Searching {
		return literalPage(rq.Scope, cur, limit), nil
	}
	return searchPage(ctx, u, rq.Scope, cur, limit)
}

// literalPage is a page of the IDs the include names without a wildcard, sorted; after the last it goes on to the patterns.
func literalPage(scope discover.Scope, cur mirrorCursor, limit int) discover.Page {
	var all []string
	for _, pattern := range scope.Include {
		literal, wildcard := discover.LiteralPrefix(pattern)
		id, ok := mirrorID(scope, literal)
		if wildcard || !ok || slices.Contains(all, id) {
			continue
		}
		all = append(all, id)
	}
	slices.Sort(all)
	from := min(cur.Skip, len(all))
	to := min(from+limit, len(all))
	page := discover.Page{Names: all[from:to]}
	next := mirrorCursor{Skip: to}
	if to == len(all) {
		next = mirrorCursor{Searching: true, Pattern: nextWildcard(scope.Include, 0)}
		if next.Pattern == len(scope.Include) {
			page.Done = true
			return page
		}
	}
	page.Cursor, _ = json.Marshal(next) //nolint:errchkjson // a struct of ints and a bool always encodes
	return page
}

// nextWildcard is the index of the first pattern with a wildcard from i on, len(include) for none.
func nextWildcard(include []string, i int) int {
	for ; i < len(include); i++ {
		if _, wildcard := discover.LiteralPrefix(include[i]); wildcard {
			return i
		}
	}
	return len(include)
}

// searchPage is one page of the upstream's search for the literal prefix of the cursor's pattern: the IDs the scope admits.
func searchPage(ctx context.Context, u discover.Upstream, scope discover.Scope, cur mirrorCursor, limit int) (discover.Page, error) {
	if cur.Pattern >= len(scope.Include) {
		return discover.Page{Done: true}, nil
	}
	if cur.Searched >= maxMirrorSearched {
		return discover.Page{Done: true, Truncated: true, Note: "the patterns with a wildcard name more than " +
			strconv.Itoa(maxMirrorSearched) + " extensions in the registry's search; the pass stops there"}, nil
	}
	prefix, _ := discover.LiteralPrefix(scope.Include[cur.Pattern])
	size := min(limit, maxSearchSize, maxMirrorSearched-cur.Searched)
	hits, total, err := mirrorSearch(ctx, u, strings.TrimRight(prefix, ".-_"), size, cur.Offset)
	if ue := (*discover.UnavailableError)(nil); errors.As(err, &ue) {
		return discover.Page{Done: true, Truncated: true, Note: "the registry answers no search at api/-/search; a pattern with a wildcard names only the extensions the repository holds"}, nil
	}
	if err != nil {
		return discover.Page{}, err
	}
	var page discover.Page
	for _, h := range hits {
		if id, ok := mirrorID(scope, h.Namespace+"."+h.Name); ok && !slices.Contains(page.Names, id) {
			page.Names = append(page.Names, id)
		}
	}
	next := cur
	next.Offset += len(hits)
	next.Searched += len(hits)
	if len(hits) == 0 || next.Offset >= total {
		next.Pattern, next.Offset = nextWildcard(scope.Include, cur.Pattern+1), 0
		if next.Pattern == len(scope.Include) {
			page.Done = true
			return page, nil
		}
	}
	page.Cursor, _ = json.Marshal(next) //nolint:errchkjson // a struct of ints and a bool always encodes
	return page, nil
}

// mirrorID is the folded ID of a text the scope admits.
func mirrorID(scope discover.Scope, text string) (string, bool) {
	id, err := names.ParseID(strings.TrimSpace(text))
	if err != nil {
		return "", false
	}
	folded := names.Fold(id.Namespace) + "." + names.Fold(id.Name)
	return folded, scope.Admits != nil && scope.Admits(folded)
}

// mirrorSearch reads one page of the upstream's search: its hits and the count it names.
func mirrorSearch(ctx context.Context, u discover.Upstream, text string, size, offset int) ([]catalogueHit, int, error) {
	target, err := upstreamurl.Path(u.Base(), pathSearch)
	if err != nil {
		return nil, 0, err
	}
	target.RawQuery = url.Values{
		"query": {text}, "size": {strconv.Itoa(size)}, "offset": {strconv.Itoa(offset)}, "includeAllVersions": {"false"},
	}.Encode()
	resp, err := u.Get(ctx, target, "application/json", maxSearchBytes)
	if err != nil {
		return nil, 0, err
	}
	switch resp.Status {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone, http.StatusMethodNotAllowed, http.StatusNotImplemented, http.StatusNotAcceptable:
		return nil, 0, &discover.UnavailableError{Reason: noSearchAnswer, Hint: discover.SearchHintNoSearch}
	default:
		return nil, 0, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The registry's search answered "+strconv.Itoa(resp.Status)+".")
	}
	var in struct {
		TotalSize  int            `json:"totalSize"`
		Extensions []catalogueHit `json:"extensions"`
	}
	if err := untrusted.UnmarshalJSON(resp.Body, untrusted.Limits{DocumentBytes: maxSearchBytes}, &in); err != nil || in.Extensions == nil {
		return nil, 0, &discover.UnavailableError{Reason: noSearchAnswer, Hint: discover.SearchHintNoSearch, Shape: true}
	}
	if len(in.Extensions) > size {
		in.Extensions = in.Extensions[:size]
	}
	return in.Extensions, in.TotalSize, nil
}

// MirrorPlan reads the extension's document and its pages of versions through u.Document and plans, newest first by SemVer's precedence,
// the versions the pass keeps (Q-VSX-68): a pre-release only with includePrereleases, only what the delivery rules deliver, and none the
// release age holds back by the upstream's timestamp, read here so that a version left out costs no request; of those the newest, or the
// n newest with maxVersionsPerPackage n. Each kept version is the .vsix of every platform it lists, with the size the upstream names. An ID
// the upstream does not have, or a text that is no ID, is an empty plan.
func (remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	plan := discover.Plan{Name: name}
	id, err := names.ParseID(name)
	if err != nil {
		return plan, nil //nolint:nilerr // a text that is no ID plans nothing
	}
	e := extension{ns: names.Fold(id.Namespace), name: names.Fold(id.Name)}
	objects, found, err := catalogueObjects(ctx, u, e)
	if err != nil || !found {
		return plan, err
	}
	byVersion := map[string][]upstreamObject{}
	var versions []string
	for _, o := range objects {
		if _, seen := byVersion[o.Version]; !seen {
			versions = append(versions, o.Version)
		}
		byVersion[o.Version] = append(byVersion[o.Version], o)
	}
	slices.SortFunc(versions, func(a, b string) int { return version.CompareStrings(b, a) })
	bounds := discover.BoundsOf(u)
	keep := max(bounds.MaxVersions, 1)
	delivers := discover.DeliveredBy(u)
	age := time.Duration(mirrorSettings(u).MinimumReleaseAge) * day
	now := time.Now()
	kept := 0
	for _, v := range versions {
		if kept == keep {
			break
		}
		of := byVersion[v]
		pre := slices.ContainsFunc(of, func(o upstreamObject) bool { return o.PreRelease })
		if bounds.LeavesOut(v, pre) || !delivers(e.id(), v) || youngerThan(age, of[0], now) {
			continue
		}
		kept++
		for _, o := range of {
			plan.Items = append(plan.Items, discover.Item{Version: v, Path: o.location(e).stored(), Size: o.downloadSize(), Prerelease: pre})
		}
	}
	return plan, nil
}

// mirrorSettings reads the format's member of the repository document the pass lends.
func mirrorSettings(u discover.Upstream) settings {
	member := u.Settings()
	if len(member) == 0 {
		return settingsOf(nil)
	}
	return settingsOf([]byte(`{"vsx":` + string(member) + `}`))
}

// youngerThan reports whether the release age holds back an upstream's object by its timestamp; an object without one is left to the
// fill's own check (R-VSX-022), which counts from when the remote first wrote its row.
func youngerThan(age time.Duration, o upstreamObject, now time.Time) bool {
	v := o.versionRow("")
	return !v.PublishedAt.IsZero() && heldBack(age, v, now)
}
