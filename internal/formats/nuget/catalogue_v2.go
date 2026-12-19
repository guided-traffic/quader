package nuget

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The upstream catalogue of a remote whose upstream speaks NuGet v2 (formats/nuget.md R-NUGET-035, R-NUGET-045, Q-NUGET-252,
// Q-NUGET-253): the PowerShell Gallery's and Chocolatey's feeds. A lookup reads the ID's feed as the remote does, FindPackagesById and
// every page its next links name, within the bounds of one ID's feed (Q-NUGET-237); a search asks the upstream's Search() for the
// newest version of each package. Nothing is stored (R-CUR-008).
//
//	lookup  .v2/0.xml (Document: the stored copy or an unstored read)  ─next─▶ Get(next link) … at most remote.MaxV2Pages
//	search  Search()?$filter=IsAbsoluteLatestVersion&searchTerm='…'&includePrerelease=true&semVerLevel=2.0.0&$inlinecount=allpages&$skip&$top

const (
	// v2Accept is the Accept of a request to a v2 upstream.
	v2Accept = "application/atom+xml, application/xml"
	// noLevelsV2 is why the IDs of a v2 upstream have no levels.
	noLevelsV2 = "NuGet IDs have no levels; search for a word of the ID."
)

// v2CatalogueCaps are the capabilities of a v2 upstream: its Search(), no window (the galleries answer any $skip [V-live]), sizes from
// each entry's PackageSize.
func v2CatalogueCaps() discover.CatalogueCaps {
	return discover.CatalogueCaps{
		Search: discover.SearchUpstream, SearchHint: discover.SearchHintNuGetV2Search, LevelsReason: noLevelsV2, Sizes: "known",
		Guide: discover.NameGuideNuGet,
	}
}

// v2Search answers one page of the upstream's Search() from the cursor's offset: one hit per package, its newest version pre-releases
// included. The total is the upstream's m:count only where it counts past the page (Chocolatey's counts the page alone [V-live]); a page
// shorter than asked ends the search.
func v2Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	limit := q.Limit
	if limit <= 0 || limit > discover.MaxSearchHits {
		limit = discover.MaxSearchHits
	}
	skip := discover.Offset(q.Cursor)
	latest, err := odata.ParseFilter("IsAbsoluteLatestVersion")
	if err != nil {
		return discover.SearchPage{}, internalError(err)
	}
	asked := odata.Query{
		Function: odata.Search, Filter: latest, SearchTerm: strings.TrimSpace(q.Text), IncludePrerelease: true, SemVer2: true,
		InlineCount: true, Skip: skip, Top: limit, HasTop: true,
	}
	root, err := v2Root(u.Base())
	if err != nil {
		return discover.SearchPage{}, err
	}
	target := v2Function(root, "Search")
	target.RawQuery = asked.Encode()
	resp, err := u.Get(ctx, target, v2Accept, maxSearchAnswerBytes)
	if err != nil {
		return discover.SearchPage{}, err
	}
	body, err := fetchResponse(resp, "search")
	if err != nil {
		return discover.SearchPage{}, err
	}
	feed, err := odata.ReadFeed(body, maxSearchAnswerBytes, odata.MaxTop)
	if err != nil {
		return discover.SearchPage{}, invalidDocument("The upstream's NuGet v2 search answer is no feed: " + err.Error())
	}
	page := discover.SearchPage{Total: -1}
	for _, e := range feed.Entries {
		if h, ok := v2Hit(e); ok {
			page.Hits = append(page.Hits, h)
		}
	}
	got := len(feed.Entries)
	next := skip + got
	switch {
	case got < limit:
		page.Done, page.Total = true, next
	case feed.HasCount && feed.Count > int64(next):
		page.Total = int(min(feed.Count, int64(1<<31-1)))
	}
	if !page.Done {
		page.Cursor = discover.OffsetCursor(next)
	}
	return page, nil
}

// v2Hit is the hit of a search entry: its ID lower-cased, its description, tags and download count, and its version as the newest.
func v2Hit(e odata.UpstreamEntry) (discover.Hit, bool) {
	declared := strings.TrimSpace(e.Value("Id"))
	if declared == "" {
		declared = strings.TrimSpace(e.Title) // Chocolatey writes no d:Id [V-live]
	}
	lower, ok := lowerID(declared)
	if !ok {
		return discover.Hit{}, false
	}
	h := discover.Hit{Name: lower, Description: e.Value("Description")}
	if v, err := version.Parse(strings.TrimSpace(e.Value("Version"))); err == nil {
		h.Latest = v.URLForm()
	}
	h.Keywords = strings.Fields(e.Value("Tags"))
	if n, err := strconv.ParseInt(strings.TrimSpace(e.Value("DownloadCount")), 10, 64); err == nil && n >= 0 {
		h.Downloads = &n
	}
	return h, true
}

