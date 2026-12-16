package huggingface

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The rows of a local repository (formats/huggingface.md R-HF-020, migration 00268): huggingface_commits on the version rows,
// huggingface_commit_files and huggingface_refs, behind the port's LocalStore.

// localFile is a file of a listing as HuggingFacePutLocalFiles reads it.
type localFile struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	Git    string `json:"git"`
}

// PutLocalCommit implements the port.
func (s *Store) PutLocalCommit(ctx context.Context, tx meta.Tx, c rows.NewLocalCommit) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	if err := qs.HuggingFacePutLocalCommit(ctx, q.HuggingFacePutLocalCommitParams{
		VersionID: c.VersionID, RepoID: c.RepoID, Model: c.Model, CommitID: c.Commit, ParentID: c.Parent,
		Summary: c.Summary, Description: c.Description,
	}); err != nil {
		return fmt.Errorf("huggingface: record the commit %s of %q: %w", c.Commit, c.Model, err)
	}
	if len(c.Files) == 0 {
		return nil
	}
	files := make([]localFile, len(c.Files))
	for i, f := range c.Files {
		files[i] = localFile{Path: f.Path, Size: f.Size, SHA256: hex.EncodeToString(f.SHA256[:])}
		if f.GitSHA1 != nil {
			files[i].Git = hex.EncodeToString(f.GitSHA1[:])
		}
	}
	raw, err := json.Marshal(files)
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: a listing does not encode", errs.WithCause(err))
	}
	if err := qs.HuggingFacePutLocalFiles(ctx, q.HuggingFacePutLocalFilesParams{VersionID: c.VersionID, Files: raw}); err != nil {
		return fmt.Errorf("huggingface: record the listing of the commit %s of %q: %w", c.Commit, c.Model, err)
	}
	return nil
}

// SetLocalRef implements the port.
func (s *Store) SetLocalRef(ctx context.Context, tx meta.Tx, repoID int64, model string, r rows.LocalRef) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	err = qs.HuggingFaceSetLocalRef(ctx, q.HuggingFaceSetLocalRefParams{
		RepoID: repoID, Model: model, Name: r.Name, Kind: r.Kind, VersionID: r.VersionID, Message: r.Message,
	})
	if err != nil {
		return fmt.Errorf("huggingface: point %s %q of %q: %w", r.Kind, r.Name, model, err)
	}
	return nil
}

// DeleteLocalRef implements the port.
func (s *Store) DeleteLocalRef(ctx context.Context, tx meta.Tx, repoID int64, model, name string) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.HuggingFaceDeleteLocalRef(ctx, q.HuggingFaceDeleteLocalRefParams{RepoID: repoID, Model: model, Name: name})
	if err != nil {
		return false, fmt.Errorf("huggingface: delete %q of %q: %w", name, model, err)
	}
	return n > 0, nil
}

// LocalCommit implements the port.
func (s *Store) LocalCommit(ctx context.Context, repoID int64, model, commit string) (rows.LocalCommit, bool, error) {
	var found []q.HuggingFaceLocalCommitRow
	err := s.inTx(ctx, func(qs *q.Queries) (err error) {
		found, err = qs.HuggingFaceLocalCommit(ctx, q.HuggingFaceLocalCommitParams{RepoID: repoID, Model: model, CommitID: commit})
		return err
	})
	if err != nil || len(found) == 0 {
		return rows.LocalCommit{}, false, wrap(err, "the commit "+commit+" of "+model)
	}
	r := found[0]
	return rows.LocalCommit{
		VersionID: r.VersionID, Commit: r.CommitID, Parent: r.ParentID, Summary: r.Summary, Description: r.Description,
		CreatedAt: r.CreatedAt.Time, ModelCreatedAt: r.ModelCreatedAt.Time,
	}, true, nil
}

// LocalFiles implements the port.
func (s *Store) LocalFiles(ctx context.Context, versionID int64, max int) ([]rows.LocalFile, error) {
	var found []q.HuggingFaceLocalFilesRow
	err := s.inTx(ctx, func(qs *q.Queries) (err error) {
		found, err = qs.HuggingFaceLocalFiles(ctx, q.HuggingFaceLocalFilesParams{VersionID: versionID, MaxRows: int32(min(max, 1<<30))}) //nolint:gosec // bounded above
		return err
	})
	if err != nil {
		return nil, wrap(err, "a commit's listing")
	}
	out := make([]rows.LocalFile, 0, len(found))
	for _, r := range found {
		if len(r.Sha256) != 32 || (r.GitSha1 != nil && len(r.GitSha1) != 20) {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "huggingface: a stored file of a commit has a digest of the wrong length")
		}
		f := rows.LocalFile{Path: r.Path, Size: r.Size, SHA256: [32]byte(r.Sha256)}
		if r.GitSha1 != nil {
			g := [20]byte(r.GitSha1)
			f.GitSHA1 = &g
		}
		out = append(out, f)
	}
	return out, nil
}

