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
INSERT INTO composer_versions (repo_id, name, version_normalized, version, sort_key, sha1, sha256, entry, readme, readme_file)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version_normalized)::text, sqlc.arg(version)::text,
        sqlc.arg(sort_key)::bytea, sqlc.arg(sha1)::bytea, sqlc.arg(sha256)::bytea, sqlc.arg(entry)::bytea, sqlc.arg(readme)::bytea,
        sqlc.arg(readme_file)::text);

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
-- Records a version a copy stored in the target repository (R-COMPOSER-013, Q-COMPOSER-35): the source's live row with its digests, its
-- README and its dates, and its entry or the one the format gives in its place (a remote's version promoted into a local), under the target. The
-- format checked under the package's lock that the target never took the version, so no row of it is there; no row is written when the
-- source holds no live row of the version.
INSERT INTO composer_versions (repo_id, name, version_normalized, version, sort_key, sha1, sha256, entry, readme, readme_file,
                               published_at)
SELECT sqlc.arg(to_repo_id)::bigint, s.name, s.version_normalized, s.version, s.sort_key, s.sha1, s.sha256,
       COALESCE(sqlc.narg(entry)::bytea, s.entry), s.readme, s.readme_file, s.published_at
FROM composer_versions s
WHERE s.repo_id = sqlc.arg(from_repo_id)::bigint AND s.name = sqlc.arg(name)::text
  AND s.version_normalized = sqlc.arg(version_normalized)::text AND s.state = 'live';

-- name: ComposerPutRemoteVersion :exec
-- Records a version a remote stored as live (R-COMPOSER-016): a new row, a tombstone or a trashed row the upstream lists again revived,
-- or the row of a dev version whose later archive the remote stored updated, with the upstream's entry as it came and the archive's
-- README. published_at is the
-- upstream's time of the version where it names one (published_unix, whole seconds since the epoch, as Composer's times are), else the
-- time it was stored (published_unix 0); the data port carries no driver type (R-ARCH-002).
INSERT INTO composer_versions (repo_id, name, version_normalized, version, sort_key, sha1, sha256, entry, readme, readme_file,
                               published_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version_normalized)::text, sqlc.arg(version)::text,
        sqlc.arg(sort_key)::bytea, sqlc.arg(sha1)::bytea, sqlc.arg(sha256)::bytea, sqlc.arg(entry)::bytea, sqlc.arg(readme)::bytea,
        sqlc.arg(readme_file)::text, COALESCE(to_timestamp(NULLIF(sqlc.arg(published_unix)::bigint, 0)), now()))
ON CONFLICT (repo_id, name, version_normalized) DO UPDATE
   SET version = EXCLUDED.version, sort_key = EXCLUDED.sort_key, sha1 = EXCLUDED.sha1, sha256 = EXCLUDED.sha256, entry = EXCLUDED.entry,
       readme = EXCLUDED.readme, readme_file = EXCLUDED.readme_file, published_at = EXCLUDED.published_at, state = 'live', removed_at = NULL, changed_at = now();

-- name: ComposerSetRemoteReadme :exec
-- Sets the README of a remote's live version as a second read of its stored archive found it (storage.md Q-STOR-8750); a version whose row
-- names another archive by now (a dev version whose branch moved) keeps its own.
UPDATE composer_versions
   SET readme = sqlc.arg(readme)::bytea, readme_file = sqlc.arg(readme_file)::text
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text
   AND version_normalized = sqlc.arg(version_normalized)::text AND sha256 = sqlc.arg(sha256)::bytea AND state = 'live';

-- name: ComposerVersionsBySHA256 :many
-- The versions of a package whose rows name the archive of the SHA-256 and are no tombstones, normalized and as written: the format
-- takes the one a remote's removed archive's address names (R-COMPOSER-013), as two versions of one upstream archive (two tags on one
-- commit) name the same SHA-256 (Q-COMPOSER-55).
SELECT version_normalized, version
  FROM composer_versions
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND sha256 = sqlc.arg(sha256)::bytea AND state <> 'deleted'
 ORDER BY version_normalized;

-- name: ComposerStoredDocument :one
-- The upstream's document a remote stores at path (R-COMPOSER-014): the blob of the stored metadata entry and its size, which an
-- archive's version and its fill read the entry from. No row: none is stored.
SELECT e.blob_sha256, b.size
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata';

-- name: ComposerHoldRemoteDocument :one
-- The blob of the document a remote stores at path, its row held for the fill of an archive before the package's row is locked: a fill of the
-- document waits until the caller's transaction ended and then finds the version (architecture.md Q-ARCH-150140). It joins nothing: after a
-- wait the row is read anew and a joined blob would not be.
SELECT e.blob_sha256
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata'
   FOR SHARE OF e;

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

-- name: ComposerVersionEntries :many
-- The entries of the given package versions, for the task describe's reading of their dependencies and their PHP (R-API-086, R-VULN-056):
-- the live row of the version's repository, package and version as written. A version without a live row is absent.
SELECT pv.id, c.entry
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN composer_versions c ON c.repo_id = p.repo_id AND c.name = p.name AND c.version = pv.version
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]) AND c.state = 'live';

-- name: ComposerViewVersions :many
-- What the screens show of package versions by their ids (formats/composer.md R-COMPOSER-025), from the live row: its entry, the archive's
-- SHA-1 and whether a README is kept with its name; the README's text only with with_readme, which a list of versions never reads. A
-- version without a live row is absent.
SELECT pv.id, c.entry, c.sha1, c.readme_file, octet_length(c.readme) > 0 AS has_readme,
       (CASE WHEN sqlc.arg(with_readme)::boolean THEN c.readme ELSE ''::bytea END)::bytea AS readme
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN composer_versions c ON c.repo_id = p.repo_id AND c.name = p.name AND c.version = pv.version
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]) AND c.state = 'live';

-- name: ComposerViewFind :many
-- Versions of the given Composer repositories (qualified names, <project>/<key>) whose description contains the text in any case (text is
-- textfold.Pattern of it, Q-HA-511) or whose keywords hold the keyword; one of text and keyword is set (R-COMPOSER-025, R-API-062). The
-- description and the keywords are the version's attributes, which its upload, fill or copy wrote from its entry. At most max_rows rows;
-- the caller asks for one more than it accepts and intersects the ids with what the subject may read.
SELECT pv.id
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project rp ON rp.id = r.project_id
 WHERE pv.trashed_at IS NULL AND r.format = 'composer'
   AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND ((sqlc.arg(text)::text <> '' AND COALESCE(pv.attributes ->> 'description', '') ~ sqlc.arg(text)::text)
     OR (sqlc.arg(keyword)::text <> '' AND jsonb_typeof(pv.attributes -> 'keywords') = 'array'
         AND (pv.attributes -> 'keywords') @> to_jsonb(sqlc.arg(keyword)::text)))
 ORDER BY pv.id
 LIMIT sqlc.arg(max_rows)::int;
