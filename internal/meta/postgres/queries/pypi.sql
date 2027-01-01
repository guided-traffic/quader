-- The statements of the PyPI data port (internal/formatdata/pypi; formats/pypi.md R-PYPI-006, R-PYPI-009, R-PYPI-010, R-PYPI-012): the
-- row of a distribution file an upload writes, the check of its name under the package's lock, its removal to the trash or to a
-- tombstone and its restore, the reads of the pages, and a version's yank (pypi_yanks, migration 00247). A
-- digest travels as bytea; the project is the normalized name and the version the canonical form, both built by the format.

-- name: PyPIFile :many
-- The row of a file name, whatever its state: a deleted row is the name's tombstone.
SELECT version, kind, sha256, size, requires_python, core_metadata_sha256, provenance_sha256, state
FROM pypi_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND project = sqlc.arg(project)::text AND filename = sqlc.arg(filename)::text;

-- name: PyPIPutFile :exec
-- Records a stored file. A row of the name that is deleted or in the trash holds the same digest (the format checked it under the
-- package's lock) and becomes live again with the new upload's facts, its provenance included (R-PYPI-027). A live row of these bytes is a
-- remote's file read a second time (storage.md Q-STOR-8750): it keeps the time of its first.
INSERT INTO pypi_files (repo_id, project, filename, version, kind, sha256, size, requires_python, core_metadata_sha256,
                        provenance_sha256)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(project)::text, sqlc.arg(filename)::text, sqlc.arg(version)::text, sqlc.arg(kind)::text,
        sqlc.arg(sha256)::bytea, sqlc.arg(size)::bigint, sqlc.arg(requires_python)::text, sqlc.narg(core_metadata_sha256)::bytea,
        sqlc.narg(provenance_sha256)::bytea)
ON CONFLICT (repo_id, project, filename) DO UPDATE
   SET version = EXCLUDED.version, kind = EXCLUDED.kind, sha256 = EXCLUDED.sha256, size = EXCLUDED.size,
       requires_python = EXCLUDED.requires_python, core_metadata_sha256 = EXCLUDED.core_metadata_sha256,
       provenance_sha256 = EXCLUDED.provenance_sha256, state = 'live', removed_at = NULL,
       uploaded_at = CASE WHEN pypi_files.state = 'live' AND pypi_files.sha256 = EXCLUDED.sha256 THEN pypi_files.uploaded_at ELSE now() END;

-- name: PyPISetCompanions :execrows
-- Names the companions a copy brought at a live file the repository holds (R-PYPI-012, storage.md Q-STOR-862): each digest given, where the
-- row names none or the same. A file of other bytes, and one that names another companion, is no row, so nothing a client verified changes.
UPDATE pypi_files
   SET core_metadata_sha256 = COALESCE(core_metadata_sha256, sqlc.narg(core_metadata_sha256)::bytea),
       provenance_sha256 = COALESCE(provenance_sha256, sqlc.narg(provenance_sha256)::bytea)
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND project = sqlc.arg(project)::text AND filename = sqlc.arg(filename)::text
   AND sha256 = sqlc.arg(sha256)::bytea AND state = 'live'
   AND (sqlc.narg(core_metadata_sha256)::bytea IS NULL OR COALESCE(core_metadata_sha256, sqlc.narg(core_metadata_sha256)::bytea) = sqlc.narg(core_metadata_sha256)::bytea)
   AND (sqlc.narg(provenance_sha256)::bytea IS NULL OR COALESCE(provenance_sha256, sqlc.narg(provenance_sha256)::bytea) = sqlc.narg(provenance_sha256)::bytea);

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

-- name: PyPIProjectFiles :many
-- The live files of a project with what its page lists of each (R-PYPI-006, R-PYPI-007).
SELECT filename, version, kind, sha256, size, requires_python, core_metadata_sha256, provenance_sha256, uploaded_at
FROM pypi_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND project = sqlc.arg(project)::text AND state = 'live'
ORDER BY filename;

-- name: PyPIHeldItems :many
-- The live files of a repository among the paths: the companions a copy of a version takes along with its files (R-PYPI-012).
SELECT path::text AS path
FROM items
WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = ANY(sqlc.arg(paths)::text[]) AND kind = 'file' AND trashed_at IS NULL;

-- name: PyPILiveFilesOfRepo :many
-- Every live file of a repository by project, for the project list (R-PYPI-006): the list names a project with a file the caller may
-- read, so each file's path is decided.
SELECT project, filename
FROM pypi_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND state = 'live'
ORDER BY project, filename;

-- name: PyPIYank :many
-- The yank of a version, none when it is not yanked.
SELECT reason FROM pypi_yanks WHERE version_id = sqlc.arg(version_id)::bigint;

-- name: PyPIPutYank :exec
-- Yanks a version or changes its reason.
INSERT INTO pypi_yanks (version_id, reason) VALUES (sqlc.arg(version_id)::bigint, sqlc.arg(reason)::text)
ON CONFLICT (version_id) DO UPDATE SET reason = EXCLUDED.reason, yanked_at = now();

-- name: PyPIDeleteYank :execrows
-- Unyanks a version.
DELETE FROM pypi_yanks WHERE version_id = sqlc.arg(version_id)::bigint;

