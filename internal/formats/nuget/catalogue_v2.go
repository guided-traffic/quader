package nuget

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The upstream catalogue of a remote whose upstream speaks NuGet v2 (formats/nuget.md R-NUGET-035, R-NUGET-045, Q-NUGET-252 to
// Q-NUGET-255, Q-NUGET-42900): the PowerShell Gallery's and Chocolatey's feeds. A lookup reads the ID's feed as the remote does, FindPackagesById and
// every page its next links name, the pages the remote holds from its store, within the bounds of one ID's feed (Q-NUGET-237); a search
// asks the upstream's Search() for the newest version of each package; a Chocolatey package's README is its description. Nothing is
// stored (R-CUR-008).
//
//	lookup  .v2/0.xml (Held: the stored copy; else Document, an unstored read)  ─next─▶ .v2/n.xml while held, else Get(next link)
//	        … at most remote.MaxV2Pages
//	README  the version's entry on the held pages, else Packages(Id='…',Version='…')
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
// shorter than asked ends the search. Of an answer with more entries than were asked for it takes those, as the search of a v3 upstream
// does (Search), and what it reads is charged and given back with the answer (Q-NUGET-66300).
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
	body, err := answered(resp, "search")
	if err != nil {
		return discover.SearchPage{}, err
	}
	budget := remote.NewBudget(ctx, maxSearchAnswerBytes)
	defer budget.Release()
	feed, err := budget.V2Search(body, odata.MaxTop)
	if err != nil {
		return discover.SearchPage{}, err
	}
	rows := feed.Entries
	if len(rows) > limit && feed.HasCount && int64(skip+len(rows)) > feed.Count {
		// More than was asked for and than can follow skip: a feed of static files, which answers every package to every page.
		rows = rows[min(skip, len(rows)):]
	}
	rows = rows[:min(limit, len(rows))]
	page := discover.SearchPage{Total: -1}
	for _, e := range rows {
		if h, ok := v2Hit(e); ok {
			page.Hits = append(page.Hits, h)
		}
	}
	got := len(rows)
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
	if chocolateyHit(e) {
		h.Description = chocolateyLine(e.Value("Summary"), h.Description) // Markdown (Q-NUGET-254)
	}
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
	budget := remote.NewBudget(ctx, remote.MaxV2FeedBytes)
	defer budget.Release()
	pages, part, err := v2CataloguePages(ctx, u, lower, budget)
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
			es = append(es, entry{v: v, facts: v2Facts(v, leaf.Entry, p.Sizes[v.URLForm()]), raw: leaf.Entry, description: v2Line(leaf.Entry)})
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
	info := discover.PackageInfo{Found: true, HeldPart: part, Name: lower, Description: newest.description, About: newest.about(), Keywords: newest.keywords()}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(all, rq)
	return info, nil
}

// chocolateyHit reports whether a search's entry names one of the five addresses of Chocolatey's .nuspec (R-NUGET-049), which mark a
// Chocolatey package as they do a stored version (rows.IsChocolatey).
func chocolateyHit(e odata.UpstreamEntry) bool {
	for _, p := range [...]string{"PackageSourceUrl", "ProjectSourceUrl", "DocsUrl", "BugTrackerUrl", "MailingListUrl"} {
		if strings.TrimSpace(e.Value(p)) != "" {
			return true
		}
	}
	return false
}

// v2Line is the description an entry is shown with: a Chocolatey package's line (Q-NUGET-254), else the description as written.
func v2Line(entry json.RawMessage) string {
	var e struct {
		Description string `json:"description"`
		Summary     string `json:"summary"`
	}
	_ = json.Unmarshal(entry, &e) //nolint:errcheck // an entry without the texts tells none
	if !rows.IsChocolatey(entry) {
		return e.Description
	}
	return chocolateyLine(e.Summary, e.Description)
}

// v2Facts is what an entry tells of its version: listed is a Published after 1901 (an unlisted version is dated 1900), the size its
// PackageSize announces.
func v2Facts(v version.Version, entry json.RawMessage, size int64) discover.VersionFacts {
	f := discover.VersionFacts{Version: v.URLForm(), Size: size}
	e := struct {
		Listed    bool   `json:"listed"`
		Published string `json:"published"`
	}{Listed: true}
	_ = json.Unmarshal(entry, &e) //nolint:errcheck // an entry that says nothing is listed and has no date
	if t, err := time.Parse(time.RFC3339Nano, e.Published); err == nil && e.Listed {
		f.Published = t.UTC()
	}
	if !e.Listed {
		f.Flags = append(f.Flags, "unlisted")
	}
	return f
}

