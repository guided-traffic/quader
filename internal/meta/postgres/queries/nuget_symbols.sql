-- The statements of the symbol server (internal/formatdata/nuget; R-NUGET-020, R-NUGET-021, R-NUGET-022, Q-NUGET-11): the
-- indexing job of a symbol package, the lookup of a symbol key, and the checksum a remote recorded of a cached PDB. The push's
-- own statement, NuGetInsertSymbolPackage, is in nuget_local.sql: it runs in the transaction of the push.

-- name: NuGetSymbolPackageForIndex :many
-- What the indexing job of one symbol package reads by its .snupkg item: its blob and size, those of the version's .nupkg (the lead item),
-- whose assemblies name the PDBs that belong to it, the repository and the ID and version of the package, and the indexing state. No row:
-- the symbol package or its .nupkg is gone or in the trash, and the job has nothing to do.
SELECT sp.version_id,
       i.blob_sha256,
       i.size,
       lead.blob_sha256 AS package_sha256,
       lead.size AS package_size,
       p.repo_id AS repository_id,
       r.class AS repository_class,
       pr.key AS project_key,
       r.key AS repository_key,
       p.name AS lower_id,
       pv.version AS lower_version,
       sp.indexed_at,
       COALESCE(sp.index_error, '')::text AS index_error
  FROM nuget_symbol_package sp
  JOIN items i ON i.id = sp.item_id AND i.trashed_at IS NULL
  JOIN package_versions pv ON pv.id = sp.version_id
  JOIN items lead ON lead.id = pv.lead_item_id AND lead.trashed_at IS NULL
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project pr ON pr.id = r.project_id
 WHERE sp.item_id = sqlc.arg(item_id)::bigint;

-- name: NuGetLinkSymbolFile :many
-- In the transaction that published one extracted PDB as a generated item (the publication port, Q-STOR-182): the item is
-- linked to its version, so that it goes to the trash, comes back and is removed with the version as the version's other files
-- do (R-NUGET-007), and its key is recorded. A run that is retried writes the same row again. No row: the symbol package is
-- gone or in the trash since the job began, and the publication is rolled back. Its item stays locked, so a removal waits and then takes
-- the PDB along.
WITH pkg AS (
    SELECT sp.item_id, sp.version_id
      FROM nuget_symbol_package sp
      JOIN items i ON i.id = sp.item_id AND i.trashed_at IS NULL
     WHERE sp.item_id = sqlc.arg(package_item_id)::bigint
       FOR SHARE OF sp, i
), it AS (
    UPDATE items i SET version_id = pkg.version_id
      FROM pkg
     WHERE i.repo_id = sqlc.arg(repository_id)::bigint AND i.path = sqlc.arg(path)::text AND i.trashed_at IS NULL
       AND i.kind = 'file' AND i.generated
    RETURNING i.id
)
INSERT INTO nuget_symbol_file (repository_id, symbol_key, package_item_id, item_id, pdb_kind, checksum)
SELECT sqlc.arg(repository_id)::bigint, sqlc.arg(symbol_key)::text, sqlc.arg(package_item_id)::bigint, it.id,
       sqlc.arg(pdb_kind)::text, sqlc.narg(checksum)::bytea
  FROM it
ON CONFLICT (repository_id, symbol_key, package_item_id)
DO UPDATE SET item_id = EXCLUDED.item_id, pdb_kind = EXCLUDED.pdb_kind, checksum = EXCLUDED.checksum
RETURNING item_id;

-- name: NuGetFinishSymbolIndex :many
-- The end of an indexing run: the symbol package's row is locked and, unless an earlier run set it, indexed_at is set with
-- the reason the package could not be indexed (empty for none). A package that ended with an error keeps no key: its rows go,
-- and the generated items of its PDBs are removed by the same publication (R-NUGET-021). The row returned says whether this
-- run set it; none that the package is gone or in the trash.
WITH pkg AS (
    SELECT sp.item_id, sp.indexed_at
      FROM nuget_symbol_package sp
      JOIN items i ON i.id = sp.item_id AND i.trashed_at IS NULL
     WHERE sp.item_id = sqlc.arg(item_id)::bigint
       FOR UPDATE OF sp
), gone AS (
    DELETE FROM nuget_symbol_file sf
     USING pkg
     WHERE sf.package_item_id = pkg.item_id AND pkg.indexed_at IS NULL AND sqlc.arg(index_error)::text <> ''
), done AS (
    UPDATE nuget_symbol_package sp
       SET indexed_at = now(), index_error = NULLIF(sqlc.arg(index_error)::text, '')
      FROM pkg
     WHERE sp.item_id = pkg.item_id AND pkg.indexed_at IS NULL
    RETURNING sp.item_id
)
SELECT (SELECT count(*) FROM done) > 0 AS set_now FROM pkg;

-- name: NuGetSymbolFiles :many
-- The files of a symbol key in one repository (R-NUGET-021): the key's PDB in every version whose symbol package is indexed
-- without an error and not in the trash (the PDB goes there with it), the symbol package pushed first in front, so that no later
-- one replaces a file another package's users are served (Q-NUGET-267). checksums are the SHA-256 checksums the request names, NULL for a
-- request without checksums: a Portable PDB of another checksum is left out before the bound counts, so that no number of them hides the
-- right one. A key a debugger asks for is in a handful of versions; the bound keeps a key pushed in every version of a long history cheap.
SELECT p.name AS lower_id,
       pv.version AS lower_version,
       i.path,
       sf.pdb_kind,
       sf.checksum
  FROM nuget_symbol_file sf
  JOIN nuget_symbol_package sp ON sp.item_id = sf.package_item_id
  JOIN package_versions pv ON pv.id = sp.version_id
  JOIN packages p ON p.id = pv.package_id
  JOIN items i ON i.id = sf.item_id
 WHERE sf.repository_id = sqlc.arg(repository_id)::bigint AND sf.symbol_key = sqlc.arg(symbol_key)::text
   AND sp.indexed_at IS NOT NULL AND sp.index_error IS NULL
   AND pv.trashed_at IS NULL AND i.trashed_at IS NULL
   AND (sqlc.narg(checksums)::bytea[] IS NULL OR sf.pdb_kind <> 'portable' OR sf.checksum = ANY(sqlc.narg(checksums)::bytea[]))
 ORDER BY sp.item_id
 LIMIT 100;

