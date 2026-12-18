-- The reads of the NuGet v2 feed (internal/formatdata/nuget/v2.go; formats/nuget.md R-NUGET-041, R-NUGET-042). The format decides
-- in Go which versions a request may see, what a $filter matches and how the answer is ordered; these statements read the rows it
-- decides on, each in one statement. A trashed version is left out (R-NUGET-005). A version's download count is the count of its
-- .nupkg, the lead item (R-STOR-015).

-- name: NuGetV2VersionsOf :many
-- Every stored version of the IDs named, ascending by ID and sort key, with the texts a $filter compares (the title, the description
-- and the tags of the metadata) and the version's download count.
SELECT p.name AS lower_id, nv.version_id, pv.version, pv.display_version, nv.declared_id, nv.listed, nv.is_prerelease, nv.is_semver2,
       nv.published_at,
       COALESCE(nv.metadata ->> 'title', '')::text AS title,
       COALESCE(nv.metadata ->> 'description', '')::text AS description,
       COALESCE(nv.metadata -> 'tags', '[]'::jsonb)::text AS tags,
       COALESCE(s.downloads, 0)::bigint AS downloads
  FROM packages p
  JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
  JOIN nuget_version nv ON nv.version_id = pv.id
  LEFT JOIN item_download_stats s ON s.item_id = pv.lead_item_id
 WHERE p.repo_id = sqlc.arg(repository_id)::bigint
   AND p.name = ANY(sqlc.arg(lower_ids)::text[])
 ORDER BY p.name, nv.sort_key;

-- name: NuGetV2VersionsAfter :many
-- The versions of a batch of a scan of the repository: every stored version of the first max_ids IDs after after_id in ID order
-- that hold one, with the columns of NuGetV2VersionsOf. An ID whose versions are all trashed takes no place in the batch, so a batch
-- of fewer than max_ids IDs is the last.
WITH ids AS (
    SELECT p.id, p.name
      FROM packages p
     WHERE p.repo_id = sqlc.arg(repository_id)::bigint
       AND p.name > sqlc.arg(after_id)::text
       AND EXISTS (SELECT 1 FROM package_versions pv JOIN nuget_version nv ON nv.version_id = pv.id
                    WHERE pv.package_id = p.id AND pv.trashed_at IS NULL)
     ORDER BY p.name
     LIMIT sqlc.arg(max_ids)::int
)
SELECT ids.name AS lower_id, nv.version_id, pv.version, pv.display_version, nv.declared_id, nv.listed, nv.is_prerelease,
       nv.is_semver2, nv.published_at,
       COALESCE(nv.metadata ->> 'title', '')::text AS title,
       COALESCE(nv.metadata ->> 'description', '')::text AS description,
       COALESCE(nv.metadata -> 'tags', '[]'::jsonb)::text AS tags,
       COALESCE(s.downloads, 0)::bigint AS downloads
  FROM ids
  JOIN package_versions pv ON pv.package_id = ids.id AND pv.trashed_at IS NULL
  JOIN nuget_version nv ON nv.version_id = pv.id
  LEFT JOIN item_download_stats s ON s.item_id = pv.lead_item_id
 ORDER BY ids.name, nv.sort_key;

-- name: NuGetV2Entries :many
-- What the v2 entries of the versions by id are written from: each version's row with its package types and metadata, its download
-- count, and the SHA-512 and the size of the blob of its lead item, the .nupkg (empty and 0 for a version without one).
SELECT p.name AS lower_id, nv.version_id, pv.version, pv.display_version, nv.declared_id, nv.listed, nv.is_prerelease, nv.is_semver2,
       nv.published_at, nv.package_types, nv.metadata::text AS metadata,
       COALESCE(s.downloads, 0)::bigint AS downloads,
       COALESCE(b.sha512, ''::bytea)::bytea AS sha512,
       COALESCE(b.size, 0)::bigint AS size
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN nuget_version nv ON nv.version_id = pv.id
  LEFT JOIN items i ON i.id = pv.lead_item_id
  LEFT JOIN blobs b ON b.sha256 = i.blob_sha256
  LEFT JOIN item_download_stats s ON s.item_id = pv.lead_item_id
 WHERE pv.id = ANY(sqlc.arg(version_ids)::bigint[])
   AND p.repo_id = sqlc.arg(repository_id)::bigint
   AND pv.trashed_at IS NULL;
