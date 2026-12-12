package ollama

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// handleBlobGet is GET and HEAD of a blob of a name (R-OLL-003, R-OLL-007): a config, a layer or a list's child, served from the item
// store as application/octet-stream with its length and its digest; a request with Range is answered with the part (R-STOR-012). A
// digest outside the grammar names no blob. A remote repository answers from its upstream (remote_handlers.go).
func (f *Format) handleBlobGet(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if rq.Repo.Class == formats.Remote {
		return f.remoteBlobGet(ctx, rq, w)
	}
	name, digest := rq.Params.Get(paramName), rq.Params.Get(paramDigest)
	if !ValidDigest(digest) {
		return errBlobUnknown()
	}
	path := BlobPath(name, digest)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	return serveStored(ctx, rq, w, path, blobContentType, errBlobUnknown)
}
