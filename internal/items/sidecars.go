package items

import (
	"bytes"
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// SidecarSpec is the upload of a checksum file beside a file (storage.md R-STOR-010), which is no item: the declaration is
// checked against the digests of the file's blob and recorded as the file's declared digest, or, while no file lives at the path,
// kept as a pending declaration for the file's commit.
type SidecarSpec struct {
	Repo repository.Repository
	// File is the canonical path of the file the checksum is of.
	File      string
	Algorithm sidecar.Algorithm
	Digest    []byte
	// Uploader is the caller's uploader key ([UploaderOf]): a pending declaration constrains only the same uploader's upload of
	// the file (Q-STOR-641), and sidecar.MaxPending bounds what one uploader leaves per repository.
	Uploader string
	// TTL is storage.sidecars.pending_ttl: a pending declaration older than it is no longer counted or checked.
	TTL time.Duration
	// Extra runs in the transaction of the declaration: the generic layer records the allowed write with it (R-AUTHZ-029).
	Extra func(ctx context.Context, tx meta.Tx) error
}

// SidecarResult is what [Store.DeclareSidecar] did: Pending when no file lived at the path, else the file with its new declared
// digest.
type SidecarResult struct {
	Pending bool
	Item    Item
}

// DeclareSidecar records the upload of a checksum file (R-STOR-010). The file at spec.File is locked, so an overwrite of it waits
// for the declaration: a digest that differs from its blob's is 409 checksum_mismatch and nothing is recorded; an equal one becomes
// the file's declared digest of the algorithm. Without a file at the path the declaration waits in pending_sidecars for the file's
// commit ([Store.ApplyPendingSidecars]), at most sidecar.MaxPending per uploader and repository (429 pending_checksums_limit). A
// folder at the path is a path conflict.
func (s *Store) DeclareSidecar(ctx context.Context, spec SidecarSpec) (SidecarResult, error) {
	repo := RepoOf(spec.Repo)
	var res SidecarResult
	err := s.run.InTx(ctx, func(tx meta.Tx) error {
		res = SidecarResult{}
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err := qs.LockSidecarFile(ctx, q.LockSidecarFileParams{RepoID: repo.ID, Path: spec.File})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			res.Pending = true
			return s.pend(ctx, qs, repo.ID, spec, tx)
		}
		row := rows[0]
		if row.Kind != KindFile {
			return PathConflict("the checksum file's file is a folder")
		}
		computed := sidecar.Digests{SHA256: row.Sha256, SHA512: row.Sha512, SHA1: row.Sha1, MD5: row.Md5}.Of(spec.Algorithm)
		if !bytes.Equal(computed, spec.Digest) {
			return sidecar.Mismatch(spec.Algorithm, spec.File, spec.Digest, computed, false)
		}
		if _, err := qs.SetDeclaredDigest(ctx, q.SetDeclaredDigestParams{Algorithm: string(spec.Algorithm), Digest: spec.Digest, ID: row.ID}); err != nil {
			return err
		}
		if spec.Extra != nil {
			if err := spec.Extra(ctx, tx); err != nil {
				return err
			}
		}
		res.Item, _, err = liveItem(ctx, qs, repo, spec.File)
		return err
	})
	return res, err
}

// pend keeps a checksum file uploaded before its file, under the uploader's bound.
func (s *Store) pend(ctx context.Context, qs *q.Queries, repoID int64, spec SidecarSpec, tx meta.Tx) error {
	ttl := spec.TTL.Seconds()
	held, err := qs.PendingSidecarsOf(ctx, q.PendingSidecarsOfParams{RepoID: repoID, Uploader: spec.Uploader, TtlSeconds: ttl})
	if err != nil {
		return err
	}
	if held.Held >= sidecar.MaxPending {
		retry := time.Until(held.Oldest.Time.Add(spec.TTL))
		return sidecar.PendingLimit(spec.File, max(retry, time.Second))
	}
	if err := qs.UpsertPendingSidecar(ctx, q.UpsertPendingSidecarParams{
		RepoID: repoID, Path: spec.File, Uploader: spec.Uploader, Algorithm: string(spec.Algorithm), Digest: spec.Digest,
	}); err != nil {
		return err
	}
	if spec.Extra != nil {
		return spec.Extra(ctx, tx)
	}
	return nil
}

// ApplyPendingSidecars runs in the commit transaction of a file (CommitSpec.Extra), whichever replica takes it (INV-18): the
// checksum files the uploader sent for the path before the file are taken, and a live one that differs from the digest of the
// committed body refuses the whole commit with 409 checksum_mismatch (R-STOR-010). An equal one becomes the file's declared digest.
func (s *Store) ApplyPendingSidecars(ctx context.Context, tx meta.Tx, it Ref, uploader string, ttl time.Duration, sp *Spooled) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	rows, err := qs.TakePendingSidecars(ctx, q.TakePendingSidecarsParams{RepoID: it.Repo.ID, Path: it.Path, Uploader: uploader, TtlSeconds: ttl.Seconds()})
	if err != nil {
		return err
	}
	computed := sidecar.Digests{SHA256: sp.SHA256[:], SHA512: sp.SHA512[:], SHA1: sp.SHA1[:], MD5: sp.MD5[:]}
	for _, r := range rows {
		if !r.Live {
			continue
		}
		alg := sidecar.Algorithm(r.Algorithm)
		if want := computed.Of(alg); !bytes.Equal(want, r.Digest) {
			return sidecar.Mismatch(alg, it.Path, r.Digest, want, true)
		}
		if _, err := qs.SetDeclaredDigest(ctx, q.SetDeclaredDigestParams{Algorithm: r.Algorithm, Digest: r.Digest, ID: it.ID}); err != nil {
			return err
		}
	}
	return nil
}

// SidecarSweepTask is the task and job kind that removes the checksum files that waited longer than storage.sidecars.pending_ttl for
// their file (R-STOR-010), and SidecarSweepSchedule its default schedule, which maintenance.tasks.sidecar-sweep overrides.
const (
	SidecarSweepTask     = "sidecar-sweep"
	SidecarSweepSchedule = "*/10 * * * *"
)

// sweepBatch is how many expired declarations one statement of the sweep removes.
const sweepBatch = 10_000

// SweepPendingSidecars removes the checksum files that waited longer than ttl for their file, in batches; the task sidecar-sweep
// runs it. It returns how many it removed.
func (s *Store) SweepPendingSidecars(ctx context.Context, ttl time.Duration) (int64, error) {
	var total int64
	for {
		var n int64
		err := s.run.InTx(ctx, func(tx meta.Tx) error {
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			n, err = qs.DeleteExpiredPendingSidecars(ctx, q.DeleteExpiredPendingSidecarsParams{TtlSeconds: ttl.Seconds(), BatchSize: sweepBatch})
			return err
		})
		if err != nil {
			return total, err
		}
		total += n
		if n < sweepBatch {
			return total, nil
		}
	}
}
