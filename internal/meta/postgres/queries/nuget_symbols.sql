-- The statements of the symbol server (internal/formatdata/nuget; R-NUGET-020, R-NUGET-021, R-NUGET-022, Q-NUGET-11): the
-- indexing job of a symbol package, the lookup of a symbol key, and the checksum a remote recorded of a cached PDB. The push's
-- own statement, NuGetInsertSymbolPackage, is in nuget_local.sql: it runs in the transaction of the push.

-- name: NuGetSymbolPackageForIndex :many
-- What the indexing job of one symbol package reads: the stored .snupkg (its blob and size), the repository and the ID and
-- version of the package it belongs to, and the indexing state. No row: the version (or its symbol package) is gone, and the job
-- has nothing to do.
SELECT sp.item_id,
       i.blob_sha256,
       i.size,
       p.repo_id AS repository_id,
       r.class AS repository_class,
       pr.key AS project_key,
       r.key AS repository_key,
       p.name AS lower_id,
       pv.version AS lower_version,
       sp.indexed_at,
       COALESCE(sp.index_error, '')::text AS index_error
  FROM nuget_symbol_package sp
  JOIN items i ON i.id = sp.item_id
  JOIN package_versions pv ON pv.id = sp.version_id
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project pr ON pr.id = r.project_id
 WHERE sp.version_id = sqlc.arg(version_id)::bigint;

-- name: NuGetLinkSymbolFile :many
-- In the transaction that published one extracted PDB as a generated item (the publication port, Q-STOR-182): the item is
-- linked to its version, so that it goes to the trash, comes back and is removed with the version as the version's other files
-- do (R-NUGET-007), and its key is recorded. A run that is retried writes the same row again. No row: the symbol package is
-- gone (its version was removed while the job ran), and the publication is rolled back.
WITH pkg AS (
    SELECT version_id FROM nuget_symbol_package WHERE version_id = sqlc.arg(version_id)::bigint FOR SHARE
), it AS (
    UPDATE items i SET version_id = pkg.version_id
      FROM pkg
     WHERE i.repo_id = sqlc.arg(repository_id)::bigint AND i.path = sqlc.arg(path)::text AND i.trashed_at IS NULL
       AND i.kind = 'file' AND i.generated
    RETURNING i.id
)
INSERT INTO nuget_symbol_file (repository_id, symbol_key, version_id, item_id, pdb_kind, checksum)
SELECT sqlc.arg(repository_id)::bigint, sqlc.arg(symbol_key)::text, sqlc.arg(version_id)::bigint, it.id,
       sqlc.arg(pdb_kind)::text, sqlc.narg(checksum)::bytea
  FROM it
ON CONFLICT (repository_id, symbol_key, version_id)
DO UPDATE SET item_id = EXCLUDED.item_id, pdb_kind = EXCLUDED.pdb_kind, checksum = EXCLUDED.checksum
RETURNING item_id;

-- name: NuGetFinishSymbolIndex :many
-- The end of an indexing run: the symbol package's row is locked and, unless an earlier run set it, indexed_at is set with
-- the reason the package could not be indexed (empty for none). A package that ended with an error keeps no key: its rows go,
-- and the generated items of its PDBs are removed by the same publication (R-NUGET-021). The row returned says whether this
-- run set it; none that the package is gone.
WITH pkg AS (
    SELECT version_id, indexed_at FROM nuget_symbol_package WHERE version_id = sqlc.arg(version_id)::bigint FOR UPDATE
), gone AS (
    DELETE FROM nuget_symbol_file sf
     USING pkg
     WHERE sf.version_id = pkg.version_id AND pkg.indexed_at IS NULL AND sqlc.arg(index_error)::text <> ''
), done AS (
    UPDATE nuget_symbol_package sp
       SET indexed_at = now(), index_error = NULLIF(sqlc.arg(index_error)::text, '')
      FROM pkg
     WHERE sp.version_id = pkg.version_id AND pkg.indexed_at IS NULL
    RETURNING sp.version_id
)
SELECT (SELECT count(*) FROM done) > 0 AS set_now FROM pkg;

-- name: NuGetSymbolFiles :many
-- The files of a symbol key in one repository (R-NUGET-021): the key's PDB in every version whose symbol package is indexed
-- without an error and whose version and item are not in the trash, the newest version first (by precedence, the sort key of
-- R-NUGET-004), so that the serving picks the newest one the caller may read and whose checksum the request names. A key a
-- debugger asks for is in a handful of versions; the bound keeps a key pushed in every version of a long history cheap.
SELECT p.name AS lower_id,
       pv.version AS lower_version,
       i.path,
       sf.pdb_kind,
       sf.checksum
  FROM nuget_symbol_file sf
  JOIN nuget_symbol_package sp ON sp.version_id = sf.version_id
  JOIN nuget_version nv ON nv.version_id = sf.version_id
  JOIN package_versions pv ON pv.id = sf.version_id
  JOIN packages p ON p.id = pv.package_id
  JOIN items i ON i.id = sf.item_id
 WHERE sf.repository_id = sqlc.arg(repository_id)::bigint AND sf.symbol_key = sqlc.arg(symbol_key)::text
   AND sp.indexed_at IS NOT NULL AND sp.index_error IS NULL
   AND pv.trashed_at IS NULL AND i.trashed_at IS NULL
 ORDER BY nv.sort_key DESC
 LIMIT 100;

-- name: NuGetItemPropertyValue :many
-- One property of an item: the kind and the checksum a remote recorded of a PDB it cached (R-NUGET-022).
SELECT value FROM item_properties WHERE item_id = sqlc.arg(item_id)::bigint AND key = sqlc.arg(key)::text;
