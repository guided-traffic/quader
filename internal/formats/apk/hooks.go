package apk

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
)

var (
	_ formats.ItemsRestorer = (*Format)(nil)
	_ formats.RemovalLocker = (*Format)(nil)
)

// OnCommit runs in the transaction that wrote a package file (R-APK-013). It takes the package row lock of the name, so that the checks
// after it run alone among the commits that could break them: the name and version once per directory (Q-APK-10), and the name's first
// version (another publish may have taken it meanwhile). It creates the version, or joins it when another directory holds the same name
// and version (Q-APK-26), sets the file's properties, records the file's row, its scripts (R-APK-11560) and package.published, and marks the
// directory, whose indexes then list the package (R-APK-009). A remote's fill records its package (commitFill, R-APK-015). Anything else is
// refused: a package enters a local apk repository through its upload, the deploy through /files/ included; a file that reached it any
// other way would be one no index lists.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote {
		return f.commitFill(ctx, tx, c)
	}
	if p, ok := c.Payload.(*upload); ok {
		return f.commitPackage(ctx, tx, c, p)
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"A package reaches an apk repository through its upload (PUT of <path>/<arch>/<name>-<version>.apk) or a deploy through /files/; "+
			"a write of another kind is not accepted.")
}

func (f *Format) commitPackage(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *upload) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	in, name, v := p.in, p.in.info.Name, p.in.info.Version
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, name, name)
	if err != nil {
		return err
	}
	repeat, err := admit(ctx, st, tx, c.Repo.ID, p.ap, in, c.Digests.SHA256)
	switch {
	case err != nil:
		return err
	case repeat:
		// The same bytes stored meanwhile: the publish finds the repeat when it asks again (publish).
		return packageExists(p.ap.dir, name, v)
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	first := len(live) == 0
	if first && p.shadowSkipped {
		// The last version went away between the shadowing check and this commit: R-REPO-048 has not been asked.
		return retryLater(name)
	}
	target := formats.Target{Package: name, Version: v, Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	claim := ""
	if first {
		res, err := c.Packages.AutoClaim(ctx, name)
		if err != nil {
			return err
		}
		claim = res.String()
	}
	if err := f.joinVersion(ctx, c, pkg, live, v); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, properties(p.ap, in.info)); err != nil {
		return err
	}
	if err := st.PutPackage(ctx, tx, in.row(c, p.ap)); err != nil {
		return err
	}
	if err := c.Packages.SetScripts(ctx, c.Item, in.scriptsRead, in.scripts); err != nil {
		return err
	}
	if err := st.DirGains(ctx, tx, c.Repo.ID, p.ap.dir, in.takes, func(seq int64) { p.changeSeq = seq }); err != nil {
		return err
	}
	pub := rows.Published{RepoKey: p.repoKey, Name: name, Version: v, Path: c.Path.Path, Size: c.Size, Actor: c.Actor}
	copy(pub.SHA256[:], c.Digests.SHA256)
	if first {
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = claim, p.shadowing.undetermined, p.shadowing.shadowed
	}
	return st.RecordPublished(ctx, tx, pub)
}

// joinVersion links the file to its version (Q-APK-26): a name and version are one version of the package however many directories
// hold a file of it (an architecture each, a release branch each); the first file creates the version and leads it.
func (f *Format) joinVersion(ctx context.Context, c formats.CommitEvent, pkg formats.PackageRef, live []formats.VersionRow, v string) error {
	if i := slices.IndexFunc(live, func(r formats.VersionRow) bool { return r.Version == v }); i >= 0 {
		return c.Packages.LinkItem(ctx, c.Item, live[i].ID, false)
	}
	_, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: v, DisplayVersion: v, LeadItem: &c.Item, CreatedBy: c.Actor})
	return err
}

// removed is a package file among the items of a removal or a restore, with its directory.
type removed struct {
	item      formats.ItemRef
	name, v   string
	dir       string
	versionID formats.VersionID
}

// dirsOf are the directories of the package files of an event, sorted: the units whose indexes change (R-APK-009).
func dirsOf(groups map[string][]removed) []string {
	seen := map[string]bool{}
	for _, files := range groups {
		for _, r := range files {
			seen[r.dir] = true
		}
	}
	return sortedNames(seen)
}

