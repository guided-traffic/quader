package vsx

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// handleControl is GET vscode/control: the control manifest that names the extensions and publishers the editors remove (R-VSX-023).
// VSX-7 builds it from the repository's block rules; it answers 404 until then.
func (f *Format) handleControl(context.Context, *formats.Request, http.ResponseWriter) error {
	return notServedYet()
}
