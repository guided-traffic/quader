package ollama

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// WithheldContent answers, of the model names in a remote repository, the manifests and blobs no delivered tag holds, by name
// (remote-curation.md Q-CUR-108150): a manifest and a blob are stored by their digest, which names no tag. A tag withheld does not report is
// delivered. It is a requests.ContentReader: one statement for the tags of all the names and one for what the delivered ones hold.
func (s *Store) WithheldContent(ctx context.Context, tx meta.Tx, repoID int64, names []string, withheld func(name, tag string) bool) (map[string][]string, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return nil, err
	}
	tags, err := qs.DeliveryRequestsTagEntries(ctx, q.DeliveryRequestsTagEntriesParams{RepoID: repoID, Names: names})
	if err != nil {
		return nil, err
	}
	p := q.OllamaWithheldContentParams{RepoID: repoID, Names: names}
	for _, t := range tags {
		if !withheld(t.Name, t.Tag) {
			p.TagNames, p.Digests = append(p.TagNames, t.Name), append(p.Digests, t.Digest)
		}
	}
	rows, err := qs.OllamaWithheldContent(ctx, p)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, r := range rows {
		out[r.Name] = append(out[r.Name], r.Path)
	}
	return out, nil
}
