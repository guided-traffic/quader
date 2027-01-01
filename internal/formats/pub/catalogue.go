package pub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/pub.md R-PUB-017): a package is looked up by its exact name
// over its listing, the one document the repository specification serves of it, and searched through the upstream's api/search, which
// pub.dev answers with ten names a page and the address of the next [V-live] and the repository specification does not name (Q-PUB-23).
// The search reads the first page: a text that is a package's exact name answers that package first, from the page where the page names
// it, else from its listing where the upstream has it. An upstream whose api/search answers no search offers none for the engine's cache
// period, and the guide under the lookup says where pub.dev shows a package's name.
//
//	Search(q)             ─▶ GET <url>api/search?q=<q> ─▶ a package the text names exactly first ─▶ the page's other names from the
//	                         cursor's offset
//	Package(name)         ─▶ u.Document(api/packages/<name>) ─▶ its versions in canonical form, newest first
//	VersionProbe(name, v) ─▶ the same ─▶ the version's archive (a probe, R-CUR-011)

// noLevels is the declaration's reason for no levels.
const noLevels = "a package name has no levels"

// searchWindow is the deepest hit the catalogue's search reaches: the first page of api/search, ten names on pub.dev [V-live].
const searchWindow = 10

// maxSearchBytes bounds an answer of api/search: pub.dev's page of ten names is about 350 bytes [V-live].
const maxSearchBytes = 256 << 10

// pathSearch is the search below the hosted URL, as pub.dev's site asks it [V-live].
const pathSearch = "api/search"

// noSearchAnswer is why an upstream whose api/search answers no search offers none: the reason of the engine's refusal for the cache
// period.
const noSearchAnswer = "The pub repository answers no search at api/search."

var (
	_ formats.Catalogue     = remoteAdapter{}
	_ discover.Catalogue    = remoteAdapter{}
	_ formats.VersionProber = remoteAdapter{}
)

// CatalogueCaps implements [discover.Catalogue]: the search through the upstream's api/search, on its own host; no levels; a listing
// tells no size; the guide of a package's name, for an upstream that answers no search.
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchUpstream, SearchWindow: searchWindow, SearchHint: discover.SearchHintPubSearch, LevelsReason: noLevels,
		Sizes: "unknown", Guide: discover.NameGuidePub,
	}, nil
}

// searchURL is the first page of the upstream's search for a text.
func searchURL(base *url.URL, text string) (*url.URL, error) {
	u, err := upstreamurl.Path(base, pathSearch)
	if err != nil {
		return nil, err
	}
	u.RawQuery = url.Values{"q": {text}}.Encode()
	return u, nil
}

// searchCursor is the position of a search: the names of the page already answered, and the package answered first by its name, which
// the page's later names leave out.
type searchCursor struct {
	Offset int    `json:"offset,omitempty"`
	Pinned string `json:"pinned,omitempty"`
}

// foundPackage is a package of an answer of api/search [V-live].
type foundPackage struct {
	Package string `json:"package"`
}

// Search implements [discover.Catalogue]: the first page of the upstream's api/search, answered limit hits a call. A text that is a
// package's exact name answers that package first: from the page where the page names it, else from its listing where the upstream has
// it. A name that is no package name is left out. A page names no description and no version: a hit is its name.
func (remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	text := strings.TrimSpace(q.Text)
	limit := q.Limit
	if limit <= 0 || limit > discover.MaxSearchHits {
		limit = discover.MaxSearchHits
	}
	cur, err := readSearchCursor(q.Cursor)
	if err != nil {
		return discover.SearchPage{}, err
	}
	m := readMeter(ctx)
	defer m.Release()
	found, more, err := searchNames(ctx, m, u, text)
	if err != nil {
		return discover.SearchPage{}, err
	}
	var page discover.SearchPage
	if len(q.Cursor) == 0 {
		hit, ok, err := pinnedHit(ctx, u, text, found)
		if err != nil {
			return discover.SearchPage{}, err
		}
		if ok {
			page.Hits, cur.Pinned = append(page.Hits, hit), hit.Name
		}
	}
	rest := slices.DeleteFunc(slices.Clone(found), func(n string) bool { return n == cur.Pinned })
	i := min(cur.Offset, len(rest))
	for ; i < len(rest) && len(page.Hits) < limit; i++ {
		page.Hits = append(page.Hits, discover.Hit{Name: rest[i]})
	}
	// The page's names and the pinned one, counted once; a page with a next has more behind it, which api/search does not count.
	page.Total = -1
	if !more {
		page.Total = len(rest)
		if cur.Pinned != "" {
			page.Total++
		}
	}
	if i == len(rest) {
		page.Done, page.Truncated = true, more
		return page, nil
	}
	cur.Offset = i
	page.Cursor, _ = json.Marshal(cur) //nolint:errchkjson // a struct of an int and a string always encodes
	return page, nil
}

