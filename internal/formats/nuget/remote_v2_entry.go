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
//	a page held and fresh names it with the tags whole ──► the answer, no request
//	        └─► {id}/.v2/{version}.entry.xml ──► the answer
//	                ├─any failure, and a fresh page names it with its tags shortened─► that page's entry
//	                ├─any failure, and the whole feed is held and fresh─► no such version
//	                └─no such entry, no such function─► the feed, page by page (v2Reader.feed)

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
	// shortened says that the entry stands on a page of the feed and lost tags there (remote.V2Page.Shortened).
	shortened bool
	budget    *remote.Budget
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
	return &v2Entry{version: v, sha512: page.Hashes[ver], latest: page.Latest[ver], shortened: page.Shortened[ver], budget: b}
}

// entryFor is what the upstream says of one version, nil for a version it does not have: from a page of the ID's feed the remote holds
// within its period, else from the upstream's entry of the version, fresh, refreshed or stale. Only an answer that says that the upstream
// has no such entry or no such function is followed by the feed; a rate limit, a refused credential or a failure of the server is not,
// since the feed would meet the same upstream with more requests. A page held past its period answers then, within cache.maxStaleSeconds,
// as every stale document does (R-REPO-029). With whole the answer is shown as the one version asked for: a page that shortened its tags
// answers only where the upstream's entry cannot be had (Q-NUGET-81120). A version the whole held feed does not name may be published
// since: its entry is asked too, whose answer or 404 the remote keeps for its period, and where it cannot be had the held feed's word stands.
func (r *v2Reader) entryFor(ctx context.Context, ver string, whole bool) (*v2Entry, error) {
	held, doc, none := r.heldEntry(ctx, ver)
	current := held != nil && doc.Current()
	if current && (!whole || !held.shortened) {
		return held, nil
	}
	e, err := r.askedEntry(ctx, ver)
	if err == nil {
		held.release()
		return e, nil
	}
	if current || none {
		return held, nil
	}
	if noV2Entry(err) {
		held.release()
		return r.entryOfFeed(ctx, ver)
	}
	if s, _ := r.rq.Repo.Remote(); held != nil && withinMaxStale(s.Cache.MaxStaleSeconds, doc) {
		return held, nil
	}
	held.release()
	return nil, err
}

// heldEntry reads the pages of the feed the remote holds, in their order, up to the one that names ver, without a request: the entry with
// the page it stands on, or none, when every page of the feed is held within its period and none names it. A page is asked of the store
// only where the remote holds it (EntryState), so a page it lacks is no missing resource of the request.
func (r *v2Reader) heldEntry(ctx context.Context, ver string) (e *v2Entry, on *formats.RemoteDocument, none bool) {
	view := *r.rq
	view.CacheView = true
	budget := r.budget(ctx)
	defer func() {
		if e == nil {
			budget.Release()
		}
	}()
	feed, current := r.feedOf(budget), true
	for n := 0; ; n++ {
		path := formats.Path{Path: V2PagePath(r.id, n)}
		if st, err := r.h.Remote().EntryState(ctx, r.rq, path); err != nil || !st.Stored {
			return nil, nil, false // what cannot be read here is asked of the upstream
		}
		doc, err := r.h.Remote().Metadata(ctx, &view, path, documentVariant)
		if err != nil || !doc.Found() {
			return nil, nil, false
		}
		page, err := r.page(ctx, feed, storedPageOf(doc)) // the page after the last one Quader reads is an error here
		if err != nil {
			return nil, nil, false
		}
		if found := entryOn(page, r.id, ver, budget); found != nil {
			return found, doc, false
		}
		if current = current && doc.Current(); page.Next == nil {
			return nil, nil, current
		}
	}
}

// askedEntry reads the upstream's entry of the version through the engine. An entry the upstream does not have, or no longer has, is
// NotFound.
func (r *v2Reader) askedEntry(ctx context.Context, ver string) (*v2Entry, error) {
	doc, err := r.h.Remote().Metadata(ctx, r.rq, formats.Path{Path: V2EntryPath(r.id, ver)}, documentVariant)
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
	page, err := remote.ReadV2EntryPage(raw, maxV2EntryBytes, r.id, ver, r.origin, budget.Meter())
	if err != nil {
		budget.Release()
		return nil, err
	}
	e := entryOn(page, r.id, ver, budget)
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

// entryOfFeed reads the entry of ver from the whole feed of the ID, nil where it does not name it.
func (r *v2Reader) entryOfFeed(ctx context.Context, ver string) (*v2Entry, error) {
	feed, err := r.feed(ctx)
	if err != nil {
		return nil, err
	}
	budget := r.budget(ctx)
	l, err := feed.listing(ctx, budget)
	if err == nil {
		for _, v := range l.versions {
			if v.Row.LowerVersion == ver {
				return &v2Entry{version: v, sha512: l.hashes[ver], latest: l.latest[ver], shortened: l.shortened[ver], budget: budget}, nil
			}
		}
	}
	budget.Release()
	return nil, err
}

// withinMaxStale reports whether a document past its period may still answer where the upstream cannot be asked: until the seconds of
// cache.maxStaleSeconds after the period ended, 0 for no bound, and always when the upstream deleted it (R-REPO-029).
func withinMaxStale(seconds int, doc *formats.RemoteDocument) bool {
	longest := time.Duration(seconds) * time.Second
	return longest <= 0 || !doc.GoneAt.IsZero() || time.Since(doc.ExpiresAt) <= longest
}
