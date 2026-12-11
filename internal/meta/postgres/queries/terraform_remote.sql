-- name: TerraformRecordVerified :exec
-- The row of a remote's version whose check passed (R-TF-016): its kind, the protocols of a provider and the key whose signature
-- verified its SHA256SUMS, NULL for an upstream that returned no keys and for a module. A row that exists stays as it is.
INSERT INTO tf_versions (repo_id, name, version, kind, sort_key, published_by, published_at, protocols, signed_by)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(kind)::text, sqlc.arg(sort_key)::bytea,
        sqlc.arg(published_by)::text, sqlc.arg(published_at), sqlc.arg(protocols)::text[], NULLIF(sqlc.arg(signed_by)::text, ''))
ON CONFLICT (repo_id, name, version) DO NOTHING;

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
