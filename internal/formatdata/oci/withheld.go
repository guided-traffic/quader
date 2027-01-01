package oci

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// WithheldContent answers, of the image names in a remote repository, the manifests, blobs and attachment tags no delivered tag holds, by
// name (remote-curation.md Q-CUR-108150): a manifest and a blob are stored by their digest, which names no tag. A tag withheld does not
// report is delivered. An attachment tag is no version and follows its subject (R-OCI-038, Q-CUR-160). It is a requests.ContentReader: one
// statement for the tags of all the names and one for what the delivered ones hold.
func (s *Store) WithheldContent(ctx context.Context, tx meta.Tx, repoID int64, names []string, withheld func(name, tag string) bool) (map[string][]string, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return nil, err
	}
	tags, err := qs.DeliveryRequestsTagEntries(ctx, q.DeliveryRequestsTagEntriesParams{RepoID: repoID, Names: names})
	if err != nil {
		return nil, err
	}
	p := q.OCIWithheldContentParams{RepoID: repoID, Names: names}
	for _, t := range tags {
		if attachmentTag.MatchString(t.Tag) {
			continue
		}
		p.TagNames, p.Digests, p.Withheld = append(p.TagNames, t.Name), append(p.Digests, t.Digest), append(p.Withheld, withheld(t.Name, t.Tag))
	}
	rows, err := qs.OCIWithheldContent(ctx, p)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, r := range rows {
		out[r.Name] = append(out[r.Name], r.Path)
	}
	return out, nil
}
