package nuget

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/workmem"
)

// A question about one version of a remote whose upstream speaks NuGet v2 (R-NUGET-045, Q-NUGET-66240): Packages(Id,Version), and the
// SHA-512 of a package to fetch. It costs the upstream one request, whatever number of pages the ID's feed has.
//
//	pages held and fresh ──names it, or is the whole feed──► the answer, no request
//	        └─► {id}/.v2/{version}.entry.xml ──► the answer
//	                └─no such entry, no such function─► the feed, page by page (readV2Feed)

const v2EntrySuffix = ".entry.xml"

// V2EntryPath is the canonical path of a v2 upstream's entry of one version, both in their URL form.
func V2EntryPath(lowerID, lowerVersion string) string {
	return lowerID + "/" + canonV2 + "/" + lowerVersion + v2EntrySuffix
}

// v2EntryVersion reads the file name of an entry, "<version>.entry.xml" with the version in its URL form.
func v2EntryVersion(file string) (string, bool) {
	raw, ok := strings.CutSuffix(file, v2EntrySuffix)
	if !ok {
		return "", false
	}
	v, ok := urlForm(raw)
	if !ok || v != raw {
		return "", false
	}
	return v, true
}

// v2EntryURL is the address of the entry of one version below a v2 upstream's root: Packages(Id='…',Version='…'), a quote inside a
// text doubled (R-NUGET-042).
func v2EntryURL(root *url.URL, lowerID, lowerVersion string) *url.URL {
	entity := func(escape func(string) string) string {
		quoted := func(s string) string { return "'" + escape(strings.ReplaceAll(s, "'", "''")) + "'" }
		return "Packages(Id=" + quoted(lowerID) + ",Version=" + quoted(lowerVersion) + ")"
	}
	u := *root
	u.RawPath = root.EscapedPath() + entity(url.PathEscape)
	u.Path += entity(func(s string) string { return s })
	return &u
}

// v2EntryMappings checks a fetched entry before it is stored, that it is the entry of the ID and the version asked for, and returns the
// URL-map row of its package, as the fill of a page does (v2PageMappings). An entry lists nothing: it says nothing of the ID's other
// versions (R-REPO-079).
func v2EntryMappings(rc formats.RemoteContext, t target, doc []byte, m *workmem.Meter) ([]formats.URLMapping, error) {
	page, err := remote.ReadV2EntryPage(doc, maxV2EntryBytes, t.id, t.version, rc.Upstream, m)
	if err != nil {
		return nil, err
	}
	u, ok := page.Packages[t.version]
	if !ok {
		return nil, nil
	}
	return []formats.URLMapping{{Path: formats.Path{Path: NupkgPath(t.id, t.version)}, Upstream: u.String()}}, nil
}

// v2Entry is what a v2 upstream says of one version: the version as the registration's conversion reads it, the SHA-512 it announces, nil
// for none, and its latest flags.
type v2Entry struct {
	version remote.Version
	sha512  []byte
	latest  remote.V2Latest
	budget  *remote.Budget
}

// release gives back the memory what was read for the entry charged; an entry that is nil has none.
func (e *v2Entry) release() {
	if e != nil {
		e.budget.Release()
	}
}

// entryOn is the entry of ver on a page; nil where the page does not name it. What it holds stays charged to b.
func entryOn(page *remote.V2Page, lowerID, ver string, b *remote.Budget) *v2Entry {
	i := slices.Index(page.Versions, ver)
	if i < 0 {
		return nil
	}
	v, ok := remote.Convert(page.Leaves[i], lowerID)
	if !ok {
		return nil
	}
	return &v2Entry{version: v, sha512: page.Hashes[ver], latest: page.Latest[ver], budget: b}
}

// v2EntryFor is what the upstream of a remote of a v2 upstream says of one version, nil for a version it does not have: from a page of
// the ID's feed the remote holds within its period, else from the upstream's entry of the version, fresh, refreshed or stale. Only an
// answer that says that the upstream has no such entry or no such function is followed by the feed; a rate limit, a refused credential
// or a failure of the server is not, since the feed would meet the same upstream with more requests. A page held past its period
// answers then, within cache.maxStaleSeconds, as every stale document does (R-REPO-029).
func v2EntryFor(ctx context.Context, h formats.Host, rq *formats.Request, lowerID, ver string) (*v2Entry, error) {
	origin, err := upstreamOf(rq)
	if err != nil {
		return nil, err
	}
	held, doc, whole := heldV2Entry(ctx, h, rq, lowerID, ver, origin)
	if whole || held != nil && doc.Current() {
		return held, nil
	}
	e, err := askedV2Entry(ctx, h, rq, lowerID, ver, origin)
	if err == nil {
		held.release()
		return e, nil
	}
	if noV2Entry(err) {
		held.release()
		return v2EntryOfFeed(ctx, h, rq, lowerID, ver, origin)
	}
	if s, _ := rq.Repo.Remote(); held != nil && withinMaxStale(s.Cache.MaxStaleSeconds, doc) {
		return held, nil
	}
	held.release()
	return nil, err
}

