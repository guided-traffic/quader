package nuget

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

var _ formats.ViewRefresher = remoteAdapter{}

// ViewPages implements [formats.ViewRefresher]: the registration index states the deprecation of the versions its inlined pages hold and
// names the pages of the others (R-NUGET-036); the version list names every version the feed offers (R-REPO-079). A screen of the ID
// renews each past its period (Q-NUGET-215).
func (remoteAdapter) ViewPages(id, _ string) []formats.PageRef {
	lower, ok := lowerID(id)
	if !ok {
		return nil
	}
	return []formats.PageRef{
		{Path: formats.Path{Path: RegistrationIndexPath(lower)}, Variant: documentVariant},
		{Path: formats.Path{Path: PackageDocumentPath(lower)}, Variant: documentVariant},
	}
}

// RefreshPage implements [formats.ViewRefresher]: the version list alone; the registration as the job nuget-remote-describe reads it
// (DescribeCached), but through the upstream of what the remote stores (formats.PageRefresh.StoredUpstream): the index, and of the pages
// it does not inline those whose bounds hold a version the remote holds and that the remote stores, each a fill that writes the
// deprecations it states. A page cleanup removed is skipped, not fetched (Q-NUGET-215): a screen's read fills nothing new.
func (remoteAdapter) RefreshPage(ctx context.Context, r formats.PageRefresh) error {
	lower, ok := lowerID(r.Package)
	if !ok || r.Page.Path.Path != RegistrationIndexPath(lower) {
		return formats.RefreshDocument(ctx, r)
	}
	st, err := storeOf(r.Data)
	if err != nil {
		return err
	}
	return DescribeCached(ctx, r.StoredUpstream(), st, r.RepoID, lower)
}
