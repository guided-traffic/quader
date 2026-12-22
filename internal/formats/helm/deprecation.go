package helm

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/names"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
)

// A chart version is deprecated by its Chart.yaml (`deprecated: true`) or through the platform (R-HELM-012, R-API-085, Q-HELM-32): the
// index writes `deprecated: true` for either, which `helm install` and `helm upgrade` print as a warning. Helm carries the flag and no
// message, as an OCI chart's Chart.yaml does, so a chart reads the same in both formats. What the Chart.yaml says is in the archive and
// cannot be cleared.

var (
	_ formats.DeprecationFinder = (*Format)(nil)
	_ formats.Deprecator        = (*Format)(nil)
)

// DeprecationSubject is the version.
func (*Format) DeprecationSubject() formats.DeprecationSubject { return formats.DeprecateVersion }

// DeprecatedVersions returns the stored versions of the repositories that are deprecated, by their Chart.yaml or the platform.
func (*Format) DeprecatedVersions(ctx context.Context, ports formats.DataPorts, repos []string, limit int) ([]formats.VersionID, error) {
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids, err := st.ViewDeprecated(ctx, repos, limit+1)
	return versionIDs(ids), err
}

// checkDeprecation checks what a deprecation of a chart version can hold: the flag alone.
func checkDeprecation(d *formats.Deprecation) error {
	if d == nil {
		return nil
	}
	if f := d.Uncarried("message", "reasons", "alternatePackage"); len(f) > 0 {
		return errs.E(errs.Unprocessable, errs.CodeValidation,
			"Helm carries whether a chart version is deprecated and nothing else: no message, no reasons, no alternate package.", errs.WithFields(f...))
	}
	return nil
}

// Deprecate sets or clears the platform's deprecation of one version of a local repository (R-HELM-012), decided as an upload
// is: deploy on the version's archive and the chart's ownership, the package's lock, a version the repository does not hold (or the caller
// may not read) answered as a missing one, the row, the package's revision, the repository's index revision (the index writes the flag)
// and package.metadata_changed, in one transaction. A clear of a version whose Chart.yaml says deprecated is refused: the archive says it.
func (f *Format) Deprecate(ctx context.Context, rq *formats.Request, c formats.DeprecationChange) (*formats.Deprecation, bool, error) {
	if c.Version == "" {
		return nil, false, errs.RefusedField(errs.Required(c.VersionAt(), "Helm deprecates single chart versions; name the version."))
	}
	if err := checkDeprecation(c.Deprecation); err != nil {
		return nil, false, err
	}
	pv, err := version.Parse(c.Version)
	if names.Check(c.Package) != nil || err != nil {
		return nil, false, errNoVersion()
	}
	name, canon := c.Package, pv.Canonical()
	repo := rq.RepoRef()
	live, _, err := rq.Host.Packages().Versions(ctx, repo, name)
	if err != nil {
		return nil, false, err
	}
	i := indexOfVersion(live, canon)
	if i < 0 {
		return nil, false, errNoVersion()
	}
	target := formats.Target{
		Package: name, Version: canon, Path: ArchivePath(name, live[i].DisplayVersion), Actions: []formats.Action{formats.ActionDeploy},
	}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return nil, false, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, false, err
	}
	change := rows.DeprecationChange{
		RepoID: repo.ID, RepoKey: rq.Repo.Name.String(), Name: name, Version: canon, Display: live[i].DisplayVersion,
		Deprecated: c.Deprecation != nil, Actor: rq.Subject.ID,
	}
	changed := false
	err = rq.Host.Write(ctx, rq, func(tx formats.Tx, pw formats.PackageWriter) error {
		changed = false
		pkg, _, err := pw.EnsureLocked(ctx, repo, name, name)
		if err != nil {
			return err
		}
		if err := pw.Claim(ctx, target, formats.OwnershipWrite{}); err != nil {
			return err
		}
		vs, err := pw.Versions(ctx, pkg)
		if err != nil {
			return err
		}
		j := indexOfVersion(vs, canon)
		if j < 0 {
			return errNoVersion()
		}
		if c.Deprecation == nil && chartDeprecated(vs[j].Attributes) {
			return errs.RefusedField(errs.InvalidValue(c.VersionAt(), errs.ReasonFixedValue, name+" "+vs[j].DisplayVersion+
				" is deprecated by its Chart.yaml, which is part of the archive; publish a new version to end it."))
		}
		if changed, err = st.SetDeprecation(ctx, tx, change); err != nil || !changed {
			return err
		}
		// The package row lock first and the revision row last, as in every hook.
		if _, _, err := pw.BumpRevision(ctx, pkg); err != nil {
			return err
		}
		_, err = st.RaiseRevision(ctx, tx, repo.ID)
		return err
	})
	if err != nil || c.Deprecation == nil {
		return nil, changed, err
	}
	return &formats.Deprecation{}, changed, nil
}

// chartDeprecated reports whether a version's attributes, the facts of its Chart.yaml, say `deprecated: true`.
func chartDeprecated(attrs []byte) bool {
	var m struct {
		Deprecated bool `json:"deprecated"`
	}
	return json.Unmarshal(attrs, &m) == nil && m.Deprecated
}

func indexOfVersion(live []formats.VersionRow, canon string) int {
	for i, v := range live {
		if v.Version == canon {
			return i
		}
	}
	return -1
}

func errNoVersion() error {
	return errs.NotFoundBecause("the repository holds no such chart version")
}
