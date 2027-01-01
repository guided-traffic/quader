package nuget

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The re-parse of the reindex of a local repository (formats/nuget.md R-NUGET-025, Q-NUGET-182): the job nuget-reindex reads every
// stored .nupkg again through the format's reader (rows.PackageReader: the reading of a push, with ranged reads of the end record, the
// central directory and the .nuspec), compares what it read with the version's row (rows.Reparse) and rewrites the row where they
// differ, with the dependency and runtime rows its metadata gives, and raises the revision of every package it changed. Its purpose is a
// fix of the reader: the rows a push wrote under the old reader are written as the new one reads them. It never changes stored bytes.

// reparseBatch is the number of stored packages one step reads; their rewrites are one transaction.
const reparseBatch = 50

// Raised is called in the step's transaction for every package whose revision the re-parse raised, so the composition root can attach
// the early-eviction signal the package writer attaches for a raised package (Q-ARCH-259). nil signals nothing.
type Raised func(tx meta.Tx, repoID int64, name string)

// ReparseResult counts what the re-parse did: the packages read, the version rows rewritten, and the packages left as they are stored
// because the reader refuses them today or reads another version from them (findings of the repository, not failures of the job).
type ReparseResult struct {
	Read      int `json:"read"`
	Rewritten int `json:"rewritten"`
	Refused   int `json:"refused"`
}

// ReparseStep is one step of the re-parse.
type ReparseStep struct {
	ReparseResult
	// Next is the cursor to continue from and Done says the step reached the last version.
	Next int64
	Done bool
}

// ReparseCount is the number of live versions of a repository, the total of the job's progress.
func (s *Store) ReparseCount(ctx context.Context, repoID int64) (int64, error) {
	var n int64
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		n, err = qs.NuGetReparseCount(ctx, repoID)
		return err
	})
	return n, err
}

// Reparse is one step of the re-parse: the next live versions after the cursor, at most limit. The packages are read outside a
// transaction; the rewrites of the step and the revision raises are one transaction, so a drain between two steps leaves rows that are
// all of one reader or the other, never half of a version.
func (s *Store) Reparse(ctx context.Context, repoID, after int64, limit int, reader rows.PackageReader, raised Raised) (ReparseStep, error) {
	if s.o.Blobs == nil {
		return ReparseStep{}, jobs.Permanent(errors.New("nuget-reindex: this replica reads no blob"))
	}
	var list []q.NuGetReparseBatchRow
	if err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		list, err = qs.NuGetReparseBatch(ctx, q.NuGetReparseBatchParams{
			RepositoryID: repoID, After: after, RowLimit: int32(min(limit, 1<<20)), //nolint:gosec // bounded above
		})
		return err
	}); err != nil {
		return ReparseStep{}, err
	}
	out := ReparseStep{Next: after, Done: len(list) < limit}
	var rewrites []versionRewrite
	for _, r := range list {
		out.Next = r.VersionID
		out.Read++
		w, changed, err := reparseOne(ctx, reader, s.o.Blobs, r)
		switch {
		case errors.Is(err, rows.ErrRefused):
			out.Refused++
		case err != nil:
			return out, err
		case changed:
			rewrites = append(rewrites, versionRewrite{versionID: r.VersionID, lowerID: r.LowerID, Rewrite: w})
		}
	}
	if len(rewrites) == 0 {
		return out, nil
	}
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		var bumped []string
		if out.Rewritten, bumped, err = s.writeRewrites(ctx, qs, repoID, rewrites); err != nil {
			return err
		}
		if raised != nil {
			for _, name := range bumped {
				raised(tx, repoID, name)
			}
		}
		return nil
	})
	return out, err
}

// reparseOne reads the stored package of a row and compares it with the row. An object store that fails during the read is that failure,
// whatever the reader made of it: neither a refusal nor a package without its icon. What the read charges to the replica's memory ends
// with it (Q-ARCH-179560).
func reparseOne(ctx context.Context, reader rows.PackageReader, blobs BlobReader, r q.NuGetReparseBatchRow) (rows.Rewrite, bool, error) {
	ctx, end := workmem.Scope(ctx)
	defer end()
	from := &notedReader{r: blobs.ReaderAt(ctx, r.BlobSha256, r.Size)}
	facts, err := reader.ReadPackage(ctx, from, r.Size)
	if from.err != nil {
		err = from.err
	}
	if err != nil {
		return rows.Rewrite{}, false, err
	}
	return rows.Reparse(rows.StoredVersion{
		LowerID: r.LowerID, LowerVersion: r.LowerVersion, DeclaredID: r.DeclaredID, OriginalVersion: r.OriginalVersion,
		SortKey: r.SortKey, IsPrerelease: r.IsPrerelease, IsSemver2: r.IsSemver2, PackageTypes: r.PackageTypes, Metadata: []byte(r.Metadata),
	}, facts)
}

// versionRewrite is what a step writes of one version.
type versionRewrite struct {
	versionID int64
	lowerID   string
	rows.Rewrite
}

// writeRewrites writes the rewrites of a step and raises the revisions of their packages, whose names it returns with the number of rows
// written. It takes the package rows first, as a publish and a removal do (Q-ARCH-207040).
func (s *Store) writeRewrites(ctx context.Context, qs *q.Queries, repoID int64, rewrites []versionRewrite) (int, []string, error) {
	all := make([]string, len(rewrites))
	for i, w := range rewrites {
		all[i] = w.lowerID
	}
	if _, err := qs.LockPackagesOfNames(ctx, q.LockPackagesOfNamesParams{RepoID: repoID, Names: all}); err != nil {
		return 0, nil, err
	}
	var names []string
	for _, w := range rewrites {
		n, err := s.writeReparsed(ctx, qs, repoID, w.versionID, w.Facts)
		if err != nil {
			return 0, nil, err
		}
		if n > 0 {
			names = append(names, w.lowerID)
		}
	}
	if len(names) == 0 {
		return 0, nil, nil
	}
	bumped, err := qs.NuGetReparseBump(ctx, q.NuGetReparseBumpParams{RepositoryID: repoID, Names: names})
	return len(names), bumped, err
}

// writeReparsed writes the facts of a version's package to its row, and the rows its metadata gives: who depends on what (R-API-086)
// and the runtimes it needs (R-VULN-038), as InsertVersion writes them. A version removed since it was read writes nothing.
func (s *Store) writeReparsed(ctx context.Context, qs *q.Queries, repoID, versionID int64, f rows.PackageFacts) (int64, error) {
	types := f.PackageTypes
	if len(types) == 0 {
		types = []string{"dependency"}
	}
	w := foldSearch(f.DeclaredID, f.Title, f.Tags, f.Authors, f.Summary, f.Description)
	fields, err := w.fields()
	if err != nil {
		return 0, err
	}
	n, err := qs.NuGetReparseWrite(ctx, q.NuGetReparseWriteParams{
		DeclaredID: f.DeclaredID, OriginalVersion: f.OriginalVersion, SortKey: f.SortKey, IsPrerelease: f.IsPrerelease,
		IsSemver2: f.IsSemver2, PackageTypes: types, Metadata: string(f.Metadata),
		IDTokens: w.ID, Title: w.Title, Tags: w.Tags, Authors: w.Authors, Summary: w.Summary, Description: w.Description,
		SearchFields: fields, VersionID: versionID, RepositoryID: repoID,
	})
	if err != nil || n == 0 {
		return n, err
	}
	if err := dependents.Put(ctx, qs, versionID, Dependencies(f.Metadata)); err != nil {
		return 0, err
	}
	return n, runtimes.Put(ctx, qs, versionID, Runtimes(f.Metadata))
}