// LocalRef implements the port.
func (s *Store) LocalRef(ctx context.Context, repoID int64, model, name string) (rows.LocalRef, bool, error) {
	var found []q.HuggingFaceLocalRefRow
	err := s.inTx(ctx, func(qs *q.Queries) (err error) {
		found, err = qs.HuggingFaceLocalRef(ctx, q.HuggingFaceLocalRefParams{RepoID: repoID, Model: model, Name: name})
		return err
	})
	if err != nil || len(found) == 0 {
		return rows.LocalRef{}, false, wrap(err, "the name "+name+" of "+model)
	}
	r := found[0]
	return rows.LocalRef{Name: r.Name, Kind: r.Kind, Commit: r.CommitID, VersionID: r.VersionID, Message: r.Message, CreatedAt: r.CreatedAt.Time}, true, nil
}

// LocalRefIn implements the port.
func (s *Store) LocalRefIn(ctx context.Context, tx meta.Tx, repoID int64, model, name string) (rows.LocalRef, bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return rows.LocalRef{}, false, err
	}
	found, err := qs.HuggingFaceLocalRef(ctx, q.HuggingFaceLocalRefParams{RepoID: repoID, Model: model, Name: name})
	if err != nil || len(found) == 0 {
		return rows.LocalRef{}, false, wrap(err, "the name "+name+" of "+model)
	}
	r := found[0]
	return rows.LocalRef{Name: r.Name, Kind: r.Kind, Commit: r.CommitID, VersionID: r.VersionID, Message: r.Message, CreatedAt: r.CreatedAt.Time}, true, nil
}

// LocalFilesBySHA256 implements the port.
func (s *Store) LocalFilesBySHA256(ctx context.Context, repoID int64, model, itemPrefix string, sums [][32]byte) (map[[32]byte]rows.StoredFile, error) {
	if len(sums) == 0 {
		return map[[32]byte]rows.StoredFile{}, nil
	}
	args := make([][]byte, len(sums))
	for i := range sums {
		args[i] = sums[i][:]
	}
	var found []q.HuggingFaceLocalFilesBySHA256Row
	err := s.inTx(ctx, func(qs *q.Queries) (err error) {
		found, err = qs.HuggingFaceLocalFilesBySHA256(ctx, q.HuggingFaceLocalFilesBySHA256Params{Prefix: itemPrefix, RepoID: repoID, Model: model, Sums: args})
		return err
	})
	if err != nil {
		return nil, wrap(err, "the files of "+model+" by their SHA-256")
	}
	out := make(map[[32]byte]rows.StoredFile, len(found))
	for _, f := range found {
		if len(f.Sha256) == 32 {
			out[[32]byte(f.Sha256)] = rows.StoredFile{Commit: f.CommitID, Path: f.Path, Size: f.Size}
		}
	}
	return out, nil
}

// LocalRefs implements the port.
func (s *Store) LocalRefs(ctx context.Context, repoID int64, model string) ([]rows.LocalRef, error) {
	var found []q.HuggingFaceLocalRefsRow
	err := s.inTx(ctx, func(qs *q.Queries) (err error) {
		found, err = qs.HuggingFaceLocalRefs(ctx, q.HuggingFaceLocalRefsParams{RepoID: repoID, Model: model, MaxRows: rows.MaxLocalRefs + 1})
		return err
	})
	if err != nil {
		return nil, wrap(err, "the names of "+model)
	}
	out := make([]rows.LocalRef, 0, len(found))
	for _, r := range found {
		out = append(out, rows.LocalRef{Name: r.Name, Kind: r.Kind, Commit: r.CommitID, VersionID: r.VersionID, Message: r.Message, CreatedAt: r.CreatedAt.Time})
	}
	return out, nil
}

// LocalModelExists implements the port.
func (s *Store) LocalModelExists(ctx context.Context, repoID int64, model string) (bool, error) {
	var found bool
	err := s.inTx(ctx, func(qs *q.Queries) (err error) {
		found, err = qs.HuggingFaceLocalModelExists(ctx, q.HuggingFaceLocalModelExistsParams{RepoID: repoID, Model: model})
		return err
	})
	return found, wrap(err, "the model "+model)
}

