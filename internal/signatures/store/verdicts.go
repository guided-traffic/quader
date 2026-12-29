package store

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures"
)

// PublicProvenance answers, of stored files of a repository (npm's provenance bundles by their canonical paths), the predicate type of each
// whose signature npm itself would verify (signatures.md R-SIG-028, Q-SIG-35), while the shipped anchor sigstore-public is switched on:
// valid, not blocked and known in the installation's scope by that anchor; or invalid by publisher_mismatch alone after the public root
// verified its bundle, and matched by no block (R-SIG-084, Q-SIG-455: what npm's clients get does not change when Quader holds a
// provenance to its package's repository). None while a restore holds the public root out of use (Q-SIG-8430). A path absent from the answer is not served to npm. It reads the stored verdicts only.
func (s *Store) PublicProvenance(ctx context.Context, repoID int64, paths []string) (map[string]string, error) {
	out := map[string]string{}
	if len(paths) == 0 || repoID == 0 {
		return out, nil
	}
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rows, err := qs.SignaturePublicProvenance(ctx, q.SignaturePublicProvenanceParams{RepoID: repoID, Paths: paths})
		if err != nil {
			return err
		}
		var blocks []q.SignatureGateBlocksRow
		read := false
		for _, r := range rows {
			if _, ok := out[r.Path]; ok {
				continue
			}
			if r.Held {
				if !read {
					if blocks, err = qs.SignatureGateBlocks(ctx); err != nil {
						return err
					}
					read = true
				}
				if heldBlocked(blocks, r) {
					continue
				}
			}
			out[r.Path] = r.PredicateType
		}
		return nil
	})
	return out, err
}

// heldBlocked reports whether a block matches the signer of a held provenance (R-SIG-020): its key IDs or its identity, as the trust step
// matches the signer of a valid one.
func heldBlocked(blocks []q.SignatureGateBlocksRow, r q.SignaturePublicProvenanceRow) bool {
	ids := make(map[string]bool, len(r.KeyIds))
	for _, id := range r.KeyIds {
		ids[id] = true
	}
	for _, b := range blocks {
		if signatures.BlockMatches(b.Kind, b.Value, b.Issuer, ids, r.Issuer, r.Identity) {
			return true
		}
	}
	return false
}

// VersionBlobs answers the blobs of the files of versions of a package in repositories, in one statement (R-SIG-034): what a page of the
// version list counts the signatures of, and, for a version a remote holds as a document (an OCI tag), the document's blob (Q-SIG-219).
func (s *Store) VersionBlobs(ctx context.Context, repoIDs []int64, name string, versions []string) ([]signatures.VersionBlob, error) {
	if len(repoIDs) == 0 || len(versions) == 0 {
		return nil, nil
	}
	asked := make(map[string]bool, len(versions))
	for _, v := range versions {
		asked[v] = true
	}
	var out []signatures.VersionBlob
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rows, err := qs.SignatureVersionBlobs(ctx, q.SignatureVersionBlobsParams{RepoIds: repoIDs, Name: name, Versions: versions})
		if err != nil {
			return err
		}
		for _, r := range rows {
			v := r.Version
			if !asked[v] {
				v = r.DisplayVersion
			}
			out = append(out, signatures.VersionBlob{Version: v, RepoID: r.RepoID, Blob: digest(r.BlobSha256), Path: r.Path, Document: r.Document})
		}
		return nil
	})
	return out, err
}
