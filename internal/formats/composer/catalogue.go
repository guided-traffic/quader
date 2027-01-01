package composer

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
	"github.com/guided-traffic/quader/internal/formats/composer/names"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/composer.md R-COMPOSER-018): a package is looked up by its
// exact name over its two documents, as Composer reads them, and searched through the search template the upstream's packages.json names
// (Packagist's on packagist.org, Drupal's on its own host), as composer search asks it, within its first 100 hits (Q-COMPOSER-40). A
// search for a package's name answers that package first where the upstream has it, also where the upstream's own search ranks it
// elsewhere or not at all (Drupal's search finds no name with its vendor). An upstream without a search searches none, and the guide
// under the lookup says where Packagist shows a package's name. A version is named in the form a person reads (Q-COMPOSER-41).
//
//	CatalogueCaps         ─▶ u.Document(upstream/packages.json) ─▶ search upstream with a search template, none without
//	Search(q)             ─▶ u.Document(p2/<q>.json) for a q that is a package's name ─▶ GET <search with %query% q>, then each next
//	Package(name)         ─▶ u.Document(p2/<name>.json), u.Document(p2/<name>~dev.json) ─▶ their versions, newest first
//	VersionProbe(name, v) ─▶ the same ─▶ the version's archive (a probe, R-CUR-011)

// noLevels is the declaration's reason for no levels.
const noLevels = "a package's name has no levels Composer lists"

// searchWindow is the deepest hit the catalogue's search reaches (Q-COMPOSER-40): the upstream's pages are followed by their next up to
// this many hits, as Cargo's search reaches its API's largest page.
const searchWindow = 100

// maxSearchPages bounds the upstream's pages one call of Search reads: Packagist answers 15 hits a page, Drupal 50 [V-live], and a call
// asks for at most discover.MaxSearchHits.
const maxSearchPages = 4

// maxSearchBytes bounds an upstream's page of a search: Packagist's page of 15 hits is about 4 KB, Drupal's of 50 about 13 KB [V-live].
const maxSearchBytes = 1 << 20

// noSearchAnswer is why an upstream whose search template answers no search offers none: the reason of the engine's refusal for the
// cache period.
const noSearchAnswer = "The upstream's search named in its packages.json answers no search."

var (
	_ formats.Catalogue     = remoteAdapter{}
	_ discover.Catalogue    = remoteAdapter{}
	_ formats.VersionProber = remoteAdapter{}
)

// catalogueRoot reads the upstream's packages.json through u, which names the search: the stored copy, else the catalogue's kept one
// (discover.KeptBytes), which the engine resolves the address of a package's document from as well.
func catalogueRoot(ctx context.Context, u discover.Upstream) (*upstreamRoot, error) {
	doc, found, err := discover.Held(ctx, u, UpstreamDiscoveryPath, "")
	if err == nil && !found {
		doc, found, err = discover.KeptBytes(ctx, u, UpstreamDiscoveryPath, "", func(_ context.Context, doc []byte) error {
			_, err := parseRoot(doc)
			return err
		})
	}
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, notARoot("the upstream has none at its URL")
	}
	return parseRoot(doc)
}

// CatalogueCaps implements [discover.Catalogue]: a search through the upstream's search template where its packages.json names one,
// none otherwise; no levels; a document tells no size; the guide of a package's name.
func (remoteAdapter) CatalogueCaps(ctx context.Context, u discover.Upstream) (discover.CatalogueCaps, error) {
	root, err := catalogueRoot(ctx, u)
	if err != nil {
		return discover.CatalogueCaps{}, err
	}
	caps := discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, LevelsReason: noLevels, Sizes: "unknown",
		Guide: discover.NameGuideComposer,
	}
	if root.search == "" {
		return caps, nil
	}
	target, err := root.searchURL(u.Base(), "q")
	if err != nil {
		return caps, nil //nolint:nilerr // a template that names no address is no search: the remote looks names up alone
	}
	caps.Search, caps.SearchWindow, caps.SearchHint = discover.SearchUpstream, searchWindow, discover.SearchHintComposerSearch
	if host := strings.ToLower(target.Hostname()); host != strings.ToLower(u.Base().Hostname()) {
		caps.Hosts = []string{host}
	}
	return caps, nil
}

