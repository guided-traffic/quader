package conan

import (
	"cmp"
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
)

// What a remote's cache loses (R-CONAN-017): the cleanup of unused content, an emptied cache and the purge after a restore remove files of
// its revisions. The rows of the files go with their items and a version with its last file. A revision's own row stays, so that its time
// is the same when it is fetched again.

var _ formats.RemovalLocker = (*Format)(nil)

// packageVersion is a version of a package.
type packageVersion struct{ name, text string }

// versionsOf are the versions the stored paths belong to, by name and version: the order in which every removal locks.
func versionsOf(paths func(yield func(string) bool)) []packageVersion {
	var out []packageVersion
	for p := range paths {
		if l, ok := parseStored(p); ok {
			out = append(out, packageVersion{l.ref.Name, l.ref.VersionText()})
		}
	}
	slices.SortFunc(out, func(a, b packageVersion) int { return cmp.Or(cmp.Compare(a.name, b.name), cmp.Compare(a.text, b.text)) })
	return slices.Compact(out)
}

// LockRemoval takes the rows of the packages whose files a remote's removal takes, before the items go: a fill writes its item and then
// locks the package, so a removal that met the version's row first would wait for it in the other order.
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	if repo.Class != formats.Remote {
		return nil
	}
	last := ""
	for _, v := range versionsOf(slices.Values(paths)) {
		if v.name == last {
			continue
		}
		last = v.name
		if _, _, err := w.EnsureLocked(ctx, repo, v.name, v.name); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRemoved runs in the transaction that removed files of a remote repository. A local's removals are package CONAN-5's
// (R-CONAN-015).
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Remote {
		return nil
	}
	ids := map[packageVersion]formats.VersionID{}
	for _, it := range e.Items {
		if l, ok := parseStored(it.Item.Path); ok && it.Version != 0 {
			ids[packageVersion{l.ref.Name, l.ref.VersionText()}] = it.Version
		}
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	for _, v := range versionsOf(func(yield func(string) bool) {
		for _, it := range e.Items {
			if !yield(it.Item.Path) {
				return
			}
		}
	}) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, v.name, v.name)
		if err != nil {
			return err
		}
		if id := ids[v]; id != 0 {
			files, err := st.VersionFiles(ctx, tx, e.Repo.ID, v.name, v.text)
			if err != nil {
				return err
			}
			if len(files) == 0 {
				if err := e.Packages.TrashOrDeleteVersion(ctx, id, e.Reason != "trash"); err != nil {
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
