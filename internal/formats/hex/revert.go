package hex

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// handleRevert is DELETE api/packages/<name>/releases/<version>, the revert: 404 until package HEX-7 (R-HEX-014).
func (f *Format) handleRevert(context.Context, *formats.Request, http.ResponseWriter) error {
	return notYet("the revert")
}
