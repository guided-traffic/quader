// Package packages holds the generic package rows of a repository: the packages,
// their versions, the links from items to versions and the namespaced item
// properties (R-ARCH-009, FMT-007, storage.md). The format contract offers them to
// a format as PackageStore and PackageWriter; internal/formathost adapts the types.
//
// The writer owns the one rule a format must not be able to forget: every write
// that changes the rows of a package raises packages.rev_seq of that package, once
// per transaction however many writes there are (R-ARCH-009, R-ARCH-012,
// Q-ARCH-212). The revision is what clients hold as an ETag and what the merged-
// metadata cache of a virtual repository compares, so a write without it would
// serve stale documents.
//
// The package reaches PostgreSQL through sqlc queries only
// (internal/meta/postgres/queries/packages.sql) and imports no driver type.
package packages

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

var errForeignTx = errors.New("packages: the transaction is not one of internal/meta/postgres")

// queries returns the sqlc queries on the transaction behind tx.
func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

// Ref names a package row. Name is the normalized name.
type Ref struct {
	ID     int64
	RepoID int64
	Name   string
	// RevSeq is the revision as read under the lock.
	RevSeq int64
}

// Package is a package row.
type Package struct {
	Ref
	DisplayName string
	Attributes  json.RawMessage
}

// Version is a live version of a package. LeadItem is 0 for none.
type Version struct {
	ID             int64
	Version        string
	DisplayVersion string
	LeadItem       int64
	Attributes     json.RawMessage
	CreatedAt      time.Time
	// CreatedBy is a principal id, "" for none.
	CreatedBy string
	// Upstream marks a version of a local repository that is an upstream's: a copy brought it under its name and its version as a remote
	// repository had fetched it, and no file of the repository's own was stored in it since (repositories-and-proxy.md R-REPO-023).
	Upstream bool
}

// NewVersion is a version to insert. LeadItem is 0 for none.
type NewVersion struct {
	Version        string
	DisplayVersion string
	LeadItem       int64
	Attributes     json.RawMessage
	CreatedBy      string
	// SortKey is the key of the format's order of versions (formats.ViewAdapter.SortKey, R-API-029, Q-API-429) and Prerelease the
	// format's answer whether the version is a pre-release: the version list in the order of the versions and the latest version
	// of a package are read by them. The host sets both; an empty key is refused.
	SortKey    []byte
	Prerelease bool
	// Unlisted stores the version with the mark that its upstream no longer offers it, which every other insert clears
	// (repositories-and-proxy.md R-REPO-079, formats.NewVersion).
	Unlisted bool
}

// Store reads the package rows. It asks PostgreSQL every time: the rows are the
// source of the documents a format renders (R-ARCH-012).
type Store struct{ run meta.Runner }

// NewStore creates the store.
func NewStore(run meta.Runner) (*Store, error) {
	if run == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "packages: no transaction runner")
	}
	return &Store{run: run}, nil
}

func (s *Store) read(ctx context.Context, fn func(*q.Queries) error) error {
	return s.run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		return fn(qs)
	})
}

// Package returns the row of a normalized name, found false when there is none.
func (s *Store) Package(ctx context.Context, repoID int64, name string) (p Package, found bool, err error) {
	err = s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.GetPackage(ctx, q.GetPackageParams{RepoID: repoID, Name: name})
		if err != nil || len(rows) == 0 {
			return err
		}
		r := rows[0]
		p = Package{Ref: Ref{ID: r.ID, RepoID: r.RepoID, Name: r.Name, RevSeq: r.RevSeq}, DisplayName: r.DisplayName, Attributes: r.Attributes}
		found = true
		return nil
	})
	return p, found, err
}

// Versions lists the live versions of a package with its revision; a package that
// does not exist has none and revision 0. One statement reads both, so the revision
// and the versions are one snapshot, and the read costs one statement (R-ARCH-027).
func (s *Store) Versions(ctx context.Context, repoID int64, name string) (vs []Version, rev int64, err error) {
	err = s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.ListLiveVersionsByName(ctx, q.ListLiveVersionsByNameParams{RepoID: repoID, Name: name})
		if err != nil || len(rows) == 0 {
			return err
		}
		rev = rows[0].RevSeq
		vs = make([]Version, 0, len(rows))
		for _, r := range rows {
			if r.ID == 0 {
				continue // the package has no live version
			}
			vs = append(vs, Version{
				ID: r.ID, Version: r.Version, DisplayVersion: r.DisplayVersion, LeadItem: r.LeadItemID,
				Attributes: r.Attributes, CreatedAt: r.CreatedAt.Time, CreatedBy: r.CreatedBy, Upstream: r.Upstream,
			})
		}
		return nil
	})
	return vs, rev, err
}

// FirstFiles returns for each of names the path of the first file the repository holds of the package: of the files of its live versions
// that were not generated, the one stored first (R-REPO-048, Q-REPO-8360). A name without one is not in the map.
func (s *Store) FirstFiles(ctx context.Context, repoID int64, names []string) (map[string]string, error) {
	out := make(map[string]string, len(names))
	if len(names) == 0 {
		return out, nil
	}
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.FirstFilesOfPackages(ctx, q.FirstFilesOfPackagesParams{RepoID: repoID, Names: names})
		if err != nil {
			return err
		}
		for _, r := range rows {
			out[r.Name] = r.Path
		}
		return nil
	})
	return out, err
}

// RevSeqs returns packages.rev_seq of a package name per repository id; a
// repository without the package maps to 0 (R-ARCH-015).
func (s *Store) RevSeqs(ctx context.Context, repoIDs []int64, name string) (map[int64]int64, error) {
	out := make(map[int64]int64, len(repoIDs))
	for _, id := range repoIDs {
		out[id] = 0
	}
	if len(repoIDs) == 0 {
		return out, nil
	}
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.ListPackageRevisions(ctx, q.ListPackageRevisionsParams{RepoIds: repoIDs, Name: name})
		if err != nil {
			return err
		}
		for _, r := range rows {
			out[r.RepoID] = r.RevSeq
		}
		return nil
	})
	return out, err
}
