package items

import (
	"cmp"
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// actPaths are the paths an act of several units changes, by repository.
type actPaths map[int64]*repoPaths

type repoPaths struct {
	repo  RepoRef
	paths []string
}

func (a actPaths) add(repo RepoRef, path string) {
	r, ok := a[repo.ID]
	if !ok {
		r = &repoPaths{repo: repo}
		a[repo.ID] = r
	}
	r.paths = append(r.paths, path)
}

// byID are the repositories of the act by their id, the order every act takes their rows in.
func (a actPaths) byID() []*repoPaths {
	repos := make([]*repoPaths, 0, len(a))
	for _, r := range a {
		repos = append(repos, r)
	}
	slices.SortFunc(repos, func(a, b *repoPaths) int { return cmp.Compare(a.repo.ID, b.repo.ID) })
	return repos
}

// copyPaths are the target paths of a copy's units, and for a move their source paths too, which its removal takes.
func copyPaths(spec CopySpec) actPaths {
	a := actPaths{}
	for _, u := range spec.Units {
		for _, f := range u.Files {
			a.add(spec.To, f.Target)
			if spec.Move {
				a.add(spec.From, f.Source)
			}
		}
	}
	return a
}

// trashPaths are the paths of a restore's or a purge's units.
func trashPaths(units []TrashUnit) actPaths {
	a := actPaths{}
	for _, u := range units {
		for _, f := range u.Files {
			a.add(u.Repo, f.Path)
		}
	}
	return a
}

// inPackageOrder runs units, the units of an act in one transaction, between the two halves of the format's lock pass (PackagesLocker,
// R-STOR-019): first the package rows of the whole act, by repository id and then, in the format, by name; after the last unit, whatever
// became of each, the package rows the pass made and no version uses are gone. An error of units ends the transaction, and with it every
// row the pass made.
func (s *Store) inPackageOrder(ctx context.Context, tx meta.Tx, act actPaths, units func() error) error {
	var settles []func(context.Context) error
	for _, r := range act.byID() {
		settle, err := LockPackagesOf(ctx, s.hooks, tx, r.repo, r.paths)
		if err != nil {
			return err
		}
		if settle != nil {
			settles = append(settles, settle)
		}
	}
	if err := units(); err != nil {
		return err
	}
	for _, settle := range settles {
		if err := settle(ctx); err != nil {
			return err
		}
	}
	return nil
}

// lockOfFormat takes the locks the format's writers take before they change rows of files (RemovalLocker).
func (s *Store) lockOfFormat(ctx context.Context, tx meta.Tx, repo RepoRef, paths []string) error {
	if l, ok := s.hooks.(RemovalLocker); ok {
		return l.LockRemoval(ctx, tx, repo, paths)
	}
	return nil
}

// lockDeleted holds the files a removal deletes for good and then the package rows of their versions, before the delete (Q-ARCH-207040).
// The delete of a version's lead file writes the version's row, and a publish and a fill write it under the package's row, which they ask for
// while they hold their own file: files, packages, versions is the one order of all three, for every format. A move to the trash can
// keeps the file's row and writes no version.
func lockDeleted(ctx context.Context, qs *q.Queries, repo RepoRef, ids []int64) error {
	held, err := qs.LockRemovedItems(ctx, q.LockRemovedItemsParams{Ids: ids, RepoID: repo.ID})
	if err != nil {
		return err
	}
	slices.Sort(held)
	versions := slices.DeleteFunc(slices.Compact(held), func(v int64) bool { return v == 0 })
	if len(versions) == 0 {
		return nil
	}
	_, err = qs.LockPackagesOfVersions(ctx, versions)
	return err
}

// lockPurged takes the locks of a removal from the trash can in the order of a live file's: the format's own, the live files that hold
// the paths again, which a hook asks for (RemovedEvent.Held), and then lockDeleted's.
func (s *Store) lockPurged(ctx context.Context, tx meta.Tx, qs *q.Queries, repo RepoRef, ids []int64, files []string) error {
	if len(files) > 0 {
		if err := s.lockOfFormat(ctx, tx, repo, files); err != nil {
			return err
		}
		if _, err := qs.LockLivePaths(ctx, q.LockLivePathsParams{RepoID: repo.ID, Paths: files}); err != nil {
			return err
		}
	}
	return lockDeleted(ctx, qs, repo, ids)
}
