package hex

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// handleRetire is POST and DELETE api/packages/<name>/releases/<version>/retire, retire and unretire: 404 until package HEX-7
// (R-HEX-014).
func (f *Format) handleRetire(context.Context, *formats.Request, http.ResponseWriter) error {
	return notYet("the retirement")
}
