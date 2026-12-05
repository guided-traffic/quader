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
// discarded tags recorded (paths), those only the examination fetched (H-1842, remote-curation.md R-CUR-016): a manifest that no tag
// entry of the name other than the discarded ones reaches (through an index, a subject, an attachment tag) and that no other manifest
// of the name that stays lists, and a layer that only manifests going with it reference; neither of them downloaded by a client. It
// runs in the discard's transaction, which removes them through the item store; the storage hook drops the manifests' rows.
func (s *Store) ExaminationLeftovers(ctx context.Context, tx meta.Tx, repoID int64, name string, tags, paths []string) ([]string, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return nil, err
	}
	manifests, blobs := map[[32]byte]string{}, map[[32]byte]string{}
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
	if len(manifests) == 0 && len(blobs) == 0 {
		return nil, nil
	}
	g, err := readGraph(ctx, qs, repoID, name)
	if err != nil {
		return nil, err
	}
	// A remote's tags are its tag entries; the discarded ones reach nothing any more.
	g.Tags = map[string][32]byte{}
	entries, err := qs.OCIRemoteTagEntries(ctx, q.OCIRemoteTagEntriesParams{RepoID: repoID, Name: name})
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if d, ok := digestOf(e.Digest); ok && !slices.Contains(tags, e.Tag) {
			g.Tags[e.Tag] = d
		}
	}
	used, err := qs.OCIItemsDownloaded(ctx, q.OCIItemsDownloadedParams{RepoID: repoID, Paths: paths})
	if err != nil {
		return nil, err
	}
	downloaded := map[string]bool{}
	for _, p := range used {
		downloaded[p] = true
	}
	reach := g.reachable()
	going := map[[32]byte]bool{}
	for d, p := range manifests {
		if _, stored := g.Manifests[d]; stored && !reach[d] && !downloaded[p] {
			going[d] = true
		}
	}
	// A manifest another manifest that stays lists, stays too; to a fixed point, as a kept index keeps its children.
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

// hexDigest reads 64 lower-case hexadecimal digits as the 32 bytes they name.
func hexDigest(s string) (d [32]byte, ok bool) {
	if len(s) != 64 || strings.ToLower(s) != s {
		return d, false
	}
	_, err := hex.Decode(d[:], []byte(s))
	return d, err == nil
}
