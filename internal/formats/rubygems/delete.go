package rubygems

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// The platform's delete of a .gem, of a version or of a gem's folder removes the files and their rows together (R-GEMS-013): a removed
// .gem's row leaves the index in the same transaction and stays as the file's tombstone, which keeps its SHA-256 (R-GEMS-010), or goes to
// the trash with the file; the trash's restore brings both back unchanged. A remote's .gem takes its row the same way, so the held lines
// of its info leave the file out (R-GEMS-016), and its next fill writes the row live again. The attestations kept beside a .gem go with
// it, whatever the reason (storage.md Q-STOR-744), and are not removed while it stays. RubyGems' protocol has no delete; gem yank is
// R-GEMS-012's.

var (
	_ formats.ItemsRestorer = (*Format)(nil)
	_ formats.RemovalLocker = (*Format)(nil)
)

// removedGem is a .gem among the items of a removal or a restore: the row of the reading of its path the repository holds, and the
// version the item belonged to.
type removedGem struct {
	row     rows.File
	version formats.VersionID
}

// gemsOf resolves the .gem files among items by their gem's fold: of the readings of each path (names.ParseFull), the one the repository
// holds a row of, in any state. A path of no held row is none: nothing of the index names it.
func gemsOf(ctx context.Context, st Store, tx formats.Tx, repoID int64, items []formats.RemovedItem) (map[string][]removedGem, error) {
	out := map[string][]removedGem{}
	held := map[string][]rows.File{}
	for _, it := range items {
		for _, f := range names.ParseGemPath(it.Item.Path) {
			fold := names.Fold(f.Name)
			files, ok := held[fold]
			if !ok {
				var err error
				if files, err = st.Files(ctx, tx, repoID, fold); err != nil {
					return nil, err
				}
				held[fold] = files
			}
			i := slices.IndexFunc(files, func(r rows.File) bool {
				return r.Name == f.Name && r.Version == f.Version.String() && r.Platform == f.Platform
			})
			if i >= 0 {
				out[fold] = append(out[fold], removedGem{row: files[i], version: it.Version})
				break
			}
		}
	}
	return out, nil
}

