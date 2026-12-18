-- The statements of the Composer data port (internal/formatdata/composer; formats/composer.md R-COMPOSER-005, R-COMPOSER-009,
-- R-COMPOSER-011): the row of a version an upload writes, the check of a version, the live versions of a package in Composer's order for
-- its documents and its stored versions for the screens. The normalized version, the sort key and the entry are built by the format.

-- name: ComposerVersion :many
-- The row of a version by its normalized form, whatever its state.
SELECT version, sort_key, sha1, sha256, entry, state, published_at
FROM composer_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text
  AND version_normalized = sqlc.arg(version_normalized)::text;

-- name: ComposerPutVersion :exec
-- Records a stored version as live. The format checked under the package's lock that the repository never took the version, so a row
-- of it is not there.
INSERT INTO composer_versions (repo_id, name, version_normalized, version, sort_key, sha1, sha256, entry)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version_normalized)::text, sqlc.arg(version)::text,
        sqlc.arg(sort_key)::bytea, sqlc.arg(sha1)::bytea, sqlc.arg(sha256)::bytea, sqlc.arg(entry)::bytea);

-- name: ComposerEntries :many
-- The live versions of a package with their entries, the newest first by Composer's order: a package's documents (R-COMPOSER-005). The
-- data port reads the rows one at a time (q.ComposerEntriesSQL).
SELECT version_normalized, version, sort_key, sha1, sha256, entry, published_at
FROM composer_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND state = 'live'
ORDER BY sort_key DESC;

-- name: ComposerStoredVersions :many
-- At most max_rows live versions of a package as uploaded, the newest upload first: the stored versions of the package screens.
SELECT version
FROM composer_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND state = 'live'
ORDER BY published_at DESC, sort_key DESC
LIMIT sqlc.arg(max_rows)::bigint;
