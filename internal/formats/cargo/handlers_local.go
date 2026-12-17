package cargo

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// fileCacheControl is the Cache-Control of a .crate (R-CARGO-011): a version is published once, so its bytes never change and a client
// keeps them for a year. Private: whether the anonymous principal may read the file is a decision of the repository's policies, which a
// shared cache cannot follow.
const fileCacheControl = "private, max-age=31536000, immutable"

// handleCrate is GET and HEAD of `crates/<name>/<name>-<version>.crate` (R-CARGO-002): the stored item, with the ETag and the conditional
// answers of every download. The path is the crate's spelling; another spelling holds nothing. A remote's is its engine's
// (handleRemoteCrate), a virtual's the engine's walk of its members (handleVirtualCrate).
func (f *Format) handleCrate(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	canonical, v := rq.Params.Get(paramName), rq.Params.Get(paramVersion)
	target := formats.Target{Package: canonical, Version: v, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	switch rq.Repo.Class {
	case formats.Remote:
		return handleRemoteCrate(ctx, rq, w, v)
	case formats.Virtual:
		return f.handleVirtualCrate(ctx, rq, w, v)
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), rq.Path)
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notFound("crate version " + rq.Params.Get(paramCrate) + "@" + v)
	}
	return rq.Host.Items().Serve(ctx, rq, immutableWriter{w}, it, formats.ServeStored)
}

// immutableWriter sets the Cache-Control of a .crate on the status line of an answer that carries or validates it: the core's serving
// sets the revalidation header of a stored file, which a file of a version published once outgrows.
type immutableWriter struct{ http.ResponseWriter }

func (w immutableWriter) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified:
		w.Header().Set("Cache-Control", fileCacheControl)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w immutableWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// handleRemoteCrate answers a remote's .crate (R-CARGO-015, R-CARGO-017): the stored item, or one fetch from the address the upstream's
// dl names, checked against the line's cksum (BeforeArtifact) and stored once. A HEAD names the version's one .crate without fetching it:
// a probe (R-CARGO-018).
func handleRemoteCrate(ctx context.Context, rq *formats.Request, w http.ResponseWriter, v string) error {
	if err := rq.Host.Remote().Artifact(ctx, rq, rq.Path, formats.Digests{}, immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: rq.Params.Get(paramName), Version: v, Files: []formats.Path{rq.Path}})
	}
	return nil
}