// heldV2Entry reads the pages of the feed of lowerID the remote holds, in their order, up to the one that names ver, without a request:
// the entry with the page it stands on, or whole, when every page of the feed is held within its period and none names it. A page is
// asked of the store only where the remote holds it (EntryState), so a page it lacks is no missing resource of the request.
func heldV2Entry(ctx context.Context, h formats.Host, rq *formats.Request, lowerID, ver string, origin *url.URL) (e *v2Entry, on *formats.RemoteDocument, whole bool) {
	view := *rq
	view.CacheView = true
	budget := remote.NewBudget(ctx, remote.MaxV2FeedBytes)
	defer func() {
		if e == nil {
			budget.Release()
		}
	}()
	current := true
	for n := range remote.MaxV2Pages {
		path := formats.Path{Path: V2PagePath(lowerID, n)}
		if st, err := h.Remote().EntryState(ctx, rq, path); err != nil || !st.Stored {
			return nil, nil, false // what cannot be read here is asked of the upstream
		}
		doc, err := h.Remote().Metadata(ctx, &view, path, documentVariant)
		if err != nil || !doc.Found() {
			return nil, nil, false
		}
		raw, err := doc.Bytes(ctx)
		if err != nil {
			return nil, nil, false
		}
		page, err := budget.V2Page(raw, lowerID, origin)
		if err != nil {
			return nil, nil, false
		}
		if found := entryOn(page, lowerID, ver, budget); found != nil {
			return found, doc, false
		}
		if current = current && doc.Current(); page.Next == nil {
			return nil, nil, current
		}
	}
	return nil, nil, false
}

// askedV2Entry reads the upstream's entry of the version through the engine. An entry the upstream does not have, or no longer has, is
// NotFound.
func askedV2Entry(ctx context.Context, h formats.Host, rq *formats.Request, lowerID, ver string, origin *url.URL) (*v2Entry, error) {
	doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: V2EntryPath(lowerID, ver)}, documentVariant)
	if err != nil {
		return nil, err
	}
	missing := errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
	if !doc.Found() || !doc.GoneAt.IsZero() {
		return nil, missing
	}
	raw, err := doc.Bytes(ctx)
	if err != nil {
		return nil, err
	}
	budget := remote.NewBudget(ctx, maxV2EntryBytes)
	page, err := remote.ReadV2EntryPage(raw, maxV2EntryBytes, lowerID, ver, origin, budget.Meter())
	if err != nil {
		budget.Release()
		return nil, err
	}
	e := entryOn(page, lowerID, ver, budget)
	if e == nil {
		budget.Release()
		return nil, missing
	}
	return e, nil
}

// noV2Entry reports whether the answer for an entry says that the upstream has no such entry or does not serve the function: its 404, a
// refusal of the request itself, and an answer that is no entry of the version.
func noV2Entry(err error) bool {
	if errs.KindOf(err) == errs.NotFound || errs.IsUpstreamNotServed(err) {
		return true
	}
	e, ok := errs.As(err)
	if !ok {
		return false
	}
	switch e.Code {
	case errs.CodeNuGetInvalidUpstreamDocument, errs.CodeUpstreamItemTooLarge, errs.CodeUpstreamContentTypeBlocked,
		errs.CodeForeignHostDenied, errs.CodeInsecureRedirect, errs.CodeTooManyRedirects:
		return true
	}
	return false
}

// v2EntryOfFeed reads the entry of ver from the whole feed of the ID, which it records as the listing it is (recordV2Listing).
func v2EntryOfFeed(ctx context.Context, h formats.Host, rq *formats.Request, lowerID, ver string, origin *url.URL) (*v2Entry, error) {
	feed, err := readV2Feed(ctx, h, rq, lowerID)
	if err != nil {
		return nil, err
	}
	budget := remote.NewBudget(ctx, remote.MaxV2FeedBytes)
	e, err := feed.entry(ctx, lowerID, ver, origin, budget, func(vs []remote.Version) {
		recordV2Listing(ctx, rq, lowerID, "v2/"+feed.fingerprint(), len(feed.pages), vs)
	})
	if e == nil {
		budget.Release()
	}
	return e, err
}

// entry is the entry of ver in the pages, nil where none names it; listed is told every version of them.
func (f *v2Feed) entry(ctx context.Context, lowerID, ver string, origin *url.URL, b *remote.Budget, listed func([]remote.Version)) (*v2Entry, error) {
	hashes, latest := map[string][]byte{}, map[string]remote.V2Latest{}
	vs, err := f.versions(ctx, lowerID, origin, b, hashes, latest)
	if err != nil {
		return nil, err
	}
	listed(vs)
	for _, v := range vs {
		if v.Row.LowerVersion == ver {
			return &v2Entry{version: v, sha512: hashes[ver], latest: latest[ver], budget: b}, nil
		}
	}
	return nil, nil
}

// withinMaxStale reports whether a document past its period may still answer where the upstream cannot be asked: until the seconds of
// cache.maxStaleSeconds after the period ended, 0 for no bound, and always when the upstream deleted it (R-REPO-029).
func withinMaxStale(seconds int, doc *formats.RemoteDocument) bool {
	longest := time.Duration(seconds) * time.Second
	return longest <= 0 || !doc.GoneAt.IsZero() || time.Since(doc.ExpiresAt) <= longest
}
