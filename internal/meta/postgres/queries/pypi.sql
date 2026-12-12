-- The statements of the PyPI data port (internal/formatdata/pypi; formats/pypi.md R-PYPI-009, R-PYPI-010): the row of a distribution
-- file an upload writes, the check of its name under the package's lock, its removal to the trash or to a tombstone and its restore. A
-- digest travels as bytea; the project is the normalized name and the version the canonical form, both built by the format.

-- name: PyPIFile :many
-- The row of a file name, whatever its state: a deleted row is the name's tombstone.
SELECT version, kind, sha256, size, requires_python, core_metadata_sha256, state
FROM pypi_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND project = sqlc.arg(project)::text AND filename = sqlc.arg(filename)::text;

-- name: PyPIPutFile :exec
-- Records a stored file. A row of the name that is deleted or in the trash holds the same digest (the format checked it under the
-- package's lock) and becomes live again with the new upload's facts.
INSERT INTO pypi_files (repo_id, project, filename, version, kind, sha256, size, requires_python, core_metadata_sha256)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(project)::text, sqlc.arg(filename)::text, sqlc.arg(version)::text, sqlc.arg(kind)::text,
        sqlc.arg(sha256)::bytea, sqlc.arg(size)::bigint, sqlc.arg(requires_python)::text, sqlc.narg(core_metadata_sha256)::bytea)
ON CONFLICT (repo_id, project, filename) DO UPDATE
   SET version = EXCLUDED.version, kind = EXCLUDED.kind, sha256 = EXCLUDED.sha256, size = EXCLUDED.size,
       requires_python = EXCLUDED.requires_python, core_metadata_sha256 = EXCLUDED.core_metadata_sha256, uploaded_at = now(),
       state = 'live', removed_at = NULL;

-- name: PyPIRemoveFile :many
-- Moves a file's row to the trash or to its tombstone and returns its version; a row that is a tombstone already stays one, and a
-- name without a row returns none.
UPDATE pypi_files
   SET state = sqlc.arg(state)::text, removed_at = COALESCE(removed_at, now())
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND project = sqlc.arg(project)::text AND filename = sqlc.arg(filename)::text
   AND state <> 'deleted'
RETURNING version;

-- name: PyPIRestoreFile :many
-- Brings a file's row back from the trash and returns its version; a row that is not in the trash returns none.
UPDATE pypi_files
   SET state = 'live', removed_at = NULL
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND project = sqlc.arg(project)::text AND filename = sqlc.arg(filename)::text
   AND state = 'trashed'
RETURNING version;

-- name: PyPILiveFiles :one
-- The number of live files of a version.
SELECT count(*)::bigint AS files
FROM pypi_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND project = sqlc.arg(project)::text AND version = sqlc.arg(version)::text AND state = 'live';

-- name: PyPIStoredVersions :many
-- The versions of a project that have a live file, the newest upload first.
SELECT version
FROM pypi_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND project = sqlc.arg(project)::text AND state = 'live'
GROUP BY version
ORDER BY max(uploaded_at) DESC, version
LIMIT sqlc.arg(max_rows)::bigint;