func sortedFolds[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// LockRemoval takes the package rows of the gems whose files a removal takes, in name order, before the item store deletes the rows of
// the files: a yank and the commit of a push hold the package's row before they write the files' rows, so a removal locks in that order.
// A path with more than one reading names no package here; OnItemsRemoved takes its package's row once it read which one it is.
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	if repo.Class == formats.Virtual {
		return nil
	}
	seen := map[string]bool{}
	for _, p := range paths {
		gem, _ := strings.CutSuffix(p, attestationsSuffix)
		if r := names.ParseGemPath(gem); len(r) == 1 {
			seen[r[0].Name] = true
		}
	}
	for _, name := range sortedFolds(seen) {
		if _, _, err := w.EnsureLocked(ctx, repo, name, name); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRemoved runs in the transaction that removed files of a local or a remote repository (R-GEMS-013): the delete of a .gem, a version or a
// gem's folder through the items API, the package API or /files/, a move out of the repository, a cleanup rule, the purge of the trash.
// A removed .gem's row becomes the file's tombstone, or goes to the trash with it; its attestations go with it, the version goes with its
// last file or declares what its other files declare, and the gem's info MD5 and the package's revision change, so every document of the index leaves the file out from the next
// read. The attestations of a .gem that stays are refused (409): the .gem would keep a provenance nothing serves.
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class == formats.Virtual {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	groups, err := gemsOf(ctx, st, tx, e.Repo.ID, e.Items)
	if err != nil {
		return err
	}
	if err := keepsItsGem(ctx, st, tx, e, groups); err != nil {
		return err
	}
	state, permanent := rows.StateDeleted, e.Reason != "trash"
	if !permanent {
		state = rows.StateTrashed
	}
	var companions []string
	for _, fold := range sortedFolds(groups) {
		gems := groups[fold]
		name := gems[0].row.Name
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		var removed []removedGem
		for _, r := range gems {
			found, err := st.RemoveFile(ctx, tx, e.Repo.ID, fold, r.row.Version, r.row.Platform, state)
			if err != nil {
				return err
			}
			if r.row.Attestations {
				companions = append(companions, gemPathOf(r.row)+attestationsSuffix)
			}
			if found {
				removed = append(removed, r)
			}
		}
		if err := settleVersions(ctx, tx, st, e, fold, removed); err != nil {
			return err
		}
		if err := refreshInfo(ctx, st, tx, e.Repo.ID, fold); err != nil {
			return err
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	if len(companions) == 0 {
		return nil
	}
	return e.Cascade(ctx, companions...)
}

// keepsItsGem refuses the removal of the attestations kept beside a .gem that stays live; those whose .gem this removal takes, or took
// before (the cascade of its removal), pass.
func keepsItsGem(ctx context.Context, st Store, tx formats.Tx, e formats.ItemsEvent, removing map[string][]removedGem) error {
	for _, it := range e.Items {
		gem, ok := strings.CutSuffix(it.Item.Path, attestationsSuffix)
		if !ok {
			continue
		}
		held, err := gemsOf(ctx, st, tx, e.Repo.ID, []formats.RemovedItem{{Item: formats.ItemRef{Path: gem}}})
		if err != nil {
			return err
		}
		for fold, gems := range held {
			for _, g := range gems {
				taken := slices.ContainsFunc(removing[fold], func(r removedGem) bool {
					return r.row.Version == g.row.Version && r.row.Platform == g.row.Platform
				})
				if g.row.State == rows.StateLive && !taken {
					return errs.E(errs.Conflict, errs.CodeConflict, "The attestations of "+gemFile(gem)+" go with it; delete the .gem, and they go with it.")
				}
			}
		}
	}
	return nil
}

// settleVersions settles each version of a gem's removed .gem files once they are all removed: a version that keeps no live file goes,
// to the trash or for good (ItemsEvent.ForGood); one that keeps a file declares what its live files declare (R-GEMS-025).
func settleVersions(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, fold string, removed []removedGem) error {
	if len(removed) == 0 {
		return nil
	}
	files, err := st.Files(ctx, tx, e.Repo.ID, fold)
	if err != nil {
		return err
	}
	done := map[formats.VersionID]bool{}
	for _, r := range removed {
		if r.version == 0 || done[r.version] {
			continue
		}
		done[r.version] = true
		if slices.ContainsFunc(files, func(f rows.File) bool { return f.Version == r.row.Version && f.State == rows.StateLive }) {
			if err := st.PutVersionFacts(ctx, tx, int64(r.version), e.Repo.ID, fold, r.row.Version); err != nil {
				return err
			}
			continue
		}
		forGood, err := e.ForGood(ctx, r.version)
		if err != nil {
			return err
		}
		if err := e.Packages.TrashOrDeleteVersion(ctx, r.version, forGood); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRestored runs in the transaction that restored items from the trash (R-GEMS-013, storage.md R-STOR-022): a restored .gem's row
// is live again, unchanged, so the index lists the file with the same line, checksum and .rz, and its version declares what its live
// files declare (R-GEMS-025).
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class == formats.Virtual {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	groups, err := gemsOf(ctx, st, tx, e.Repo.ID, e.Items)
	if err != nil {
		return err
	}
	for _, fold := range sortedFolds(groups) {
		gems := groups[fold]
		name := gems[0].row.Name
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		done := map[formats.VersionID]bool{}
		for _, r := range gems {
			if _, err := st.RestoreFile(ctx, tx, e.Repo.ID, fold, r.row.Version, r.row.Platform); err != nil {
				return err
			}
		}
		for _, r := range gems {
			if r.version == 0 || done[r.version] {
				continue
			}
			done[r.version] = true
			if err := st.PutVersionFacts(ctx, tx, int64(r.version), e.Repo.ID, fold, r.row.Version); err != nil {
				return err
			}
		}
		if err := refreshInfo(ctx, st, tx, e.Repo.ID, fold); err != nil {
			return err
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}

// gemPathOf is the path of a row's .gem: gems/<full>.gem. A row holds a version a push read, so it parses.
func gemPathOf(r rows.File) string {
	v, _ := gemver.Parse(r.Version)
	return names.GemPath(names.Full{Name: r.Name, Version: v, Platform: r.Platform})
}

// gemFile is the file name of a .gem's path, <full>.gem.
func gemFile(p string) string { return strings.TrimPrefix(p, "gems/") }
