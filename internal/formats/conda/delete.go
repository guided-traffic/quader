package conda

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

var (
	_ formats.ItemsRestorer = (*Format)(nil)
	_ formats.RemovalLocker = (*Format)(nil)
)

// removed is a package file among the items of a removal or a restore.
type removed struct {
	item      formats.ItemRef
	cp        condaPath
	versionID formats.VersionID
}

// filesOf picks the package files of an event's items, by name; any other path is none of a version.
func filesOf(items []formats.RemovedItem) map[string][]removed {
	out := map[string][]removed{}
	for _, it := range items {
		cp, ok := parsePath(it.Item.Path)
		if !ok || cp.kind != kindFile {
			continue
		}
		out[cp.file.Name] = append(out[cp.file.Name], removed{item: it.Item, cp: cp, versionID: it.Version})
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
	if !holdsRecords(repo) {
		return nil
	}
	names := map[string]bool{}
	for _, p := range paths {
		if cp, ok := parsePath(p); ok && cp.kind == kindFile {
			names[cp.file.Name] = true
		}
	}
	for _, n := range sortedNames(names) {
		if _, _, err := w.EnsureLocked(ctx, repo, n, n); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRemoved runs in the transaction that removed package files of a local or a remote repository (R-CONDA-011, R-CONDA-014): the
// delete of a file or a subdir through the items API or /files/, a move out of the repository, a cleanup rule, the purge of the trash. A
// trashed file's record goes to the trash with it; a file removed for good takes its record along. A version goes with the last of its
// files: to the trash while one of them is there, for good when none is left, so the path may be published again (Q-CONDA-6). A local's
// shards are written again in the same transaction, so the indexes drop the file at once (R-CONDA-010); a remote's indexes are its
// upstream's.
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if !holdsRecords(e.Repo) {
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
	trash := e.Reason == "trash"
	names := sortedNames(groups)
	for _, n := range names {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, n, n)
		if err != nil {
			return err
		}
		if err := dropRecords(ctx, tx, st, e.Repo.ID, groups[n], trash); err != nil {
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
	return rewriteShards(ctx, tx, st, e.Repo.ID, groups, names, nil)
}

// holdsRecords reports whether the repository keeps a record per stored package file: a local and a remote; a virtual stores nothing.
func holdsRecords(repo formats.RepoRef) bool {
	return repo.Class == formats.Local || repo.Class == formats.Remote
}

// dropRecords moves the records of removed files to the trash with them, or drops the records of files removed for good.
func dropRecords(ctx context.Context, tx formats.Tx, st Store, repoID int64, files []removed, trash bool) error {
	if !trash {
		ids := make([]int64, len(files))
		for i, r := range files {
			ids[i] = r.item.ID
		}
		return st.RemoveRecords(ctx, tx, repoID, ids)
	}
	for _, r := range files {
		if _, _, err := st.TrashRecord(ctx, tx, repoID, r.item.ID); err != nil {
			return err
		}
	}
	return nil
}

// settleVersions trashes or deletes the versions of removed files that hold no live file any more: deleted when no file of the version
// is left in the trash either. A version that keeps a live file declares what its live files declare (R-CONDA-023).
func settleVersions(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, files []removed) error {
	done := map[formats.VersionID]bool{}
	for _, r := range files {
		if r.versionID == 0 || done[r.versionID] {
			continue
		}
		done[r.versionID] = true
		live, trashed, err := st.Files(ctx, tx, e.Repo.ID, r.cp.file.Name, r.cp.file.Version)
		if err != nil {
			return err
		}
		if live > 0 {
			if err := declareVersion(ctx, tx, st, e.Packages, r.versionID, e.Repo.ID, r.cp.file.Name, r.cp.file.Version); err != nil {
				return err
			}
			continue
		}
		if err := e.Packages.TrashOrDeleteVersion(ctx, r.versionID, trashed == 0); err != nil {
			return err
		}
	}
	return nil
}

// rewriteShards raises the repository's index revision and writes the shard of every name and subdir the event touched again
// (R-CONDA-010), in name order, each held to within ([writeShard]).
func rewriteShards(ctx context.Context, tx formats.Tx, st Store, repoID int64, groups map[string][]removed, names []string, within *untrusted.Limits) error {
	rev, err := st.RaiseRevision(ctx, tx, repoID)
	if err != nil {
		return err
	}
	for _, n := range names {
		subdirs := map[string]bool{}
		for _, r := range groups[n] {
			subdirs[r.cp.subdir] = true
		}
		for _, s := range sortedNames(subdirs) {
			if err := writeShard(ctx, tx, st, repoID, s, n, rev.ChangedAt, within); err != nil {
				return err
			}
		}
	}
	return nil
}

// redeclare writes what the versions of restored files declare from their live files again (R-CONDA-023).
func redeclare(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, files []removed) error {
	done := map[formats.VersionID]bool{}
	for _, r := range files {
		if r.versionID == 0 || done[r.versionID] {
			continue
		}
		done[r.versionID] = true
		if err := declareVersion(ctx, tx, st, e.Packages, r.versionID, e.Repo.ID, r.cp.file.Name, r.cp.file.Version); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRestored runs in the transaction that restored package files from the trash (R-CONDA-011, storage.md R-STOR-022): a restored
// file's record is live again, its version declares what its live files declare, and a local's shard of its name lists it; the item
// store brings its version back. A name that became full meanwhile refuses the restore of its unit (409 conda_name_full), except of a
// restore a backup's replay repeats.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if !holdsRecords(e.Repo) {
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
	names := sortedNames(groups)
	for _, n := range names {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, n, n)
		if err != nil {
			return err
		}
		for _, r := range groups[n] {
			if _, _, err := st.RestoreRecord(ctx, tx, e.Repo.ID, r.item.ID); err != nil {
				return err
			}
		}
		if err := redeclare(ctx, tx, st, e, groups[n]); err != nil {
			return err
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	if e.Repo.Class != formats.Local {
		return nil
	}
	within := &f.bounds.Shard
	if e.Replay {
		within = nil
	}
	return rewriteShards(ctx, tx, st, e.Repo.ID, groups, names, within)
}
