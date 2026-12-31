package pub

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// The platform's delete of an archive, of a version or of a package's folder removes the archive and its version's row together
// (R-PUB-013): the row leaves the listing in the same transaction and stays as the version's tombstone, which keeps the archive's SHA-256
// for 90 days (R-PUB-010), or goes to the trash with the archive; the trash's restore brings both back unchanged. pub's protocol has no
// delete. A version has one file, so nothing cascades. A remote's archive lies at the same path and takes its version and its row the same
// way; the next fill of the version makes it live again (fill.go). The package's row stays with its discontinuation (discontinue.go).

var (
	_ formats.ItemsRestorer = (*Format)(nil)
	_ formats.RemovalLocker = (*Format)(nil)
)

// removedArchive is an archive among the items of a removal or a restore: its version as recorded, the canonical form of its row, and the
// platform's version it belonged to.
type removedArchive struct {
	version, canonical string
	versionID          formats.VersionID
}

// archivesOf picks the archives of an event's items, by package; any other item is none of a version.
func archivesOf(items []formats.RemovedItem) map[string][]removedArchive {
	out := map[string][]removedArchive{}
	for _, it := range items {
		name, version, ok := parseArchivePath(it.Item.Path)
		if !ok {
			continue
		}
		v, err := pubver.Parse(version)
		if err != nil {
			continue
		}
		out[name] = append(out[name], removedArchive{version: version, canonical: v.Canonical(), versionID: it.Version})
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
// rows of the files: a publish writes its archive and then takes the package's row in OnCommit, and a retraction and a discontinuation are
// set under it, so a removal locks in the order every writer of a package's rows does.
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	if repo.Class == formats.Virtual {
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

// OnItemsRemoved runs in the transaction that removed archives of a local or a remote repository (R-PUB-013): the delete of an archive, a
// version or a package's folder through the items API, the package API or /files/, a move out of the repository, a cleanup rule, the purge
// of the trash. A removed archive's row becomes the version's tombstone, or goes to the trash with it; its version goes with it, and the
// package's revision rises, so the listing leaves the version out from the next read. The last version's removal leaves the name
// answered 404.
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class == formats.Virtual {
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
			found, err := st.RemoveVersion(ctx, tx, e.Repo.ID, names.Fold(name), r.canonical, r.version, state)
			if err != nil {
				return err
			}
			// A remote's version has no row where Quader did not read its archive and no listing named it (Q-PUB-29510).
			if r.versionID != 0 && (found || e.Repo.Class == formats.Remote) {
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

// OnItemsRestored runs in the transaction that restored items from the trash (R-PUB-013, storage.md R-STOR-022): a restored archive's row
// is live again, unchanged, so the listing names the version with the same archive_sha256, retraction and publish time.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class == formats.Virtual {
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
			if _, err := st.RestoreVersion(ctx, tx, e.Repo.ID, names.Fold(name), r.canonical, r.version); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}
