-- name: TerraformPutVersion :execrows
-- The row of a version; a row the reindex finds again keeps its publisher and time. It counts a row only where it wrote one, so an
-- unchanged reindex raises no revision.
INSERT INTO tf_versions AS v (repo_id, name, version, kind, sort_key, published_by, published_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(kind)::text, sqlc.arg(sort_key)::bytea,
        sqlc.arg(published_by)::text, sqlc.arg(published_at))
ON CONFLICT (repo_id, name, version) DO UPDATE SET kind = EXCLUDED.kind, sort_key = EXCLUDED.sort_key
 WHERE (v.kind, v.sort_key) IS DISTINCT FROM (EXCLUDED.kind, EXCLUDED.sort_key);

-- name: TerraformPutFile :execrows
-- The row of a stored file of a version, counted only where it was written.
INSERT INTO tf_files AS f (repo_id, name, version, file, item_id, sha256, size)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(file)::text, sqlc.arg(item_id)::bigint,
        sqlc.arg(sha256)::bytea, sqlc.arg(size)::bigint)
ON CONFLICT (repo_id, name, version, file) DO UPDATE SET item_id = EXCLUDED.item_id, sha256 = EXCLUDED.sha256, size = EXCLUDED.size
 WHERE (f.item_id, f.sha256, f.size) IS DISTINCT FROM (EXCLUDED.item_id, EXCLUDED.sha256, EXCLUDED.size);

-- name: TerraformTombstone :exec
-- The number of a removed version, never accepted again (R-TF-003); a tombstone that exists stays as it is.
INSERT INTO tf_tombstones (repo_id, name, version, kind, sha256, deleted_by)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(kind)::text, sqlc.arg(sha256)::bytea,
        sqlc.arg(deleted_by)::text)
ON CONFLICT (repo_id, name, version) DO NOTHING;

-- name: TerraformDeleteVersion :exec
-- The row of a version that left the repository; its files' rows go with it.
DELETE FROM tf_versions WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: TerraformTombstoned :one
SELECT EXISTS (
    SELECT 1 FROM tf_tombstones
     WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
)::boolean AS tombstoned;

-- name: TerraformClearTombstone :exec
DELETE FROM tf_tombstones WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: TerraformViewRows :many
-- The rows of the generic versions the package screens ask about, one row per file.
SELECT pv.id AS version_id, v.repo_id, v.name, v.version, v.kind, v.sort_key, v.published_by, v.published_at,
       f.file, f.item_id, f.sha256, f.size
  FROM package_versions pv
  JOIN packages pk ON pk.id = pv.package_id
  JOIN tf_versions v ON v.repo_id = pk.repo_id AND v.name = pk.name AND v.version = pv.version
  JOIN tf_files f ON f.repo_id = v.repo_id AND f.name = v.name AND f.version = v.version
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[])
 ORDER BY pv.id, f.file;

-- name: TerraformStored :many
-- The versions of a package a repository serves, newest first by the time they were published: a file of each is live, and no
-- tombstone withholds it.
SELECT v.version
  FROM tf_versions v
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.name = sqlc.arg(name)::text
   AND NOT EXISTS (SELECT 1 FROM tf_tombstones t WHERE t.repo_id = v.repo_id AND t.name = v.name AND t.version = v.version)
   AND EXISTS (SELECT 1 FROM tf_files f JOIN items i ON i.id = f.item_id
                WHERE f.repo_id = v.repo_id AND f.name = v.name AND f.version = v.version AND i.trashed_at IS NULL)
 ORDER BY v.published_at DESC, v.sort_key DESC
 LIMIT sqlc.arg(row_limit)::int;

-- name: TerraformReindexRepository :many
-- The class of the Terraform repository a reindex job names; a job about any other repository finds nothing.
SELECT r.class::text AS class
  FROM repositories r
 WHERE r.id = sqlc.arg(repo_id)::bigint AND r.format = 'terraform';

-- name: TerraformArchivesAfter :many
-- The live module archives of a local repository after a path, in path order, with the item's digest, size and author (the reindex,
-- R-TF-011). The trash can's items are not.
SELECT i.id AS item_id, i.path, COALESCE(i.blob_sha256, ''::bytea)::bytea AS sha256, COALESCE(i.size, 0)::bigint AS size,
       COALESCE(i.created_by::text, '00000000-0000-0000-0000-000000000000')::text AS created_by, i.created_at
  FROM items i
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NULL AND i.blob_sha256 IS NOT NULL
   AND i.path LIKE 'modules/%/archive.%' AND i.path > sqlc.arg(after)::text
 ORDER BY i.path
 LIMIT sqlc.arg(row_limit)::int;

-- name: TerraformBumpPackage :execrows
-- Raises the revision of a package whose rows the reindex changed, so the documents' validators change.
UPDATE packages SET rev_seq = rev_seq + 1 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;
