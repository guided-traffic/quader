package pub

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// A version is retracted through the platform's yank (R-PUB-012, Q-PUB-12): it stays in the listing with retracted: true, so a lockfile
// that names it still resolves and a new resolution avoids it; latest passes over it; its archive is served. Quader keeps the reason for
// its screens; the listing has no member for it. pub has no command of its own for it, so the operation of R-API-085 is the one way in,
// and it writes as a publish does: deploy on the package and its ownership, the package's lock, manage for a copy of an upstream's version (formats.AuthorizeMark), the row, the package's revision and
// package.metadata_changed, in one transaction. The column retracted of the version's row is the one truth the listing, a remote's held
// versions and the screens read: a remote's retraction is its upstream's, which each fill of a listing writes into the same column
// (Q-PUB-43), and the operation refuses a remote and a virtual repository before it asks the format.

var _ formats.Yanker = (*Format)(nil)

// Yank retracts, changes the reason of or undoes the retraction of a version of a local repository (R-API-085, R-PUB-012). A package
// the repository does not hold in this spelling, a version it holds no live archive of, and a version the caller may not read are
// missing. A change that changes nothing writes and records nothing.
func (f *Format) Yank(ctx context.Context, rq *formats.Request, c formats.YankChange) (*formats.Yank, bool, error) {
	name := c.Package
	if names.Valid(name) != nil {
		return nil, false, notFound("package " + c.Package)
	}
	v, err := pubver.Parse(c.Version)
	if err != nil {
		return nil, false, notFound("version " + c.Version + " of " + name)
	}
	target := formats.Target{Package: name, Version: v.String(), Path: archivePath(name, v.String()), Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return nil, false, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, false, err
	}
	repo := rq.RepoRef()
	fold, canonical := names.Fold(name), v.Canonical()
	row, err := retractable(ctx, st, nil, repo, name, v)
	if err != nil {
		return nil, false, err
	}
	if err := readableVersion(ctx, rq, name, row.Version); err != nil {
		return nil, false, err
	}
	target.Version, target.Path = row.Version, archivePath(name, row.Version)
	var held *formats.Yank
	if c.Yank != nil {
		held = heldYank(true, c.Yank.Reason)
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
		if _, err := st.LockPackage(ctx, tx, repo.ID, fold, name); err != nil {
			return err
		}
		live, err := pw.Versions(ctx, pkg)
		if err != nil {
			return err
		}
		mine, ok := formats.LiveVersion(live, row.Version)
		if !ok {
			return notFound("version " + row.Version + " of " + name)
		}
		if err := formats.AuthorizeMark(ctx, rq, target, mine); err != nil {
			return err
		}
		if row, err = retractable(ctx, st, tx, repo, name, v); err != nil {
			return err
		}
		r := rows.Retraction{
			RepoID: repo.ID, RepoKey: rq.Repo.Name.String(), Fold: fold, Name: name, Version: row.Version, Canonical: canonical,
			Retracted: held != nil, Actor: rq.Subject.ID,
		}
		if held != nil {
			r.Reason = held.Reason
		}
		if changed, err = st.SetRetracted(ctx, tx, r); err != nil || !changed {
			return err
		}
		_, _, err = pw.BumpRevision(ctx, pkg)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return held, changed, nil
}

// retractable reads the live row of the version v of the package name, the spelling the repository holds, by pub's equality: missing for
// a package of another spelling or none, and for a version without a live row.
func retractable(ctx context.Context, st Store, tx formats.Tx, repo formats.RepoRef, name string, v pubver.Version) (rows.Version, error) {
	fold := names.Fold(name)
	p, found, err := st.Package(ctx, tx, repo.ID, fold)
	switch {
	case err != nil:
		return rows.Version{}, err
	case !found || p.Name != name:
		return rows.Version{}, notFound("package " + name)
	}
	vs, err := st.Versions(ctx, tx, repo.ID, fold)
	if err != nil {
		return rows.Version{}, err
	}
	for _, r := range vs {
		if r.Canonical == v.Canonical() && r.State == rows.StateLive {
			return r, nil
		}
	}
	return rows.Version{}, notFound("version " + v.String() + " of " + name)
}

// readableVersion answers a version the caller may not read, or the platform does not hold, as missing (R-API-085).
func readableVersion(ctx context.Context, rq *formats.Request, name, version string) error {
	vs, _, err := rq.Host.Packages().Versions(ctx, rq.RepoRef(), name)
	if err != nil {
		return err
	}
	if !holdsVersion(vs, version) {
		return notFound("version " + version + " of " + name)
	}
	kept, err := readable(ctx, rq, name, []formats.VersionRow{{Version: version}})
	if err != nil {
		return err
	}
	if len(kept) == 0 {
		return notFound("version " + version + " of " + name)
	}
	return nil
}

// holdsVersion reports whether the platform's live versions hold the version as recorded.
func holdsVersion(vs []formats.VersionRow, version string) bool {
	for _, v := range vs {
		if v.Version == version {
			return true
		}
	}
	return false
}

// heldYank is a version's retraction as the platform's yank: nil for a version that is not retracted. The view's summary reads it as
// ViewData.Yanked (R-API-085).
func heldYank(retracted bool, reason string) *formats.Yank {
	if !retracted {
		return nil
	}
	return &formats.Yank{Reason: reason}
}
