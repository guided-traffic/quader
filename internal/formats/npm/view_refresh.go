package npm

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
)

var _ formats.ViewRefresher = remoteAdapter{}

// ViewPages implements [formats.ViewRefresher]: a package's full document holds the deprecation of every version and the versions the
// registry offers; its fill writes the mark of a version it no longer names (R-REPO-079) and queues npm-remote-describe, which writes the
// deprecation into the version's row (R-NPM-050). A screen of the package renews it past its period (Q-NPM-128).
func (remoteAdapter) ViewPages(pkg, _ string) []formats.PageRef {
	n, err := name.Parse(pkg)
	if err != nil {
		return nil
	}
	return []formats.PageRef{{Path: formats.Path{Path: n.String()}, Variant: documentVariant}}
}

// RefreshPage implements [formats.ViewRefresher]: the document alone.
func (remoteAdapter) RefreshPage(ctx context.Context, r formats.PageRefresh) error {
	return formats.RefreshDocument(ctx, r)
}
