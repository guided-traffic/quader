-- Queries of the remote repository settings (R-REPO-024, R-REPO-033): the stored
-- secret fields of a repository. The repository package is a domain package and
-- imports no driver, so parameters are plain Go types: a reference travels as text
-- and is cast to jsonb here, and comes back as the generated model's raw JSON.

-- name: ListRepositorySecrets :many
-- A column that is NULL comes back as the empty text: exactly one of the two is set.
SELECT field, COALESCE(sealed, '')::text AS sealed, COALESCE(secret_ref::text, '')::text AS secret_ref
  FROM repository_secrets
 WHERE repo_id = sqlc.arg(repo_id)::bigint
 ORDER BY field;

-- name: StoredRepositorySecrets :many
-- The configuration version of a repository with its stored secret fields, in one statement, so that the version says which configuration
-- the fields belong to (R-REPO-033, Q-REPO-8400). A repository without a secret is one row with the empty field; no row is no repository.
SELECT r.config_version, COALESCE(s.field, '')::text AS field, COALESCE(s.sealed, '')::text AS sealed,
       COALESCE(s.secret_ref::text, '')::text AS secret_ref
  FROM repositories r
  LEFT JOIN repository_secrets s ON s.repo_id = r.id
 WHERE r.id = sqlc.arg(repo_id)::bigint
 ORDER BY field;

-- name: UpsertSealedRepositorySecret :exec
-- The write of an inline value. The sealed text carries the repository id and the
-- field in its associated data, so the row cannot be moved without breaking it.
-- updated_at is the clock's time under the repository's lock, not the transaction's
-- start: the replay of a replaced credential orders the writes by it (R-REPO-061).
INSERT INTO repository_secrets (repo_id, field, sealed, secret_ref, updated_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(field)::text, sqlc.arg(sealed)::text, NULL, clock_timestamp())
ON CONFLICT (repo_id, field) DO UPDATE
   SET sealed = EXCLUDED.sealed, secret_ref = NULL, updated_at = EXCLUDED.updated_at;

-- name: UpsertReferenceRepositorySecret :exec
INSERT INTO repository_secrets (repo_id, field, sealed, secret_ref, updated_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(field)::text, NULL, sqlc.arg(secret_ref)::text::jsonb, clock_timestamp())
ON CONFLICT (repo_id, field) DO UPDATE
   SET sealed = NULL, secret_ref = EXCLUDED.secret_ref, updated_at = EXCLUDED.updated_at;

-- name: RepositorySecretTimes :many
-- When each of the repository's secret fields was written, in microseconds of the epoch: what an entry of repository.narrowed carries of
-- a replaced credential and what its replay compares (R-REPO-061).
SELECT field, (extract(epoch FROM updated_at) * 1000000)::bigint AS updated_us
  FROM repository_secrets
 WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: RepositorySecretClock :one
-- The time of a credential's removal, by the clock its row would have been written with.
SELECT (extract(epoch FROM clock_timestamp()) * 1000000)::bigint AS now_us;

-- name: DeleteRepositorySecretsExcept :execrows
-- Removes the secret fields a document no longer carries. An empty list removes
-- all of them.
DELETE FROM repository_secrets
 WHERE repo_id = sqlc.arg(repo_id)::bigint
   AND NOT (field = ANY (sqlc.arg(keep)::text[]));

-- name: ListSealedRepositorySecretsAfter :many
-- One batch of the re-encryption walk (R-ARCH-021): the sealed values after a
-- (repo_id, field) cursor, locked so that a concurrent write waits.
SELECT repo_id, field, sealed::text AS sealed
  FROM repository_secrets
 WHERE sealed IS NOT NULL
   AND (repo_id, field) > (sqlc.arg(after_repo)::bigint, sqlc.arg(after_field)::text)
 ORDER BY repo_id, field
 LIMIT sqlc.arg(batch)::bigint
   FOR UPDATE;

-- name: UpdateSealedRepositorySecret :exec
UPDATE repository_secrets
   SET sealed = sqlc.arg(sealed)::text
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND field = sqlc.arg(field)::text;
