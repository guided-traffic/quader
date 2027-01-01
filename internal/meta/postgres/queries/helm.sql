-- The statements of the Helm data port (internal/formatdata/helm; formats/helm.md R-HELM-006, R-HELM-010, R-HELM-012, Q-HELM-3): the row
-- of a chart version an upload or a copy writes, the checks of a version and of a name's case under the repository's revision row, a version's removal to the
-- trash or to its tombstone and its restore, and the revision every commit raises. A digest travels as bytea; the name is as written, its
-- fold and the version's canonical form are built by the format.

-- name: HelmVersion :many
-- The row of a chart version, whatever its state: a deleted row is the version's tombstone.
SELECT display_version, sha256, size, state, uploaded_at
FROM helm_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: HelmConfused :many
-- A live chart whose name is the folded name and is not the name itself.
SELECT name
FROM helm_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_folded = sqlc.arg(name_folded)::text AND name <> sqlc.arg(name)::text
  AND state = 'live'
ORDER BY name
LIMIT 1;

-- name: HelmPutVersion :exec
-- Records a stored version. A row of the version that is a tombstone holds the same digest (the format checked it under the revision
-- row) and becomes live again with the new upload's facts. chart_files is the archive's README and values the upload read (Q-HELM-42),
-- or a remote's fill read, with why an archive was not taken (Q-HELM-901).
INSERT INTO helm_versions (repo_id, name, name_folded, version, display_version, sha256, size, chart, chart_files)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(name_folded)::text, sqlc.arg(version)::text,
        sqlc.arg(display_version)::text, sqlc.arg(sha256)::bytea, sqlc.arg(size)::bigint, sqlc.arg(chart)::jsonb,
        sqlc.narg(chart_files)::jsonb)
ON CONFLICT (repo_id, name, version) DO UPDATE
   SET name_folded = EXCLUDED.name_folded, display_version = EXCLUDED.display_version, sha256 = EXCLUDED.sha256, size = EXCLUDED.size,
       chart = EXCLUDED.chart, uploaded_at = now(), state = 'live', removed_at = NULL, chart_files = EXCLUDED.chart_files;

-- name: HelmArchiveRead :many
-- Whether the archive of a live version was read (chart_files) and why an upload would refuse it, '' for one an upload takes: what a copy
-- asks of its source before it writes a row (Q-HELM-901).
SELECT (chart_files IS NOT NULL)::boolean AS done, COALESCE(chart_files ->> 'unreadable', '')::text AS unreadable
FROM helm_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text AND state = 'live';

-- name: HelmCopyVersion :execrows
-- Records a version a copy stored in the target repository (R-HELM-012, Q-HELM-38): the source's live row as its index writes it, the
-- platform's deprecation included, under the target; a tombstone of the version in the target holds the same digest (the format checked
-- it under the target's revision row) and becomes live again. No row is written when the source holds no live row of the version. The
-- README and values the source read go with the row (Q-HELM-42).
INSERT INTO helm_versions (repo_id, name, name_folded, version, display_version, sha256, size, chart, chart_files)
SELECT sqlc.arg(to_repo_id)::bigint, s.name, s.name_folded, s.version, s.display_version, s.sha256, s.size, s.chart, s.chart_files
FROM helm_versions s
WHERE s.repo_id = sqlc.arg(from_repo_id)::bigint AND s.name = sqlc.arg(name)::text AND s.version = sqlc.arg(version)::text
  AND s.state = 'live'
ON CONFLICT (repo_id, name, version) DO UPDATE
   SET name_folded = EXCLUDED.name_folded, display_version = EXCLUDED.display_version, sha256 = EXCLUDED.sha256, size = EXCLUDED.size,
       chart = EXCLUDED.chart, uploaded_at = now(), state = 'live', removed_at = NULL, chart_files = EXCLUDED.chart_files;

-- name: HelmRemoveVersion :execrows
-- Moves a version's row to the trash or to its tombstone; a row that is a tombstone already stays one.
UPDATE helm_versions
   SET state = sqlc.arg(state)::text, removed_at = COALESCE(removed_at, now())
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
   AND state <> 'deleted';

-- name: HelmRestoreVersion :execrows
-- Brings a version's row back from the trash.
UPDATE helm_versions
   SET state = 'live', removed_at = NULL
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
   AND state = 'trashed';

-- name: HelmRaiseRevision :one
-- Raises the repository's index revision, creating its row at 1; the row lock it takes is held until the transaction ends.
INSERT INTO helm_index_revisions AS r (repo_id)
VALUES (sqlc.arg(repo_id)::bigint)
ON CONFLICT (repo_id) DO UPDATE SET revision = r.revision + 1, changed_at = now()
RETURNING revision, changed_at;

-- name: HelmStoredVersions :many
-- The live versions of a chart, the newest upload first.
SELECT version
FROM helm_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND state = 'live'
ORDER BY uploaded_at DESC, version
LIMIT sqlc.arg(max_rows)::bigint;

-- name: HelmStoredFile :many
-- The live file of a repository at a path: the provenance file a remote stored before its archive.
SELECT id
FROM items
WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text AND kind = 'file' AND trashed_at IS NULL;

-- name: HelmRevision :many
-- The repository's index revision (R-HELM-006): no row for a repository that never stored a version.
SELECT revision, changed_at
FROM helm_index_revisions
WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: HelmIndexRows :many
-- The rows of a repository's index (R-HELM-006) with the revision they were read at, in one statement and so one snapshot: no row for a
-- repository without a revision; one row without a version for one whose versions are all gone; else one row per live version, by chart
-- name byte for byte, each chart's newest upload first. The format orders each chart's versions by precedence (R-HELM-004). Read as the
-- rows arrive through HelmIndexRowsSQL.
WITH rev AS (
    SELECT revision, changed_at FROM helm_index_revisions WHERE repo_id = sqlc.arg(repo_id)::bigint
)
SELECT rev.revision, rev.changed_at, v.name, v.display_version, v.sha256, v.chart, v.uploaded_at
FROM rev
LEFT JOIN helm_versions v ON v.repo_id = sqlc.arg(repo_id)::bigint AND v.state = 'live'
ORDER BY v.name, v.uploaded_at DESC, v.version;
