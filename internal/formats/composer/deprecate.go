package composer

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/names"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
)

// A Composer package is abandoned as a whole (R-COMPOSER-012, Q-COMPOSER-16): Composer's abandoned, true or the name of the package to use
// instead, is the platform's deprecation of the package (R-API-085), set and cleared by the management operation, rendered into every
// version's entry of both documents while it stands. Composer prints "Package <name> is abandoned, you should avoid using it. Use <other>
// instead." at an install, and `composer audit` fails on it by default. Composer's metadata carries no message and no reasons.

var (
	_ formats.DeprecationFinder = (*Format)(nil)
	_ formats.Deprecator        = (*Format)(nil)
)

// DeprecationSubject is the package.
func (*Format) DeprecationSubject() formats.DeprecationSubject { return formats.DeprecatePackage }

// DeprecatedVersions returns the stored versions of the repositories whose package is abandoned (R-COMPOSER-012).
func (*Format) DeprecatedVersions(ctx context.Context, ports formats.DataPorts, repos []string, limit int) ([]formats.VersionID, error) {
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids, err := st.ViewAbandoned(ctx, repos, limit+1)
	out := make([]formats.VersionID, len(ids))
	for i, id := range ids {
		out[i] = formats.VersionID(id)
	}
	return out, err
}

// abandonment checks what a deprecation of a package of name can carry (R-COMPOSER-012): no version, no message, no reasons, and at most
// the package to use instead, a Composer name other than the package itself, with no range. It returns the mark to hold, nil to clear.
func abandonment(name string, c formats.DeprecationChange, by string) (*rows.Abandoned, error) {
	if c.Version != "" {
		return nil, errs.RefusedField(errs.InvalidValue(c.VersionAt(), errs.ReasonNotForKind,
			"Composer abandons a whole package, every version of it; name no version."))
	}
	d := c.Deprecation
	if d == nil {
		return nil, nil
	}
	if f := d.Uncarried("message", "reasons"); len(f) > 0 {
		return nil, errs.E(errs.Unprocessable, errs.CodeValidation,
			"Composer's metadata carries whether a package is abandoned and the package to use instead, no message and no reasons.", errs.WithFields(f...))
	}
	a := &rows.Abandoned{By: by}
	if alt := d.Alternate; alt != nil {
		if strings.TrimSpace(alt.Range) != "" {
			return nil, errs.RefusedField(errs.InvalidValue("/alternatePackage/range", errs.ReasonNotForKind,
				"Composer names the package to use instead without its versions; leave the range empty."))
		}
		a.Replacement = lowerASCII(strings.TrimSpace(alt.Package))
		switch {
		case names.Valid(a.Replacement) != nil:
			return nil, errs.RefusedField(errs.InvalidValue("/alternatePackage/name", errs.ReasonPackageName,
				"The package to use instead is no Composer package name (<vendor>/<package>): "+alt.Package+"."))
		case a.Replacement == name:
			return nil, errs.RefusedField(errs.InvalidValue("/alternatePackage/name", errs.ReasonItself,
				"A package cannot name itself as the package to use instead."))
		}
	}
	return a, nil
}

// heldDeprecation is a package's abandoned mark as the platform's deprecation.
func heldDeprecation(a rows.Abandoned) *formats.Deprecation {
	d := &formats.Deprecation{Package: true}
	if a.Replacement != "" {
		d.Alternate = &formats.DeprecationAlternate{Package: a.Replacement}
	}
	return d
}

// Deprecate sets, changes or clears the abandoned mark of a package of a local repository (R-COMPOSER-012), decided as an upload into the
// package is: deploy on the package and its ownership, the package's lock, a package none of whose versions the caller may read
// answered as a missing one, the row, the package's revision (which both documents are rendered under) and package.metadata_changed, in
// one transaction.
func (f *Format) Deprecate(ctx context.Context, rq *formats.Request, c formats.DeprecationChange) (*formats.Deprecation, bool, error) {
	name := lowerASCII(c.Package)
	if names.Valid(name) != nil {
		return nil, false, notFound("package " + c.Package)
	}
	mark, err := abandonment(name, c, rq.Subject.ID)
	if err != nil {
		return nil, false, err
	}
	target := formats.Target{Package: name, Path: documentPath(name, false), Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return nil, false, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, false, err
	}
	repo := rq.RepoRef()
	vs, _, err := rq.Host.Packages().Versions(ctx, repo, name)
	if err != nil {
		return nil, false, err
	}
	if kept, err := readable(ctx, rq, name, vs); err != nil {
		return nil, false, err
	} else if len(kept) == 0 {
		return nil, false, notFound("package " + name)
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
		live, err := pw.Versions(ctx, pkg)
		if err != nil {
			return err
		}
		if len(live) == 0 {
			return notFound("package " + name)
		}
		if changed, err = st.SetAbandoned(ctx, tx, repo.ID, rq.Repo.Name.String(), name, mark, rq.Subject.ID); err != nil || !changed {
			return err
		}
		_, _, err = pw.BumpRevision(ctx, pkg)
		return err
	})
	if err != nil || mark == nil {
		return nil, changed, err
	}
	return heldDeprecation(*mark), changed, nil
}
