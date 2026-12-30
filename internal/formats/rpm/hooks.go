package rpm

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
)

var _ formats.ItemsRestorer = (*Format)(nil)

// OnCommit runs in the transaction that wrote a package file (R-RPM-009). It takes the package row lock of the name, so that the checks
// after it run alone among the commits that could break them: the path once and the <NEVRA> once per root (R-RPM-010; the <NEVRA>
// holds the name, so every package that could take it waits for the same lock), the name's first version, and the folder depth the root
// was cut at, under the share lock of the repository's row (Q-RPM-45). It creates the version, or joins it when another architecture or
// root holds the same name and <EVR>, sets the file's properties and its scripts (R-RPM-8530) and records the file's row
// with its frames, which raises its root's change_seq and enqueues its build, and package.published. A file a remote cached is recorded as
// the version of its package (commitFill). Anything else is refused: a package enters a local RPM repository through its upload; a file
// that reached it another way would be one no metadata list.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if p, ok := c.Payload.(*upload); ok {
		return f.commitPackage(ctx, tx, c, p)
	}
	if c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote {
		return f.commitFill(ctx, tx, c)
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"A package reaches an RPM repository through its upload (PUT of <path>/<file>.rpm); a write of another kind is not accepted.")
}

func (f *Format) commitPackage(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *upload) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	in := p.in
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, in.name, in.name)
	if err != nil {
		return err
	}
	if err := sameDepth(ctx, st, tx, c.Repo.ID, in.depth); err != nil {
		return err
	}
	repeat, err := admit(ctx, st, tx, c.Repo.ID, in)
	switch {
	case err != nil:
		return err
	case repeat:
		// The same bytes stored meanwhile: the publish finds the repeat when it asks again (publish).
		return packageExists(in.rp.path())
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	first := len(live) == 0
	if first && p.shadowSkipped {
		// The last version went away between the shadowing check and this commit: R-REPO-048 has not been asked.
		return retryLater(in.name)
	}
	target := formats.Target{Package: in.name, Version: in.evr, Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	claim := ""
	if first {
		res, err := c.Packages.AutoClaim(ctx, in.name)
		if err != nil {
			return err
		}
		claim = res.String()
	}
	version, err := joinVersion(ctx, c, pkg, live, in.evr)
	if err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, in.properties()); err != nil {
		return err
	}
	if err := c.Packages.SetScripts(ctx, c.Item, in.pkg.ScriptsRead, in.pkg.Scripts); err != nil {
		return err
	}
	row := in.row(c)
	row.VersionID = int64(version)
	if err := st.PutPackage(ctx, tx, row); err != nil {
		return err
	}
	if err := st.RootSeq(ctx, tx, c.Repo.ID, in.root, func(seq int64) { in.changeSeq = seq }); err != nil {
		return err
	}
	pub := rows.Published{RepoKey: p.repoKey, Name: in.name, Version: in.evr, Path: c.Path.Path, Size: c.Size, Actor: c.Actor}
	copy(pub.SHA256[:], c.Digests.SHA256)
	if first {
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = claim, p.shadowing.undetermined, p.shadowing.shadowed
	}
	return st.RecordPublished(ctx, tx, pub)
}

// joinVersion links the file to its version: a name and <EVR> are one version of the package however many files hold it (an
// architecture each, a source package, a root each, R-RPM-004); the first file creates the version and leads it.
func joinVersion(ctx context.Context, c formats.CommitEvent, pkg formats.PackageRef, live []formats.VersionRow, evr string) (formats.VersionID, error) {
	if i := slices.IndexFunc(live, func(r formats.VersionRow) bool { return r.Version == evr }); i >= 0 {
		return live[i].ID, c.Packages.LinkItem(ctx, c.Item, live[i].ID, false)
	}
	return c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: evr, DisplayVersion: evr, LeadItem: &c.Item, CreatedBy: c.Actor})
}

// packagesOf picks the package files of an event's items, by the package their names say (Q-RPM-42); a path below repodata/ and any
// other file is none of a version.
func (f *Format) packagesOf(items []formats.RemovedItem) map[string][]formats.RemovedItem {
	out := map[string][]formats.RemovedItem{}
	for _, it := range items {
		if n := f.Classify(formats.Path{Path: it.Item.Path}).Package; n != "" {
			out[n] = append(out[n], it)
		}
	}
	return out
}

var (
	_ formats.RemovalLocker  = (*Format)(nil)
	_ formats.PackagesLocker = (*Format)(nil)
)

// LockRemoval takes the package rows of the names whose files a removal takes, in name order, before the item store deletes the rows
// of the files: an upload writes its file and then takes the name's package row in OnCommit, so a removal that deleted rows first and
// locked the package in its hook could wait for an upload that waits for it; a remote's fill takes the same lock after its write. The
// file name says the package (Q-RPM-42); a cached file that its row or header names otherwise is locked by its version in the hook, where a
// deadlock with a fill ends one of the two transactions, which runs again.
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	if repo.Class == formats.Virtual {
		return nil
	}
	return lockNames(ctx, w, repo, f.namesAt(paths))
}