// searchNames reads the first page of the upstream's search for text: the names of its first searchWindow packages, each once, and
// whether there are more: on the page behind those, or on a next page the upstream names.
func searchNames(ctx context.Context, m *workmem.Meter, u discover.Upstream, text string) (found []string, more bool, err error) {
	target, err := searchURL(u.Base(), text)
	if err != nil {
		return nil, false, err
	}
	resp, err := u.Get(ctx, target, "application/json", maxSearchBytes)
	if err != nil {
		return nil, false, err
	}
	switch resp.Status {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone, http.StatusMethodNotAllowed, http.StatusNotImplemented, http.StatusNotAcceptable:
		return nil, false, &discover.UnavailableError{Reason: noSearchAnswer, Hint: discover.SearchHintNoSearch}
	default:
		return nil, false, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The pub repository's search answered "+strconv.Itoa(resp.Status)+".")
	}
	noAnswer := &discover.UnavailableError{
		Reason: "The pub repository's answer at api/search is no answer of pub.dev's search.", Hint: discover.SearchHintNoSearch, Shape: true,
	}
	var next string
	packages, listed, err := untrusted.ReadListing[foundPackage](resp.Body, untrusted.Listing{
		List: "packages", First: searchWindow, Members: map[string]any{"next": &next}, Unusable: noAnswer,
	}, m)
	if err != nil {
		return nil, false, err
	}
	if listed < 0 {
		return nil, false, noAnswer
	}
	for _, p := range packages {
		if name := strings.TrimSpace(p.Package); validName(name) && !slices.Contains(found, name) {
			found = append(found, name)
		}
	}
	return found, next != "" || listed > searchWindow, nil
}

// readSearchCursor reads a search's cursor: the start for none.
func readSearchCursor(c discover.Cursor) (searchCursor, error) {
	var cur searchCursor
	if len(c) == 0 {
		return cur, nil
	}
	if err := json.Unmarshal(c, &cur); err != nil || cur.Offset < 0 || cur.Offset > searchWindow || cur.Pinned != "" && !validName(cur.Pinned) {
		return searchCursor{}, errs.E(errs.Invalid, errs.CodeInvalidCursor, "The search cursor is not one this format wrote.")
	}
	return cur, nil
}

// pinnedHit is the hit of a search's text that is a package's exact name the upstream has: the page's name, else the package's listing,
// which names its newest version and its description. ok is false for a text that is no package name and for a package the upstream does
// not have.
func pinnedHit(ctx context.Context, u discover.Upstream, text string, found []string) (h discover.Hit, ok bool, err error) {
	if !validName(text) {
		return discover.Hit{}, false, nil
	}
	if slices.Contains(found, text) {
		return discover.Hit{Name: text}, true, nil
	}
	m := readMeter(ctx)
	defer m.Release()
	up, ok, err := catalogueListing(ctx, m, u, text)
	if err != nil || !ok {
		return discover.Hit{}, false, err
	}
	newest := up.entries[0]
	for _, e := range up.entries[1:] {
		if pubver.CompareStrings(e.version, newest.version) > 0 {
			newest = e
		}
	}
	latest, _ := versionCanon{}.Canonical(newest.version)
	return discover.Hit{Name: up.name, Latest: latest, Description: description(newest.pubspec)}, true, nil
}

