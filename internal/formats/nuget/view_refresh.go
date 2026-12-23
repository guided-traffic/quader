package nuget

import (
	"context"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
)

var _ formats.ViewRefresher = remoteAdapter{}

// ViewPages implements [formats.ViewRefresher]: the registration index states the deprecation of the versions its inlined pages hold and
// names the pages of the others (R-NUGET-036); the version list names every version the feed offers (R-REPO-079); the first page of a v2
// upstream's feed of the ID names the versions with the pages after it (R-NUGET-045). A remote stores the documents of its upstream's
// protocol alone, so the core renews the one kind it stores and skips the other unread. A screen of the ID renews each past its period
// (Q-NUGET-215).
func (remoteAdapter) ViewPages(id, _ string) []formats.PageRef {
	lower, ok := lowerID(id)
	if !ok {
		return nil
	}
	return []formats.PageRef{
		{Path: formats.Path{Path: RegistrationIndexPath(lower)}, Variant: documentVariant},
		{Path: formats.Path{Path: PackageDocumentPath(lower)}, Variant: documentVariant},
		{Path: formats.Path{Path: V2PagePath(lower, 0)}, Variant: documentVariant},
	}
}

// RefreshPage implements [formats.ViewRefresher]: the version list alone; the registration as the job nuget-remote-describe reads it
// (DescribeCached), but through the upstream of what the remote stores (formats.PageRefresh.StoredUpstream): the index, and of the pages
// it does not inline those whose bounds hold a version the remote holds and that the remote stores, each a fill that writes the
// deprecations it states; a v2 upstream's feed as refreshV2Feed reads it. A page cleanup removed is skipped, not fetched (Q-NUGET-215): a
// screen's read fills nothing new.
func (remoteAdapter) RefreshPage(ctx context.Context, r formats.PageRefresh) error {
	lower, ok := lowerID(r.Package)
	if !ok {
		return formats.RefreshDocument(ctx, r)
	}
	switch r.Page.Path.Path {
	case RegistrationIndexPath(lower):
		st, err := storeOf(r.Data)
		if err != nil {
			return err
		}
		return DescribeCached(ctx, r.StoredUpstream(), st, r.RepoID, lower)
	case V2PagePath(lower, 0):
		return refreshV2Feed(ctx, r, lower)
	}
	return formats.RefreshDocument(ctx, r)
}

// refreshV2Feed renews the feed of an ID at a v2 upstream (R-NUGET-045, Q-NUGET-257): the first page and every next page it names that the
// remote stores, one after the other within one budget of the feed's bounds (Q-NUGET-237), each a fill. A feed of one page records the
// versions it offers in its fill; a feed of more pages read whole is recorded here, as a client's read of every page records it
// (recordV2Listing), so the gone mark of R-REPO-079 follows the upstream. A page the remote does not store ends the read and records
// nothing: the feed was not read whole, and a screen's read fills nothing new.
func refreshV2Feed(ctx context.Context, r formats.PageRefresh, lower string) error {
	up := r.StoredUpstream()
	budget := remote.NewBudget(ctx, remote.MaxV2FeedBytes)
	defer budget.Release()
	c := remote.NewCollector(lower, budget.Meter())
	for n := 0; ; n++ {
		doc, found, err := up.Document(ctx, V2PagePath(lower, n), documentVariant)
		if err != nil || !found {
			return err
		}
		page, err := budget.V2Page(doc, lower, up.Base())
		if err != nil {
			return err
		}
		if err := c.Add(page.Leaves); err != nil {
			return err
		}
		switch {
		case page.Next == nil && n == 0:
			return nil // the fill of the one page recorded it (ListedVersions)
		case page.Next == nil:
			return recordV2Versions(ctx, r, lower, c.Versions())
		case n+1 >= remote.MaxV2Pages:
			return invalidDocument("The upstream's NuGet v2 feed of " + lower + " has more than " + strconv.Itoa(remote.MaxV2Pages) +
				" pages; Quader reads at most that many of one ID.")
		}
	}
}

// recordV2Versions records the versions of a feed of more than one page as every version the upstream offers of the ID (R-REPO-079).
func recordV2Versions(ctx context.Context, r formats.PageRefresh, lower string, vs []remote.Version) error {
	st, err := storeOf(r.Data)
	if err != nil {
		return err
	}
	versions := make([]string, len(vs))
	for i, v := range vs {
		versions[i] = v.Row.LowerVersion
	}
	return st.RecordUpstreamVersions(ctx, r.RepoID, lower, versions)
}
