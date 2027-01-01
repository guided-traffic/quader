package rpm

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The statements of the virtual class (internal/meta/postgres/queries/rpm_virtual.sql, migration 00306): which virtual repositories a
// change reaches, and which are due for the periodic refresh (R-RPM-021).

// VirtualsOfMember lists the virtual rpm repositories that contain a repository, directly or through nested virtual repositories.
func (s *Store) VirtualsOfMember(ctx context.Context, memberID int64) ([]int64, error) {
	var ids []int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		ids, err = qs.RpmVirtualsOfMember(ctx, memberID)
		return err
	})
	return ids, err
}

// EnqueueBuild enqueues the build of a repository's metadata in tx, without delay: a virtual repository's build after a change of its
// configuration or of a member (R-RPM-021).
func (s *Store) EnqueueBuild(ctx context.Context, tx meta.Tx, repoID int64) error {
	return indexjob.Enqueue(ctx, tx, s.o.Jobs, IndexJobKind, repoID, 0)
}

// EnqueueVirtualBuilds enqueues in tx the build of every virtual repository that lists a repository whose claims or delivery rules changed,
// of every virtual rpm repository for a global claim (R-REPO-023): a claim decides which member a name comes from, a rule which packages a
// remote member gives (R-RPM-019).
func (s *Store) EnqueueVirtualBuilds(ctx context.Context, tx meta.Tx, repoID int64, global bool) error {
	return s.runTx(ctx, tx, func(tx meta.Tx, qs *q.Queries) error {
		if !global {
			return s.enqueueVirtualsOf(ctx, tx, qs, repoID)
		}
		ids, err := qs.RpmVirtualRepositories(ctx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := s.EnqueueBuild(ctx, tx, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// enqueueVirtualsOf enqueues in tx the build of the virtual repositories that contain a repository: a local member's new generation and
// a remote member's changed repomd.xml are inputs of their merge (R-RPM-021).
func (s *Store) enqueueVirtualsOf(ctx context.Context, tx meta.Tx, qs *q.Queries, repoID int64) error {
	if s.o.Jobs == nil {
		return nil
	}
	ids, err := qs.RpmVirtualsOfMember(ctx, repoID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.EnqueueBuild(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

// EnqueueVirtualsDue is the periodic task rpm-index-refresh (R-RPM-021): it enqueues the build of every virtual rpm repository whose last
// build or check of a root is older than interval, so that a remote member's change reaches it without a client request. The build reads
// each remote member's repomd.xml through the remote's period and publishes only what changed.
func (s *Store) EnqueueVirtualsDue(ctx context.Context, interval time.Duration) error {
	return s.runTx(ctx, nil, func(tx meta.Tx, qs *q.Queries) error {
		ids, err := qs.RpmVirtualsDue(ctx, interval.Seconds())
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := s.EnqueueBuild(ctx, tx, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// claimsFingerprint is a digest of the claim revisions of the rpm repositories, an input of a virtual repository's build.
func (s *Store) claimsFingerprint(ctx context.Context) (string, error) {
	var fp string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		fp, err = qs.RpmClaimsFingerprint(ctx)
		return err
	})
	return fp, err
}

// publishedRoots are the roots with a published generation of the local repositories named, by repository.
func (s *Store) publishedRoots(ctx context.Context, ids []int64) (map[int64][]string, error) {
	out := map[int64][]string{}
	if len(ids) == 0 {
		return out, nil
	}
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.RpmPublishedRoots(ctx, ids)
		for _, r := range rs {
			out[r.RepoID] = append(out[r.RepoID], r.Root)
		}
		return err
	})
	return out, err
}

// ensureRoots creates the rows of a virtual repository's roots, a root served again no longer retired.
func (s *Store) ensureRoots(ctx context.Context, repoID int64, roots []string) error {
	return s.run(ctx, nil, func(qs *q.Queries) error {
		return qs.RpmEnsureRoots(ctx, q.RpmEnsureRootsParams{RepoID: repoID, Roots: orEmpty(roots)})
	})
}

// markRoot raises a virtual repository's root's change_seq when its inputs changed and returns it.
func (s *Store) markRoot(ctx context.Context, repoID int64, root string) (int64, error) {
	var seq int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		seq, err = qs.RpmMarkRoot(ctx, q.RpmMarkRootParams{RepoID: repoID, Root: root})
		return err
	})
	return seq, err
}

// recordInputs records what a virtual repository's build of a root merged, in tx or in a transaction of its own.
func (s *Store) recordInputs(ctx context.Context, tx meta.Tx, repoID int64, root, inputs string) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.RpmRecordInputs(ctx, q.RpmRecordInputsParams{Inputs: inputs, RepoID: repoID, Root: root})
	})
}

// recordCheck records that a build looked at a virtual repository's root and left its state.
func (s *Store) recordCheck(ctx context.Context, repoID int64, root string) error {
	return s.run(ctx, nil, func(qs *q.Queries) error {
		return qs.RpmRecordCheck(ctx, q.RpmRecordCheckParams{RepoID: repoID, Root: root})
	})
}

// memberGenerations are, per virtual repository and root, the digest of the generations its local members publish (RpmMemberGenerations);
// virtual 0 asks for every virtual repository. A root no local member publishes has none.
func memberGenerations(ctx context.Context, qs *q.Queries, virtual int64) (map[int64]map[string]string, error) {
	rs, err := qs.RpmMemberGenerations(ctx, virtual)
	if err != nil {
		return nil, err
	}
	out := map[int64]map[string]string{}
	for _, r := range rs {
		if out[r.VirtualID] == nil {
			out[r.VirtualID] = map[string]string{}
		}
		out[r.VirtualID][r.Root] = r.Members
	}
	return out, nil
}
