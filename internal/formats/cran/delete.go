package cran

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
)

// Removing from a local or a remote repository and restoring into it (R-CRAN-014, R-CRAN-015). Whatever removes a package file (its
// delete on the screen, the delete of its version or its package, a path of /files/, a cleanup rule, a move, the purge of the trash, a
// remote's cache emptied) reaches the storage hook below in the transaction of the removal, and so does the trash's restore:
//
//	trash    ─▶ the file's row to the trash with its item; the version to the trash with its last live file
//	delete   ─▶ the file's row removed, which frees the version for an upload of any bytes (R-CRAN-012); the version removed with its last
//	move        file, for good when none of its files lies in the trash
//	purge
//	restore  ─▶ the file's row live again; the item store brings the version back
//
// Each of them raises the package's revision and the revision of every contrib directory a file was in, so the next index, archive.rds and
// Archive/ answer of every replica follow at once (R-CRAN-008, Q-CRAN-58): the next older version of a name becomes the one its index lists.

var (
	_ formats.ItemsRestorer  = (*Format)(nil)
	_ formats.RemovalLocker  = (*Format)(nil)
	_ formats.PackagesLocker = (*Format)(nil)
)

// removedFile is a package file among the items of a removal or a restore.
type removedFile struct {
	item    formats.ItemRef
	loc     location
	version formats.VersionID
}

// filesOf picks the package files of an event's items, by name; any other path is none of a version.
func filesOf(items []formats.RemovedItem) map[string][]removedFile {
	out := map[string][]removedFile{}
	for _, it := range items {
		if l, ok := parsePath(it.Item.Path); ok && l.kind == kindFile && l.name != "" {
			out[l.name] = append(out[l.name], removedFile{item: it.Item, loc: l, version: it.Version})
		}
	}
	return out
}

func sortedKeys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// LockRemoval takes the package rows of the names whose files a removal or a restore takes, in name order, before the item store changes
// the rows of the files: an upload writes its file and then takes the name's package row in OnCommit, so a removal that changed rows first
// and locked the package in its hook could wait for an upload that waits for it.
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	if repo.Class == formats.Virtual {
		return nil
	}
	return lockNames(ctx, w, repo, namesAt(paths))
}

// LockPackages implements formats.PackagesLocker (R-CRAN-014): an act of several packages holds the package rows of all of them, in name
// order, before its first hook raises a directory's revision. An act of one package has no order to keep. A remote is left out: a fill
// asks for the package row while it holds the item's, so there the item rows come first.
func (f *Format) LockPackages(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	names := namesAt(paths)
	if repo.Class != formats.Local || len(names) < 2 {
		return nil
	}
	return lockNames(ctx, w, repo, names)
}

// namesAt are the packages whose files the paths are, in name order.
func namesAt(paths []string) []string {
	names := map[string]bool{}
	for _, p := range paths {
		if l, ok := parsePath(p); ok && l.kind == kindFile && l.name != "" {
			names[l.name] = true
		}
	}
	return sortedKeys(names)
}

func lockNames(ctx context.Context, w formats.PackageWriter, repo formats.RepoRef, names []string) error {
	for _, n := range names {
		if _, _, err := w.EnsureLocked(ctx, repo, n, n); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRemoved runs in the transaction that removed package files of a local or a remote repository (R-CRAN-014): a trashed file's row goes to the
// trash with it, a file removed for good takes its row along, and a version goes with the last of its live files: to the trash while one
// of its files lies there, for good when none is left. The package's revision and every directory's revision rise.
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class == formats.Virtual {
		return nil
	}
	groups := filesOf(e.Items)
	if len(groups) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	for _, name := range sortedKeys(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		ids := itemIDs(groups[name])
		if e.Reason == "trash" {
			err = st.SetFileState(ctx, tx, e.Repo.ID, ids, rows.StateTrashed)
		} else {
			err = st.RemoveFiles(ctx, tx, e.Repo.ID, ids)
		}
		if err != nil {
			return err
		}
		if err := settleVersions(ctx, tx, st, e, name, groups[name]); err != nil {
			return err
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return raiseDirectories(ctx, tx, st, e.Repo.ID, groups)
}

// settleVersions removes each version of the removed files that holds no live file any more, in any directory: to the trash while one of
// its files lies there, for good otherwise. A version that keeps a live file has its dependencies written again from those files.
func settleVersions(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, name string, files []removedFile) error {
	done := map[formats.VersionID]bool{}
	for _, r := range files {
		if r.version == 0 || done[r.version] {
			continue
		}
		done[r.version] = true
		v, err := version.Parse(r.loc.version)
		if err != nil {
			continue // the path's version is the stored file's, which its upload read
		}
		live, trashed, err := st.VersionCounts(ctx, tx, e.Repo.ID, name, canonical(v))
		if err != nil {
			return err
		}
		if live > 0 {
			// The version keeps files: it uses what they name (R-API-086, R-CRAN-025).
			if err := st.PutDependencies(ctx, tx, int64(r.version)); err != nil {
				return err
			}
			continue
		}
		if err := e.Packages.TrashOrDeleteVersion(ctx, r.version, trashed == 0); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRestored runs in the transaction that restored package files from the trash (R-CRAN-014, storage.md R-STOR-022): a restored
// file's row is live again, unchanged, so the next index lists it with the same MD5sum and SHA256; the item store brings its version back.
// The package's revision and every directory's revision rise.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class == formats.Virtual {
		return nil
	}
	groups := filesOf(e.Items)
	if len(groups) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	for _, name := range sortedKeys(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		if err := st.SetFileState(ctx, tx, e.Repo.ID, itemIDs(groups[name]), rows.StateLive); err != nil {
			return err
		}
		if err := restoredDependencies(ctx, tx, st, groups[name]); err != nil {
			return err
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return raiseDirectories(ctx, tx, st, e.Repo.ID, groups)
}

// restoredDependencies writes the dependencies of each version a restored file belongs to again from its live files, the restored ones
// among them (R-API-086, R-CRAN-025).
func restoredDependencies(ctx context.Context, tx formats.Tx, st Store, files []removedFile) error {
	done := map[formats.VersionID]bool{}
	for _, r := range files {
		if r.version == 0 || done[r.version] {
			continue
		}
		done[r.version] = true
		if err := st.PutDependencies(ctx, tx, int64(r.version)); err != nil {
			return err
		}
	}
	return nil
}

func itemIDs(files []removedFile) []int64 {
	out := make([]int64, len(files))
	for i, r := range files {
		out[i] = r.item.ID
	}
	return out
}

// raiseDirectories raises the revision of each contrib directory of the files, in the order of the directories' paths, as every commit
// takes their rows (R-CRAN-008, Q-CRAN-58).
func raiseDirectories(ctx context.Context, tx formats.Tx, st Store, repoID int64, groups map[string][]removedFile) error {
	var dirs []string
	for _, files := range groups {
		for _, r := range files {
			dirs = append(dirs, r.loc.dir.String())
		}
	}
	slices.Sort(dirs)
	for _, d := range slices.Compact(dirs) {
		if _, err := st.RaiseRevision(ctx, tx, repoID, d); err != nil {
			return err
		}
	}
	return nil
}
