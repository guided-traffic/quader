package vsx

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsix"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The package screens' reads (formats/vsx.md R-VSX-025): the statements of queries/vsx_view.sql and the ranged reads of a stored .vsix.

// ViewFiles implements the port: one statement, whatever the number of versions.
func (s *Store) ViewFiles(ctx context.Context, versionIDs []int64) ([]rows.ViewFile, error) {
	if len(versionIDs) == 0 {
		return nil, nil
	}
	var rs []q.VsxViewFilesRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		rs, err = qs.VsxViewFiles(ctx, versionIDs)
		return err
	})
	out := make([]rows.ViewFile, 0, len(rs))
	for _, r := range rs {
		out = append(out, rows.ViewFile{
			VersionID: r.VersionID, Platform: r.Platform, Signature: r.Signature, KeyID: r.KeyID, Path: r.Path, Size: r.Size,
			SHA256: r.BlobSha256,
		})
	}
	return out, err
}

// ViewFind implements the port.
func (s *Store) ViewFind(ctx context.Context, repos []string, text string, limit int) ([]int64, error) {
	if text == "" || len(repos) == 0 {
		return nil, nil
	}
	var out []int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.VsxViewFind(ctx, q.VsxViewFindParams{Repos: repos, Text: textfold.Pattern(text), MaxRows: atMost(limit)})
		return err
	})
	return out, err
}

// StoredVersions implements the port.
func (s *Store) StoredVersions(ctx context.Context, repoID int64, folded string, limit int) ([]string, error) {
	if limit <= 0 {
		return nil, nil
	}
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.VsxStoredVersions(ctx, q.VsxStoredVersionsParams{RepoID: repoID, Folded: folded, MaxRows: atMost(limit)})
		return err
	})
	return out, err
}

// ViewAssets implements the port: the members the .vsix's manifest names for the asset types, read by ranged reads of the stored blob
// (vsix.ReadAssets: its manifest and those members; the replica keeps its directory, Q-VSX-16920). A .vsix the reader refuses has none; a store that fails is an
// error, so that a failure is never shown as a missing readme. Without ranged reads (no blob store bound) there is none.
func (s *Store) ViewAssets(ctx context.Context, f rows.ViewFile, lim untrusted.Limits, want map[string]int64) (map[string]rows.Asset, error) {
	if s.o.Ranges == nil || len(f.SHA256) != 32 || f.Size <= 0 {
		return nil, nil
	}
	z, err := vsix.OpenStored(ctx, s.o.Ranges.ReaderAt(ctx, f.SHA256, f.Size), f.Size, f.SHA256, lim, s)
	var as map[string]vsix.Asset
	if err == nil {
		defer z.Close()
		as, err = vsix.ReadAssets(z, lim, want)
	}
	switch {
	case err != nil && (untrusted.IsRefused(err) || untrusted.IsTooLarge(err)):
		return nil, nil
	case err != nil:
		return nil, err
	}
	out := make(map[string]rows.Asset, len(as))
	for k, a := range as {
		out[k] = rows.Asset{Name: a.Name, Data: a.Data, Cut: a.Cut}
	}
	return out, nil
}

// atMost is a limit as the statements take it.
func atMost(limit int) int32 {
	switch {
	case limit < 0:
		return 0
	case limit > 1<<20:
		return 1 << 20
	}
	return int32(limit) //nolint:gosec // bounded above
}
