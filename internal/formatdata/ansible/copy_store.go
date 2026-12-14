package ansible

import (
	"context"
	"strconv"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// CopySignatures implements ansible.CopyStore: the posted signatures of a copied version, in the copy's transaction, after the version
// row they belong to (R-ANS-012). Their attachments in the signature store go with the archive's item, which the platform copies.
func (s localStore) CopySignatures(ctx context.Context, tx meta.Tx, fromRepo, toRepo int64, name, version string) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	_, err = qs.AnsibleCopyVersionSignatures(ctx, q.AnsibleCopyVersionSignaturesParams{ToRepo: toRepo, FromRepo: fromRepo, Name: name, Version: version})
	return err
}

// QueueReindex implements ansible.CopyStore: the repository's reindex in tx, which generates the documentation of a copied version whose
// source holds none generated from the archive (Q-ANS-157). It coalesces on the key of R-REPO-016 with every other reindex.
func (s localStore) QueueReindex(ctx context.Context, tx meta.Tx, repoID int64, by string) error {
	if s.o.Jobs == nil {
		return errNotBuilt("the reindex queue")
	}
	_, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: ReindexJobKind, DedupKey: ReindexDedupKey(repoID), TargetKind: "repository", TargetKey: strconv.FormatInt(repoID, 10), CreatedBy: by,
	})
	return err
}
