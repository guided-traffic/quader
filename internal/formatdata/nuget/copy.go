package nuget

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
)

// The rows of a copy into a local NuGet repository (storage.md R-STOR-019, formats/nuget.md R-NUGET-005): the format decided the copy,
// the store repeats the source's rows on the target's ids (internal/meta/postgres/queries/nuget_copy.sql).

// CopySource reads what a copy decides on of a source's version.
func (s *Store) CopySource(ctx context.Context, tx meta.Tx, versionID int64) (rows.CopySource, bool, error) {
	qs, err := queries(tx)
	if err != nil {
		return rows.CopySource{}, false, err
	}
	rs, err := qs.NuGetCopySource(ctx, versionID)
	if err != nil || len(rs) == 0 {
		return rows.CopySource{}, false, err
	}
	src := rows.CopySource{DeclaredID: rs[0].DeclaredID, OriginalVersion: rs[0].OriginalVersion, SHA512: rs[0].Sha512}
	if err := json.Unmarshal([]byte(rs[0].DependencyGroups), &src.DependencyGroups); err != nil {
		return rows.CopySource{}, false, fmt.Errorf("the dependency groups of version %d: %w", versionID, err)
	}
	return src, true, nil
}

// CopyVersion stores the NuGet row of a copied version with its dependency, runtime and symbol rows, queues the extraction of its .nuspec
// when the copy took none (Q-NUGET-193), and records package.published.
func (s *Store) CopyVersion(ctx context.Context, tx meta.Tx, in rows.CopyInput) (bool, error) {
	qs, err := queries(tx)
	if err != nil {
		return false, err
	}
	md, err := qs.NuGetCopyVersion(ctx, q.NuGetCopyVersionParams{
		VersionID: in.VersionID, RepositoryID: in.RepoID, PublishedAt: stamp(in.PublishedAt), SourceVersionID: in.SourceVersionID,
	})
	if err != nil || len(md) == 0 {
		return false, err
	}
	if err := dependents.Put(ctx, qs, in.VersionID, Dependencies([]byte(md[0]))); err != nil {
		return false, err
	}
	if err := runtimes.Put(ctx, qs, in.VersionID, Runtimes([]byte(md[0]))); err != nil {
		return false, err
	}
	if err := s.copySymbols(ctx, tx, qs, in); err != nil {
		return false, err
	}
	if in.ExtractNuspec {
		if err := s.queueNuspec(ctx, tx, in.VersionID, in.RepoID); err != nil {
			return false, err
		}
	}
	details := audit.Published{
		Package: in.LowerID, Version: in.LowerVersion, Files: publishedFiles(in.Files), Format: "nuget",
		Unit: in.LowerID + "@" + in.LowerVersion, CopiedFrom: in.CopiedFrom,
	}
	details.Guards(in.Claim, false)
	journal, err := journalEntry(in.RepoID, in.LowerID, in.LowerVersion, in.SHA512)
	if err != nil {
		return false, err
	}
	return true, s.record(ctx, tx, audit.EventPackagePublished, in.Audit, in.LowerID, in.LowerVersion, details, journal)
}

// CopySymbols writes the symbol rows of the items a copy linked anew to a version the target holds.
func (s *Store) CopySymbols(ctx context.Context, tx meta.Tx, in rows.CopyInput) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	return s.copySymbols(ctx, tx, qs, in)
}

// copySymbols copies the source's symbol package and the keys of its PDBs onto their copies; a package that waits for its indexing
// gets the target's own indexing job in the copy's transaction (Q-NUGET-11).
func (s *Store) copySymbols(ctx context.Context, tx meta.Tx, qs *q.Queries, in rows.CopyInput) error {
	if len(in.Items) == 0 {
		return nil
	}
	src := slices.Sorted(maps.Keys(in.Items))
	dst := make([]int64, len(src))
	for i, id := range src {
		dst[i] = in.Items[id]
	}
	copied, err := qs.NuGetCopySymbolPackage(ctx, q.NuGetCopySymbolPackageParams{
		VersionID: in.VersionID, SourceItems: src, TargetItems: dst, SourceVersionID: in.SourceVersionID,
	})
	if err != nil {
		return err
	}
	if len(copied) == 1 && !copied[0].Indexed {
		if _, err := s.enqueueIndex(ctx, tx, copied[0].ItemID, in.RepoID, 0); err != nil {
			return err
		}
	}
	_, err = qs.NuGetCopySymbolFiles(ctx, q.NuGetCopySymbolFilesParams{
		RepositoryID: in.RepoID, SourceItems: src, TargetItems: dst, VersionID: in.VersionID, SourceVersionID: in.SourceVersionID,
	})
	return err
}
