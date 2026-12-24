package rubygems

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
)

// handleGem is GET and HEAD of gems/<full>.gem (R-GEMS-002): the stored item, with the ETag and the conditional answers of every
// download. The path is the file's spelling; another spelling holds nothing. A yanked version's file stays and answers whoever may read
// it, so that an unyank restores the version (R-GEMS-012). A remote's .gem is handleRemoteFile's.
func (f *Format) handleGem(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	r, ok := names.ParseGemPath(rq.Path.Path)
	if !ok {
		return notFound("file " + rq.Path.Path)
	}
	switch rq.Repo.Class {
	case formats.Remote:
		return f.handleRemoteFile(ctx, rq, w, r, true)
	case formats.Virtual:
		return f.handleVirtualFile(ctx, rq, w, r, f.handleGem)
	}
	target := formats.Target{Package: r.Name, Version: r.Version.String(), Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), rq.Path)
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notFound("file " + r.String())
	}
	return rq.Host.Items().Serve(ctx, rq, immutableWriter{w}, it, formats.ServeStored)
}
