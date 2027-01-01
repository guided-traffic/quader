package items

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// The replay for a format whose files name each other by digest ([Linker], architecture.md Q-ARCH-1533): an image's tag names a manifest, the
// manifest its layers. The journal names the file a write was about, the tag or the manifest pushed by its digest, and the replay finds
// the rest from the format's rows, which the trash keeps: a file comes back with every file it names, whichever deletion holds them, or
// not at all. A tag is a pointer: its path is written again with other bytes, so the replay links it to its target instead of looking for
// a file with the digest.

// pointsAt is [Linker.PointsAt], false for a format without one.
func (s *Store) pointsAt(repo RepoRef, f EntryFile) (PointedFile, bool) {
	if l, ok := s.hooks.(Linker); ok {
		return l.PointsAt(repo, f)
	}
	return PointedFile{}, false
}

// withNamed completes a unit the replay brings back with the files its files and those of also name that no live file holds, from whichever
// deletion the trash has them in ([liftSeeds] picks the copy). What the trash does not hold stays missing, and the format's hook refuses
// the unit.
func (s *Store) withNamed(ctx context.Context, tx meta.Tx, qs *q.Queries, u TrashUnit, also ...EntryFile) (TrashUnit, error) {
	l, ok := s.hooks.(Linker)
	if !ok || len(u.Files)+len(also) == 0 {
		return u, nil
	}
	have := make(map[string]bool, len(u.Files))
	files := slices.Clone(also)
	for _, f := range u.Files {
		have[f.Path] = true
		files = append(files, EntryFile{Path: f.Path, SHA256: hex.EncodeToString(f.SHA256)})
	}
	named, err := l.NamedBy(ctx, tx, u.Repo, files)
	if err != nil {
		return u, err
	}
	named = slices.DeleteFunc(named, func(f EntryFile) bool { return have[f.Path] })
	if len(named) == 0 {
		return u, nil
	}
	m, err := s.match(ctx, qs, u.Repo, FilesEntry{Files: named})
	if err != nil {
		return u, err
	}
	seeds, _ := liftSeeds(m, "", false)
	u.Files = append(slices.Clone(u.Files), trashFiles(m, seeds)...)
	if u.Operation == "" && len(u.Files) > 0 {
		u.Operation = u.Files[0].Operation
	}
	return u, nil
}

// trashFiles are the trashed files of m that seeds picks.
func trashFiles(m matched, seeds map[int64]bool) []TrashFile {
	var out []TrashFile
	for _, r := range m.trashed {
		if seeds[r.ID] {
			out = append(out, TrashFile{ID: r.ID, Path: r.Path, SHA256: r.BlobSha256, Size: r.Size, Version: r.VersionID, Generated: r.Generated, Operation: r.Operation})
		}
	}
	return out
}

// lostPointers are the live pointers at the paths of a removal's entry that point elsewhere than the entry says because the restored
// database does not hold what they pointed at: a tag moved to an image pushed after the backup and then deleted. The source deleted the
// pointer, so the replay withholds it as it stands.
func (s *Store) lostPointers(ctx context.Context, qs *q.Queries, repo RepoRef, e FilesEntry, m matched) ([]q.ReplayFilesAtRow, error) {
	if len(m.moved) == 0 {
		return nil, nil
	}
	want := make(map[string]string, len(e.Files))
	for _, f := range e.Files {
		want[f.Path] = f.SHA256
	}
	var out []q.ReplayFilesAtRow
	for _, r := range m.moved {
		target, ok := s.pointsAt(repo, EntryFile{Path: r.Path, SHA256: want[r.Path]})
		if !ok {
			continue
		}
		at, err := s.match(ctx, qs, repo, FilesEntry{Files: []EntryFile{target.EntryFile}})
		if err != nil {
			return nil, err
		}
		if len(at.live) == 0 {
			out = append(out, r)
		}
	}
	return out, nil
}

