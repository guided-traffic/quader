package pub

import (
	"context"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// A package is discontinued as a whole through the platform's deprecation of a package (R-PUB-012, Q-PUB-13): the listing carries
// isDiscontinued: true and, where a package replaces it, replacedBy, and the client warns of it with its replacement. pub has no message
// and no reasons. The mark is the package's row; it stays when the package's last version goes, so that a new version keeps it, until
// 90 days after the last version went (R-PUB-013). As with a retraction, a remote's mark is its upstream's, which each fill of a listing
// writes into the same row (Q-PUB-43).

var (
	_ formats.DeprecationFinder = (*Format)(nil)
	_ formats.Deprecator        = (*Format)(nil)
)

// DeprecationSubject is the package.
func (*Format) DeprecationSubject() formats.DeprecationSubject { return formats.DeprecatePackage }

// DeprecatedVersions returns the stored versions of the repositories whose package is discontinued (R-API-085, R-PUB-012).
func (*Format) DeprecatedVersions(ctx context.Context, ports formats.DataPorts, repos []string, limit int) ([]formats.VersionID, error) {
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids, err := st.DiscontinuedVersions(ctx, repos, limit+1)
	out := make([]formats.VersionID, len(ids))
	for i, id := range ids {
		out[i] = formats.VersionID(id)
	}
	return out, err
}

// discontinuation checks what a deprecation of the package name can carry (R-PUB-012): no version, no message, no reasons, and at most
// the package that replaces it, a pub name other than the package's, without a range. It returns the mark to hold, nil to clear it.
func discontinuation(name string, c formats.DeprecationChange) (*rows.Package, error) {
	if c.Version != "" {
		return nil, errs.RefusedField(errs.InvalidValue(c.VersionAt(), errs.ReasonNotForKind,
			"pub discontinues a whole package, every version of it; name no version."))
	}
	d := c.Deprecation
	if d == nil {
		return nil, nil
	}
	if f := d.Uncarried("message", "reasons"); len(f) > 0 {
		return nil, errs.E(errs.Unprocessable, errs.CodeValidation,
			"pub's listing carries whether a package is discontinued and the package that replaces it, no message and no reasons.", errs.WithFields(f...))
	}
	mark := &rows.Package{Name: name, Discontinued: true}
	if alt := d.Alternate; alt != nil {
		if strings.TrimSpace(alt.Range) != "" {
			return nil, errs.RefusedField(errs.InvalidValue("/alternatePackage/range", errs.ReasonNotForKind,
				"pub names the package that replaces a discontinued one without its versions; leave the range empty."))
		}
		mark.ReplacedBy = strings.TrimSpace(alt.Package)
		switch {
		case names.Valid(mark.ReplacedBy) != nil:
			return nil, errs.RefusedField(errs.InvalidValue("/alternatePackage/name", errs.ReasonPackageName,
				"The package that replaces "+name+" is no pub package name: "+alt.Package+"."))
		case names.Fold(mark.ReplacedBy) == names.Fold(name):
			return nil, errs.RefusedField(errs.InvalidValue("/alternatePackage/name", errs.ReasonItself,
				"A package cannot name itself as the package that replaces it."))
		}
	}
	return mark, nil
}

// heldDiscontinuation is a package's discontinuation as the platform's deprecation; nil for a package that is not discontinued. The
// view's summary reads it as ViewData.Deprecation of each of the package's versions (R-API-085).
func heldDiscontinuation(p rows.Package) *formats.Deprecation {
	if !p.Discontinued {
		return nil
	}
	d := &formats.Deprecation{Package: true}
	if p.ReplacedBy != "" {
		d.Alternate = &formats.DeprecationAlternate{Package: p.ReplacedBy}
	}
	return d
}

// Deprecate discontinues a package of a local repository, changes its replacement or clears the mark (R-API-085, R-PUB-012), decided as a
// publish into the package is: deploy on the package and its ownership, the package's lock, a package none of whose versions the caller
// may read answered as a missing one, the row, the package's revision and package.metadata_changed, in one transaction.
func (f *Format) Deprecate(ctx context.Context, rq *formats.Request, c formats.DeprecationChange) (*formats.Deprecation, bool, error) {
	name := c.Package
	if names.Valid(name) != nil {
		return nil, false, notFound("package " + c.Package)
	}
	mark, err := discontinuation(name, c)
	if err != nil {
		return nil, false, err
	}
	target := formats.Target{Package: name, Path: listingPath(name), Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return nil, false, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, false, err
	}
	repo := rq.RepoRef()
	fold := names.Fold(name)
	if p, found, err := st.Package(ctx, nil, repo.ID, fold); err != nil {
		return nil, false, err
	} else if !found || p.Name != name {
		return nil, false, notFound("package " + name)
	}
	vs, _, err := rq.Host.Packages().Versions(ctx, repo, name)
	if err != nil {
		return nil, false, err
	}
	if kept, err := readable(ctx, rq, name, vs); err != nil {
		return nil, false, err
	} else if len(kept) == 0 {
		return nil, false, notFound("package " + name)
	}
	change := rows.Discontinuation{RepoID: repo.ID, RepoKey: rq.Repo.Name.String(), Fold: fold, Name: name, Actor: rq.Subject.ID}
	if mark != nil {
		change.Discontinued, change.ReplacedBy = true, mark.ReplacedBy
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
		if held, err := st.LockPackage(ctx, tx, repo.ID, fold, name); err != nil {
			return err
		} else if held != name {
			return notFound("package " + name)
		}
		live, err := pw.Versions(ctx, pkg)
		if err != nil {
			return err
		}
		if len(live) == 0 {
			return notFound("package " + name)
		}
		if changed, err = st.SetDiscontinued(ctx, tx, change); err != nil || !changed {
			return err
		}
		_, _, err = pw.BumpRevision(ctx, pkg)
		return err
	})
	if err != nil || mark == nil {
		return nil, changed, err
	}
	return heldDiscontinuation(*mark), changed, nil
}

// expireDiscontinuation clears, in the transaction of a package's first version, a discontinuation that the package's last version left
// behind more than 90 days before (R-PUB-013): the newest removal among the package's rows is when its last version went. A mark of a
// package whose rows name no removal (a live row whose archive went before the format wrote tombstones) stays.
func expireDiscontinuation(ctx context.Context, st Store, tx formats.Tx, repo formats.RepoRef, fold string, now time.Time) error {
	p, found, err := st.Package(ctx, tx, repo.ID, fold)
	if err != nil || !found || !p.Discontinued {
		return err
	}
	vs, err := st.Versions(ctx, tx, repo.ID, fold)
	if err != nil {
		return err
	}
	var last time.Time
	for _, r := range vs {
		if r.State == rows.StateLive {
			return nil
		}
		if r.RemovedAt.After(last) {
			last = r.RemovedAt
		}
	}
	if last.IsZero() || now.Sub(last) < tombstoneKeeps {
		return nil
	}
	_, err = st.SetDiscontinued(ctx, tx, rows.Discontinuation{RepoID: repo.ID, RepoKey: repo.Name.String(), Fold: fold, Name: p.Name})
	return err
}
