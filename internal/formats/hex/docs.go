package hex

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// handleDocs is GET and HEAD of docs/<name>-<version>.tar.gz: after the read check, 404 until the documentation is stored (R-HEX-013,
// package HEX-7).
func (f *Format) handleDocs(ctx context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	info := f.Classify(rq.Path)
	target := formats.Target{Package: info.Package, Version: info.Version, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	return notServed("documentation at " + short(rq.Path.Path))
}

// handleDocsPublish is POST api/packages/<name>/releases/<version>/docs: 404 until package HEX-7 (R-HEX-013).
func (f *Format) handleDocsPublish(context.Context, *formats.Request, http.ResponseWriter) error {
	return notYet("the documentation")
}

// handleDocsDelete is DELETE api/packages/<name>/releases/<version>/docs: 404 until package HEX-7 (R-HEX-013).
func (f *Format) handleDocsDelete(context.Context, *formats.Request, http.ResponseWriter) error {
	return notYet("the documentation")
}
