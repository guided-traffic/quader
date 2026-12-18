package nuget

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The reads of the v2 feed (R-NUGET-041, R-NUGET-042). Each is one statement; the format decides in Go which of the versions a
// request may see and what a $filter matches.

// v2Version converts a row of NuGetV2VersionsOf, whose columns NuGetV2VersionsAfter shares; tags is the JSON array of the
// metadata's member tags.
func v2Version(r q.NuGetV2VersionsOfRow) (rows.V2Version, error) {
	var tags []string
	if err := json.Unmarshal([]byte(r.Tags), &tags); err != nil {
		return rows.V2Version{}, fmt.Errorf("nuget: the tags of version %d: %w", r.VersionID, err)
	}
	return rows.V2Version{
		LowerID: r.LowerID,
		VersionEntry: rows.VersionEntry{
			VersionID: r.VersionID, LowerVersion: r.Version, FullVersion: r.DisplayVersion, Downloads: r.Downloads, DeclaredID: r.DeclaredID,
			Listed: r.Listed, IsPrerelease: r.IsPrerelease, IsSemver2: r.IsSemver2, PublishedAt: r.PublishedAt.Time,
		},
		Title: r.Title, Description: r.Description, Tags: tags,
	}, nil
}

// V2Versions reads the versions of the IDs a query names, or of a batch of the repository's IDs after q.After.
func (s *Store) V2Versions(ctx context.Context, query rows.V2Query) ([]rows.V2Version, error) {
	var out []rows.V2Version
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out = nil
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		var rs []q.NuGetV2VersionsOfRow
		if len(query.LowerIDs) > 0 {
			if rs, err = qs.NuGetV2VersionsOf(ctx, q.NuGetV2VersionsOfParams{RepositoryID: query.RepoID, LowerIds: query.LowerIDs}); err != nil {
				return err
			}
		} else {
			got, err := qs.NuGetV2VersionsAfter(ctx, q.NuGetV2VersionsAfterParams{
				RepositoryID: query.RepoID, AfterID: query.After, MaxIds: int32(min(max(query.Limit, 1), 1<<20)), //nolint:gosec // bounded above
			})
			if err != nil {
				return err
			}
			for _, r := range got {
				rs = append(rs, q.NuGetV2VersionsOfRow(r))
			}
		}
		out = make([]rows.V2Version, 0, len(rs))
		for _, r := range rs {
			v, err := v2Version(r)
			if err != nil {
				return err
			}
			out = append(out, v)
		}
		return nil
	})
	return out, err
}

// V2Entries reads what the entries of the versions by id are written from.
func (s *Store) V2Entries(ctx context.Context, repoID int64, versionIDs []int64) ([]rows.V2Entry, error) {
	var out []rows.V2Entry
	if len(versionIDs) == 0 {
		return nil, nil
	}
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out = nil
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rs, err := qs.NuGetV2Entries(ctx, q.NuGetV2EntriesParams{VersionIds: versionIDs, RepositoryID: repoID})
		if err != nil {
			return err
		}
		out = make([]rows.V2Entry, len(rs))
		for i, r := range rs {
			var sha512 []byte
			if len(r.Sha512) > 0 {
				sha512 = r.Sha512
			}
			out[i] = rows.V2Entry{
				LowerID: r.LowerID,
				RegistrationVersion: rows.RegistrationVersion{
					VersionEntry: rows.VersionEntry{
						VersionID: r.VersionID, LowerVersion: r.Version, FullVersion: r.DisplayVersion, Downloads: r.Downloads,
						DeclaredID: r.DeclaredID, Listed: r.Listed, IsPrerelease: r.IsPrerelease, IsSemver2: r.IsSemver2,
						PublishedAt: r.PublishedAt.Time,
					},
					PackageTypes: r.PackageTypes, Metadata: []byte(r.Metadata),
				},
				SHA512: sha512, Size: r.Size,
			}
		}
		return nil
	})
	return out, err
}