// LockPackages implements formats.PackagesLocker (R-RPM-013): a restore of several packages holds the package rows of all of them, in name
// order, before its first hook marks a root changed. An act of one package has no order to keep. A remote is left out: a fill asks for the
// package row while it holds the item's, so there the item rows come first.
func (f *Format) LockPackages(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	names := f.namesAt(paths)
	if repo.Class != formats.Local || len(names) < 2 {
		return nil
	}
	return lockNames(ctx, w, repo, names)
}

// namesAt are the packages the names of the files at paths say, in name order (Q-RPM-42).
func (f *Format) namesAt(paths []string) []string {
	names := map[string]bool{}
	for _, p := range paths {
		if n := f.Classify(formats.Path{Path: p}).Package; n != "" {
			names[n] = true
		}
	}
	return sortedNames(names)
}

func lockNames(ctx context.Context, w formats.PackageWriter, repo formats.RepoRef, names []string) error {
	for _, n := range names {
		if _, _, err := w.EnsureLocked(ctx, repo, n, n); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRemoved runs in the transaction that removed package files of a local repository (R-RPM-013), or of a remote (removeCached): the DELETE of the protocol, the
// delete of a file or a directory through the items API or /files/, a move out of the repository, a cleanup rule, a backup's replay of
// a journaled deletion, the purge of the trash. A trashed file's row goes to the trash with it; a file removed for good takes its row
// along. Either way a live row's root is marked changed, so the next build of the root leaves the package out (R-RPM-012). A version
// goes with the last of its files: to the trash while one of them is there, for good when none is left.
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	switch e.Repo.Class {
	case formats.Remote:
		return f.removeCached(ctx, e)
	case formats.Local:
	default:
		return nil
	}
	groups := f.packagesOf(e.Items)
	if len(groups) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	trash := e.Reason == "trash"
	var left []string
	for _, n := range sortedNames(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, n, n)
		if err != nil {
			return err
		}
		for _, it := range groups[n] {
			left = append(left, it.Item.Path)
		}
		if err := dropRows(ctx, tx, st, e.Repo.ID, groups[n], trash); err != nil {
			return err
		}
		if err := settleVersions(ctx, tx, st, e, groups[n]); err != nil {
			return err
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return st.Left(ctx, tx, e.Repo.ID, left)
}

// dropRows moves the rows of removed files to the trash with them, or drops the rows of files removed for good.
func dropRows(ctx context.Context, tx formats.Tx, st Store, repoID int64, files []formats.RemovedItem, trash bool) error {
	if !trash {
		ids := make([]int64, len(files))
		for i, r := range files {
			ids[i] = r.Item.ID
		}
		return st.Drop(ctx, tx, repoID, ids)
	}
	for _, r := range files {
		if _, err := st.Trash(ctx, tx, repoID, r.Item.ID); err != nil {
			return err
		}
	}
	return nil
}

// settleVersions trashes or deletes the versions of removed files that hold no live file any more: deleted when no file of the version
// is left in the trash either.
func settleVersions(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, files []formats.RemovedItem) error {
	done := map[formats.VersionID]bool{}
	for _, r := range files {
		if r.Version == 0 || done[r.Version] {
			continue
		}
		done[r.Version] = true
		live, trashed, err := st.VersionFiles(ctx, tx, int64(r.Version))
		if err != nil {
			return err
		}
		if live > 0 {
			continue
		}
		if err := e.Packages.TrashOrDeleteVersion(ctx, r.Version, trashed == 0); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRestored runs in the transaction that restored package files from the trash (R-RPM-013, storage.md R-STOR-022): a restored
// file's row is live again and its root marked changed, so the next build lists it; the item store brings its version back. A file whose
// <NEVRA> another live path of its root holds meanwhile is refused with 409 rpm_nevra_exists naming that path, one whose root is full by now
// with 409 rpm_root_full (Restore), and the restore of its unit with it.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local || len(e.Items) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	groups := f.packagesOf(e.Items)
	for _, n := range sortedNames(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, n, n)
		if err != nil {
			return err
		}
		for _, it := range groups[n] {
			r, found, err := st.Trashed(ctx, tx, e.Repo.ID, it.Item.ID)
			if err != nil {
				return err
			}
			if !found {
				continue
			}
			other, found, err := st.NEVRAPath(ctx, tx, e.Repo.ID, r.Root, r.NEVRA)
			if err != nil {
				return err
			}
			if found && other != r.Path {
				return nevraExists(r.NEVRA, other)
			}
			if err := st.Restore(ctx, tx, e.Repo.ID, r.ItemID); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}

func sortedNames[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
