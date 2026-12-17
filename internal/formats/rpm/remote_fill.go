package rpm

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// The record of what a remote cached (R-RPM-015, R-API-081, Q-RPM-59): a package file it stored is a version of its package, so that the
// repository lists what was fetched through it as every other format does; a metadata file and any other file of the tree is none. The
// version is the <EVR> the parsed rows name for the path, else the one the file's name says; a file whose name says no package and that
// no row names (a vendor's name) is stored without a version.

// commitFill links a package file a remote stored to its version, creating the version for its first file; the name's package row lock
// is taken first, as an upload's commit does.
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	rp, ok := parsePath(c.Path.Path)
	if !ok || rp.kind != kindPackage {
		return nil
	}
	name, version := f.fillIdentity(ctx, tx, c)
	if name == "" {
		return nil
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, name, name)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	linked := false
	for _, v := range live {
		if v.Version == version {
			if err := c.Packages.LinkItem(ctx, c.Item, v.ID, v.LeadItem == 0); err != nil {
				return err
			}
			linked = true
			break
		}
	}
	if !linked {
		if _, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: version, DisplayVersion: version, LeadItem: &c.Item}); err != nil {
			return err
		}
	}
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
}

// fillIdentity is the package and version of a cached file: the parsed rows' for its path, else its name's; "" for none.
func (f *Format) fillIdentity(ctx context.Context, tx formats.Tx, c formats.CommitEvent) (name, version string) {
	if st, ok := c.Data.(RemoteStore); ok && st != nil {
		if r, found, err := remotePackageRow(ctx, st, tx, c.Repo.ID, c.Path.Path); err == nil && found {
			return r.Name, r.EVR
		}
	}
	info := f.Classify(c.Path)
	return info.Package, info.Version
}

// removeCached takes the version of a cached package file out with the file that was its lead (R-API-081): a remote lists what it holds.
// A file of another architecture that stays loses its link with the version and is listed again when it is fetched again.
func (f *Format) removeCached(ctx context.Context, e formats.ItemsEvent) error {
	locked := map[string]formats.PackageRef{}
	for _, it := range e.Items {
		if it.Version == 0 {
			continue
		}
		name := f.Classify(formats.Path{Path: it.Item.Path}).Package
		if name == "" {
			continue
		}
		pkg, ok := locked[name]
		if !ok {
			var err error
			if pkg, _, err = e.Packages.EnsureLocked(ctx, e.Repo, name, name); err != nil {
				return err
			}
			locked[name] = pkg
		}
		live, err := e.Packages.Versions(ctx, pkg)
		if err != nil {
			return err
		}
		for _, v := range live {
			// The removal of the item cleared the version's link to it: a version of the removed file without a lead lost its lead.
			if v.ID == it.Version && (v.LeadItem == 0 || v.LeadItem == it.Item.ID) {
				if err := e.Packages.TrashOrDeleteVersion(ctx, v.ID, true); err != nil {
					return err
				}
			}
		}
	}
	for _, n := range sortedNames(locked) {
		if _, _, err := e.Packages.BumpRevision(ctx, locked[n]); err != nil {
			return err
		}
	}
	return nil
}
