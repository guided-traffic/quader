package vsx

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// The gallery's files of a version (R-VSX-008): an asset by its type, and a file inside the .vsix for the editors' web resources. VSX-4
// answers them; they answer 404 until then.

// handleAsset is GET vscode/asset/<ns>/<ext>/<v>/<type>[/<path>] (VSX-4).
func (f *Format) handleAsset(context.Context, *formats.Request, http.ResponseWriter) error {
	return notServedYet()
}

// handleUnpkg is GET vscode/unpkg/<ns>/<ext>/<v>/<path> (VSX-4).
func (f *Format) handleUnpkg(context.Context, *formats.Request, http.ResponseWriter) error {
	return notServedYet()
}
