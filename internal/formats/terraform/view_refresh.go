package terraform

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
)

var _ formats.ViewRefresher = remoteAdapter{}

// ViewPages implements [formats.ViewRefresher] (repositories-and-proxy.md Q-REPO-627): a module's and a provider's version list name every
// version the registry offers, and a module version's stored download answer whether the registry still has it (R-REPO-079); a screen of
// the module or the provider renews them past their period. The registry protocols carry no deprecation or yank of a version.
func (remoteAdapter) ViewPages(pkg, ver string) []formats.PageRef {
	if _, ok := SplitPackage(pkg); ok {
		pages := []formats.PageRef{{Path: formats.Path{Path: VersionsDocumentPath(pkg)}}}
		if ver != "" && version.Valid(ver) {
			pages = append(pages, formats.PageRef{Path: formats.Path{Path: LocationPath(pkg, ver)}})
		}
		return pages
	}
	if _, ok := SplitMirrorProvider(pkg); ok {
		return []formats.PageRef{{Path: formats.Path{Path: MirrorVersionsPath(pkg)}}}
	}
	return nil
}

// RefreshPage implements [formats.ViewRefresher]: the page alone.
func (remoteAdapter) RefreshPage(ctx context.Context, r formats.PageRefresh) error {
	return formats.RefreshDocument(ctx, r)
}
