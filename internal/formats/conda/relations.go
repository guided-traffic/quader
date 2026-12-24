package conda

import (
	"context"
	"io"
	"sync"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// An upstream's channel relations (CEP 42) name other channels by a path from the upstream's address, which on Quader's address leads to
// whatever repository has that key. A remote serves its classic index without them (Q-CONDA-83, Q-CONDA-84); a shard index loses them in
// rewriteIndex, and every index Quader writes has an info of its own.

// maxRelations bounds the documents a relationsCache knows: a remote has one classic index per subdir it was asked for.
const maxRelations = 4096

// relationsCache keeps where a classic index names other channels, by the stored document's digest, so that a replica looks once per
// document. A changed document is a new key, so nothing is ever stale; a full cache starts again.
type relationsCache struct {
	mu sync.Mutex
	m  map[[32]byte]repodata.Span
}

func (c *relationsCache) get(digest [32]byte) (repodata.Span, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.m[digest]
	return s, ok
}

func (c *relationsCache) put(digest [32]byte, s repodata.Span) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil || len(c.m) >= maxRelations {
		c.m = map[[32]byte]repodata.Span{}
	}
	c.m[digest] = s
}

// relationsOf is the part of the stored classic index doc that names other channels, the zero Span for none. The first request of a
// document on a replica reads it up to its info: the head where the info comes first, the whole document where it stands behind the records.
func (f *Format) relationsOf(ctx context.Context, doc *formats.RemoteDocument, zst bool) (repodata.Span, error) {
	if s, ok := f.relations.get(doc.Digest); ok {
		return s, nil
	}
	rc, err := openDoc(ctx, doc, zst)
	if err != nil {
		return repodata.Span{}, err
	}
	defer rc.Close()
	s, err := repodata.FindRelations(untrusted.WithContext(ctx, rc), untrusted.DefaultLimits())
	switch {
	case untrusted.IsRefused(err) || untrusted.IsTooLarge(err):
		return repodata.Span{}, invalidUpstream("classic index", err)
	case err != nil: // the read of the store, or the request's end
		return repodata.Span{}, err
	}
	f.relations.put(doc.Digest, s)
	return s, nil
}

// writeCut writes the classic index src without cut, compressed when zst.
func writeCut(w io.Writer, src io.Reader, cut repodata.Span, zst bool) error {
	if !zst {
		return repodata.CopyWithout(w, src, cut)
	}
	zw, err := repodata.NewCompressor(w)
	if err != nil {
		return err
	}
	if err := repodata.CopyWithout(zw, src, cut); err != nil {
		return err
	}
	return zw.Close()
}
