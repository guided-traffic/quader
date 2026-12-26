package proxy

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// HeldArtifact is a stored artifact of a remote and what its upstream stated in the answer whose body was stored.
type HeldArtifact struct {
	Path         string
	SHA256       [32]byte
	Size         int64
	ETag         string
	LastModified time.Time
	StoredAt     time.Time
}

// HeldArtifacts reads, in the transaction of a fill, the artifacts the remote repoID holds at the paths; a path it holds nothing at has
// no element. It takes no lock: an item's commit and its removal take the item before the entry, and a fill that held the entry first
// would wait for them in the other order.
func HeldArtifacts(ctx context.Context, tx meta.Tx, repoID int64, paths []string) ([]HeldArtifact, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := qs.ProxyHeldArtifacts(ctx, q.ProxyHeldArtifactsParams{RepoID: repoID, Paths: paths})
	if err != nil {
		return nil, err
	}
	out := make([]HeldArtifact, len(rows))
	for i, r := range rows {
		out[i] = HeldArtifact{Path: r.Path, Size: r.Size, ETag: r.UpstreamEtag, LastModified: micro(r.LastModifiedUs), StoredAt: micro(r.FetchedUs)}
		copy(out[i].SHA256[:], r.BlobSha256)
	}
	return out, nil
}
