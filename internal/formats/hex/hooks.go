package hex

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

// OnCommit runs in the transaction that stores a tarball (R-HEX-010, R-HEX-011); a remote's fill is commitFill (fill.go). It takes the
// package row lock of the name, so that the checks after it run alone among the commits that could break them: the version once
// (Q-HEX-12) and the name's first version (another publish may have taken it meanwhile). It creates the version, records the release's
// row and records package.published. Anything else is refused: a tarball enters a Hex repository through its publish, the deploy through /files/ included; a file that reached it any
// other way would be one no Package lists. A release's documentation joins the release it was published for (commitDocs, R-HEX-013); a
// copy writes its rows in OnItemsCopied (copy.go, R-HEX-014).
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	switch p := c.Payload.(type) {
	case *upload:
		return f.commitRelease(ctx, tx, c, p)
	case *docsUpload:
		return f.commitDocs(ctx, tx, c, p)
	}
	if c.Repo.Class == formats.Remote && c.Origin == formats.OriginFill {
		return f.commitFill(ctx, tx, c)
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
	first, ownFirst := len(live) == 0, formats.OwnVersions(live) == 0
	if ownFirst && p.shadowSkipped {
		// The last own version went away between the shadowing check and this commit: R-REPO-048 has not been asked.
		return retryLater(r.Name)
	}
	claim, err := claimRelease(ctx, c.Packages, r.Name, r.Version, first, ownFirst)
	if err != nil {
		return err
	}
	nv := formats.NewVersion{Version: r.Version, DisplayVersion: r.Version, LeadItem: &c.Item, CreatedBy: c.Actor}
	ver, err := c.Packages.InsertVersion(ctx, pkg, nv)
	if err != nil {
		return err
	}
	r.RepoID, r.ItemID = c.Repo.ID, c.Item.ID
	if err := st.PutRelease(ctx, tx, r); err != nil {
		return err
	}
	if err := st.PutDependencies(ctx, tx, int64(ver)); err != nil {
		return err
	}
	pub := rows.Published{RepoKey: p.repoKey, Name: r.Name, Version: r.Version, Path: c.Path.Path, Size: c.Size, Actor: c.Actor}
	copy(pub.SHA256[:], c.Digests.SHA256)
	if ownFirst {
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = claim, p.shadowing.undetermined, p.shadowing.shadowed
	}
	return st.RecordPublished(ctx, tx, pub)
}

// claimRelease decides the write of a release as a publish: the package's ownership and, for its first own release, the auto claim,
// whose outcome it returns, "" for a later one.
func claimRelease(ctx context.Context, pw formats.PackageWriter, name, version string, first, ownFirst bool) (string, error) {
	target := formats.Target{Package: name, Version: version, Path: TarballPath(name, version), Actions: []formats.Action{formats.ActionDeploy}}
	if err := pw.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil || !ownFirst {
		return "", err
	}
	res, err := pw.AutoClaim(ctx, name)
	if err != nil {
		return "", err
	}
	return res.String(), nil
}

var _ formats.RemovalLocker = (*Format)(nil)

// releaseFile is a tarball or a documentation a removal took or a restore brought back.
type releaseFile struct {
	version   string
	docs      bool
	item      formats.ItemRef
	versionID formats.VersionID
}

// filesOf groups the tarballs and documentations of an event's items by package, in name order.
func filesOf(items []formats.RemovedItem) ([]string, map[string][]releaseFile) {
	out := map[string][]releaseFile{}
	var names []string
	for _, it := range items {
		l := parsePath(it.Item.Path)
		if l.kind != kindTarball && l.kind != kindDocs {
			continue
		}
		if _, ok := out[l.name]; !ok {
			names = append(names, l.name)
		}
		out[l.name] = append(out[l.name], releaseFile{version: l.version, docs: l.kind == kindDocs, item: it.Item, versionID: it.Version})
	}
	slices.Sort(names)
	return names, out
}

// LockRemoval takes the package rows of the releases whose tarballs or documentation a removal takes, in name order, before the item store deletes the
// rows of the files: a publish writes its tarball and then takes the package row in OnCommit, so a removal locks in the order every
// writer of a package's rows does.
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	var names []string
	for _, p := range paths {
		if l := parsePath(p); (l.kind == kindTarball || l.kind == kindDocs) && !slices.Contains(names, l.name) {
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
// The release takes its documentation into the same removal, whatever its reason (ItemsEvent.Cascade, R-HEX-013, storage.md Q-STOR-744):
// it is trashed with the release and restored with it. Documentation removed alone takes nothing; its release stays.
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	names, groups := filesOf(e.Items)
	if len(names) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	permanent := e.Reason != "trash"
	var docs []string
	for _, n := range names {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, n, n)
		if err != nil {
			return err
		}
		for _, r := range groups[n] {
			// The row of a remote's release stays: the upstream lists it still, and it holds no tarball any longer (R-HEX-017).
			if r.docs {
				continue
			}
			docs = append(docs, DocsPath(n, r.version))
			if permanent && e.Repo.Class != formats.Remote {
				if err := st.DropRelease(ctx, tx, e.Repo.ID, n, r.version, r.item.ID); err != nil {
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
	if len(docs) == 0 {
		return nil
	}
	return e.Cascade(ctx, docs...)
}

var _ formats.ItemsRestorer = (*Format)(nil)

// OnItemsRestored runs in the transaction that restored files from the trash (R-HEX-012, storage.md R-STOR-022). A release's row stayed,
// and the registry lists it again because it reads the item's state. A restored documentation is its release's again (R-HEX-013), in
// place of none or of one published after it; the documentation of a release the repository does not serve is refused, so that no file is
// served beside a release that is not there. The package's revision is raised, so that every rendering keyed by it is made anew.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	names, groups := filesOf(e.Items)
	if len(names) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	for _, n := range names {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, n, n)
		if err != nil {
			return err
		}
		for _, r := range groups[n] {
			if !r.docs {
				continue
			}
			err := joinDocs(ctx, tx, st, e.Packages, pkg, r.item, r.version)
			if refused, ok := errs.As(err); ok && refused.Kind == errs.NotFound {
				return errs.E(errs.Conflict, errs.CodeConflict,
					n+" "+r.version+" is not in the repository; restore the release, and its documentation comes with it.", errs.WithCause(err))
			}
			if err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}
