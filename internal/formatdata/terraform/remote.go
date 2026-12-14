package terraform

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// RecordVerified implements the remote part of the port (R-TF-016): the row of a remote's version whose check passed, written in a
// transaction of its own so that the files fetched after it find it.
func (s *Store) RecordVerified(ctx context.Context, v rows.Version) error {
	protocols := v.Protocols
	if protocols == nil {
		protocols = []string{}
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		return qs.TerraformRecordVerified(ctx, q.TerraformRecordVerifiedParams{
			RepoID: v.RepoID, Name: v.Name, Version: v.Version, Kind: v.Kind, SortKey: v.SortKey, PublishedBy: v.PublishedBy,
			PublishedAt: v.PublishedAt, Protocols: protocols, SignedBy: v.SignedBy,
		})
	})
}

// PutRemoteFile implements the remote part of the port: the row of a stored file beside its version's row; found is false when the
// version has none.
func (s *Store) PutRemoteFile(ctx context.Context, tx meta.Tx, repoID int64, name, ver string, f rows.File) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.TerraformPutRemoteFile(ctx, q.TerraformPutRemoteFileParams{
		RepoID: repoID, Name: name, Version: ver, File: f.Name, ItemID: f.ItemID, Sha256: f.SHA256[:], Size: f.Size, H1: f.H1,
	})
	return n > 0, err
}

// Held implements the remote part of the port: the versions of a package with a live file, newest first, each with its live files.
func (s *Store) Held(ctx context.Context, repoID int64, name string) ([]rows.Version, error) {
	var list []q.TerraformHeldRow
	if err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.TerraformHeld(ctx, q.TerraformHeldParams{RepoID: repoID, Name: name})
		return err
	}); err != nil {
		return nil, err
	}
	var out []rows.Version
	for _, r := range list {
		if n := len(out); n == 0 || out[n-1].Version != r.Version {
			out = append(out, rows.Version{
				RepoID: repoID, Name: name, Version: r.Version, Kind: r.Kind, SortKey: r.SortKey, PublishedBy: r.PublishedBy,
				PublishedAt: r.PublishedAt, Protocols: providerProtocols(r.Kind, r.Protocols), SignedBy: r.SignedBy,
			})
		}
		f := rows.File{Name: r.File, ItemID: r.ItemID, Size: r.Size, H1: r.H1}
		copy(f.SHA256[:], r.Sha256)
		last := &out[len(out)-1]
		last.Files = append(last.Files, f)
	}
	return out, nil
}

// RemoteSums implements the remote part of the port (signatures.md R-SIG-030): the blob of the SHA256SUMS a remote stores at sumsPath for
// a provider version it checked, and the key that verified the version; found is false for a version without a row or a SHA256SUMS that
// is no longer stored.
func (s *Store) RemoteSums(ctx context.Context, repoID int64, name, ver, sumsPath string) (rows.RemoteSums, bool, error) {
	var r q.TerraformRemoteSumsRow
	err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		r, err = qs.TerraformRemoteSums(ctx, q.TerraformRemoteSumsParams{RepoID: repoID, Name: name, Version: ver, SumsPath: sumsPath})
		return err
	})
	switch {
	case postgres.IsNoRows(err):
		return rows.RemoteSums{}, false, nil
	case err != nil:
		return rows.RemoteSums{}, false, err
	}
	out := rows.RemoteSums{SignedBy: r.SignedBy}
	copy(out.SHA256[:], r.BlobSha256)
	return out, true, nil
}

// EraseFunc empties one remote repository's cached items through the storage delete path (R-STOR-018, the trash can bypassed). It is
// idempotent.
type EraseFunc func(ctx context.Context, repoID int64, name qname.Repo, format string) error

// PurgeRemoteCaches empties the cache of every Terraform remote repository after a restore from a backup that left the remote caches out
// (R-BAK-008): per repository the cached items through erase, then its cache entries (the stored documents among them) and the rows of
// tf_versions and tf_files that recorded the checked versions, so that the first request for a version checks it as on an empty remote.
// Local repositories are not touched. A resumed restore runs it again; every step finds what is left.
func PurgeRemoteCaches(ctx context.Context, db meta.Runner, erase EraseFunc) error {
	type remote struct {
		id   int64
		name qname.Repo
	}
	var repos []remote
	err := db.InTx(ctx, func(tx meta.Tx) error {
		repos = repos[:0]
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		rs, err := qs.BackupRemoteRepositories(ctx, "terraform")
		if err != nil {
			return err
		}
		for _, r := range rs {
			repos = append(repos, remote{id: r.ID, name: qname.Repo{Project: r.ProjectKey, Key: r.Key}})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("terraform remote caches: list the repositories: %w", err)
	}
	for _, r := range repos {
		if err := erase(ctx, r.id, r.name, "terraform"); err != nil {
			return fmt.Errorf("terraform remote caches: empty %s/%s: %w", r.name.Project, r.name.Key, err)
		}
		err := db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			if _, err := qs.BackupDeleteCacheEntries(ctx, r.id); err != nil {
				return err
			}
			_, err = qs.TerraformPurgeRemote(ctx, r.id)
			return err
		})
		if err != nil {
			return fmt.Errorf("terraform remote caches: forget the versions of %s/%s: %w", r.name.Project, r.name.Key, err)
		}
	}
	return nil
}
