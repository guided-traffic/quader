package helm

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/names"
)

var _ formats.ViewRefresher = remoteAdapter{}

// ViewPages implements [formats.ViewRefresher] (repositories-and-proxy.md Q-REPO-627): the chart repository's index.yaml names every
// chart and version the upstream offers (R-REPO-079), so a screen of any chart renews that one page past its period, once for every chart
// of the remote within the pause. A chart's deprecation is its Chart.yaml's, in the archive, which never changes (R-HELM-012).
func (remoteAdapter) ViewPages(chart, _ string) []formats.PageRef {
	if names.Check(chart) != nil {
		return nil
	}
	return []formats.PageRef{{Path: remoteIndexPath()}}
}

// RefreshPage implements [formats.ViewRefresher]: the index alone.
func (remoteAdapter) RefreshPage(ctx context.Context, r formats.PageRefresh) error {
	return formats.RefreshDocument(ctx, r)
}
