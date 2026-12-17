package apk

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// MediaType is the type of a package file (R-APK-002); a package is served as it is stored, without a transformation.
const MediaType = "application/vnd.apk"

// handleIndex and handleKeys answer the indexes and the keys until their builds and the repository's key exist (R-APK-006 to R-APK-012,
// package APK-3, which replaces both): an index answers 404, as one of a directory without packages does (R-APK-006), and so does a key,
// each after the read check and with the not found of a hidden item, so a caller learns nothing of a repository it may not read.
func (f *Format) handleIndex(ctx context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	return errs.NotFoundBecause("the directory has no index " + rq.Path.Path)
}

func (f *Format) handleKeys(ctx context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	return errs.NotFoundBecause("the repository has no signing key yet")
}

// handlePackage is GET and HEAD of a package file (R-APK-002): the stored item, as it was uploaded, with the ETag and the conditional
// answers of every download.
func (f *Format) handlePackage(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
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
