package terraform

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// CopyVersion implements the port (storage.md R-STOR-019, formats/terraform.md Q-TF-85): in the copy's transaction, the source's row of
// the version under the target with the copy's publisher and signing key at the transaction's time, the rows of the files the copy linked, and a provider
// version's documentation set. found is false when the source keeps no row of the version or the target keeps one already.
func (s *Store) CopyVersion(ctx context.Context, tx meta.Tx, in rows.CopyInput) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.TerraformCopyVersion(ctx, q.TerraformCopyVersionParams{
		TargetRepoID: in.TargetRepoID, PublishedBy: in.PublishedBy,
		SignedBy: in.SignedBy, SourceRepoID: in.SourceRepoID, Name: in.Name, Version: in.Version,
	})
	if err != nil || n == 0 {
		return false, err
	}
	p := q.TerraformCopyFilesParams{TargetRepoID: in.TargetRepoID, SourceRepoID: in.SourceRepoID, Name: in.Name, Version: in.Version}
	for src, dst := range in.Items {
		p.Sources, p.Targets = append(p.Sources, src), append(p.Targets, dst)
	}
	if _, err := qs.TerraformCopyFiles(ctx, p); err != nil {
		return false, err
	}
	if _, err := qs.TerraformCopyViews(ctx, q.TerraformCopyViewsParams{
		TargetRepoID: in.TargetRepoID, SourceRepoID: in.SourceRepoID, Name: in.Name, Version: in.Version,
	}); err != nil {
		return false, err
	}
	key := q.TerraformCopyDocSetParams{TargetRepoID: in.TargetRepoID, SourceRepoID: in.SourceRepoID, Name: in.Name, Version: in.Version}
	if sets, err := qs.TerraformCopyDocSet(ctx, key); err != nil || sets == 0 {
		return err == nil, err
	}
	_, err = qs.TerraformCopyDocPages(ctx, q.TerraformCopyDocPagesParams(key))
	return err == nil, err
}

// VersionFiles implements the port: the names of a version's stored files, sorted.
func (s *Store) VersionFiles(ctx context.Context, repoID int64, name, ver string) ([]string, error) {
	var out []string
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.TerraformVersionFiles(ctx, q.TerraformVersionFilesParams{RepoID: repoID, Name: name, Version: ver})
		for _, f := range list {
			out = append(out, f.File)
		}
		return err
	})
	return out, err
}
