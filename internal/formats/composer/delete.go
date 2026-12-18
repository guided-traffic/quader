package composer

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
)

// The platform's delete of an archive, of a version or of a package's folder removes the archive and its version's row together
// (R-COMPOSER-013): the row leaves both documents in the same transaction and stays as the version's tombstone, which keeps the archive's
// SHA-256 (R-COMPOSER-011), or goes to the trash with the archive; the trash's restore brings both back unchanged. Composer's protocol
// has no delete. A version has one file, so nothing cascades. A remote's archives and rows are package COMPOSER-4's.

var (
	_ formats.ItemsRestorer = (*Format)(nil)
	_ formats.RemovalLocker = (*Format)(nil)
)

// removedArchive is an archive among the items of a removal or a restore.
type removedArchive struct {
	normalized string
	versionID  formats.VersionID
}

// archivesOf picks the archives of an event's items, by package; any other item is none of a version.
func archivesOf(items []formats.RemovedItem) map[string][]removedArchive {
	out := map[string][]removedArchive{}
	for _, it := range items {
		name, v, ok := parseArchivePath(it.Item.Path)
		if !ok {
			continue
		}
		n, err := semver.Normalize(v)
		if err != nil {
			continue
		}
		out[name] = append(out[name], removedArchive{normalized: n, versionID: it.Version})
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

// LockRemoval takes the package rows of the packages whose archives a removal takes, in name order, before the item store deletes the
// rows of the files: an upload writes its archive and then takes the package's row in OnCommit, and the abandoned mark is set under it,
// so a removal locks in the order every writer of a package's rows does.
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	if repo.Class != formats.Local {
		return nil
	}
	seen := map[string]bool{}
	for _, p := range paths {
		if name, _, ok := parseArchivePath(p); ok {
			seen[name] = true
		}
	}
	for _, name := range sortedNames(seen) {
		if _, _, err := w.EnsureLocked(ctx, repo, name, name); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRemoved runs in the transaction that removed archives of a local repository (R-COMPOSER-013): the delete of an archive, a
// version or a package's folder through the items API, the package API or /files/, a move out of the repository, a cleanup rule, the
// purge of the trash. A removed archive's row becomes the version's tombstone, or goes to the trash with it; its version goes with it,
// and the package's revision rises, so both documents leave the version out from the next read. The last version's removal leaves the
// name answered 404.
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local {
		return nil
	}
	groups := archivesOf(e.Items)
	if len(groups) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	state, permanent := rows.StateDeleted, e.Reason != "trash"
	if !permanent {
		state = rows.StateTrashed
	}
	for _, name := range sortedNames(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		for _, r := range groups[name] {
			found, err := st.RemoveVersion(ctx, tx, e.Repo.ID, name, r.normalized, state)
			if err != nil {
				return err
			}
			if found && r.versionID != 0 {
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

// OnItemsRestored runs in the transaction that restored items from the trash (R-COMPOSER-013, storage.md R-STOR-022): a restored
// archive's row is live again, unchanged, so both documents list the version with the same dist, reference and shasum.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local {
		return nil
	}
	groups := archivesOf(e.Items)
	if len(groups) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	for _, name := range sortedNames(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		for _, r := range groups[name] {
			if _, err := st.RestoreVersion(ctx, tx, e.Repo.ID, name, r.normalized); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}
