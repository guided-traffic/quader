package ollama

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

var _ formats.ViewRefresher = remoteAdapter{}

// ViewPages implements [formats.ViewRefresher] (repositories-and-proxy.md Q-REPO-627): a tag's manifest says whether the registry still
// has the tag (R-REPO-079), and the registry has no list of a model's tags a client reads, so only a tag's screen renews a page: that
// tag's manifest, past its period.
func (remoteAdapter) ViewPages(name, tag string) []formats.PageRef {
	n, ok := FoldName(name)
	if !ok || tag == "" {
		return nil
	}
	t, ok := FoldTag(tag)
	if !ok {
		return nil
	}
	return []formats.PageRef{{Path: formats.Path{Path: TagPath(n, t)}}}
}

// RefreshPage implements [formats.ViewRefresher]: the page alone.
func (remoteAdapter) RefreshPage(ctx context.Context, r formats.PageRefresh) error {
	return formats.RefreshDocument(ctx, r)
}
