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
-- The rows of the generic versions the package screens ask about, one row per file: a provider version's protocols and signing key, and
-- each zip's h1: hash, which its details show (R-TF-013).
SELECT pv.id AS version_id, v.repo_id, v.name, v.version, v.kind, v.sort_key, v.published_by, v.published_at,
       v.protocols, COALESCE(v.signed_by, '')::text AS signed_by, f.file, f.item_id, f.sha256, f.size, COALESCE(f.h1, '')::text AS h1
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

-- name: TerraformPutProviderVersion :execrows
-- The row of a provider version with its protocols and the key that signed its SHA256SUMS (R-TF-006, R-TF-008); each file of the
-- publish writes it again with the same values, which changes nothing.
INSERT INTO tf_versions AS v (repo_id, name, version, kind, sort_key, published_by, published_at, protocols, signed_by)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, 'provider', sqlc.arg(sort_key)::bytea,
        sqlc.arg(published_by)::text, sqlc.arg(published_at), sqlc.arg(protocols)::text[], sqlc.arg(signed_by)::text)
ON CONFLICT (repo_id, name, version) DO UPDATE SET sort_key = EXCLUDED.sort_key, protocols = EXCLUDED.protocols,
                                                   signed_by = EXCLUDED.signed_by
 WHERE (v.sort_key, v.protocols, v.signed_by) IS DISTINCT FROM (EXCLUDED.sort_key, EXCLUDED.protocols, EXCLUDED.signed_by);

-- name: TerraformPutProviderFile :execrows
-- The row of a stored file of a provider version, with the h1: hash of a zip, empty for any other file.
INSERT INTO tf_files AS f (repo_id, name, version, file, item_id, sha256, size, h1)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(file)::text, sqlc.arg(item_id)::bigint,
        sqlc.arg(sha256)::bytea, sqlc.arg(size)::bigint, NULLIF(sqlc.arg(h1)::text, ''))
ON CONFLICT (repo_id, name, version, file) DO UPDATE SET item_id = EXCLUDED.item_id, sha256 = EXCLUDED.sha256, size = EXCLUDED.size,
                                                        h1 = EXCLUDED.h1
 WHERE (f.item_id, f.sha256, f.size, f.h1) IS DISTINCT FROM (EXCLUDED.item_id, EXCLUDED.sha256, EXCLUDED.size, EXCLUDED.h1);

-- name: TerraformNowText :one
-- The transaction's time, to the second as RFC 3339 text: a generated key is created one hour before it.
SELECT to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')::text AS now;

-- name: TerraformRepoRef :many
-- The repository a key belongs to: its reference "<project>/<key>" and its project. No row for an unknown id.
SELECT r.id, p.key::text AS project, (p.key || '/' || r.key)::text AS ref
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE r.id = sqlc.arg(repo_id)::bigint;

-- name: TerraformInsertKey :exec
-- A generated key (R-TF-008); private_key is the sealed secret.
INSERT INTO tf_signing_keys (id, repo_id, fingerprint, algorithm, bits, key_created, state, public_key, private_key, created_by)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(repo_id)::bigint, sqlc.arg(fingerprint)::text, sqlc.arg(algorithm)::smallint,
        sqlc.arg(bits)::int, sqlc.arg(key_created)::text::timestamptz, sqlc.arg(state)::text, sqlc.arg(public_key)::text,
        sqlc.arg(private_key)::text, NULLIF(sqlc.arg(created_by)::text, '')::uuid);

-- name: TerraformPrimaryKeySecret :many
-- The sealed primary key of a repository with its row id, the AAD it was sealed under: the publish signs with it. No row without one.
SELECT k.id::text AS id, k.fingerprint, COALESCE(k.private_key, '')::text AS private_key
  FROM tf_signing_keys k
 WHERE k.repo_id = sqlc.arg(repo_id)::bigint AND k.state = 'primary';

-- name: TerraformKeys :many
-- The keys of a repository without their private part, the primary first (the management read, R-TF-008).
SELECT k.fingerprint, k.algorithm::int AS algorithm, k.bits, to_char(k.key_created AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')::text AS key_created,
       k.state, k.public_key, to_char(k.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')::text AS created_at
  FROM tf_signing_keys k
 WHERE k.repo_id = sqlc.arg(repo_id)::bigint
 ORDER BY (k.state = 'primary') DESC, k.key_created DESC, k.fingerprint;

-- name: TerraformPublicKey :many
-- The armored public key of one key of a repository, by fingerprint: the key that made a version's signature. No row for an unknown one.
SELECT k.public_key FROM tf_signing_keys k
 WHERE k.repo_id = sqlc.arg(repo_id)::bigint AND k.fingerprint = sqlc.arg(fingerprint)::text;

-- name: ListSealedTerraformKeysAfter :many
-- The sealed private keys after an id, in id order: the walk of secrets-reencrypt over tf_signing_keys.private_key (R-ARCH-021). The
-- rows of a batch are locked, so a concurrent change of a key waits.
SELECT k.id::text AS id, k.private_key::text AS private_key
  FROM tf_signing_keys k
 WHERE k.private_key IS NOT NULL AND k.id::text > sqlc.arg(after_id)::text
 ORDER BY k.id::text
 LIMIT sqlc.arg(batch)::bigint
   FOR UPDATE;

-- name: UpdateSealedTerraformKey :exec
UPDATE tf_signing_keys SET private_key = sqlc.arg(sealed)::text WHERE id = sqlc.arg(id)::text::uuid;
