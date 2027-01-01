package terraform

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
)

// KeysStored implements the remote part of the port through the signature store the composition root wired; a replica without it does
// nothing.
func (s *Store) KeysStored(ctx context.Context, tx meta.Tx, repoID int64, folder string) error {
	if s.o.Rechecks == nil {
		return nil
	}
	_, err := s.o.Rechecks.RecheckStoredKeys(ctx, tx, repoID, folder)
	return err
}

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

// StoredDocument implements the remote part of the port (Q-TF-89): the document a remote stores at path, read whole from the blob store
// and verified against its digest; none when it is not stored or larger than limit.
func (s *Store) StoredDocument(ctx context.Context, repoID int64, path string, limit int64) ([]byte, bool, error) {
	if s.o.Blobs == nil {
		return nil, false, errNotBuilt("the read of a remote's stored document without the blob store")
	}
	var r q.TerraformRemoteDocumentRow
	err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		r, err = qs.TerraformRemoteDocument(ctx, q.TerraformRemoteDocumentParams{RepoID: repoID, Path: path})
		return err
	})
	switch {
	case postgres.IsNoRows(err):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case r.Size > limit || len(r.BlobSha256) != 32:
		return nil, false, nil
	}
	var sum [32]byte
	copy(sum[:], r.BlobSha256)
	rc, err := s.o.Blobs.Open(ctx, sum, r.Size)
	if err != nil {
		return nil, false, lostContent(ctx, err)
	}
	defer func() { _ = rc.Close() }()
	doc, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, false, lostContent(ctx, err)
	}
	return doc, int64(len(doc)) <= limit, nil
}

// lostContent names the error of a read whose stored object is gone or damaged as the item store does ([errs.ContentLost]), so that a
// caller can tell it from an object store that does not answer; any other error stays as it is.
func lostContent(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, object.ErrNotFound):
		return errs.ContentMissing(observability.RequestID(ctx), err)
	case errors.Is(err, blob.ErrCorrupt):
		return errs.BlobUnreadable(observability.RequestID(ctx), err)
	}
	return err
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

// ModuleSubdirectory implements the remote part of the port (Q-TF-99): the property the fill of a remote's module archive recorded on its
// item; found is false when it carries none or, which no fill writes, more than one value.
func (s *Store) ModuleSubdirectory(ctx context.Context, itemID int64) (string, bool, error) {
	var vs []string
	err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		vs, err = qs.TerraformItemProperty(ctx, q.TerraformItemPropertyParams{ItemID: itemID, Key: rows.PropertySubdirectory})
		return err
	})
	if err != nil || len(vs) != 1 {
		return "", false, err
	}
	return vs[0], true, nil
}
