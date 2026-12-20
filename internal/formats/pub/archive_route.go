package pub

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// archiveCacheControl is the Cache-Control of an archive (R-PUB-008, R-PUB-010): a version is published once, so its bytes never change
// and a client keeps them for a year. Private: whether the anonymous principal may read the file is a decision of the repository's
// policies, which a shared cache cannot follow.
const archiveCacheControl = "private, max-age=31536000, immutable"

// handleArchive is GET and HEAD of packages/<name>/versions/<version>.tar.gz (R-PUB-008), by the class of the repository.
func (f *Format) handleArchive(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch classOf(rq) {
	case formats.Remote:
		return f.handleRemoteArchive(ctx, rq, w)
	case formats.Virtual:
		return f.handleVirtualArchive(ctx, rq, w)
	default:
		return f.handleLocalArchive(ctx, rq, w)
	}
}

// handleLocalArchive is the archive of a local repository (R-PUB-008): the stored item with Range, its ETag, Repr-Digest and the conditional answers of every download, or the signed link the route's ClientDigest allows. The path names the
// package and the version as published; another spelling holds nothing. A retracted version's archive is served: a lockfile names it.
func (f *Format) handleLocalArchive(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, v := rq.Params.Get(paramName), rq.Params.Get(paramVersion)
	target := formats.Target{Package: name, Version: v, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), rq.Path)
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notFound("archive of " + name + " " + v)
	}
	return rq.Host.Items().Serve(ctx, rq, immutableWriter{w}, it, formats.ServeStored)
}

// immutableWriter sets the Cache-Control of an archive on the status line of an answer that carries or validates it: the core's serving
// sets the revalidation header of a stored file, which the archive of a version published once outgrows.
type immutableWriter struct{ http.ResponseWriter }

func (w immutableWriter) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified:
		w.Header().Set("Cache-Control", archiveCacheControl)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w immutableWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