// searchCursor is the position of a search: the upstream's page it continues on (the first page's address or a next the upstream
// named), the hits of that page already answered, the hits answered before, the package answered first by its name, which a later
// page leaves out, and whether the upstream's own hits named it, so that the total counts it once.
type searchCursor struct {
	Page   string `json:"page"`
	Skip   int    `json:"skip,omitempty"`
	Offset int    `json:"offset,omitempty"`
	Pinned string `json:"pinned,omitempty"`
	Listed bool   `json:"listed,omitempty"`
}

// searchAnswer is a page of a Composer repository's search, the members Quader reads [V-live]: the results a search can still answer,
// how many the page lists, the upstream's count and the address of its next page.
type searchAnswer struct {
	results []searchResult
	listed  int
	total   int
	next    string
}

type searchResult struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Downloads   *int64          `json:"downloads"`
	Virtual     bool            `json:"virtual"`
	Abandoned   json.RawMessage `json:"abandoned"`
}

// Search implements [discover.Catalogue]: one page of the upstream's search, `<search>` with %query% the text and %type% empty, as
// composer search asks it, the upstream's pages followed by their next on the search's own address. A text that is a package's name
// first reads that package's document: a package the upstream has is the first hit, whatever the search ranks. A hit is named by its
// name in lower case, the name rule's (R-COMPOSER-003); a virtual package, which names no package of its own, is left out, an abandoned
// one carries the flag deprecated.
func (a remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	root, err := catalogueRoot(ctx, u)
	if err != nil {
		return discover.SearchPage{}, err
	}
	if root.search == "" {
		return discover.SearchPage{}, discover.ErrNotOffered
	}
	first, err := root.searchURL(u.Base(), strings.TrimSpace(q.Text))
	if err != nil {
		return discover.SearchPage{}, &discover.UnavailableError{Reason: noSearchAnswer, Hint: discover.SearchHintNoSearch, Shape: true}
	}
	limit := q.Limit
	if limit <= 0 || limit > discover.MaxSearchHits {
		limit = discover.MaxSearchHits
	}
	cur, err := readSearchCursor(q.Cursor, first)
	if err != nil {
		return discover.SearchPage{}, err
	}
	var page discover.SearchPage
	if len(q.Cursor) == 0 {
		hit, ok, err := a.pinnedHit(ctx, u, q.Text)
		if err != nil {
			return discover.SearchPage{}, err
		}
		if ok {
			page.Hits, cur.Pinned = append(page.Hits, hit), hit.Name
		}
	}
	if cur.Offset >= searchWindow {
		return discover.SearchPage{Total: -1, Done: true, Truncated: true}, nil
	}
	return searchPages(ctx, u, first, cur, page, limit)
}

// searchPages fills page from the upstream's pages from cur on, until it holds limit hits, the upstream's pages end or the window does.
func searchPages(ctx context.Context, u discover.Upstream, first *url.URL, cur searchCursor, page discover.SearchPage, limit int) (discover.SearchPage, error) {
	m := newMeter(ctx)
	defer m.Release()
	for range maxSearchPages {
		target, _ := url.Parse(cur.Page) // readSearchCursor parsed it
		ans, err := searchPage(ctx, m, u, target)
		if err != nil {
			return discover.SearchPage{}, err
		}
		rows := ans.results[min(cur.Skip, len(ans.results)):]
		taken := 0
		for _, r := range rows {
			if len(page.Hits) == limit || cur.Offset+taken >= searchWindow {
				break
			}
			taken++
			name := lowerASCII(strings.TrimSpace(r.Name))
			if name == cur.Pinned {
				cur.Listed = true
			}
			if r.Virtual || names.Valid(name) != nil || name == cur.Pinned {
				continue
			}
			h := discover.Hit{Name: name, Description: r.Description}
			if r.Downloads != nil && *r.Downloads > 0 {
				n := *r.Downloads
				h.Downloads = &n
			}
			if abandoned(r.Abandoned) {
				h.Flags = []string{"deprecated"}
			}
			page.Hits = append(page.Hits, h)
		}
		cur.Skip, cur.Offset = cur.Skip+taken, cur.Offset+taken
		// The upstream's count, and the package the text names where its own hits have not named it so far (Drupal's search does not
		// find drupal/token by that text).
		page.Total = max(ans.total, cur.Offset)
		if cur.Pinned != "" && !cur.Listed {
			page.Total++
		}
		next, more := nextPage(first, ans.next)
		switch {
		case cur.Offset >= searchWindow:
			page.Done, page.Truncated = true, page.Total > searchWindow
			return page, nil
		case cur.Skip < ans.listed:
			// The page holds more than the call took: the next call goes on on it.
		case !more:
			page.Done = true
			return page, nil
		default:
			cur.Page, cur.Skip = next.String(), 0
		}
		if len(page.Hits) == limit {
			break
		}
	}
	page.Cursor, _ = json.Marshal(cur) //nolint:errchkjson // a struct of strings and ints always encodes
	return page, nil
}

