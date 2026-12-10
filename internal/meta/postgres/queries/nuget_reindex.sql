-- The re-parse of the reindex of a local NuGet repository (formats/nuget.md R-NUGET-025, Q-NUGET-182): the job nuget-reindex reads
-- every stored .nupkg again as a push reads it and rewrites the columns of nuget_version the reading fills where they differ. The
-- symbol part of the same job is in nuget_symbols.sql.

-- name: NuGetReparseCount :one
-- The live versions of a repository: the total of the job's progress.
SELECT count(*)::bigint
  FROM nuget_version nv
  JOIN package_versions pv ON pv.id = nv.version_id
 WHERE nv.repository_id = sqlc.arg(repository_id)::bigint
   AND pv.trashed_at IS NULL;

-- name: NuGetReparseBatch :many
-- The next live versions of a repository after the cursor, in version id order, at most row_limit: the stored row as the re-parse
-- compares it, and the blob of the .nupkg (the lead item) it reads. A version without a lead item has no package to read and is not
-- returned.
SELECT nv.version_id,
       nv.lower_id,
       pv.version AS lower_version,
       nv.declared_id,
       nv.original_version,
       nv.sort_key,
       nv.is_prerelease,
       nv.is_semver2,
       nv.package_types,
       nv.metadata::text AS metadata,
       i.blob_sha256,
       b.size
  FROM nuget_version nv
  JOIN package_versions pv ON pv.id = nv.version_id
  JOIN items i ON i.id = pv.lead_item_id
  JOIN blobs b ON b.sha256 = i.blob_sha256
 WHERE nv.repository_id = sqlc.arg(repository_id)::bigint
   AND nv.version_id > sqlc.arg(after)::bigint
   AND pv.trashed_at IS NULL
 ORDER BY nv.version_id
 LIMIT sqlc.arg(row_limit)::int;

-- name: NuGetReparseWrite :execrows
-- Rewrites what the reading of a stored package fills (R-NUGET-025): the declared ID, the version as written, the order, the
-- classification, the package types, the metadata and the search document, weighted as NuGetInsertVersion weights it. The deprecation
-- member of the metadata is not of the package (R-NUGET-036): the one the row holds when the statement runs is kept, so a deprecation
-- set while the package was read is not lost. The listing, the publish time and the origin are not touched.
UPDATE nuget_version nv
   SET declared_id      = sqlc.arg(declared_id)::text,
       original_version = sqlc.arg(original_version)::text,
       sort_key         = sqlc.arg(sort_key)::bytea,
       is_prerelease    = sqlc.arg(is_prerelease)::boolean,
       is_semver2       = sqlc.arg(is_semver2)::boolean,
       package_types    = sqlc.arg(package_types)::text[],
       metadata         = CASE WHEN nv.metadata ? 'deprecation'
                               THEN jsonb_set(sqlc.arg(metadata)::text::jsonb, '{deprecation}', nv.metadata -> 'deprecation')
                               ELSE sqlc.arg(metadata)::text::jsonb END,
       search_doc       = setweight(to_tsvector('simple', sqlc.arg(id_tokens)::text), 'A')
                          || setweight(to_tsvector('simple', sqlc.arg(title)::text || ' ' || sqlc.arg(tags)::text), 'B')
                          || setweight(to_tsvector('simple', sqlc.arg(authors)::text || ' ' || sqlc.arg(summary)::text), 'C')
                          || setweight(to_tsvector('simple', sqlc.arg(description)::text), 'D'),
       search_fields    = NULLIF(sqlc.arg(search_fields)::text, '')::jsonb
 WHERE nv.version_id = sqlc.arg(version_id)::bigint
   AND nv.repository_id = sqlc.arg(repository_id)::bigint;

-- name: NuGetReparseBump :many
-- Raises the revision of the packages whose versions a step rewrote (R-ARCH-009), so no rendition cached under the old revision is
-- served again (R-ARCH-012). Answers the names raised.
UPDATE packages
   SET rev_seq = rev_seq + 1
 WHERE repo_id = sqlc.arg(repository_id)::bigint
   AND name = ANY(sqlc.arg(names)::text[])
RETURNING name;