// linkPointer replays the entry of a stored pointer: its target comes back from the trash with every file it names, and the path is linked
// to it as the source's write linked it. A target the restored database holds at its twin's path alone is stored from there first (Q-ARCH-1539).
// One it does not hold was stored after the backup and is lost with it: the pointer stays as the backup has it.
func (s *Store) linkPointer(ctx context.Context, tx meta.Tx, qs *q.Queries, res journal.Result, repo RepoRef, f EntryFile, target PointedFile) (journal.Result, error) {
	files := []EntryFile{f, target.EntryFile}
	if target.Twin != "" {
		files = append(files, EntryFile{Path: target.Twin, SHA256: target.SHA256})
	}
	m, err := s.match(ctx, qs, repo, FilesEntry{Files: files})
	if err != nil {
		return journal.Result{}, err
	}
	at := map[string]q.ReplayFilesAtRow{}
	for _, r := range append(m.trashed, m.live...) {
		at[r.Path] = r // a live file before a trashed one
	}
	live := func(path string) bool { r, ok := at[path]; return ok && !r.Trashed }
	if live(f.Path) && live(target.Path) {
		res.Outcome = journal.AlreadyInEffect
		return res, nil
	}
	unit := TrashUnit{Key: f.Path, Repo: repo}
	var twin *q.ReplayFilesAtRow
	if !live(target.Path) {
		m.trashed = slices.DeleteFunc(m.trashed, func(r q.ReplayFilesAtRow) bool { return r.Path != target.Path })
		seeds, _ := liftSeeds(m, "", false)
		var also []EntryFile
		if unit.Files = trashFiles(m, seeds); len(unit.Files) > 0 {
			unit.Operation = unit.Files[0].Operation
		} else if t, ok := at[target.Twin]; ok {
			twin, also = &t, []EntryFile{target.EntryFile}
		} else {
			return res, nil
		}
		if unit, err = s.withNamed(ctx, tx, qs, unit, also...); err != nil {
			return journal.Result{}, err
		}
	}
	lifted := 0
	refusal, err := inUnit(ctx, tx, unitSavepoint{qs}, func() error {
		back, err := s.restoreUnit(ctx, tx, qs, RestoreSpec{Actor: replayActor, replay: true}, unit, map[string]bool{})
		if err != nil {
			return err
		}
		lifted = back.files
		if twin != nil {
			if err := asRefusal(s.link(ctx, tx, repo, target.EntryFile, twin.Size, target.MediaType), f.Path); err != nil {
				return err
			}
		}
		it, found, err := liveItem(ctx, qs, repo, target.Path)
		if err != nil {
			return err
		}
		if !found {
			return asRefusal(errs.E(errs.Conflict, errs.CodeConflict, fmt.Sprintf("%s points at %s, which is not stored.", f.Path, target.Path)), f.Path)
		}
		return asRefusal(s.link(ctx, tx, repo, f, it.Size, it.MediaType), f.Path)
	})
	if err != nil {
		return journal.Result{}, err
	}
	if refusal != nil {
		res.Outcome = journal.Skipped
		res.Detail, err = json.Marshal(map[string]string{"reason": refusal.text, "code": refusal.code, "path": refusal.path})
		return res, err
	}
	res.Outcome = journal.Applied
	res.Detail, err = json.Marshal(map[string]any{"linked": f.Path, "lifted": lifted, "repository": repo.Name.String()})
	return res, err
}

// link writes f through the link step of a commit, with the format's hook. An item of the repository, live or in the trash can, holds the
// bytes, so they are stored and referenced.
func (s *Store) link(ctx context.Context, tx meta.Tx, repo RepoRef, f EntryFile, size int64, mediaType string) error {
	digest, ok := blob.ParseDigest(f.SHA256)
	if !ok {
		return errs.E(errs.Conflict, errs.CodeConflict, f.Path+" names no SHA-256.")
	}
	var out linkOutcome
	return s.linkFile(ctx, tx, repo, CommitSpec{
		Repo: repository.Repository{Format: repo.Format}, Path: repository.Cleaned{Path: f.Path},
		Spooled:   &Spooled{Digests: blob.Digests{SHA256: digest, Size: size}},
		MediaType: mediaType, Origin: OriginUpload, MayOverwrite: true, Actor: replayActor, replay: true,
	}, &out)
}