// searchPage reads one page of the upstream's search: its first searchWindow results, behind which no search goes.
func searchPage(ctx context.Context, m *workmem.Meter, u discover.Upstream, target *url.URL) (*searchAnswer, error) {
	resp, err := u.Get(ctx, target, "application/json", maxSearchBytes)
	if e, ok := errs.As(err); ok && e.Code == errs.CodeForeignHostDenied {
		// The search is on a host the remote may not reach: an upstream without a preset whose search is elsewhere.
		return nil, &discover.UnavailableError{Reason: "The upstream's search is on a host the remote may not reach.", Hint: discover.SearchHintNoSearch}
	}
	if err != nil {
		return nil, err
	}
	switch resp.Status {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return nil, &discover.UnavailableError{Reason: noSearchAnswer, Hint: discover.SearchHintNoSearch}
	default:
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's search answered "+strconv.Itoa(resp.Status)+".")
	}
	var ans searchAnswer
	ans.results, ans.listed, err = untrusted.ReadListing[searchResult](resp.Body, untrusted.Listing{
		List: "results", First: searchWindow, Members: map[string]any{"total": &ans.total, "next": &ans.next},
		Unusable: &discover.UnavailableError{
			Reason: "The upstream's search answer is no answer of a Composer repository's search.",
			Hint:   discover.SearchHintNoSearch, Shape: true,
		},
	}, m)
	if err != nil {
		return nil, err
	}
	return &ans, nil
}

// readSearchCursor reads a search's cursor: the first page for none, else a page on the first page's address, so that a cursor never
// sends the search elsewhere.
func readSearchCursor(c discover.Cursor, first *url.URL) (searchCursor, error) {
	if len(c) == 0 {
		return searchCursor{Page: first.String()}, nil
	}
	var cur searchCursor
	if err := json.Unmarshal(c, &cur); err == nil && cur.Skip >= 0 && cur.Offset >= 0 {
		if p, err := url.Parse(cur.Page); err == nil && samePlace(first, p) {
			return cur, nil
		}
	}
	return searchCursor{}, errs.E(errs.Invalid, errs.CodeInvalidCursor, "The search cursor is not one this format wrote.")
}

// nextPage is the upstream's next page, where it names one on its search's own address; more is false otherwise.
func nextPage(first *url.URL, next string) (*url.URL, bool) {
	if next == "" {
		return nil, false
	}
	u, err := webURL(next)
	if err != nil || !samePlace(first, u) {
		return nil, false
	}
	return u, true
}

// samePlace reports whether two addresses have one scheme, host and path: a later page of a search differs in its query alone.
func samePlace(a, b *url.URL) bool {
	return a.Scheme == b.Scheme && strings.EqualFold(a.Host, b.Host) && a.EscapedPath() == b.EscapedPath() && b.User == nil
}

// abandoned reads a search hit's abandoned: true, or the name of the package to use instead.
func abandoned(raw json.RawMessage) bool {
	var b bool
	var s string
	switch {
	case len(raw) == 0:
		return false
	case json.Unmarshal(raw, &b) == nil:
		return b
	default:
		return json.Unmarshal(raw, &s) == nil && s != ""
	}
}