// packagesOf picks the package files of an event's items, by name; an index or anything else is none of a version.
func packagesOf(items []formats.RemovedItem) map[string][]removed {
	out := map[string][]removed{}
	for _, it := range items {
		ap, ok := parsePath(it.Item.Path)
		if !ok || ap.kind != kindPackage || ap.name == "" {
			continue
		}
		out[ap.name] = append(out[ap.name], removed{item: it.Item, name: ap.name, v: ap.version, dir: ap.dir, versionID: it.Version})
	}
	return out
}

func sortedNames[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// LockRemoval takes the package rows of the names whose files a removal takes, in name order, before the item store deletes the rows
// of the files: an upload writes its file and then takes the name's package row in OnCommit, so a removal that deleted rows first and
// locked the package in its hook could wait for an upload that waits for it.
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	if repo.Class == formats.Virtual {
		return nil
	}
	names := map[string]bool{}
	for _, p := range paths {
		if ap, ok := parsePath(p); ok && ap.kind == kindPackage && ap.name != "" {
			names[ap.name] = true
		}
	}
	for _, n := range sortedNames(names) {
		if _, _, err := w.EnsureLocked(ctx, repo, n, n); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRemoved runs in the transaction that removed package files of a local or a remote repository (R-APK-014, R-APK-015): the
// delete of a file or a directory through the items API or /files/, a move out of the repository, a cleanup rule, the purge of the trash,
// a remote's cache cleanup. A trashed file's row
// goes to the trash with it; a file removed for good takes its row along. A version goes with the last of its
// files: to the trash while one of them is there, for good when none is left, so the name and version may be published again
// (Q-APK-10). A local repository's directories are marked, so their indexes, built from the live rows, drop the file (R-APK-009); a
// remote's indexes are its upstream's.
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class == formats.Virtual {
		return nil
	}
	groups := packagesOf(e.Items)
	if len(groups) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	trash := e.Reason == "trash"
	for _, n := range sortedNames(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, n, n)
		if err != nil {
			return err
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
	if e.Repo.Class != formats.Local {
		return nil
	}
	dirs := dirsOf(groups)
	if err := st.DirsLeft(ctx, tx, e.Repo.ID, dirs); err != nil {
		return err
	}
	return st.DirsLose(ctx, tx, e.Repo.ID, dirs)
}

// dropRows moves the rows of removed files to the trash with them, or drops the rows of files removed for good.
func dropRows(ctx context.Context, tx formats.Tx, st Store, repoID int64, files []removed, trash bool) error {
	if !trash {
		ids := make([]int64, len(files))
		for i, r := range files {
			ids[i] = r.item.ID
		}
		return st.RemovePackages(ctx, tx, repoID, ids)
	}
	for _, r := range files {
		if _, err := st.TrashPackage(ctx, tx, repoID, r.item.ID); err != nil {
			return err
		}
	}
	return nil
}

// settleVersions trashes or deletes the versions of removed files that hold no live file any more: deleted when no file of the version
// is left in the trash either.
func settleVersions(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, files []removed) error {
	done := map[formats.VersionID]bool{}
	for _, r := range files {
		if r.versionID == 0 || done[r.versionID] {
			continue
		}
		done[r.versionID] = true
		live, trashed, err := st.Files(ctx, tx, e.Repo.ID, r.name, r.v)
		if err != nil {
			return err
		}
		if live > 0 {
			continue
		}
		if err := e.Packages.TrashOrDeleteVersion(ctx, r.versionID, trashed == 0); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRestored runs in the transaction that restored package files from the trash (R-APK-014, storage.md R-STOR-022): a restored
// file's row is live again and a local repository's directory is marked, so the indexes list it (R-APK-009), or refuses it when it has no
// room for it (409 apk_directory_full); the item store brings its version back.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class == formats.Virtual {
		return nil
	}
	groups := packagesOf(e.Items)
	if len(groups) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	gains := map[string]rows.Entries{}
	for _, n := range sortedNames(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, n, n)
		if err != nil {
			return err
		}
		for _, r := range groups[n] {
			takes, _, err := st.RestorePackage(ctx, tx, e.Repo.ID, r.item.ID)
			if err != nil {
				return err
			}
			gains[r.dir] = gains[r.dir].Add(takes)
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	if e.Repo.Class != formats.Local {
		return nil
	}
	for _, dir := range sortedNames(gains) {
		// The commit decides (DirGains); asked here, a full directory refuses the files that go there and not the whole restore.
		if err := st.DirTakes(ctx, tx, e.Repo.ID, dir, gains[dir]); err != nil {
			return err
		}
		if err := st.DirGains(ctx, tx, e.Repo.ID, dir, gains[dir], nil); err != nil {
			return err
		}
	}
	return nil
}