// Children implements [discover.Catalogue]: a package name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// validName reports whether a string is a package name: a lookup, a search hit or a mirror's name of anything else names no package.
func validName(name string) bool { return names.Valid(name) == nil }

// catalogueListing reads a package's listing through u, filling it when stale, and charges m for it; found is false for a name that is no
// package name and for a package the upstream does not have.
func catalogueListing(ctx context.Context, m *workmem.Meter, u discover.Upstream, name string) (*upstreamListing, bool, error) {
	name = strings.TrimSpace(name)
	if names.Valid(name) != nil {
		return nil, false, nil //nolint:nilerr // a text that is no package name names no package; the lookup refused its shape before
	}
	doc, found, err := u.Document(ctx, listingPath(name), "")
	if err != nil || !found {
		return nil, false, err
	}
	up, err := readUpstreamListing(m, doc, name)
	if err != nil {
		return nil, false, err
	}
	return up, len(up.entries) > 0, nil
}

// Package implements [discover.Catalogue]: the versions the package's listing names, newest first by pub's order, each once, in its
// canonical form (R-CUR-006) and the first listed of two texts of one version, with its publish's time and the flag yanked (retracted);
// the description is the newest version's pubspec's. A filter that is a version finds it in whichever spelling it is typed.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	if names.Valid(strings.TrimSpace(name)) != nil {
		return discover.PackageInfo{}, lookupShape()
	}
	m := readMeter(ctx)
	defer m.Release()
	up, found, err := catalogueListing(ctx, m, u, name)
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	entries := canonicalEntries(up.entries)
	slices.SortStableFunc(entries, func(a, b upstreamEntry) int { return pubver.CompareStrings(b.version, a.version) })
	facts := make([]discover.VersionFacts, 0, len(entries))
	for _, e := range entries {
		f := discover.VersionFacts{Version: e.version, Published: e.published}
		if e.retracted {
			f.Flags = append(f.Flags, "yanked")
		}
		facts = append(facts, f)
	}
	// The typed text is one more name of the version it is equal to, beside the texts that hold it.
	var typed map[string]string
	if v, ok := (versionCanon{}).Canonical(rq.Filter); ok {
		typed = map[string]string{strings.TrimSpace(rq.Filter): v}
	}
	info := discover.PackageInfo{Found: true, Name: up.name, Description: description(entries[0].pubspec)}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageTaggedVersions(facts, typed, rq)
	return info, nil
}

// canonicalEntries are the entries under their versions' canonical forms, in their order: the first of those equal under pub's equality.
func canonicalEntries(entries []upstreamEntry) []upstreamEntry {
	out := make([]upstreamEntry, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		v, ok := versionCanon{}.Canonical(e.version)
		if !ok || seen[v] {
			continue
		}
		seen[v], e.version = true, v
		out = append(out, e)
	}
	return out
}

// description is a pubspec's description, "" for none.
func description(pubspec json.RawMessage) string {
	var p struct {
		Description string `json:"description"`
	}
	if json.Unmarshal(pubspec, &p) != nil {
		return ""
	}
	return strings.TrimSpace(p.Description)
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): a version the package's listing names, by its archive,
// under the listing's text, which its path carries, in whichever spelling it is asked. A version the listing does not name is not there.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	m := readMeter(ctx)
	defer m.Release()
	up, found, err := catalogueListing(ctx, m, u, name)
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	e, ok := up.asked(strings.TrimSpace(v))
	if !ok {
		return formats.Probe{}, false, nil
	}
	return formats.Probe{Name: up.name, Version: e.version, Files: []formats.Path{{Path: archivePath(up.name, e.version)}}}, true, nil
}