// LocalNames implements the port.
func (s *Store) LocalNames(ctx context.Context, tx meta.Tx, versionIDs []int64) (map[int64][]string, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return nil, err
	}
	found, err := qs.HuggingFaceLocalNames(ctx, versionIDs)
	if err != nil {
		return nil, wrap(err, "the names of commits")
	}
	out := map[int64][]string{}
	for _, r := range found {
		out[r.VersionID] = append(out[r.VersionID], r.Name)
	}
	return out, nil
}

// LocalCommitViews implements the port.
func (s *Store) LocalCommitViews(ctx context.Context, versionIDs []int64) (map[int64]rows.LocalView, error) {
	var found []q.HuggingFaceLocalCommitViewsRow
	err := s.inTx(ctx, func(qs *q.Queries) (err error) {
		found, err = qs.HuggingFaceLocalCommitViews(ctx, versionIDs)
		return err
	})
	if err != nil {
		return nil, wrap(err, "the names of commits")
	}
	out := make(map[int64]rows.LocalView, len(found))
	for _, r := range found {
		v := out[r.VersionID]
		v.Summary = r.Summary
		if r.Name != "" {
			v.Names = append(v.Names, rows.LocalRef{Name: r.Name, Kind: r.Kind})
		}
		out[r.VersionID] = v
	}
	return out, nil
}

// LocalModelNames implements the port.
func (s *Store) LocalModelNames(ctx context.Context, repoID int64, models []string) (map[string][]rows.LocalRef, error) {
	if len(models) == 0 {
		return nil, nil
	}
	var found []q.HuggingFaceLocalModelNamesRow
	err := s.inTx(ctx, func(qs *q.Queries) (err error) {
		found, err = qs.HuggingFaceLocalModelNames(ctx, q.HuggingFaceLocalModelNamesParams{Models: models, RepoID: repoID, MaxRows: rows.MaxLocalRefs + 1})
		return err
	})
	if err != nil {
		return nil, wrap(err, fmt.Sprintf("the names of %d models", len(models)))
	}
	out := map[string][]rows.LocalRef{}
	for _, r := range found {
		out[r.Model] = append(out[r.Model], rows.LocalRef{Name: r.Name, Kind: r.Kind, Commit: r.CommitID})
	}
	return out, nil
}

// LiveVersionFiles implements the port.
func (s *Store) LiveVersionFiles(ctx context.Context, tx meta.Tx, versionID int64, max int) ([]string, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return nil, err
	}
	found, err := qs.HuggingFaceLiveVersionFiles(ctx, q.HuggingFaceLiveVersionFilesParams{VersionID: versionID, MaxRows: int32(min(max, 1<<30))}) //nolint:gosec // bounded above
	return found, wrap(err, "the live files of a commit")
}

// TrashedHistories implements the port.
func (s *Store) TrashedHistories(ctx context.Context, tx meta.Tx, repoID int64, model string) ([]string, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return nil, err
	}
	found, err := qs.HuggingFaceTrashedHistories(ctx, q.HuggingFaceTrashedHistoriesParams{RepoID: repoID, Model: model})
	return found, wrap(err, "the trashed histories of "+model)
}

// RestoreEmptyCommits implements the port.
func (s *Store) RestoreEmptyCommits(ctx context.Context, tx meta.Tx, repoID int64, model string, roots []string) ([]int64, error) {
	if len(roots) == 0 {
		return nil, nil
	}
	qs, err := txQueries(tx)
	if err != nil {
		return nil, err
	}
	back, err := qs.HuggingFaceRestoreEmptyCommits(ctx, q.HuggingFaceRestoreEmptyCommitsParams{RepoID: repoID, Model: model, Roots: roots})
	if err != nil {
		return nil, fmt.Errorf("huggingface: restore the empty commits of %q: %w", model, err)
	}
	return back, nil
}

// EmptyCommitsWithoutHistory implements the port.
func (s *Store) EmptyCommitsWithoutHistory(ctx context.Context, tx meta.Tx, repoID int64, model string) ([]int64, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return nil, err
	}
	found, err := qs.HuggingFaceEmptyCommitsWithoutHistory(ctx, q.HuggingFaceEmptyCommitsWithoutHistoryParams{RepoID: repoID, Model: model})
	return found, wrap(err, "the empty commits of "+model+" in the trash")
}

// inTx runs fn in a transaction of its own.
func (s *Store) inTx(ctx context.Context, fn func(qs *q.Queries) error) error {
	return s.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		return fn(qs)
	})
}

// wrap names what a failed statement read; nil stays nil.
func wrap(err error, what string) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("huggingface: read %s: %w", what, err)
}
