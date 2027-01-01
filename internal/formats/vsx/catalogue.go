package vsx

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/vsx.md R-VSX-018): the search through the upstream's
// api/-/search, and the lookup of an extension by its exact ID over its pages of versions, with the guide vsx for the IDs.
//
//	Search(text)        ─▶ u.Get(api/-/search?query=<text>&size=50) ─▶ its hits, an ID the text names exactly first
//	Package(id)         ─▶ u.Document(api/v2/-/query/<ns>/<ext>/<offset>) ─▶ its versions, newest first by SemVer's precedence
//	VersionProbe(id, v) ─▶ the same pages ─▶ the .vsix of every platform of the version

// noLevels is the declaration's reason for no levels.
const noLevels = "an extension ID has no levels: a namespace is part of the ID"

// searchWindow is the deepest hit the catalogue's search reaches: the first page of api/-/search, asked with 50 hits (R-VSX-018).
const searchWindow = 50

// maxSearchBytes bounds an answer of the upstream's search: 50 hits of a few hundred bytes each, with room.
const maxSearchBytes = 1 << 20

// noSearchAnswer is why an upstream whose api/-/search answers no search offers none: the reason of the engine's refusal for the cache
// period.
const noSearchAnswer = "The registry answers no search at api/-/search."

var (
	_ formats.Catalogue     = remoteAdapter{}
	_ discover.Catalogue    = remoteAdapter{}
	_ formats.VersionProber = remoteAdapter{}
)

// CatalogueCaps implements [discover.Catalogue]: the search through the upstream's api/-/search, no levels, a size per version where the
// upstream's pages list it.
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchUpstream, SearchWindow: searchWindow, SearchHint: discover.SearchHintVSXSearch, Guide: discover.NameGuideVSX,
		LevelsReason: noLevels, Sizes: "perVersion",
	}, nil
}

// searchCursor is the position of a search: the hits of the page already answered, and the extension answered first by its ID, which the
// page's later hits leave out.
type searchCursor struct {
	Offset int    `json:"offset,omitempty"`
	Pinned string `json:"pinned,omitempty"`
}

// catalogueHit is a hit of Open VSX's search, the members the catalogue reads [V-live].
type catalogueHit struct {
	Namespace     string `json:"namespace"`
	Name          string `json:"name"`
	Version       string `json:"version"`
	Timestamp     string `json:"timestamp"`
	Description   string `json:"description"`
	Verified      bool   `json:"verified"`
	Deprecated    bool   `json:"deprecated"`
	DownloadCount *int64 `json:"downloadCount"`
}

// Search implements [discover.Catalogue]: the first page of the upstream's api/-/search, answered limit hits a call. A text that is an
// extension's exact ID answers that extension first: from the page where the page names it, else from its document where the upstream has
// it.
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
	m := workmem.NewMeter(ctx, untrusted.ListingStep)
	defer m.Release()
	found, total, err := upstreamHits(ctx, m, u, text)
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
	rest := slices.DeleteFunc(slices.Clone(found), func(h discover.Hit) bool { return h.Name == cur.Pinned })
	i := min(cur.Offset, len(rest))
	for ; i < len(rest) && len(page.Hits) < limit; i++ {
		page.Hits = append(page.Hits, rest[i])
	}
	// The upstream counts its hits (totalSize); the pinned one it may not have named is counted once more.
	page.Total = max(total, len(rest))
	if cur.Pinned != "" && !slices.ContainsFunc(found, func(h discover.Hit) bool { return h.Name == cur.Pinned }) {
		page.Total++
	}
	if i == len(rest) {
		page.Done, page.Truncated = true, total > len(found)
		return page, nil
	}
	cur.Offset = i
	page.Cursor, _ = json.Marshal(cur) //nolint:errchkjson // a struct of an int and a string always encodes
	return page, nil
}

// searchURL is the first page of the upstream's search for a text, searchWindow hits, the newest version of each.
func searchURL(base *url.URL, text string) (*url.URL, error) {
	u, err := upstreamurl.Path(base, pathSearch)
	if err != nil {
		return nil, err
	}
	u.RawQuery = url.Values{
		"query": {text}, "size": {strconv.Itoa(searchWindow)}, "offset": {"0"}, "includeAllVersions": {"false"},
	}.Encode()
	return u, nil
}

// upstreamHits reads the first page of the upstream's search for text: its first searchWindow hits, each ID once, and the count the
// upstream names. A hit whose ID is none is left out.
func upstreamHits(ctx context.Context, m *workmem.Meter, u discover.Upstream, text string) (found []discover.Hit, total int, err error) {
	target, err := searchURL(u.Base(), text)
	if err != nil {
		return nil, 0, err
	}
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
	noAnswer := &discover.UnavailableError{
		Reason: "The registry's answer at api/-/search is no answer of Open VSX's search.", Hint: discover.SearchHintNoSearch, Shape: true,
	}
	extensions, listed, err := untrusted.ReadListing[catalogueHit](resp.Body, untrusted.Listing{
		List: "extensions", First: searchWindow, Members: map[string]any{"totalSize": &total}, Unusable: noAnswer,
	}, m)
	if err != nil {
		return nil, 0, err
	}
	if listed < 0 {
		return nil, 0, noAnswer
	}
	for _, h := range extensions {
		e, ok := extensionOf(h.Namespace, h.Name)
		if !ok || slices.ContainsFunc(found, func(f discover.Hit) bool { return f.Name == e.id() }) {
			continue
		}
		found = append(found, h.hit(e))
	}
	return found, max(total, len(found)), nil
}

