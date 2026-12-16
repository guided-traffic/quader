package gomod

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/version"
)

var _ formats.ViewRefresher = remoteAdapter{}

// ViewPages implements [formats.ViewRefresher] (repositories-and-proxy.md Q-REPO-627): a module's @v/list names the tagged versions the
// proxy offers, and a version's .info whether the proxy still has it (R-REPO-079); a screen of the module renews them past their period.
// The retractions and the deprecation the screens show come from the go.mod of the newest version the remote stores (Q-GO-21), a file
// that never changes: no page's renewal changes them, only the fill of a newer version, which a screen never starts.
func (remoteAdapter) ViewPages(module, ver string) []formats.PageRef {
	list, ok := listPath(module)
	if !ok {
		return nil
	}
	pages := []formats.PageRef{{Path: formats.Path{Path: list}}}
	if ver != "" && version.Check(module, ver) == nil {
		if info, ok := infoPath(module, ver); ok {
			pages = append(pages, formats.PageRef{Path: formats.Path{Path: info}})
		}
	}
	return pages
}

// RefreshPage implements [formats.ViewRefresher]: the page alone.
func (remoteAdapter) RefreshPage(ctx context.Context, r formats.PageRefresh) error {
	return formats.RefreshDocument(ctx, r)
}
