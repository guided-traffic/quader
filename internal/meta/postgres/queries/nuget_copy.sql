-- The statements of a copy into a local NuGet repository (internal/formatdata/nuget; storage.md R-STOR-019, formats/nuget.md
-- R-NUGET-005, R-NUGET-020, R-NUGET-021): the target's rows are the source's, written in the copy's transaction.

-- name: NuGetCopySource :many
-- What a copy decides on of a source's live version: the ID and the version as its .nuspec declares them, the frameworks its
-- dependency groups name and the SHA-512 of its .nupkg (the lead item's blob). No row: the source keeps no NuGet row of the version,
-- or it is in the trash.
SELECT nv.declared_id, nv.original_version, b.sha512,
       ARRAY(SELECT g ->> 'targetFramework' FROM jsonb_array_elements(nv.metadata -> 'dependencyGroups') g
              WHERE g ? 'targetFramework')::text[] AS frameworks
  FROM nuget_version nv
  JOIN package_versions pv ON pv.id = nv.version_id AND pv.trashed_at IS NULL
  JOIN items i ON i.id = pv.lead_item_id AND i.trashed_at IS NULL
  JOIN blobs b ON b.sha256 = i.blob_sha256
 WHERE nv.version_id = sqlc.arg(version_id)::bigint;

-- name: NuGetCopyVersion :many
-- The NuGet row of a copied version: the source's, with the target's version and repository, origin copy and the target's clock. The
-- listing, the metadata (a deprecation with it) and the search document are the source's, the .nuspec being the same. Returns the
-- metadata, from which the store writes the dependency and runtime rows; no row: the source's row is gone.
INSERT INTO nuget_version (version_id, repository_id, lower_id, declared_id, original_version, sort_key, is_prerelease, is_semver2,
                           listed, published_at, package_types, metadata, search_doc, origin, search_fields)
SELECT sqlc.arg(version_id)::bigint, sqlc.arg(repository_id)::bigint, s.lower_id, s.declared_id, s.original_version, s.sort_key,
       s.is_prerelease, s.is_semver2, s.listed, sqlc.arg(published_at)::text::timestamptz, s.package_types, s.metadata,
       s.search_doc, 'copy', s.search_fields
  FROM nuget_version s
 WHERE s.version_id = sqlc.arg(source_version_id)::bigint
RETURNING metadata::text AS metadata;

-- name: NuGetCopySymbolPackage :many
-- The symbol package of a copied version, when the copy linked the source's .snupkg anew: its copy, with the source's indexing state.
-- A package that waits for its indexing waits from now on in the target, whose store queues its job. Returns the copy's item and whether it is indexed;
-- no row: the source has no symbol package among the items.
INSERT INTO nuget_symbol_package (version_id, item_id, indexed_at, index_error)
SELECT sqlc.arg(version_id)::bigint, m.target_item, s.indexed_at, s.index_error
  FROM nuget_symbol_package s
  JOIN (SELECT unnest(sqlc.arg(source_items)::bigint[]) AS source_item, unnest(sqlc.arg(target_items)::bigint[]) AS target_item) m
    ON m.source_item = s.item_id
 WHERE s.version_id = sqlc.arg(source_version_id)::bigint
RETURNING item_id, (indexed_at IS NOT NULL)::boolean AS indexed;

-- name: NuGetCopySymbolFiles :execrows
-- The keys of the copied PDBs, on their copies in the target, for the symbol package the target's version holds (R-NUGET-021): the
-- symbol server finds them by the key at once.
INSERT INTO nuget_symbol_file (repository_id, symbol_key, package_item_id, item_id, pdb_kind, checksum)
SELECT sqlc.arg(repository_id)::bigint, sf.symbol_key, tp.item_id, m.target_item, sf.pdb_kind, sf.checksum
  FROM nuget_symbol_file sf
  JOIN nuget_symbol_package sp ON sp.item_id = sf.package_item_id AND sp.version_id = sqlc.arg(source_version_id)::bigint
  JOIN (SELECT unnest(sqlc.arg(source_items)::bigint[]) AS source_item, unnest(sqlc.arg(target_items)::bigint[]) AS target_item) m
    ON m.source_item = sf.item_id
  JOIN nuget_symbol_package tp ON tp.version_id = sqlc.arg(version_id)::bigint
  JOIN items ti ON ti.id = tp.item_id AND ti.trashed_at IS NULL
ON CONFLICT (repository_id, symbol_key, package_item_id) DO NOTHING;

-- name: NuGetNuspecTarget :many
-- What the job nuget-nuspec-extract reads of a copied version (Q-NUGET-193): its .nupkg (the lead item's blob and size), the repository,
-- the ID and the version, and whether a live item holds the version's .nuspec already. No row: the version or its package is gone or in
-- the trash, and the job has nothing to do.
SELECT i.blob_sha256,
       i.size,
       p.repo_id AS repository_id,
       r.class AS repository_class,
       pr.key AS project_key,
       r.key AS repository_key,
       p.name AS lower_id,
       pv.version AS lower_version,
       EXISTS (SELECT 1 FROM items n
                WHERE n.repo_id = p.repo_id AND n.path = p.name || '/' || pv.version || '/' || p.name || '.nuspec'
                  AND n.trashed_at IS NULL)::bool AS has_nuspec
  FROM package_versions pv
  JOIN items i ON i.id = pv.lead_item_id AND i.trashed_at IS NULL
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project pr ON pr.id = r.project_id
 WHERE pv.id = sqlc.arg(version_id)::bigint AND pv.trashed_at IS NULL;