// hit is the catalogue's hit of a search's entry.
func (h catalogueHit) hit(e extension) discover.Hit {
	out := discover.Hit{Name: e.id(), Description: h.Description, Latest: h.Version}
	out.Updated, _ = time.Parse(time.RFC3339Nano, h.Timestamp)
	if h.Verified {
		out.Flags = append(out.Flags, "verified")
	}
	if h.Deprecated {
		out.Flags = append(out.Flags, "deprecated")
	}
	if h.DownloadCount != nil && *h.DownloadCount >= 0 {
		out.Downloads = h.DownloadCount
	}
	return out
}

// readSearchCursor reads a search's cursor: the start for none.
func readSearchCursor(c discover.Cursor) (searchCursor, error) {
	var cur searchCursor
	if len(c) == 0 {
		return cur, nil
	}
	if err := json.Unmarshal(c, &cur); err != nil || cur.Offset < 0 || cur.Offset > searchWindow || cur.Pinned != "" && !validID(cur.Pinned) {
		return searchCursor{}, errs.E(errs.Invalid, errs.CodeInvalidCursor, "The search cursor is not one this format wrote.")
	}
	return cur, nil
}

// validID reports whether a text is an extension's ID.
func validID(text string) bool {
	_, err := names.ParseID(text)
	return err == nil
}

// pinnedHit is the hit of a search's text that is an extension's exact ID the upstream has: the page's hit, else the extension's
// document, which names its newest version. ok is false for a text that is no ID and for an extension the upstream does not have.
func pinnedHit(ctx context.Context, u discover.Upstream, text string, found []discover.Hit) (h discover.Hit, ok bool, err error) {
	id, err := names.ParseID(text)
	if err != nil {
		return discover.Hit{}, false, nil //nolint:nilerr // a text that is no ID pins nothing
	}
	e := extension{ns: names.Fold(id.Namespace), name: names.Fold(id.Name)}
	if i := slices.IndexFunc(found, func(f discover.Hit) bool { return f.Name == e.id() }); i >= 0 {
		return found[i], true, nil
	}
	doc, found2, err := u.Document(ctx, e.document(), "")
	if err != nil || !found2 {
		return discover.Hit{}, false, err
	}
	o, err := readObject(e, doc)
	if err != nil {
		return discover.Hit{}, false, nil //nolint:nilerr // a document that is none pins nothing; the lookup names it
	}
	var c catalogueHit
	_ = json.Unmarshal(o.Description, &c.Description)
	_ = json.Unmarshal(o.Verified, &c.Verified)
	_ = json.Unmarshal(o.Deprecated, &c.Deprecated)
	c.Version, c.Timestamp = o.Version, o.Timestamp
	return c.hit(e), true, nil
}

// Children implements [discover.Catalogue]: an ID has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// Package implements [discover.Catalogue]: the versions the upstream's pages list for the ID, newest first, each with the sum of its
// platforms' downloadSizes where the pages list them; an extension the upstream does not have is not found.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	id, err := names.ParseID(strings.TrimSpace(name))
	if err != nil {
		return discover.PackageInfo{}, formats.NameShapeError("An extension's ID is <namespace>.<name>, as redhat.vscode-yaml.")
	}
	e := extension{ns: names.Fold(id.Namespace), name: names.Fold(id.Name)}
	objects, found, err := catalogueObjects(ctx, u, e)
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	var versions []string
	pre := map[string]bool{}
	size := map[string]int64{}
	for _, o := range objects {
		if !slices.Contains(versions, o.Version) {
			versions = append(versions, o.Version)
		}
		pre[o.Version] = pre[o.Version] || o.PreRelease
		size[o.Version] += o.downloadSize()
	}
	if len(versions) == 0 {
		return discover.PackageInfo{}, nil
	}
	slices.SortFunc(versions, func(a, b string) int { return version.CompareStrings(b, a) })
	facts := make([]discover.VersionFacts, len(versions))
	for i, v := range versions {
		facts[i].Version, facts[i].Size = v, size[v]
		if pre[v] {
			facts[i].Flags = []string{discover.FlagPrerelease}
		}
	}
	info := discover.PackageInfo{Found: true, Name: e.id()}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(facts, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): the .vsix of every platform the upstream lists for the
// version.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	id, err := names.ParseID(strings.TrimSpace(name))
	if err != nil {
		return formats.Probe{}, false, nil //nolint:nilerr // a text that is no ID names no version
	}
	e := extension{ns: names.Fold(id.Namespace), name: names.Fold(id.Name)}
	objects, found, err := catalogueObjects(ctx, u, e)
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	p := formats.Probe{Name: e.id(), Version: v}
	for _, o := range objects {
		if o.Version == v {
			p.Files = append(p.Files, formats.Path{Path: o.location(e).stored()})
		}
	}
	return p, len(p.Files) > 0, nil
}

// catalogueObjects reads every page of an extension's versions through the upstream's documents; found is false where the upstream has no
// document of the extension.
func catalogueObjects(ctx context.Context, u discover.Upstream, e extension) ([]upstreamObject, bool, error) {
	if _, found, err := u.Document(ctx, e.document(), ""); err != nil || !found {
		return nil, false, err
	}
	var out []upstreamObject
	err := eachPage(e, func(path string) ([]byte, bool, error) { return u.Document(ctx, path, "") }, func(o upstreamObject) bool {
		out = append(out, o)
		return false
	})
	if err != nil {
		return nil, false, err
	}
	return out, true, nil
}
