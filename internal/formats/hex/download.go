package hex

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// MediaTarball is the media type a tarball is stored and served with (R-HEX-004): the clients read the bytes as they are.
const MediaTarball = "application/octet-stream"

// The answers of a tarball (R-HEX-002): a release never changes once published (Q-HEX-12). A repository may be private, so nothing is
// marked for a shared cache.
const immutableCacheControl = "private, max-age=31536000, immutable"

// handleTarball is GET and HEAD of tarballs/<name>-<version>.tar (R-HEX-005): the stored item, as it was published, with the strong ETag
// of its content that rebar3 requires and the conditional answers of every download.
func (f *Format) handleTarball(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	info := f.Classify(rq.Path)
	target := formats.Target{Package: info.Package, Version: info.Version, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), rq.Path)
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notServed("tarball at " + short(rq.Path.Path))
	}
	return rq.Host.Items().Serve(ctx, rq, fileWriter{ResponseWriter: w, media: MediaTarball, cache: immutableCacheControl}, it, formats.ServeStored)
}

// fileWriter gives a stored file its media type and its caching on an answer with a body.
type fileWriter struct {
	http.ResponseWriter
	media, cache string
}

func (w fileWriter) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent:
		w.Header().Set("Content-Type", w.media)
		w.Header().Set("Cache-Control", w.cache)
	case http.StatusNotModified:
		w.Header().Set("Cache-Control", w.cache)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w fileWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