-- name: NuGetItemPropertyValue :many
-- One property of an item: the kind and the checksum a remote recorded of a PDB it cached (R-NUGET-022).
SELECT value FROM item_properties WHERE item_id = sqlc.arg(item_id)::bigint AND key = sqlc.arg(key)::text;

-- name: NuGetSymbolPackagesUnreached :many
-- The task describe's selection (R-NUGET-021, Q-NUGET-181): symbol packages after the cursor that wait for their indexing (no
-- indexed_at, so no index_error either), are not in the trash and have no indexing job queued or running, in the order of their items,
-- at most row_limit, with their repository. Their job failed for good after its attempts, or a package was stored by SQL without one; a package whose push queued
-- its job is not selected while that job waits or runs. The pending rows are read through nuget_symbol_package_pending, the job by its
-- dedup key through job_one_active.
SELECT sp.item_id, i.repo_id AS repository_id
  FROM nuget_symbol_package sp
  JOIN items i ON i.id = sp.item_id AND i.trashed_at IS NULL
 WHERE sp.indexed_at IS NULL
   AND sp.item_id > sqlc.arg(after)::bigint
   AND NOT EXISTS (
       SELECT 1 FROM job j
        WHERE j.dedup_key = 'nuget-symbol-index:' || sp.item_id::text AND j.dedup_mode = 'exclusive'
          AND j.state IN ('queued', 'running', 'cancelling'))
 ORDER BY sp.item_id
 LIMIT sqlc.arg(row_limit)::int;

-- name: NuGetSymbolReindexBatch :many
-- One step of a repository's reindex (R-NUGET-025): the symbol packages of the repository after the cursor that wait for their
-- indexing or ended with index_error and are not in the trash, in the order of their items, at most row_limit. A package with index_error loses it and indexed_at, and
-- waits again from now on (pending_since); the rows are locked, so a run of the indexing job that finishes one meanwhile waits for
-- this transaction. The caller queues the indexing job of every row in the same transaction.
WITH sel AS (
    SELECT sp.item_id, sp.index_error IS NOT NULL AS failed
      FROM nuget_symbol_package sp
      JOIN items i ON i.id = sp.item_id AND i.trashed_at IS NULL
     WHERE i.repo_id = sqlc.arg(repository_id)::bigint
       AND sp.item_id > sqlc.arg(after)::bigint
       AND (sp.indexed_at IS NULL OR sp.index_error IS NOT NULL)
     ORDER BY sp.item_id
     LIMIT sqlc.arg(row_limit)::int
       FOR UPDATE OF sp
), cleared AS (
    UPDATE nuget_symbol_package sp
       SET indexed_at = NULL, index_error = NULL, pending_since = now()
      FROM sel
     WHERE sp.item_id = sel.item_id AND sel.failed
    RETURNING sp.item_id
)
SELECT sel.item_id, sel.failed::boolean AS failed FROM sel ORDER BY sel.item_id;

-- name: NuGetReindexRepositoryClass :many
-- The class of the NuGet repository a reindex job names; a job about any other repository finds nothing.
SELECT r.class::text AS class
  FROM repositories r
 WHERE r.id = sqlc.arg(repository_id)::bigint AND r.format = 'nuget';

-- name: NuGetSymbolIndexLag :many
-- quader_nuget_symbol_index_lag_seconds (R-NUGET-028, Q-NUGET-181): per local NuGet repository the age of the oldest symbol package
-- that waits for its indexing (no indexed_at; one that ended with index_error has indexed_at and does not count, nor does one in the
-- trash), measured from pending_since; 0 for a repository with none. The pending rows are read through nuget_symbol_package_pending, so the statement costs
-- the pending packages and the local NuGet repositories, not the indexed ones.
SELECT pr.key AS project_key,
       r.key AS repository_key,
       COALESCE(EXTRACT(EPOCH FROM now() - w.oldest), 0)::float8 AS lag_seconds
  FROM repositories r
  JOIN project pr ON pr.id = r.project_id
  LEFT JOIN (
      SELECT i.repo_id, min(sp.pending_since) AS oldest
        FROM nuget_symbol_package sp
        JOIN items i ON i.id = sp.item_id AND i.trashed_at IS NULL
       WHERE sp.indexed_at IS NULL
       GROUP BY i.repo_id
  ) w ON w.repo_id = r.id
 WHERE r.format = 'nuget' AND r.class = 'local'
 ORDER BY r.id;

-- name: NuGetRestoredSymbolPackage :many
-- A symbol package a restore brought back (storage.md R-STOR-023), when the package of its version is stored: the repository of its
-- indexing job, and whether it waits for that job. No row: the version's .nupkg is gone or in the trash.
SELECT p.repo_id AS repository_id, (sp.indexed_at IS NULL)::boolean AS waits
  FROM nuget_symbol_package sp
  JOIN package_versions pv ON pv.id = sp.version_id AND pv.trashed_at IS NULL
  JOIN items lead ON lead.id = pv.lead_item_id AND lead.trashed_at IS NULL
  JOIN packages p ON p.id = pv.package_id
 WHERE sp.item_id = sqlc.arg(item_id)::bigint;
