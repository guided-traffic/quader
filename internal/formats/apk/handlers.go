package apk

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// MediaType is the type of a package file (R-APK-002); a package is served as it is stored, without a transformation.
const MediaType = "application/vnd.apk"

// handlePackage is GET and HEAD of a package file (R-APK-002): the stored item, as it was uploaded, with the ETag and the conditional
// answers of every download; a remote's file through the remote engine (serveRemotePackage); a virtual repository's from the member
// whose entry its merged index kept (serveVirtualPackage).
func (f *Format) handlePackage(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	info := f.Classify(rq.Path)
	target := formats.Target{Package: info.Package, Version: info.Version, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if ap, ok := parsePath(rq.Path.Path); ok && rq.Repo.Class == formats.Remote {
		return serveRemotePackage(ctx, rq, w, ap)
	} else if ok && rq.Repo.Class == formats.Virtual {
		return f.serveVirtualPackage(ctx, rq, w, ap)
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), rq.Path)
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return errs.NotFoundBecause("the repository holds no package file " + rq.Path.Path)
	}
	return rq.Host.Items().Serve(ctx, rq, mediaWriter{ResponseWriter: w}, it, formats.ServeStored)
}

// mediaWriter gives a package file its media type on an answer with a body.
type mediaWriter struct{ http.ResponseWriter }

func (w mediaWriter) WriteHeader(code int) {
	if code == http.StatusOK || code == http.StatusPartialContent {
		w.Header().Set("Content-Type", MediaType)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w mediaWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