// v2Package answers the versions of an ID from its feed, newest first by NuGet's precedence, each with what its entry tells (listed,
// published, size); the newest entry's description and facts. An ID whose feed holds no entry is not found.
func v2Package(ctx context.Context, u discover.Upstream, lower string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	pages, err := v2CataloguePages(ctx, u, lower)
	if err != nil || len(pages) == 0 {
		return discover.PackageInfo{}, err
	}
	type entry struct {
		v           version.Version
		facts       discover.VersionFacts
		raw         json.RawMessage
		description string
	}
	seen := map[string]bool{}
	var es []entry
	for _, p := range pages {
		for i, leaf := range p.Leaves {
			v, err := version.Parse(p.Versions[i])
			if err != nil || seen[v.URLForm()] {
				continue
			}
			seen[v.URLForm()] = true
			raw, err := json.Marshal(leaf.Entry)
			if err != nil {
				continue
			}
			var description string
			_ = json.Unmarshal(leaf.Entry["description"], &description) //nolint:errcheck // an entry without a description tells none
			es = append(es, entry{v: v, facts: v2Facts(v, leaf.Entry, p.Sizes[v.URLForm()]), raw: raw, description: description})
		}
	}
	if len(es) == 0 {
		return discover.PackageInfo{}, nil
	}
	sort.SliceStable(es, func(i, j int) bool { return version.Compare(es[i].v, es[j].v) > 0 })
	all := make([]discover.VersionFacts, len(es))
	for i, e := range es {
		all[i] = e.facts
	}
	newest := newestLeaf{version: es[0].v.URLForm(), description: es[0].description, entry: es[0].raw}
	info := discover.PackageInfo{Found: true, Name: lower, Description: newest.description, About: newest.about(), Keywords: newest.keywords()}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(all, rq)
	return info, nil
}

// v2Facts is what an entry tells of its version: listed is a Published after 1901 (an unlisted version is dated 1900), the size its
// PackageSize announces.
func v2Facts(v version.Version, e map[string]json.RawMessage, size int64) discover.VersionFacts {
	f := discover.VersionFacts{Version: v.URLForm(), Size: size}
	var published string
	listed := true
	_ = json.Unmarshal(e["listed"], &listed)       //nolint:errcheck // an entry that says nothing is listed
	_ = json.Unmarshal(e["published"], &published) //nolint:errcheck // an entry without a date has none
	if t, err := time.Parse(time.RFC3339Nano, published); err == nil && listed {
		f.Published = t.UTC()
	}
	if !listed {
		f.Flags = append(f.Flags, "unlisted")
	}
	if v.IsPrerelease() {
		f.Flags = append(f.Flags, "prerelease")
	}
	return f
}

// v2CataloguePages reads the pages of the feed of lower for a lookup: the first through the repository's documents (its stored copy, or
// read without storing it), each next one at the address the page before names (Get, the upstream's origin or an extra host), within
// one budget of remote.MaxV2FeedBytes bytes and remote.MaxLeaves entries and at most remote.MaxV2Pages pages (Q-NUGET-237). A feed the
// upstream does not have answers no page; a next page it does not have is an upstream that contradicts itself.
func v2CataloguePages(ctx context.Context, u discover.Upstream, lower string) ([]*remote.V2Page, error) {
	doc, found, err := u.Document(ctx, V2PagePath(lower, 0), documentVariant)
	if err != nil || !found {
		return nil, err
	}
	budget := remote.NewBudget(remote.MaxV2FeedBytes)
	var pages []*remote.V2Page
	for n := 0; ; n++ {
		page, err := budget.V2Page(doc, lower, u.Base())
		if err != nil {
			return nil, err
		}
		pages = append(pages, page)
		if page.Next == nil {
			return pages, nil
		}
		if n+1 >= remote.MaxV2Pages {
			return nil, invalidDocument("The upstream's NuGet v2 feed of " + lower + " has more than " + strconv.Itoa(remote.MaxV2Pages) +
				" pages; Quader reads at most that many of one ID.")
		}
		resp, err := u.Get(ctx, page.Next, v2Accept, remote.MaxV2FeedBytes)
		if err != nil {
			return nil, err
		}
		switch resp.Status {
		case http.StatusOK:
			doc = resp.Body
		case http.StatusNotFound, http.StatusGone:
			return nil, invalidDocument("A page of the upstream's NuGet v2 feed of " + lower + " names a next page the upstream does not have.")
		default:
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
				"The upstream answered "+strconv.Itoa(resp.Status)+" for a page of its NuGet v2 feed of "+lower+".")
		}
	}
}
