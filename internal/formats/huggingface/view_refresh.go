package huggingface

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

var _ formats.ViewRefresher = remoteAdapter{}

// ViewPages implements [formats.ViewRefresher] (repositories-and-proxy.md Q-REPO-627): the model info of the default branch and the refs
// name the commits the Hub's branches and tags point at, which the screens show as the refs of a commit (R-HF-014) and which keep a
// commit unmarked (R-REPO-079); the model info at a commit says whether the Hub still has it. A screen of the model renews them past their
// period.
func (remoteAdapter) ViewPages(id, commit string) []formats.PageRef {
	if !ValidID(id) {
		return nil
	}
	pages := []formats.PageRef{{Path: formats.Path{Path: ModelInfoPath(id)}}, {Path: formats.Path{Path: RefsPath(id)}}}
	if commit != "" && IsCommit(commit) {
		pages = append(pages, formats.PageRef{Path: formats.Path{Path: RevisionInfoPath(id, commit)}})
	}
	return pages
}

// RefreshPage implements [formats.ViewRefresher]: the page alone.
func (remoteAdapter) RefreshPage(ctx context.Context, r formats.PageRefresh) error {
	return formats.RefreshDocument(ctx, r)
}
