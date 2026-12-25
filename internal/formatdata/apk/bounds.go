package apk

import (
	"context"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A directory of a local repository lists only what every reader of Quader takes of one directory's index (formats/alpine.md R-APK-009,
// Q-APK-1590; dirindex.Bounds). Its row keeps what its live packages take. The pre-commit step that raises the row keeps the sums too, so
// they are exact whatever runs beside it and the row is held for the commit only (Q-APK-1591):
//
//	DirGains ─▶ raise ─▶ the added ones on top (ApkAddToDirs) ─▶ past a bound: 409, the transaction ends
//	DirsLose ─▶ raise ─▶ counted anew (ApkRecountDirs)

// DirTakes implements the port. It counts what tx has added to the directory before, which its row says at the commit only.
func (s *Store) DirTakes(ctx context.Context, tx meta.Tx, repoID int64, dir string, added rows.Entries) error {
	if s.o.Replay {
		return nil
	}
	if tx != nil {
		if p, ok := tx.Value(changesKey{repoID}).(*dirChanges); ok && p.dirs[dir] != nil {
			if p.dirs[dir].lost {
				return nil // the row still counts what left: the step decides
			}
			added = added.Add(p.dirs[dir].added)
		}
	}
	return s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.ApkDirSums(ctx, q.ApkDirSumsParams{RepoID: repoID, Dir: dir})
		if err != nil {
			return err
		}
		for _, r := range rs {
			added = added.Add(rows.Entries(r))
		}
		return dirindex.DefaultBounds().Full(dir, added)
	})
}

// DirGains implements the port.
func (s *Store) DirGains(_ context.Context, tx meta.Tx, repoID int64, dir string, added rows.Entries, raised func(changeSeq int64)) error {
	c := s.changed(tx, repoID, dir)
	c.gained, c.added = true, c.added.Add(added)
	if raised != nil {
		c.raised = append(c.raised, raised)
	}
	return nil
}

// DirsLose implements the port.
func (s *Store) DirsLose(_ context.Context, tx meta.Tx, repoID int64, dirs []string) error {
	for _, d := range dirs {
		s.changed(tx, repoID, d).lost = true
	}
	return nil
}

// changesKey is the transaction's slot of a repository's changed directories.
type changesKey struct{ repoID int64 }

// dirChanges are what a transaction did to a repository's directories, until its pre-commit step writes it. They rewind with a savepoint
// (meta.Rewindable), as the raises do.
type dirChanges struct{ dirs map[string]*dirChange }

type dirChange struct {
	added        rows.Entries
	gained, lost bool
	raised       []func(changeSeq int64)
}

var _ meta.Rewindable = (*dirChanges)(nil)

// Checkpoint implements meta.Rewindable.
func (p *dirChanges) Checkpoint() func() {
	saved := make(map[string]*dirChange, len(p.dirs))
	for d, c := range p.dirs {
		kept := *c
		kept.raised = slices.Clone(c.raised)
		saved[d] = &kept
	}
	return func() { p.dirs = saved }
}

// changed is the change of a directory in tx, whose raise it registers.
func (s *Store) changed(tx meta.Tx, repoID int64, dir string) *dirChange {
	key := changesKey{repoID}
	p, _ := tx.Value(key).(*dirChanges)
	var after indexjob.After[dirSeq]
	if p == nil {
		p = &dirChanges{dirs: map[string]*dirChange{}}
		tx.SetValue(key, p)
		after = func(ctx context.Context, tx meta.Tx, seqs map[string]dirSeq) error {
			return s.count(ctx, tx, repoID, p.dirs, seqs)
		}
	}
	s.raiser().Add(tx, repoID, []string{dir}, true, after)
	if p.dirs[dir] == nil {
		p.dirs[dir] = &dirChange{}
	}
	return p.dirs[dir]
}

// count writes the sums of the changed directories, whose rows the raise holds, and refuses the transaction that took one past its
// bounds. A restore's replay repeats writes the source took, in an order that may pass a bound on the way, and refuses none.
func (s *Store) count(ctx context.Context, tx meta.Tx, repoID int64, dirs map[string]*dirChange, seqs map[string]dirSeq) error {
	add := q.ApkAddToDirsParams{RepoID: repoID}
	var again []string
	for _, d := range slices.Sorted(maps.Keys(dirs)) {
		c := dirs[d]
		for _, raised := range c.raised {
			raised(seqs[d].change)
		}
		if c.lost {
			again = append(again, d)
			continue
		}
		add.Dirs, add.Packages = append(add.Dirs, d), append(add.Packages, c.added.Packages)
		add.V2Bytes, add.V2Decoded = append(add.V2Bytes, c.added.V2Bytes), append(add.V2Decoded, c.added.V2Decoded)
		add.V3Bytes, add.V3Decoded = append(add.V3Bytes, c.added.V3Bytes), append(add.V3Decoded, c.added.V3Decoded)
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	var has []q.ApkRecountDirsRow
	if len(again) > 0 {
		if has, err = qs.ApkRecountDirs(ctx, q.ApkRecountDirsParams{RepoID: repoID, Dirs: again}); err != nil {
			return err
		}
	}
	if len(add.Dirs) > 0 {
		rs, err := qs.ApkAddToDirs(ctx, add)
		if err != nil {
			return err
		}
		for _, r := range rs {
			has = append(has, q.ApkRecountDirsRow(r))
		}
	}
	if s.o.Replay {
		return nil
	}
	for _, r := range has {
		if !dirs[r.Dir].gained {
			continue
		}
		sums := rows.Entries{Packages: r.Packages, V2Bytes: r.V2Bytes, V2Decoded: r.V2Decoded, V3Bytes: r.V3Bytes, V3Decoded: r.V3Decoded}
		if err := dirindex.DefaultBounds().Full(r.Dir, sums); err != nil {
			return err
		}
	}
	return nil
}
