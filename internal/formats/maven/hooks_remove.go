package maven

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
)

var _ formats.ItemsRestorer = (*Format)(nil)

// removedFile is a file of the layout among the items of a removal or a restore: its path, its version and the version row it belonged
// to.
type removedFile struct {
	lp        layout.Path
	versionID formats.VersionID
}

// filesOf picks the files of the layout of an event's items, by package, each package's in path order; any other item is none of the
// format's (R-MVN-003).
func filesOf(items []formats.RemovedItem) (map[string][]removedFile, []string) {
	out := map[string][]removedFile{}
	for _, it := range items {
		lp, ok := fileOf(it.Item.Path)
		if !ok {
			continue
		}
		pkg := lp.File.Package()
		out[pkg] = append(out[pkg], removedFile{lp: lp, versionID: it.Version})
	}
	pkgs := make([]string, 0, len(out))
	for p, fs := range out {
		pkgs = append(pkgs, p)
		slices.SortFunc(fs, func(a, b removedFile) int { return strings.Compare(a.lp.String(), b.lp.String()) })
	}
	slices.Sort(pkgs)
	return out, pkgs
}

// OnItemsRemoved runs in the transaction that removed files of a local repository (R-MVN-013): the delete of a file, a build's files, a
// version's or an artifact's folder through the items API, the screens or /files/, a move out of the repository, a cleanup rule. Each
// removed file's row becomes the tombstone of its bytes (Q-MVN-6), so the path takes the same bytes again and no others; a version goes
// with its last file and, on a permanent removal, a build's row with its build's last file, one in the trash can counted. A removed file takes its `.asc` into the
// same removal, whatever its reason (ItemsEvent.Cascade, storage.md Q-STOR-744): a trashed file's signature is trashed and restored
// with it. A purge meets the tombstones the trash left and deletes the build rows; a path that holds a live file again (the same bytes
// deployed while the old item lay in the trash) is that file's, and the purge of the old item takes nothing of it. The documents read
// the live rows, so they follow in the same transaction (R-MVN-011). A remote's removed files are
// recorded the same (R-MVN-014): its cache emptied, a version's files deleted; a file fetched again lives again with the upstream's bytes.
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local && e.Repo.Class != formats.Remote {
		return nil
	}
	groups, pkgs := filesOf(e.Items)
	if len(pkgs) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	permanent := e.Reason != "trash"
	var signatures []string
	builds := map[rows.Build]bool{} // each build of the event is looked at once
	for _, name := range pkgs {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		versions := map[string]formats.VersionID{}
		for _, r := range groups[name] {
			row, found, err := removedRow(ctx, tx, st, e, r.lp.String())
			if err != nil {
				return err
			}
			if found && !row.Removed {
				continue // purged while the path holds a live file again
			}
			if r.versionID != 0 {
				versions[r.lp.File.Version] = r.versionID
			}
			if permanent && found && row.BuildNumber > 0 {
				b := rows.Build{
					RepoID: e.Repo.ID, GroupID: row.GroupID, ArtifactID: row.ArtifactID, Version: row.Version, Number: row.BuildNumber, Time: row.BuildTime,
				}
				builds[b] = true
			}
			if !r.lp.Signature {
				signatures = append(signatures, r.lp.String()+".asc")
			}
		}
		for b := range builds {
			if err := st.DeleteEmptyBuild(ctx, tx, b); err != nil {
				return err
			}
		}
		clear(builds)
		if err := dropEmptyVersions(ctx, tx, st, e, groups[name][0].lp.File.Coordinates, versions); err != nil {
			return err
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	if len(signatures) == 0 {
		return nil
	}
	return e.Cascade(ctx, signatures...)
}

// removedRow makes the row of a removed file its tombstone and returns it, found false for a path without a live row. A purge reads the
// row instead: the trash made it the tombstone already, and a row that is live again belongs to a file stored since, which the caller
// leaves alone.
func removedRow(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, path string) (rows.File, bool, error) {
	if e.Reason == "purge" {
		return st.File(ctx, tx, e.Repo.ID, path)
	}
	row, found, err := st.MarkRemoved(ctx, tx, e.Repo.ID, path)
	row.Removed = true
	return row, found, err
}

// dropEmptyVersions takes the versions of a package that lost their last live file in this removal (R-MVN-013): a trash keeps the row
// in the trash, any other removal deletes it, unless another file of the version still lies in the trash can (ItemsEvent.ForGood).
func dropEmptyVersions(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, c layout.Coordinates, versions map[string]formats.VersionID) error {
	names := make([]string, 0, len(versions))
	for v := range versions {
		names = append(names, v)
	}
	slices.Sort(names)
	for _, v := range names {
		live, err := st.LiveFiles(ctx, tx, e.Repo.ID, c.GroupID, c.ArtifactID, v)
		if err != nil {
			return err
		}
		if len(live) > 0 {
			continue
		}
		forGood, err := e.ForGood(ctx, versions[v])
		if err != nil {
			return err
		}
		if err := e.Packages.TrashOrDeleteVersion(ctx, versions[v], forGood); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRestored runs in the transaction that restored files from the trash (R-MVN-013, storage.md R-STOR-023): a restored file's
// tombstone is live again, which brings back the bytes it holds, and the documents name its version and build again (R-MVN-011). The
// item store re-links the version row.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local && e.Repo.Class != formats.Remote {
		return nil
	}
	groups, pkgs := filesOf(e.Items)
	if len(pkgs) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	for _, name := range pkgs {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		for _, r := range groups[name] {
			if err := st.MarkRestored(ctx, tx, e.Repo.ID, r.lp.String()); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}
