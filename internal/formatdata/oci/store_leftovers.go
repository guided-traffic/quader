package oci

import (
	"context"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// ExaminationLeftovers answers, of the manifests and layers of an image name in a remote repository that the examinations of the
// discarded tags recorded (paths), those only the examination fetched (Q-CUR-140, remote-curation.md R-CUR-016): a manifest that no tag
// entry of the name other than the discarded ones reaches (through an index, a subject, an attachment tag) and that no other manifest
// of the name that stays lists, and a layer that only manifests going with it reference; neither of them downloaded by a client. It
// runs in the discard's transaction, which removes them through the item store; the storage hook drops the manifests' rows.
func (s *Store) ExaminationLeftovers(ctx context.Context, tx meta.Tx, repoID int64, name string, tags, paths []string) ([]string, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return nil, err
	}
	manifests, blobs := leftoverCandidates(name, paths)
	if len(manifests) == 0 && len(blobs) == 0 {
		return nil, nil
	}
	g, err := remainingTagGraph(ctx, qs, repoID, name, tags)
	if err != nil {
		return nil, err
	}
	downloaded, err := downloadedPaths(ctx, qs, repoID, paths)
	if err != nil {
		return nil, err
	}
	going := goingManifests(g, manifests, downloaded)
	held, err := heldBlobs(ctx, qs, repoID, name, going)
	if err != nil {
		return nil, err
	}
	var out []string
	for d := range going {
		out = append(out, manifests[d])
	}
	for d, p := range blobs {
		if !held[d] && !downloaded[p] {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out, nil
}

// leftoverCandidates sorts the examination's recorded paths of the name into its manifests and its layers, each by digest; a path
// of another name or without a well-formed SHA-256 is neither.
func leftoverCandidates(name string, paths []string) (manifests, blobs map[[32]byte]string) {
	manifests, blobs = map[[32]byte]string{}, map[[32]byte]string{}
	for _, p := range paths {
		switch {
		case strings.HasPrefix(p, name+"/_manifests/sha256:"):
			if d, ok := hexDigest(strings.TrimPrefix(p, name+"/_manifests/sha256:")); ok {
				manifests[d] = p
			}
		case strings.HasPrefix(p, name+"/_blobs/sha256:"):
			if d, ok := hexDigest(strings.TrimPrefix(p, name+"/_blobs/sha256:")); ok {
				blobs[d] = p
			}
		}
	}
	return manifests, blobs
}

// remainingTagGraph reads the name's manifest graph with the remote's tag entries as its tags, the discarded ones left out: they
// reach nothing any more.
func remainingTagGraph(ctx context.Context, qs *q.Queries, repoID int64, name string, discarded []string) (nameGraph, error) {
	g, err := readGraph(ctx, qs, repoID, name)
	if err != nil {
		return g, err
	}
	g.Tags = map[string][32]byte{}
	entries, err := qs.OCIRemoteTagEntries(ctx, q.OCIRemoteTagEntriesParams{RepoID: repoID, Name: name})
	if err != nil {
		return g, err
	}
	for _, e := range entries {
		if d, ok := digestOf(e.Digest); ok && !slices.Contains(discarded, e.Tag) {
			g.Tags[e.Tag] = d
		}
	}
	return g, nil
}

// downloadedPaths is the set of the paths a client downloaded.
func downloadedPaths(ctx context.Context, qs *q.Queries, repoID int64, paths []string) (map[string]bool, error) {
	used, err := qs.OCIItemsDownloaded(ctx, q.OCIItemsDownloadedParams{RepoID: repoID, Paths: paths})
	if err != nil {
		return nil, err
	}
	downloaded := map[string]bool{}
	for _, p := range used {
		downloaded[p] = true
	}
	return downloaded, nil
}

// goingManifests is the set of the examined manifests that are stored, reached by no remaining tag and downloaded by no client,
// less those a manifest that stays lists.
func goingManifests(g nameGraph, manifests map[[32]byte]string, downloaded map[string]bool) map[[32]byte]bool {
	reach := g.reachable()
	going := map[[32]byte]bool{}
	for d, p := range manifests {
		if _, stored := g.Manifests[d]; stored && !reach[d] && !downloaded[p] {
			going[d] = true
		}
	}
	keepListed(g, going)
	return going
}

// keepListed removes from going every manifest another manifest that stays lists; to a fixed point, as a kept index keeps its
// children.
func keepListed(g nameGraph, going map[[32]byte]bool) {
	for changed := true; changed; {
		changed = false
		for from, children := range g.Lists {
			if going[from] {
				continue
			}
			for _, c := range children {
				if going[c] {
					delete(going, c)
					changed = true
				}
			}
		}
	}
}

// heldBlobs is the set of the name's layers a manifest that stays references.
func heldBlobs(ctx context.Context, qs *q.Queries, repoID int64, name string, going map[[32]byte]bool) (map[[32]byte]bool, error) {
	refs, err := qs.OCIBlobReferences(ctx, q.OCIBlobReferencesParams{RepoID: repoID, Name: name})
	if err != nil {
		return nil, err
	}
	held := map[[32]byte]bool{}
	for _, r := range refs {
		m, ok1 := digestOf(r.Manifest)
		b, ok2 := digestOf(r.Target)
		if ok1 && ok2 && !going[m] {
			held[b] = true
		}
	}
	return held, nil
}

// hexDigest reads 64 lower-case hexadecimal digits as the 32 bytes they name.
func hexDigest(s string) (d [32]byte, ok bool) {
	if len(s) != 64 || strings.ToLower(s) != s {
		return d, false
	}
	_, err := hex.Decode(d[:], []byte(s))
	return d, err == nil
}
