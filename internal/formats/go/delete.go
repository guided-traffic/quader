package gomod

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cachedversions"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
)

var (
	_ formats.ItemsRestorer = (*Format)(nil)
	_ formats.RemovalLocker = (*Format)(nil)
)

// removedFile is a version's zip or .mod among the items of a removal or a restore.
type removedFile struct {
	module, version string
	zip             bool
	versionID       formats.VersionID
}

// filesOf picks the zips and .mods of an event's items, by module; any other item is none of a version.
func filesOf(items []formats.RemovedItem) map[string][]removedFile {
	out := map[string][]removedFile{}
	for _, it := range items {
		c, ok := parse(it.Item.Path)
		if !ok || !c.canonical() || (c.kind != kindZip && c.kind != kindMod) {
			continue
		}
		out[c.module] = append(out[c.module], removedFile{module: c.module, version: c.version, zip: c.kind == kindZip, versionID: it.Version})
	}
	return out
}

func sortedModules(m map[string][]removedFile) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// LockRemoval takes the package rows of the modules whose files a removal takes, in path order, before the item store deletes the rows
// of the files: a publish writes its zip, then takes the module's package row in OnCommit and writes the .mod below the same folder
// after it, so a removal that deleted the folder's rows first and locked the package in its hook could wait for a publish that waits for
// it. In a remote the item store takes them once it holds the files (Q-ARCH-207040).
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	if repo.Class != formats.Local {
		return nil
	}
	seen := map[string]bool{}
	var modules []string
	for _, p := range paths {
		if c, ok := parse(p); ok && !seen[c.module] {
			seen[c.module] = true
			modules = append(modules, c.module)
		}
	}
	slices.Sort(modules)
	for _, m := range modules {
		if _, _, err := w.EnsureLocked(ctx, repo, m, m); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRemoved runs in the transaction that removed files of a local repository (R-GO-009): the delete of a zip, a version or a
// module's folder through the items API or /files/, a move out of the repository, a cleanup rule, the purge of the trash. A removed
// zip's row becomes the version's tombstone, which keeps its two h1: hashes (R-GO-007), or goes to the trash with it; its version goes
// with it, and the list, @latest and .info, computed from the live rows, drop it. The zip takes the version's .mod into the same
// removal, whatever its reason (ItemsEvent.Cascade, storage.md Q-STOR-744): a trashed zip's .mod is trashed with it and restored with
// it. A .mod removed while its zip stays is refused: the list would name a version whose .mod answers 404.
//
// A version a remote stored leaves the package lists with its last cached file, and the next fetch brings it back (R-GO-010). Its row with
// the two h1: hashes stays: the next fetch is held to them (R-GO-007).
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class == formats.Remote {
		return cachedversions.Settle(ctx, e, f.Classify)
	}
	if e.Repo.Class != formats.Local {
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
	if err := keepsItsZip(ctx, st, tx, e, groups); err != nil {
		return err
	}
	state, permanent := rows.StateDeleted, e.Reason != "trash"
	if !permanent {
		state = rows.StateTrashed
	}
	var mods []string
	for _, m := range sortedModules(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, m, m)
		if err != nil {
			return err
		}
		for _, r := range groups[m] {
			if !r.zip {
				continue
			}
			if p, ok := ModPath(r.module, r.version); ok {
				mods = append(mods, p)
			}
			found, err := st.RemoveVersion(ctx, tx, e.Repo.ID, r.module, r.version, state)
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
	if len(mods) == 0 {
		return nil
	}
	return e.Cascade(ctx, mods...)
}

// keepsItsZip refuses the removal of a .mod whose zip is live and goes neither in this event nor in the removal it belongs to; a .mod
// whose zip went before it (the cascade of the zip's removal) passes.
func keepsItsZip(ctx context.Context, st Store, tx formats.Tx, e formats.ItemsEvent, groups map[string][]removedFile) error {
	for _, m := range sortedModules(groups) {
		for _, r := range groups[m] {
			if r.zip || slices.ContainsFunc(groups[m], func(o removedFile) bool { return o.zip && o.version == r.version }) {
				continue
			}
			row, found, err := st.Version(ctx, tx, e.Repo.ID, r.module, r.version)
			if err != nil {
				return err
			}
			if !found || row.State != rows.StateLive {
				continue
			}
			if e.InScope != nil {
				zip, _ := ZipPath(r.module, r.version)
				in, err := e.InScope(ctx, zip)
				if err != nil {
					return err
				}
				if in {
					continue
				}
			}
			return errs.E(errs.Conflict, errs.CodeConflict,
				"The .mod of "+r.module+" "+r.version+" goes with its zip; delete the zip, and the .mod goes with it.")
		}
	}
	return nil
}

// OnItemsRestored runs in the transaction that restored items from the trash (R-GO-009, storage.md R-STOR-022): a restored zip's row is
// live again, so the list names the version.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local {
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
	for _, m := range sortedModules(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, m, m)
		if err != nil {
			return err
		}
		for _, r := range groups[m] {
			if !r.zip {
				continue
			}
			if _, err := st.RestoreVersion(ctx, tx, e.Repo.ID, r.module, r.version); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}
