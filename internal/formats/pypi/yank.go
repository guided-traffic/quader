package pypi

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/names"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
)

// A PyPI version is yanked as a whole, with an optional reason (PEP 592, R-PYPI-012, Q-PYPI-9): every file of the version is listed with
// data-yanked and yanked (R-PYPI-007), stays downloadable, and pip and uv install it only for an exact pin. The upload API has no yank, so
// the management operation of yanked versions (api-and-ui.md R-API-085) is the only way to set it. The state is the row of pypi_yanks,
// which hangs on the version row.

var _ formats.Yanker = (*Format)(nil)

// Yank yanks, changes the reason of or unyanks one version of a local repository, decided as an upload is: deploy on the project and
// the project's ownership (R-AUTHZ-018), the package's lock, a version the repository does not hold answered as missing, manage for a copy of an
// upstream's (formats.AuthorizeMark), the row, the package's revision and package.metadata_changed with the change yank or unyank, in one transaction. A change that changes nothing
// writes and records nothing.
func (f *Format) Yank(ctx context.Context, rq *formats.Request, c formats.YankChange) (*formats.Yank, bool, error) {
	if !names.Valid(c.Package) {
		return nil, false, errNoVersion()
	}
	v, err := pep440.Parse(c.Version)
	if err != nil {
		return nil, false, errNoVersion()
	}
	project, version := names.Normalize(c.Package), v.Canonical()
	target := formats.Target{Package: project, Version: version, Path: dirSimple + "/" + project, Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return nil, false, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, false, err
	}
	repo := rq.RepoRef()
	if _, found, err := rq.Host.Packages().Package(ctx, repo, project); err != nil {
		return nil, false, err
	} else if !found {
		return nil, false, errNoVersion()
	}
	change := rows.YankChange{RepoID: repo.ID, RepoKey: rq.Repo.Name.String(), Project: project, Version: version, Actor: rq.Subject.ID}
	if c.Yank != nil {
		change.Yanked, change.Reason = true, c.Yank.Reason
	}
	changed := false
	err = rq.Host.Write(ctx, rq, func(tx formats.Tx, pw formats.PackageWriter) error {
		changed = false
		pkg, _, err := pw.EnsureLocked(ctx, repo, project, project)
		if err != nil {
			return err
		}
		if err := pw.Claim(ctx, target, formats.OwnershipWrite{}); err != nil {
			return err
		}
		live, err := pw.Versions(ctx, pkg)
		if err != nil {
			return err
		}
		i := indexOfVersion(live, version)
		if i < 0 {
			return errNoVersion()
		}
		if err := formats.AuthorizeMark(ctx, rq, target, live[i]); err != nil {
			return err
		}
		change.VersionID = int64(live[i].ID)
		if changed, err = st.SetYank(ctx, tx, change); err != nil || !changed {
			return err
		}
		_, _, err = pw.BumpRevision(ctx, pkg)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	if c.Yank == nil {
		return nil, changed, nil
	}
	return &formats.Yank{Reason: c.Yank.Reason}, changed, nil
}

func indexOfVersion(live []formats.VersionRow, version string) int {
	for i, v := range live {
		if v.Version == version {
			return i
		}
	}
	return -1
}

func errNoVersion() error {
	return errs.NotFoundBecause("the repository holds no such version")
}
