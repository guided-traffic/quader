package pypi

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/names"
)

var _ formats.ViewRefresher = remoteAdapter{}

// ViewPages implements [formats.ViewRefresher]: a project's page holds the upstream's yank of every file and the files it offers, which
// its fill writes into pypi_yanks (Q-PYPI-63) and version_upstream_gone (R-REPO-079); a screen of the project renews it past its period
// (Q-PYPI-70).
func (remoteAdapter) ViewPages(project, _ string) []formats.PageRef {
	if !names.Valid(project) || names.Normalize(project) != project {
		return nil
	}
	return []formats.PageRef{{Path: pagePath(project)}}
}

// RefreshPage implements [formats.ViewRefresher]: the page alone.
func (remoteAdapter) RefreshPage(ctx context.Context, r formats.PageRefresh) error {
	return formats.RefreshDocument(ctx, r)
}
