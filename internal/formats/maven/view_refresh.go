package maven

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

var _ formats.ViewRefresher = remoteAdapter{}

// ViewPages implements [formats.ViewRefresher] (repositories-and-proxy.md Q-REPO-627): an artifact's maven-metadata.xml names every
// version the repository offers (R-REPO-079), so a screen of the artifact renews it past its period. What else the screens show (the
// POM's relocation, licences, parent) is the version's POM, a file that never changes.
func (remoteAdapter) ViewPages(name, _ string) []formats.PageRef {
	p, ok := documentPath(name)
	if !ok {
		return nil
	}
	return []formats.PageRef{{Path: formats.Path{Path: p}}}
}

// RefreshPage implements [formats.ViewRefresher]: the document alone.
func (remoteAdapter) RefreshPage(ctx context.Context, r formats.PageRefresh) error {
	return formats.RefreshDocument(ctx, r)
}
