package oci

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// ExposureGraph reads the manifest graph of an image name for the exposure of an endpoint (formats/oci.md R-OCI-057): the recorded
// manifests with their subjects, the references they name, and the tags (a local repository's tag items, a remote's stored tag
// documents). Each of the reads stops at limit rows, and Cut says one did (H-3341): the format then decides over the part it read, which
// exposes less, never more. The walk over the graph is the format's; the rows are the ones the retention reads (untagged.go).
func (s *Store) ExposureGraph(ctx context.Context, repoID int64, name string, remote bool, limit int) (rows.Graph, error) {
	var g rows.Graph
	if limit <= 0 {
		return g, nil
	}
	limit = min(limit, 1<<30)
	maxRows := int32(limit + 1) //nolint:gosec // bounded above; one row more tells a cut list from a full one
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		ms, err := qs.OCIExposureManifests(ctx, q.OCIExposureManifestsParams{RepoID: repoID, Name: name, MaxRows: maxRows})
		if err != nil {
			return err
		}
		ms, g.Cut = cut(ms, limit, g.Cut)
		g.Manifests = make([]rows.GraphManifest, 0, len(ms))
		for _, m := range ms {
			d, ok := digestOf(m.Digest)
			if !ok {
				continue
			}
			gm := rows.GraphManifest{Digest: d, Receipt: m.Receipt}
			if sub, ok := digestOf(m.Subject); ok {
				gm.Subject = &sub
			}
			g.Manifests = append(g.Manifests, gm)
		}
		refs, err := qs.OCIExposureReferences(ctx, q.OCIExposureReferencesParams{RepoID: repoID, Name: name, MaxRows: maxRows})
		if err != nil {
			return err
		}
		refs, g.Cut = cut(refs, limit, g.Cut)
		g.Edges = make([]rows.GraphEdge, 0, len(refs))
		for _, r := range refs {
			from, ok1 := digestOf(r.Manifest)
			to, ok2 := digestOf(r.Target)
			if ok1 && ok2 {
				g.Edges = append(g.Edges, rows.GraphEdge{From: from, To: to, Kind: r.Kind})
			}
		}
		return s.exposureTags(ctx, qs, &g, repoID, name, remote, maxRows, limit)
	})
	return g, err
}

// exposureTags reads the tags of the graph: a remote's stored tag documents, a local repository's tag items.
func (s *Store) exposureTags(ctx context.Context, qs *q.Queries, g *rows.Graph, repoID int64, name string, remote bool, maxRows int32, limit int) error {
	add := func(tag string, digest []byte) {
		if d, ok := digestOf(digest); ok {
			g.Tags = append(g.Tags, rows.GraphTag{Tag: tag, Digest: d})
		}
	}
	if remote {
		ts, err := qs.OCIExposureRemoteTags(ctx, q.OCIExposureRemoteTagsParams{RepoID: repoID, Name: name, MaxRows: maxRows})
		if err != nil {
			return err
		}
		ts, g.Cut = cut(ts, limit, g.Cut)
		for _, t := range ts {
			add(t.Tag, t.Digest)
		}
		return nil
	}
	ts, err := qs.OCIExposureLocalTags(ctx, q.OCIExposureLocalTagsParams{RepoID: repoID, Name: name, MaxRows: maxRows})
	if err != nil {
		return err
	}
	ts, g.Cut = cut(ts, limit, g.Cut)
	for _, t := range ts {
		add(t.Tag, t.Digest)
	}
	return nil
}

// cut keeps the first limit rows of a read that asked for one more, and says whether it dropped one.
func cut[T any](rs []T, limit int, was bool) ([]T, bool) {
	if len(rs) > limit {
		return rs[:limit], true
	}
	return rs, was
}
