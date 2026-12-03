package ansible

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// DescribeCached is the work of the job ansible-remote-describe (R-ANS-060, Q-ANS-152): it reads the collection document through the
// remote's engine, the stored copy while it is fresh, and records the upstream's flag of the collection, set or cleared. `ansible-galaxy
// collection install --no-cache` skips that document, so without it a collection that only such installs cached would show no
// deprecation until a client or a mirror pass read the document through the remote. A repository that holds no version of the
// collection, or an upstream that has no document of it, records nothing.
func DescribeCached(ctx context.Context, up discover.Upstream, st Store, repoID int64, name string) error {
	ns, n, ok := collection.SplitName(name)
	if !ok {
		return nil
	}
	if _, held, err := st.Versions(ctx, repoID, name, 1, 0); err != nil || held == 0 {
		return err
	}
	doc, found, err := up.Document(ctx, CollectionDocumentPath(ns, n), documentVariant)
	if err != nil || !found {
		return err
	}
	deprecated, err := remoteAdapter{}.checkCollection(doc, target{kind: kindCollection, ns: ns, name: n})
	if err != nil {
		return err
	}
	return st.SetUpstreamDeprecated(ctx, nil, repoID, name, deprecated)
}
