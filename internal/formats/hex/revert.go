package hex

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// handleRevert is DELETE api/packages/<name>/releases/<version>, `mix hex.publish --revert <version>` (R-HEX-014, Q-HEX-18): the release
// and its documentation go to the trash, as the screen's delete of the version does, whenever the release was published; 204, and 404
// for a release the repository does not serve. The documentation follows its tarball in OnItemsRemoved; the caller needs delete on both
// paths, asked whether or not there is documentation, so that the answer tells nothing of a file the caller cannot see.
func (f *Format) handleRevert(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	rq, err := writeTarget(ctx, rq)
	if err != nil {
		return err
	}
	l := parsePath(rq.Path.Path)
	target := formats.Target{Package: l.name, Version: l.version, Path: TarballPath(l.name, l.version), Actions: []formats.Action{formats.ActionDelete}}
	for _, t := range []formats.Target{target, docsTarget(l.name, l.version, formats.ActionDelete)} {
		if err := rq.Host.Authorize(ctx, rq, t); err != nil {
			return err
		}
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	repo := rq.RepoRef()
	// Asked before the lock too: a revert of a name the repository does not hold creates no package row.
	if _, err := served(ctx, st, nil, repo.ID, l.name, l.version); err != nil {
		return err
	}
	err = rq.Host.Write(ctx, rq, func(tx formats.Tx, pw formats.PackageWriter) error {
		if _, _, err := pw.EnsureLocked(ctx, repo, l.name, l.name); err != nil {
			return err
		}
		if err := pw.Claim(ctx, target, formats.OwnershipWrite{}); err != nil {
			return err
		}
		if _, err := served(ctx, st, tx, repo.ID, l.name, l.version); err != nil {
			return err
		}
		return pw.DeleteItems(ctx, repo, target.Path)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
