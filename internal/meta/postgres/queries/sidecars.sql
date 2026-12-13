-- The checksum files beside a stored file (storage.md R-STOR-010; internal/items/sidecars.go). A checksum file is no item: one
-- uploaded after its file is checked against the digests of the file's blob and recorded as the file's declared digest, one
-- uploaded before it waits in pending_sidecars (00217) for the commit of the file. ttl_seconds is storage.sidecars.pending_ttl.

-- name: LockSidecarFile :many
-- The live item at the file's path, locked so that an overwrite of the file waits until the declaration is recorded, with the
-- four digests of its blob; no row when nothing lives there, a folder with NULL digests.
SELECT i.id, i.kind, b.sha256, b.sha512, b.sha1, b.md5
  FROM items i LEFT JOIN blobs b ON b.sha256 = i.blob_sha256
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.path = sqlc.arg(path)::text AND i.trashed_at IS NULL
   FOR UPDATE OF i;

-- name: SetDeclaredDigest :execrows
-- Records a checked checksum file as the file's declared digest of its algorithm. updated_at moves: the item's description changed.
UPDATE items
   SET declared_sha256 = CASE WHEN sqlc.arg(algorithm)::text = 'sha256' THEN sqlc.arg(digest)::bytea ELSE declared_sha256 END,
       declared_sha512 = CASE WHEN sqlc.arg(algorithm)::text = 'sha512' THEN sqlc.arg(digest)::bytea ELSE declared_sha512 END,
       declared_sha1   = CASE WHEN sqlc.arg(algorithm)::text = 'sha1'   THEN sqlc.arg(digest)::bytea ELSE declared_sha1 END,
       declared_md5    = CASE WHEN sqlc.arg(algorithm)::text = 'md5'    THEN sqlc.arg(digest)::bytea ELSE declared_md5 END,
       updated_at = now()
 WHERE id = sqlc.arg(id)::bigint AND trashed_at IS NULL;

-- name: PendingSidecarsOf :one
-- The live declarations one uploader holds in a repository, the bound sidecar.MaxPending counts, and when the oldest was made.
SELECT count(*)::bigint AS held, COALESCE(min(created_at), now())::timestamptz AS oldest
  FROM pending_sidecars
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND uploader = sqlc.arg(uploader)::text
   AND created_at > now() - make_interval(secs => sqlc.arg(ttl_seconds)::double precision);

-- name: UpsertPendingSidecar :exec
-- A checksum file uploaded before its file; the same file's checksum of the same algorithm uploaded again replaces it.
INSERT INTO pending_sidecars (repo_id, path, uploader, algorithm, digest)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(path)::text, sqlc.arg(uploader)::text, sqlc.arg(algorithm)::text, sqlc.arg(digest)::bytea)
ON CONFLICT (repo_id, path, uploader, algorithm) DO UPDATE SET digest = EXCLUDED.digest, created_at = now();

-- name: TakePendingSidecars :many
-- In the commit transaction of a file: the uploader's declarations of the path are taken, and those still live are checked.
-- An expired one goes with them and is not checked.
DELETE FROM pending_sidecars
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text AND uploader = sqlc.arg(uploader)::text
RETURNING algorithm, digest,
          (created_at > now() - make_interval(secs => sqlc.arg(ttl_seconds)::double precision))::boolean AS live;

-- name: DeleteExpiredPendingSidecars :execrows
-- The task sidecar-sweep: at most batch_size expired declarations per statement, so a run holds no long lock.
DELETE FROM pending_sidecars p
 USING (SELECT repo_id, path, uploader, algorithm FROM pending_sidecars
         WHERE created_at <= now() - make_interval(secs => sqlc.arg(ttl_seconds)::double precision)
         LIMIT sqlc.arg(batch_size)::integer) AS e
 WHERE p.repo_id = e.repo_id AND p.path = e.path AND p.uploader = e.uploader AND p.algorithm = e.algorithm;
