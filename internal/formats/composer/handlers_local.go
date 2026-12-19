package composer

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// fileCacheControl is the Cache-Control of an archive (R-COMPOSER-011, R-COMPOSER-028): a version is uploaded once, so its bytes never
// change and a client keeps them for a year. Private: whether the anonymous principal may read the file is a decision of the repository's
// policies, which a shared cache cannot follow.
const fileCacheControl = "private, max-age=31536000, immutable"

// handleArchive is GET and HEAD of `<name>/<version>.zip` (R-COMPOSER-006): the stored item, with the ETag of its SHA-256 and the
// conditional answers of every download. The path names the package in lower case and the version as it was uploaded. A version the
// endpoint's rules or the delivery rules hide answers 404 as an archive the repository does not hold, as its documents do not list it
// (R-COMPOSER-027). A virtual's is the engine's walk of its members (handleVirtualArchive).
func (f *Format) handleArchive(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, v := rq.Params.Get(paramName), rq.Params.Get(paramVersion)
	target := formats.Target{Package: lowerASCII(name), Version: v, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if !visibleVersion(formats.DocumentView(rq), target.Package, v) {
		return notFound("archive " + name + " " + v)
	}
	if rq.Repo.Class == formats.Virtual {
		return f.handleVirtualArchive(ctx, rq, w)
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), rq.Path)
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notFound("archive " + name + " " + v)
	}
	return rq.Host.Items().Serve(ctx, rq, immutableWriter{w}, it, formats.ServeStored)
}

// immutableWriter sets the Cache-Control of an archive on the status line of an answer that carries or validates it: the core's serving
// sets the revalidation header of a stored file, which the archive of a version uploaded once outgrows.
type immutableWriter struct{ http.ResponseWriter }

func (w immutableWriter) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified:
		w.Header().Set("Cache-Control", fileCacheControl)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w immutableWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
