package terraform

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
)

// nobody is the principal of a commit without one, which the rows record as their publisher.
const nobody = "00000000-0000-0000-0000-000000000000"

var _ formats.ItemsRestorer = Format{}

// OnCommit runs in the transaction that wrote an item (R-TF-004). The archive a publish commits creates the package row if absent, checks
// the number and its tombstone under the package row lock, claims the name, and stores the generic version with the archive's type and
// the format's rows. Anything else that reaches a local repository is refused: a module enters only through the upload route.
func (f Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	p, ok := c.Payload.(*publish)
	if !ok {
		return errs.E(errs.Conflict, errs.CodeConflict, uploadOnly)
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	pkgName := p.module.Package()
	// The package row lock first: the number and tombstone checks below read after it, so a publish racing a deletion of the same number
	// sees the version or its tombstone, never neither.
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, pkgName, p.module.Display())
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	if dead, err := st.Tombstoned(ctx, tx, c.Repo.ID, pkgName, p.version); err != nil {
		return err
	} else if dead {
		return versionDeleted(p.module.Display(), p.version)
	}
	for _, v := range live {
		if v.Version == p.version {
			// The path of the archive was free and the number is stored: another publish took the number meanwhile.
			return versionExists(p.module.Display(), p.version)
		}
	}
	target := formats.Target{Package: pkgName, Version: p.version, Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return err
	}
	attrs, err := json.Marshal(versionAttributes{Archive: p.archive})
	if err != nil {
		return err
	}
	if _, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: p.version, DisplayVersion: p.version, LeadItem: &c.Item, Attributes: attrs, CreatedBy: c.Actor,
	}); err != nil {
		return err
	}
	_, at, err := c.Packages.BumpRevision(ctx, pkg)
	if err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, properties(p.module, p.archive)); err != nil {
		return err
	}
	by := c.Actor
	if by == "" {
		by = nobody
	}
	var sum [32]byte
	copy(sum[:], c.Digests.SHA256)
	return st.PutVersion(ctx, tx, rows.Version{
		RepoID: c.Repo.ID, Name: pkgName, Version: p.version, Kind: rows.KindModule, SortKey: version.Key(p.version),
		PublishedBy: by, PublishedAt: at,
		Files: []rows.File{{Name: archiveFile(p.archive), ItemID: c.Item.ID, SHA256: sum, Size: c.Size}},
	})
}

// removedVersion is an archive of a version among the items of a removal or a restore.
type removedVersion struct {
	version string
	item    formats.RemovedItem
}

// archivesOf sorts the items of an event by module: the archive at its canonical path is a version; any other item is not the format's.
func archivesOf(items []formats.RemovedItem) map[string][]removedVersion {
	out := map[string][]removedVersion{}
	for _, it := range items {
		s, ok := ParsePath(it.Item.Path)
		if !ok || s.Archive == "" {
			continue
		}
		out[s.Package] = append(out[s.Package], removedVersion{version: s.Version, item: it})
	}
	return out
}

func sortedKeys(m map[string][]removedVersion) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// OnItemsRemoved runs in the transaction that removed files of a repository (R-TF-011): the deletion of a version through the management
// API, a raw delete through /files/, a move out of the repository and the purge of the trash. The removal of a version's archive is the
// removal of the version: its generic version goes to the trash with it (or away, unless it is trashed), its number is tombstoned, and the
// revision of the module is raised so that the version list stops naming it. The format's row stays while the archive is in the trash,
// so that a restore brings the version back as it was.
func (f Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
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
	by := e.Actor
	if by == "" {
		by = nobody
	}
	purge := e.Reason != "trash"
	for _, name := range sortedKeys(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		for _, r := range groups[name] {
			if r.item.Version != 0 {
				if err := e.Packages.TrashOrDeleteVersion(ctx, r.item.Version, purge); err != nil {
					return err
				}
			}
			var sum [32]byte
			copy(sum[:], r.item.SHA256)
			t := rows.Tombstone{Name: name, Version: r.version, Kind: rows.KindModule, SHA256: sum, DeletedBy: by}
			if err := st.RemoveVersion(ctx, tx, e.Repo.ID, t, purge); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRestored runs in the transaction that restored items from the trash (R-TF-011, storage.md R-STOR-022): the restored archive
// brings its version back, so its tombstone goes and the version list names it again.
func (f Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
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
	for _, name := range sortedKeys(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		for _, r := range groups[name] {
			if err := st.ClearTombstone(ctx, tx, e.Repo.ID, name, r.version); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}