// pinnedHit is the hit of a search's text that is a package's name the upstream has (Q-COMPOSER-40): its newest tagged version's
// description and the version; ok is false for a text that is no name and for a package the upstream does not have.
func (a remoteAdapter) pinnedHit(ctx context.Context, u discover.Upstream, text string) (discover.Hit, bool, error) {
	lname, ok := lookupName(text)
	if !ok {
		return discover.Hit{}, false, nil
	}
	mem := newMeter(ctx)
	defer mem.Release()
	entries, found, err := a.catalogueEntries(ctx, mem, u, lname)
	if err != nil || !found || len(entries) == 0 {
		return discover.Hit{}, false, err
	}
	newest := slices.MaxFunc(entries, func(x, y remoteEntry) int { return compareEntries(x, y) })
	h := discover.Hit{Name: lname, Latest: semver.Display(newest.normalized)}
	h.Description, _ = stringMember(newest.entry, "description")
	return h, true, nil
}

// compareEntries orders two entries as Composer orders their versions, a tagged version above every dev branch.
func compareEntries(x, y remoteEntry) int { return semver.Compare(x.normalized, y.normalized) }

// Children implements [discover.Catalogue]: a package's name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// lookupName folds a looked-up name to lower case, the only spelling Composer asks (R-COMPOSER-003); ok is false for no package's name.
func lookupName(name string) (lname string, ok bool) {
	lname = lowerASCII(strings.TrimSpace(name))
	return lname, names.Valid(lname) == nil
}

// catalogueEntries reads the entries of the package with the name lookupName gave through u, both documents, filling each when stale;
// found is false for a package the upstream does not have.
func (a remoteAdapter) catalogueEntries(ctx context.Context, mem *workmem.Meter, u discover.Upstream, name string) ([]remoteEntry, bool, error) {
	var out []remoteEntry
	found := false
	for _, dev := range []bool{false, true} {
		doc, ok, err := u.Document(ctx, documentPath(name, dev), "")
		if err != nil {
			return nil, false, err
		}
		if !ok {
			continue
		}
		up, err := readDocument(ctx, mem, doc, name, dev, a.f.limits())
		if err != nil {
			return nil, false, err
		}
		found = true
		out = append(out, up.entries...)
	}
	return out, found, nil
}

// Package implements [discover.Catalogue]: the versions both documents list, newest first by Composer's order (R-COMPOSER-004), each
// once, named in the form a person reads (versionCanon, Q-COMPOSER-41). A document tells the time a version was published and no size.
func (a remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	lname, ok := lookupName(name)
	if !ok {
		return discover.PackageInfo{}, formats.NameShapeError("A Composer lookup takes a package's name, for example monolog/monolog.")
	}
	mem := newMeter(ctx)
	defer mem.Release()
	entries, found, err := a.catalogueEntries(ctx, mem, u, lname)
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	slices.SortStableFunc(entries, func(x, y remoteEntry) int { return compareEntries(y, x) })
	seen := map[string]bool{}
	var facts []discover.VersionFacts
	for _, e := range entries {
		if seen[e.normalized] {
			continue
		}
		seen[e.normalized] = true
		facts = append(facts, discover.VersionFacts{Version: semver.Display(e.normalized), Published: publishedOf(e)})
	}
	info := discover.PackageInfo{Found: true, Name: lname}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(facts, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): a version one of the documents lists, by its archive.
// A version neither lists is not there, and neither is one of a name that names no package.
func (a remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	lname, ok := lookupName(name)
	if !ok {
		return formats.Probe{}, false, nil
	}
	want, err := semver.Normalize(strings.TrimSpace(v))
	if err != nil {
		return formats.Probe{}, false, nil //nolint:nilerr // a string that is no version names no version the upstream has
	}
	mem := newMeter(ctx)
	defer mem.Release()
	entries, found, err := a.catalogueEntries(ctx, mem, u, lname)
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	for _, e := range entries {
		if e.normalized == want {
			return formats.Probe{
				Name: lname, Version: semver.Display(e.normalized), Files: []formats.Path{{Path: e.path()}},
			}, true, nil
		}
	}
	return formats.Probe{}, false, nil
}
