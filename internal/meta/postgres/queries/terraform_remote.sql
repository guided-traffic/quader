-- name: TerraformRecordVerified :exec
-- The row of a remote's version whose check passed (R-TF-016): its kind, the protocols of a provider and the key whose signature
-- verified its SHA256SUMS, NULL for an upstream that returned no keys and for a module. A row that exists takes the key of this check
-- (Q-TF-14790) and stays as it is otherwise.
INSERT INTO tf_versions (repo_id, name, version, kind, sort_key, published_by, published_at, protocols, signed_by)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(kind)::text, sqlc.arg(sort_key)::bytea,
        sqlc.arg(published_by)::text, sqlc.arg(published_at), sqlc.arg(protocols)::text[], NULLIF(sqlc.arg(signed_by)::text, ''))
ON CONFLICT (repo_id, name, version) DO UPDATE SET signed_by = EXCLUDED.signed_by
 WHERE tf_versions.signed_by IS DISTINCT FROM EXCLUDED.signed_by;

-- name: TerraformPutRemoteFile :execrows
-- The row of a file a remote stored, beside the row of its checked version (R-TF-016); a version without a row gets none, which the
-- caller reads as a file whose version did not pass its check.
INSERT INTO tf_files AS f (repo_id, name, version, file, item_id, sha256, size, h1)
SELECT v.repo_id, v.name, v.version, sqlc.arg(file)::text, sqlc.arg(item_id)::bigint, sqlc.arg(sha256)::bytea, sqlc.arg(size)::bigint,
       NULLIF(sqlc.arg(h1)::text, '')
  FROM tf_versions v
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.name = sqlc.arg(name)::text AND v.version = sqlc.arg(version)::text
ON CONFLICT (repo_id, name, version, file) DO UPDATE SET item_id = EXCLUDED.item_id, sha256 = EXCLUDED.sha256, size = EXCLUDED.size,
                                                        h1 = EXCLUDED.h1;

-- name: TerraformHeld :many
-- The versions of a package a remote holds (R-TF-016): each row with a live file, one row per such file, newest version first.
SELECT v.version, v.kind, v.sort_key, v.published_by, v.published_at, v.protocols, COALESCE(v.signed_by, '')::text AS signed_by,
       f.file, f.item_id, f.sha256, f.size, COALESCE(f.h1, '')::text AS h1
  FROM tf_versions v
  JOIN tf_files f ON f.repo_id = v.repo_id AND f.name = v.name AND f.version = v.version
  JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.name = sqlc.arg(name)::text
 ORDER BY v.sort_key DESC, f.file;

-- name: TerraformPurgeRemote :execrows
-- The rows of a remote's checked versions and stored files (R-BAK-008): the purge after a restore without the remote caches empties them
-- with the cache, so the next request checks the version again.
DELETE FROM tf_versions WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: TerraformRemoteSums :one
-- The SHA256SUMS a remote stores for a provider version it checked (R-TF-016, signatures.md R-SIG-030): the blob of the stored document
-- at sums_path, the subject of the upstream's signature, with the key whose signature verified the version, '' for an upstream that
-- returned no keys. No row: the version is not checked or its SHA256SUMS is no longer stored.
SELECT e.blob_sha256, COALESCE(v.signed_by, '')::text AS signed_by
  FROM tf_versions v
  JOIN remote_cache_entries e ON e.repo_id = v.repo_id AND e.path = sqlc.arg(sums_path)::text AND e.variant = '' AND e.kind = 'metadata'
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.name = sqlc.arg(name)::text AND v.version = sqlc.arg(version)::text
   AND v.kind = 'provider';

-- name: TerraformRemoteDocument :one
-- A document a remote stores at a path (R-TF-017, Q-TF-89): the blob of the stored metadata entry and its size, to read a module version's
-- download answer when its archive is checked. No row: none is stored.
SELECT e.blob_sha256, b.size
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata';

-- name: TerraformItemProperty :many
-- The values of one property of an item (Q-TF-99): the subdirectory a remote's fill recorded on a module archive. No row: none.
SELECT value FROM item_properties WHERE item_id = sqlc.arg(item_id)::bigint AND key = sqlc.arg(key)::text ORDER BY value LIMIT 2;
