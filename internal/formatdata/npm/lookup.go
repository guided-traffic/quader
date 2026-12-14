package npm

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// StoredVersions reads the version in each of the repositories that stores it live with its tarball (formats/npm.md R-NPM-039,
// Q-NPM-104; internal/meta/postgres/queries/npm_lookup.sql).
func (s *Store) StoredVersions(ctx context.Context, repoIDs []int64, name, version string) ([]rows.StoredVersion, error) {
	var out []rows.StoredVersion
	if len(repoIDs) == 0 {
		return out, nil
	}
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out = out[:0]
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rs, err := qs.NPMVersionLookup(ctx, q.NPMVersionLookupParams{RepoIds: repoIDs, Name: name, Version: version})
		if err != nil {
			return err
		}
		for _, r := range rs {
			out = append(out, rows.StoredVersion{
				RepoID: r.RepoID, SHA256: r.Sha256, SHA512: r.Sha512, SHA1: r.Sha1, Size: r.Size,
				PublishedAt: r.PublishedAt.Time, PublishedBy: r.PublishedBy,
			})
		}
		return nil
	})
	return out, err
}