-- name: PyPIPutRemoteYanks :execrows
-- Writes the upstream's yank of a remote's versions (formats/pypi.md R-PYPI-013, Q-PYPI-63): version_ids[i] takes reasons[i]. A version
-- that holds that reason already is not touched, so the count says whether anything changed.
INSERT INTO pypi_yanks (version_id, reason)
SELECT unnest(sqlc.arg(version_ids)::bigint[]), unnest(sqlc.arg(reasons)::text[])
ON CONFLICT (version_id) DO UPDATE SET reason = EXCLUDED.reason, yanked_at = now()
 WHERE pypi_yanks.reason IS DISTINCT FROM EXCLUDED.reason;

-- name: PyPIDeleteYanks :execrows
-- Unyanks a remote's versions whose upstream lifted the yank (Q-PYPI-63).
DELETE FROM pypi_yanks WHERE version_id = ANY(sqlc.arg(version_ids)::bigint[]);

-- name: PyPIYanks :many
-- The yanks of versions by their rows, for the pages and the package screens.
SELECT version_id, reason FROM pypi_yanks WHERE version_id = ANY(sqlc.arg(version_ids)::bigint[]);

-- name: PyPIVersionAttributes :many
-- The attributes of the given versions as the format recorded them from each version's first file: the facts the package screens show,
-- and the Requires-Python and Requires-Dist the task describe reads the runtime and the dependencies from again (R-PYPI-021, R-PYPI-023).
SELECT pv.id, COALESCE(pv.attributes, '{}'::jsonb)::text AS attributes
FROM package_versions pv
WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: PyPICoreMetadataSources :many
-- The live files of a version its page reads the core metadata from (R-PYPI-021): the wheels whose core metadata is stored beside them,
-- at most max_metadata bytes, first, then the source distributions in tar.gz, each in the order of their upload; with the blob of a
-- wheel's core metadata. A wheel of a remote whose .metadata no client fetched, and a zip source distribution, are no source. The
-- condition is the one of PyPIVersionFiles' readable.
SELECT f.filename, f.kind, f.sha256, f.size,
       COALESCE(f.core_metadata_sha256, ''::bytea)::bytea AS core_metadata_sha256, COALESCE(b.size, 0)::bigint AS core_metadata_size
FROM package_versions pv
JOIN packages p ON p.id = pv.package_id
JOIN pypi_files f ON f.repo_id = p.repo_id AND f.project = p.name AND f.version = pv.version AND f.state = 'live'
LEFT JOIN blobs b ON b.sha256 = f.core_metadata_sha256
WHERE pv.id = sqlc.arg(version_id)::bigint
  AND ((f.kind = 'wheel' AND b.size BETWEEN 1 AND sqlc.arg(max_metadata)::bigint) OR (f.kind = 'sdist' AND f.filename LIKE '%.tar.gz'))
ORDER BY (f.kind = 'wheel') DESC, f.uploaded_at, f.filename
LIMIT 4;

-- name: PyPIVersionFiles :many
-- What the live files of the given versions are, for a version's page (R-PYPI-021, R-UI-221): whether a wheel and whether a source
-- distribution is among them, and whether one is a source of PyPICoreMetadataSources, by its condition. A version without a live file is
-- absent.
SELECT pv.id,
       bool_or(f.kind = 'wheel')::boolean AS wheel,
       bool_or(f.kind = 'sdist')::boolean AS sdist,
       bool_or((f.kind = 'wheel' AND COALESCE(b.size BETWEEN 1 AND sqlc.arg(max_metadata)::bigint, false))
               OR (f.kind = 'sdist' AND f.filename LIKE '%.tar.gz'))::boolean AS readable
FROM package_versions pv
JOIN packages p ON p.id = pv.package_id
JOIN pypi_files f ON f.repo_id = p.repo_id AND f.project = p.name AND f.version = pv.version AND f.state = 'live'
LEFT JOIN blobs b ON b.sha256 = f.core_metadata_sha256
WHERE pv.id = ANY(sqlc.arg(ids)::bigint[])
GROUP BY pv.id;

-- name: PyPIRemotePageState :one
-- Whether the project page a remote stores at simple/<project> is current, on the database clock (formats/pypi.md R-PYPI-012,
-- Q-PYPI-64): within the period its expires_at records (cache.metadataTtlSeconds at its validation, shortened by an invalidation), or
-- marked deleted upstream, which the engine serves without asking again (R-REPO-029), and in both cases by an answer of the address the
-- repository has (Q-REPO-206370); and when it was last validated. No row: none is stored.
SELECT (COALESCE(e.expires_at > clock_timestamp() AND e.remote_url = r.config #>> '{remote,url}', false)
        OR COALESCE(e.upstream_gone_at IS NOT NULL AND e.gone_remote_url = r.config #>> '{remote,url}', false))::boolean AS current,
       (extract(epoch FROM e.validated_at) * 1000000)::bigint AS validated_us
  FROM remote_cache_entries e
  JOIN repositories r ON r.id = e.repo_id
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata';

-- name: PyPIRemotePage :one
-- The project page a remote stores (formats/pypi.md R-PYPI-013): the blob of the stored metadata entry at simple/<project> and its size,
-- which a copy out of the remote reads the upstream's yank from (R-PYPI-012, Q-PYPI-61). No row: none is stored.
SELECT e.blob_sha256, b.size
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata';

-- name: PyPIHoldRemotePage :one
-- The blob of the project page a remote stores at path, its row held for the fill of a file before the project's row is locked: a
-- fill of the document waits until the caller's transaction ended and then sees what it wrote (architecture.md Q-ARCH-150140). It joins
-- nothing: after a wait the row is read anew and a joined blob would not be.
SELECT e.blob_sha256
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata'
   FOR SHARE OF e;
