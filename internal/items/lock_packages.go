package items

import (
	"cmp"
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/meta"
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
	repos := make([]*repoPaths, 0, len(act))
	for _, r := range act {
		repos = append(repos, r)
	}
	slices.SortFunc(repos, func(a, b *repoPaths) int { return cmp.Compare(a.repo.ID, b.repo.ID) })
	var settles []func(context.Context) error
	for _, r := range repos {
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
