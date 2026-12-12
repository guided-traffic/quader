package testformat

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// The test format yanks its versions (formats.Yanker, api-and-ui.md R-API-085), as PyPI's do; the yank is a row of its own data port.

// YankWithoutRevision lets the yank write the format's row and not raise the package's revision, so a client's cached package document
// would never learn of it: check 9 (R-API-085, R-ARCH-009).
const YankWithoutRevision Defect = "yank-without-revision"

var _ formats.Yanker = Format{}

// Yank implements formats.Yanker: deploy on the package document, then in one Host.Write the package's lock, a version the package
// does not hold answered as missing, the row of the data port and the package's revision. A change that changes nothing writes nothing.
func (f Format) Yank(ctx context.Context, rq *formats.Request, c formats.YankChange) (*formats.Yank, bool, error) {
	name := f.norm(c.Package)
	if name == "" {
		return nil, false, errNoVersion()
	}
	if err := rq.Host.Authorize(ctx, rq, f.documentTarget(name, formats.ActionDeploy)); err != nil {
		return nil, false, err
	}
	if _, found, err := rq.Host.Packages().Package(ctx, rq.RepoRef(), name); err != nil {
		return nil, false, err
	} else if !found {
		return nil, false, errNoVersion()
	}
	st := rq.Host.FormatData(ID).(Store)
	var held *formats.Yank
	changed := false
	err := rq.Host.Write(ctx, rq, func(_ formats.Tx, wr formats.PackageWriter) error {
		pkg, _, err := wr.EnsureLocked(ctx, rq.RepoRef(), name, name)
		if err != nil {
			return err
		}
		live, err := wr.Versions(ctx, pkg)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(live, func(v formats.VersionRow) bool { return v.Version == c.Version }) {
			return errNoVersion()
		}
		held, changed = st.SetYank(name, c.Version, c.Yank)
		if !changed || f.has(string(YankWithoutRevision)) {
			return nil
		}
		_, _, err = wr.BumpRevision(ctx, pkg)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return held, changed, nil
}

func errNoVersion() error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no such version.")
}
