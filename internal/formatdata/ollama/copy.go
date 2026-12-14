package ollama

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TagTargets implements the port (formats/ollama.md Q-OLL-61): the manifest each held tag path names, a local tag item's content or a
// remote's stored tag document.
func (s *Store) TagTargets(ctx context.Context, tx meta.Tx, repoID int64, paths []string) (map[string][32]byte, error) {
	out := make(map[string][32]byte, len(paths))
	if len(paths) == 0 {
		return out, nil
	}
	err := s.read(ctx, tx, func(qs *q.Queries) error {
		list, err := qs.OllamaTagTargets(ctx, q.OllamaTagTargetsParams{RepoID: repoID, Paths: paths})
		for _, r := range list {
			if len(r.Digest) == 32 {
				out[r.Path] = [32]byte(r.Digest)
			}
		}
		return err
	})
	return out, err
}

// CopyManifests implements the port (Q-OLL-61): the rows of the given manifests of the source, and their references, under the target
// in tx; a digest the source records no row of is skipped.
func (s *Store) CopyManifests(ctx context.Context, tx meta.Tx, in rows.ManifestCopy) error {
	if len(in.Digests) == 0 {
		return nil
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	digests := make([][]byte, len(in.Digests))
	for i := range in.Digests {
		digests[i] = in.Digests[i][:]
	}
	if _, err := qs.OllamaCopyManifests(ctx, q.OllamaCopyManifestsParams{
		ToRepoID: in.ToRepoID, ToName: in.ToName, FromRepoID: in.FromRepoID, FromName: in.FromName, Digests: digests,
	}); err != nil {
		return err
	}
	_, err = qs.OllamaCopyReferences(ctx, q.OllamaCopyReferencesParams{
		ToRepoID: in.ToRepoID, ToName: in.ToName, FromRepoID: in.FromRepoID, FromName: in.FromName, Digests: digests,
	})
	return err
}
