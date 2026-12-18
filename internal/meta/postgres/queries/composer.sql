-- The statements of the Composer data port (internal/formatdata/composer; formats/composer.md R-COMPOSER-005, R-COMPOSER-009,
-- R-COMPOSER-011 to R-COMPOSER-013): the row of a version an upload or a copy writes, the check of a version, its removal and restore,
-- the live versions of a package in Composer's order for its documents and its stored versions for the screens, and the abandoned
-- packages. The normalized version, the sort key and the entry are built by the format.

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

-- name: ComposerRemoveVersion :execrows
-- Moves a version's row to the trash or to its tombstone (R-COMPOSER-013): the documents leave it out, its SHA-256 stays
-- (R-COMPOSER-011). A row that is a tombstone already stays one.
UPDATE composer_versions
   SET state = sqlc.arg(state)::text, removed_at = COALESCE(removed_at, now())
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text
   AND version_normalized = sqlc.arg(version_normalized)::text AND state <> 'deleted';

-- name: ComposerRestoreVersion :execrows
-- Brings a version's row back from the trash unchanged (R-COMPOSER-013): its entry, its digests and its published-time.
UPDATE composer_versions
   SET state = 'live', removed_at = NULL, changed_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text
   AND version_normalized = sqlc.arg(version_normalized)::text AND state = 'trashed';

-- name: ComposerCopyVersion :execrows
-- Records a version a copy stored in the target repository (R-COMPOSER-013, Q-COMPOSER-35): the source's live row with its entry, its
-- digests and its dates, under the target. The format checked under the package's lock that the target never took the version, so no
-- row of it is there; no row is written when the source holds no live row of the version.
INSERT INTO composer_versions (repo_id, name, version_normalized, version, sort_key, sha1, sha256, entry, published_at)
SELECT sqlc.arg(to_repo_id)::bigint, s.name, s.version_normalized, s.version, s.sort_key, s.sha1, s.sha256, s.entry, s.published_at
FROM composer_versions s
WHERE s.repo_id = sqlc.arg(from_repo_id)::bigint AND s.name = sqlc.arg(name)::text
  AND s.version_normalized = sqlc.arg(version_normalized)::text AND s.state = 'live';

-- name: ComposerAbandoned :many
-- The abandoned mark of a package of a repository (R-COMPOSER-012); no row when it is not abandoned.
SELECT COALESCE(replacement, '')::text AS replacement, COALESCE(abandoned_by, '')::text AS abandoned_by
  FROM composer_abandoned
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;

-- name: ComposerSetAbandoned :execrows
-- Marks a package abandoned, or changes its replacement; a row that names that replacement already is not touched, so the count says
-- whether anything changed.
INSERT INTO composer_abandoned (repo_id, name, replacement, abandoned_by)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, NULLIF(sqlc.arg(replacement)::text, ''), NULLIF(sqlc.arg(abandoned_by)::text, ''))
ON CONFLICT (repo_id, name) DO UPDATE
   SET replacement = EXCLUDED.replacement, abandoned_by = EXCLUDED.abandoned_by, abandoned_at = now()
 WHERE composer_abandoned.replacement IS DISTINCT FROM EXCLUDED.replacement;

-- name: ComposerClearAbandoned :execrows
-- Clears the abandoned mark of a package; the count says whether it was abandoned.
DELETE FROM composer_abandoned WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;

-- name: ComposerAbandonedOf :many
-- The abandoned marks of the packages named by the pairs of repo_ids and names: the deprecation of the package screens' versions.
SELECT a.repo_id, a.name, COALESCE(a.replacement, '')::text AS replacement
  FROM composer_abandoned a
  JOIN (SELECT unnest(sqlc.arg(repo_ids)::bigint[]) AS repo_id, unnest(sqlc.arg(names)::text[]) AS name) k
    ON k.repo_id = a.repo_id AND k.name = a.name;

-- name: ComposerViewAbandoned :many
-- The generic versions of the repositories (by key) whose package is abandoned (R-COMPOSER-012), at most row_limit: the package list's
-- filter deprecated (R-API-085).
SELECT pv.id AS version_id
  FROM composer_abandoned a
  JOIN repositories r ON r.id = a.repo_id
  JOIN project p ON p.id = r.project_id
  JOIN packages pk ON pk.repo_id = a.repo_id AND pk.name = a.name
  JOIN package_versions pv ON pv.package_id = pk.id AND pv.trashed_at IS NULL
 WHERE (p.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
 ORDER BY pv.id
 LIMIT sqlc.arg(row_limit)::int;
