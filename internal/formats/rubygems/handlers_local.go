package rubygems

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
)

// handleGem is GET and HEAD of gems/<full>.gem (R-GEMS-002): the stored item, with the ETag and the conditional answers of every
// download. The path is the file's spelling; another spelling holds nothing. A yanked version's file stays and answers whoever may read
// it, so that an unyank restores the version (R-GEMS-012). Where the full name reads more than one way, the gem the repository holds
// names the package the read is decided on.
func (f *Format) handleGem(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	readings := names.ParseGemPath(rq.Path.Path)
	if len(readings) == 0 {
		return notFound("file " + rq.Path.Path)
	}
	held := readings[0]
	if len(readings) > 1 {
		st, err := hostPort(rq.Host)
		if err != nil {
			return err
		}
		for _, r := range readings {
			g, found, err := st.Gem(ctx, nil, rq.RepoRef().ID, names.Fold(r.Name))
			if err != nil {
				return err
			}
			if found && g.Name == r.Name {
				held = r
				break
			}
		}
	}
	target := formats.Target{Package: held.Name, Version: held.Version.String(), Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), rq.Path)
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notFound("file " + held.String())
	}
	return rq.Host.Items().Serve(ctx, rq, immutableWriter{w}, it, formats.ServeStored)
}
