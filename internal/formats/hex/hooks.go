package hex

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

// OnCommit runs in the transaction that stores a tarball (R-HEX-010, R-HEX-011). It takes the package row lock of the name, so that the
// checks after it run alone among the commits that could break them: the version once (Q-HEX-12) and the name's first version (another
// publish may have taken it meanwhile). It creates the version, records the release's row and records package.published. Anything else
// is refused: a tarball enters a Hex repository through its publish, the deploy through /files/ included; a file that reached it any
// other way would be one no Package lists.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if p, ok := c.Payload.(*upload); ok {
		return f.commitRelease(ctx, tx, c, p)
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"A tarball reaches a Hex repository through its publish (POST api/packages/<name>/releases) or a deploy through /files/ at "+
			"tarballs/<name>-<version>.tar; a write of another kind is not accepted.")
}

func (f *Format) commitRelease(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *upload) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	r := p.release
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, r.Name, r.Name)
	if err != nil {
		return err
	}
	repeat, err := admit(ctx, st, tx, c.Repo.ID, r.Name, r.Version, r.OuterChecksum)
	switch {
	case err != nil:
		return err
	case repeat:
		// The same tarball stored meanwhile: the publish finds the repeat when it asks again.
		return versionExists(r.Name, r.Version)
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	first := len(live) == 0
	if first && p.shadowSkipped {
		// The last version went away between the shadowing check and this commit: R-REPO-048 has not been asked.
		return retryLater(r.Name)
	}
	target := formats.Target{Package: r.Name, Version: r.Version, Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	claim := ""
	if first {
		res, err := c.Packages.AutoClaim(ctx, r.Name)
		if err != nil {
			return err
		}
		claim = res.String()
	}
	nv := formats.NewVersion{Version: r.Version, DisplayVersion: r.Version, LeadItem: &c.Item, CreatedBy: c.Actor}
	if _, err := c.Packages.InsertVersion(ctx, pkg, nv); err != nil {
		return err
	}
	r.RepoID, r.ItemID = c.Repo.ID, c.Item.ID
	if err := st.PutRelease(ctx, tx, r); err != nil {
		return err
	}
	pub := rows.Published{RepoKey: p.repoKey, Name: r.Name, Version: r.Version, Path: c.Path.Path, Size: c.Size, Actor: c.Actor}
	copy(pub.SHA256[:], c.Digests.SHA256)
	if first {
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = claim, p.shadowing.undetermined, p.shadowing.shadowed
	}
	return st.RecordPublished(ctx, tx, pub)
}

var _ formats.RemovalLocker = (*Format)(nil)

// removedRelease is a tarball a removal took.
type removedRelease struct {
	name, version string
	item          int64
	versionID     formats.VersionID
}

// releasesOf groups the tarballs of removed items by package, in name order.
func releasesOf(items []formats.RemovedItem) ([]string, map[string][]removedRelease) {
	out := map[string][]removedRelease{}
	var names []string
	for _, it := range items {
		l := parsePath(it.Item.Path)
		if l.kind != kindTarball {
			continue
		}
		if _, ok := out[l.name]; !ok {
			names = append(names, l.name)
		}
		out[l.name] = append(out[l.name], removedRelease{name: l.name, version: l.version, item: it.Item.ID, versionID: it.Version})
	}
	slices.Sort(names)
	return names, out
}

// LockRemoval takes the package rows of the releases whose tarballs a removal takes, in name order, before the item store deletes the
// rows of the files: a publish writes its tarball and then takes the package row in OnCommit, so a removal locks in the order every
// writer of a package's rows does.
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	var names []string
	for _, p := range paths {
		if l := parsePath(p); l.kind == kindTarball && !slices.Contains(names, l.name) {
			names = append(names, l.name)
		}
	}
	slices.Sort(names)
	for _, n := range names {
		if _, _, err := w.EnsureLocked(ctx, repo, n, n); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRemoved runs in the transaction that removed tarballs (R-HEX-012): the delete of a tarball, a version or a package through the
// items API, the package API or /files/, a move out of the repository, a cleanup rule, the purge of the trash. A release has one tarball,
// so its version goes with it, to the trash or for good. A release whose tarball goes to the trash keeps its row, whose version stays
// held until the purge (Q-HEX-12); the registry leaves it out because it reads the item's state. A removal for good deletes the row.
// The documentation is package HEX-7's.
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	names, groups := releasesOf(e.Items)
	if len(names) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	permanent := e.Reason != "trash"
	for _, n := range names {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, n, n)
		if err != nil {
			return err
		}
		for _, r := range groups[n] {
			if permanent {
				if err := st.DropRelease(ctx, tx, e.Repo.ID, r.name, r.version, r.item); err != nil {
					return err
				}
			}
			if r.versionID != 0 {
				if err := e.Packages.TrashOrDeleteVersion(ctx, r.versionID, permanent); err != nil {
					return err
				}
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}

var _ formats.ItemsRestorer = (*Format)(nil)

// OnItemsRestored runs in the transaction that restored tarballs from the trash (R-HEX-012, storage.md R-STOR-022): the release's row
// stayed, and the registry lists it again because it reads the item's state; the package's revision is raised so that every rendering
// keyed by it is made anew.
func (f *Format) OnItemsRestored(ctx context.Context, _ formats.Tx, e formats.ItemsEvent) error {
	names, _ := releasesOf(e.Items)
	for _, n := range names {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, n, n)
		if err != nil {
			return err
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}
