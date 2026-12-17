package cargo

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
)

// The platform's delete of a version, of a crate's folder or of a .crate removes the .crate and its line together (R-CARGO-013): the
// version's row leaves the index file and stays as its tombstone, which keeps the cksum and the spelling (R-CARGO-011); the trash's
// restore brings both back. Cargo's protocol has no delete.

var (
	_ formats.ItemsRestorer = (*Format)(nil)
	_ formats.RemovalLocker = (*Format)(nil)
)

// removedCrate is a .crate among the items of a removal or a restore.
type removedCrate struct {
	canonical, versionCanon string
	versionID               formats.VersionID
}

// cratesOf picks the .crate files of an event's items, by canonical name; any other item is none of a version.
func cratesOf(items []formats.RemovedItem) map[string][]removedCrate {
	out := map[string][]removedCrate{}
	for _, it := range items {
		name, v, ok := names.ParseCratePath(it.Item.Path)
		if !ok {
			continue
		}
		c := names.Canonical(name)
		out[c] = append(out[c], removedCrate{canonical: c, versionCanon: semver.Canon(v), versionID: it.Version})
	}
	return out
}

func sortedCrates(m map[string][]removedCrate) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// LockRemoval takes the package rows of the crates whose .crate files a removal takes, in name order, before the item store deletes the
// rows of the files: a publish writes its .crate and then takes the crate's package row in OnCommit, and a yank holds it while it
// rewrites a line, so a removal locks in the order every writer of a crate's rows does.
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	if repo.Class == formats.Virtual {
		return nil
	}
	seen := map[string]bool{}
	var crates []string
	for _, p := range paths {
		if name, _, ok := names.ParseCratePath(p); ok && !seen[names.Canonical(name)] {
			seen[names.Canonical(name)] = true
			crates = append(crates, names.Canonical(name))
		}
	}
	slices.Sort(crates)
	for _, c := range crates {
		if _, _, err := w.EnsureLocked(ctx, repo, c, c); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRemoved runs in the transaction that removed .crate files of a local or a remote repository (R-CARGO-013): the delete of a .crate, a
// version or a crate's folder through the items API, the package API or /files/, a move out of the repository, a cleanup rule, the
// purge of the trash. A removed .crate's row becomes the version's tombstone (or goes to the trash with it), so its line leaves the
// index file in the same transaction; its version goes with it. A version has one file, so nothing cascades. A remote's removed .crate
// takes its held line with it: the upstream's file still lists the version, whose .crate is fetched again on the next request.
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class == formats.Virtual {
		return nil
	}
	groups := cratesOf(e.Items)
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
	for _, c := range sortedCrates(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, c, c)
		if err != nil {
			return err
		}
		for _, r := range groups[c] {
			found, err := st.RemoveVersion(ctx, tx, e.Repo.ID, r.canonical, r.versionCanon, state)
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

// OnItemsRestored runs in the transaction that restored items from the trash (R-CARGO-013, storage.md R-STOR-022): a restored .crate's
// row is live again, so the index file lists its line at its place in the order of the publishes.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class == formats.Virtual {
		return nil
	}
	groups := cratesOf(e.Items)
	if len(groups) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	for _, c := range sortedCrates(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, c, c)
		if err != nil {
			return err
		}
		for _, r := range groups[c] {
			if _, err := st.RestoreVersion(ctx, tx, e.Repo.ID, r.canonical, r.versionCanon); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}
