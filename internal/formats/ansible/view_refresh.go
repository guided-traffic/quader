package ansible

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
)

var _ formats.ViewRefresher = remoteAdapter{}

// ViewPages implements [formats.ViewRefresher] (repositories-and-proxy.md Q-REPO-627): a collection's document holds the upstream's
// deprecation (R-ANS-060), the first page of its version list the versions the Galaxy offers, and a version's document whether the
// Galaxy still has it (R-REPO-079); a screen of the collection renews them past their period. A role's screens show nothing a renewal
// changes: no deprecation, and its version list names no version as offered (upstream_versions.go).
func (remoteAdapter) ViewPages(pkg, ver string) []formats.PageRef {
	ns, name, ok := collection.SplitName(pkg)
	if !ok {
		return nil
	}
	pages := []formats.PageRef{
		{Path: formats.Path{Path: CollectionDocumentPath(ns, name)}, Variant: documentVariant},
		{Path: formats.Path{Path: VersionsDocumentPath(ns, name)}, Variant: offsetVariant(0)},
	}
	if ver != "" && version.Valid(ver) {
		pages = append(pages, formats.PageRef{Path: formats.Path{Path: VersionDocumentPath(ns, name, ver)}, Variant: documentVariant})
	}
	return pages
}

// RefreshPage implements [formats.ViewRefresher]: the page alone.
func (remoteAdapter) RefreshPage(ctx context.Context, r formats.PageRefresh) error {
	return formats.RefreshDocument(ctx, r)
}