// v2CataloguePages reads the pages of the feed of lower for a lookup (Q-NUGET-252, Q-NUGET-255): the first the repository's stored copy
// (Held), else through its documents (read without storing it); each next one the stored copy while the page before was stored, since its
// fill recorded where the next one lies and a client's read stored it, else at the address the page before names (Get, the upstream's
// origin or an extra host). The budget is remote.MaxV2FeedBytes bytes and remote.MaxLeaves entries, at most remote.MaxV2Pages pages
// (Q-NUGET-237). A feed the upstream does not have answers no page; a next page it does not have is an upstream that contradicts itself.
// A lookup the search guard withholds reads the stored pages alone, so it answers every version the remote holds. Where the remote does
// not hold the next page, part is true and the pages are those before it (Q-NUGET-42900); a page stored behind the gap is not read,
// since no page held names it.
func v2CataloguePages(ctx context.Context, u discover.Upstream, lower string, budget *remote.Budget) (pages []*remote.V2Page, part bool, err error) {
	doc, held, err := discover.Held(ctx, u, V2PagePath(lower, 0), documentVariant)
	if err != nil {
		return nil, false, err
	}
	if !held {
		found := false
		if doc, found, err = u.Document(ctx, V2PagePath(lower, 0), documentVariant); err != nil || !found {
			return nil, false, err
		}
	}
	for n := 0; ; n++ {
		page, err := budget.V2Page(doc, lower, u.Base())
		if err != nil {
			return nil, false, err
		}
		pages = append(pages, page)
		if page.Next == nil {
			return pages, false, nil
		}
		if n+1 >= remote.MaxV2Pages {
			return nil, false, invalidDocument("The upstream's NuGet v2 feed of " + lower + " has more than " + strconv.Itoa(remote.MaxV2Pages) +
				" pages; Quader reads at most that many of one ID.")
		}
		if held {
			if doc, held, err = discover.Held(ctx, u, V2PagePath(lower, n+1), documentVariant); err != nil {
				return nil, false, err
			} else if held {
				continue
			}
		}
		if doc, err = v2NextPage(ctx, u, lower, page.Next); errors.Is(err, discover.ErrWithheld) {
			return pages, true, nil
		} else if err != nil {
			return nil, false, err
		}
	}
}

// v2NextPage asks the upstream for the page at the next link of the page before.
func v2NextPage(ctx context.Context, u discover.Upstream, lower string, next *url.URL) ([]byte, error) {
	resp, err := u.Get(ctx, next, v2Accept, remote.MaxV2FeedBytes)
	if err != nil {
		return nil, err
	}
	switch resp.Status {
	case http.StatusOK:
		return resp.Body, nil
	case http.StatusNotFound, http.StatusGone:
		return nil, invalidDocument("A page of the upstream's NuGet v2 feed of " + lower + " names a next page the upstream does not have.")
	}
	return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
		"The upstream answered "+strconv.Itoa(resp.Status)+" for a page of its NuGet v2 feed of "+lower+".")
}

// maxV2EntryBytes bounds the answer of one version: an entry of the galleries is 7 to 11 KB [V-live 2026-12-19], its
// description at most what Chocolatey's moderation lets through.
const maxV2EntryBytes = 2 << 20

// v2Readme is the README of a version at a v2 upstream (Q-NUGET-254): a Chocolatey package's description, which is Markdown; the
// description of any other package is plain text and no README. The version's entry is read from the feed's pages the repository holds,
// else by one request of Packages(Id='…',Version='…'), which both galleries answer [V-live 2026-12-19].
func v2Readme(ctx context.Context, u discover.Upstream, lower string, v version.Version) (discover.Readme, error) {
	r := discover.Readme{Version: v.URLForm()}
	e, found, err := v2HeldEntry(ctx, u, lower, v)
	if err == nil && !found {
		e, found, err = v2EntryOf(ctx, u, lower, v)
	}
	if err != nil || !found || !rows.IsChocolatey(e) {
		return r, err
	}
	var text struct {
		Description string `json:"description"`
	}
	_ = json.Unmarshal(e, &text) //nolint:errcheck // an entry without a description has no README
	if strings.TrimSpace(text.Description) == "" {
		return r, nil
	}
	r.Found, r.Text = true, text.Description
	return discover.CutReadme(r), nil
}

// v2HeldEntry is the entry of the version on the pages of the feed the repository holds, read in their order while each is held; found
// is false where they do not name it. It sends no request.
func v2HeldEntry(ctx context.Context, u discover.Upstream, lower string, v version.Version) (json.RawMessage, bool, error) {
	budget := remote.NewBudget(ctx, remote.MaxV2FeedBytes)
	defer budget.Release()
	for n := range remote.MaxV2Pages {
		doc, held, err := discover.Held(ctx, u, V2PagePath(lower, n), documentVariant)
		if err != nil || !held {
			return nil, false, err
		}
		page, err := budget.V2Page(doc, lower, u.Base())
		if err != nil {
			return nil, false, err
		}
		if i := slices.Index(page.Versions, v.URLForm()); i >= 0 {
			return page.Leaves[i].Entry, true, nil
		}
		if page.Next == nil {
			break
		}
	}
	return nil, false, nil
}

// v2EntryOf asks the upstream for the entry of one version: Packages(Id='…',Version='…') below its root. A version it does not have is
// not found.
func v2EntryOf(ctx context.Context, u discover.Upstream, lower string, v version.Version) (json.RawMessage, bool, error) {
	root, err := v2Root(u.Base())
	if err != nil {
		return nil, false, err
	}
	resp, err := u.Get(ctx, v2EntryURL(root, lower, v.URLForm()), v2Accept, maxV2EntryBytes)
	if err != nil {
		return nil, false, err
	}
	switch resp.Status {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone:
		return nil, false, nil
	default:
		return nil, false, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
			"The upstream answered "+strconv.Itoa(resp.Status)+" for the NuGet v2 entry of "+lower+" "+v.URLForm()+".")
	}
	leaf, ver, ok, err := remote.ReadV2EntryDocument(resp.Body, maxV2EntryBytes, lower)
	if err != nil || !ok || ver != v.URLForm() {
		return nil, false, err
	}
	return leaf.Entry, true, nil
}
