package vsx

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// The gallery API the editors speak (R-VSX-007, R-VSX-008): the query, an extension's newest version and its page in Quader. The answers
// are rendered from the rows by VSX-4 and answer 404 until then.

// handleQuery is POST vscode/gallery/extensionquery (VSX-4).
func (f *Format) handleQuery(context.Context, *formats.Request, http.ResponseWriter) error {
	return notServedYet()
}

// handleGalleryLatest is GET vscode/gallery/<ns>/<ext>/latest (VSX-4).
func (f *Format) handleGalleryLatest(context.Context, *formats.Request, http.ResponseWriter) error {
	return notServedYet()
}

// handleItem is GET vscode/item?itemName=<id> (VSX-4).
func (f *Format) handleItem(context.Context, *formats.Request, http.ResponseWriter) error {
	return notServedYet()
}
