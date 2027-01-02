package ollama

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// maxManifestTagsRead bounds the tags of one manifest that are read and ordered.
const maxManifestTagsRead = 1000

// ManifestTags implements the port: the tags that name each manifest, in one statement (R-UI-283).
func (s *Store) ManifestTags(ctx context.Context, of []rows.ManifestName, skip, perManifest, limit int) ([]rows.ManifestTag, error) {
	if len(of) == 0 || skip < 0 || perManifest <= 0 || limit <= 0 {
		return nil, nil
	}
	p := q.OllamaManifestTagsParams{MaxRead: maxManifestTagsRead, Skip: int64(skip), MaxTags: int64(perManifest), MaxRows: int32(min(limit, 1<<20))} //nolint:gosec // bounded above
	for i := range of {
		p.Repos, p.Names, p.Digests = append(p.Repos, of[i].Repo), append(p.Names, of[i].Name), append(p.Digests, of[i].Digest[:])
	}
	var out []rows.ManifestTag
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.OllamaManifestTags(ctx, p)
		out = make([]rows.ManifestTag, 0, len(rs))
		for _, r := range rs {
			if len(r.Digest) == 32 {
				out = append(out, rows.ManifestTag{ManifestName: rows.ManifestName{Repo: r.Repo, Name: r.Name, Digest: [32]byte(r.Digest)}, Tag: r.Tag})
			}
		}
		return err
	})
	return out, err
}
