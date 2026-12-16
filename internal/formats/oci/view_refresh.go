package oci

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

var _ formats.ViewRefresher = remoteAdapter{}

// ViewPages implements [formats.ViewRefresher] (repositories-and-proxy.md Q-REPO-627): an image's tags list names the tags the registry
// offers, and a tag's manifest whether the registry still has the tag (R-REPO-079); a screen of the image renews them past their period,
// the tag's on the screen of that tag. A version that is no tag (an image by its digest) has no page of its own: its manifest never
// changes.
func (remoteAdapter) ViewPages(name, tag string) []formats.PageRef {
	if !ValidName(name) {
		return nil
	}
	pages := []formats.PageRef{{Path: formats.Path{Path: TaglistPath(name)}}}
	if tag != "" && ValidTag(tag) && !IsAttachmentTag(tag) {
		pages = append(pages, formats.PageRef{Path: formats.Path{Path: TagPath(name, tag)}})
	}
	return pages
}

// RefreshPage implements [formats.ViewRefresher]: the page alone.
func (remoteAdapter) RefreshPage(ctx context.Context, r formats.PageRefresh) error {
	return formats.RefreshDocument(ctx, r)
}
