package remotecache

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// ErrNoDocuments is DropDocuments' refusal on a replica whose format hooks are not wired: the rows the documents wrote could not go with
// them, so the update that asked for the drop is refused rather than leave them.
var ErrNoDocuments = errors.New("remotecache: the format hooks are not wired, so a remote's documents cannot be dropped")

// DropDocuments removes every metadata document of a remote repository in the caller's transaction, the transaction of an update that
// changed a setting of its format's UpstreamEvidence (repositories-and-proxy.md R-REPO-011, Q-REPO-720) or, for a format with a name server,
// the upstream address (Q-REPO-85600), and hands their paths to the format, which drops what its fill wrote of them and what it keeps
// beside them of the old value, also when no document is stored (the cleanup may have taken them and left such rows). The next request
// reads the upstream anew; until it answers, no document of the old value is served, also not stale. The cached artifacts stay. It returns
// the number of documents removed.
func DropDocuments(ctx context.Context, tx meta.Tx, docs Documents, repo items.RepoRef) (int, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return 0, errors.New("remotecache: the transaction is not one of internal/meta/postgres")
	}
	if docs == nil {
		return 0, ErrNoDocuments
	}
	gone, err := q.New(ptx).RemoteCacheDocumentsDrop(ctx, repo.ID)
	if err != nil {
		return 0, err
	}
	paths, variants := make([]string, len(gone)), make([]string, len(gone))
	for i, g := range gone {
		paths[i], variants[i] = g.Path, g.Variant
	}
	return len(gone), docs.OnDocumentsRemoved(ctx, tx, repo, paths, variants, true)
}
