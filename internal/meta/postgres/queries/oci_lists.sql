-- The listings, the deletion cascade and the sweep of the OCI format's data port (internal/formatdata/oci;
-- R-OCI-015 to R-OCI-019). The package is a domain package and imports no driver types, so a digest travels as bytea
-- and a time as text cast to timestamptz.

-- name: OCITagPage :many
-- The tag items of an image name after a cursor path, in byte order (R-OCI-015). parent is "<name>/_tags", after_path "" or "<name>/_tags/<last>".
-- The order and the cursor are the name's, which items_children holds (item_name, 00364).
SELECT i.path
FROM items i
WHERE i.repo_id = sqlc.arg(repo_id)::bigint
  AND i.parent_path = sqlc.arg(parent)::text
  AND i.kind = 'file' AND i.trashed_at IS NULL
  AND item_name(i.path, i.parent_path) > item_name(sqlc.arg(after_path)::text, sqlc.arg(parent)::text)
ORDER BY item_name(i.path, i.parent_path)
LIMIT sqlc.arg(max_rows)::int;

-- name: OCIHoldsName :one
-- Whether the repository holds any live item below the image name: a tag, a manifest or a blob (R-OCI-015, the 404 of a name it
-- holds nothing of).
SELECT EXISTS (
  SELECT 1 FROM items
  WHERE repo_id = sqlc.arg(repo_id)::bigint
    AND parent_path IN (sqlc.arg(name)::text || '/_tags', sqlc.arg(name)::text || '/_manifests', sqlc.arg(name)::text || '/_blobs')
    AND kind = 'file' AND trashed_at IS NULL
)::boolean AS held;

-- name: OCICatalogNames :many
-- The image names of a repository that hold a manifest, in byte order after a cursor name (R-OCI-017). The catalog of the registry
-- root merges these per readable repository. A name whose manifests all lie in the trash can, which keeps their rows (R-OCI-007), is none:
-- one lookup per name in items_children, never joined to the table (OFFSET 0).
SELECT m.name::text AS name
FROM (SELECT DISTINCT name FROM oci_manifests WHERE repo_id = sqlc.arg(repo_id)::bigint) m
WHERE m.name > sqlc.arg(after)::text
  AND EXISTS (SELECT 1 FROM items i
               WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.parent_path = m.name || '/_manifests'
                 AND i.kind = 'file' AND i.trashed_at IS NULL OFFSET 0)
ORDER BY m.name
LIMIT sqlc.arg(max_rows)::int;

-- name: OCITagsPointingAt :many
-- The tag items of an image name whose content is the manifest with the digest: the tags a deletion of the manifest takes (R-OCI-018).
SELECT path
FROM items
WHERE repo_id = sqlc.arg(repo_id)::bigint
  AND parent_path = sqlc.arg(parent)::text
  AND kind = 'file' AND trashed_at IS NULL
  AND blob_sha256 = sqlc.arg(digest)::bytea
ORDER BY path;

-- name: OCISubjectManifests :many
-- The manifests of an image name whose subject is the digest: the referrers a deletion of the subject takes (R-OCI-018).
SELECT digest
FROM oci_manifests
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND subject = sqlc.arg(subject)::bytea
ORDER BY digest;

-- name: OCIDeleteManifest :execrows
-- The row of a manifest; its references go with it (the foreign key cascades, R-OCI-007).
DELETE FROM oci_manifests
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND digest = sqlc.arg(digest)::bytea;

-- name: OCIUnreferencedBlobs :many
-- The blob items of a repository that no manifest of their image name references and that are older than the cut-off, in path order
-- after a cursor (R-OCI-019). A blob that an upload session of the name holds a digest for and that is not finished is not a
-- candidate (the session is about to reference or has just committed it). name is the path without its last two segments.
SELECT i.path::text AS path,
       left(i.parent_path, length(i.parent_path) - 7)::text AS name,
       i.blob_sha256 AS digest
FROM items i
WHERE i.repo_id = sqlc.arg(repo_id)::bigint
  AND i.kind = 'file' AND i.trashed_at IS NULL
  AND right(i.parent_path, 7) = '/_blobs'
  AND i.path > sqlc.arg(after_path)::text
  AND i.created_at < sqlc.arg(before)::text::timestamptz
  AND NOT EXISTS (SELECT 1 FROM oci_references r
                  WHERE r.repo_id = i.repo_id AND r.name = left(i.parent_path, length(i.parent_path) - 7)
                    AND r.target = i.blob_sha256)
  AND NOT EXISTS (SELECT 1 FROM upload_sessions s
                  WHERE s.repo_id = i.repo_id AND s.binding = left(i.parent_path, length(i.parent_path) - 7)
                    AND s.digest = i.blob_sha256 AND s.state IN ('open', 'completing', 'assembled'))
ORDER BY i.path
LIMIT sqlc.arg(max_rows)::int;

-- name: OCIBlobStillUnreferenced :one
-- The sweep's re-check under the lock of the image name's package row, in the transaction that removes the blob item: no manifest
-- of the name references the digest and the item is the one the scan saw.
SELECT COALESCE(NOT EXISTS (SELECT 1 FROM oci_references r
                   WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.target = sqlc.arg(digest)::bytea)
   AND EXISTS (SELECT 1 FROM items i
               WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.path = sqlc.arg(path)::text AND i.kind = 'file'
                 AND i.trashed_at IS NULL AND i.blob_sha256 = sqlc.arg(digest)::bytea
                 AND i.created_at < sqlc.arg(before)::text::timestamptz)
   AND NOT EXISTS (SELECT 1 FROM upload_sessions s
                   WHERE s.repo_id = sqlc.arg(repo_id)::bigint AND s.binding = sqlc.arg(name)::text
                     AND s.digest = sqlc.arg(digest)::bytea AND s.state IN ('open', 'completing', 'assembled')), false)::boolean
  AS unreferenced;

-- name: OCIUnrecordedManifests :many
-- The manifests stored under an image name that have no row (Q-OCI-71): nobody knows which files they name, so oci-sweep leaves the name.
-- With trash those in the trash can count, since a restore brings them back; the range of the path is what the index items_trash filters by.
-- trash: reads the trashed rows.
SELECT f.path::text AS path, f.trashed::boolean AS trashed
FROM (SELECT i.blob_sha256, i.path, false AS trashed FROM items i
       WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.parent_path = sqlc.arg(name)::text || '/_manifests' AND i.kind = 'file'
         AND i.trashed_at IS NULL
      UNION ALL
      SELECT i.blob_sha256, i.path, true FROM items i
       WHERE sqlc.arg(trash)::boolean AND i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NOT NULL
         AND i.parent_path = sqlc.arg(name)::text || '/_manifests'
         AND i.path > sqlc.arg(name)::text || '/_manifests/' AND i.path < sqlc.arg(name)::text || '/_manifests0') f
WHERE NOT EXISTS (SELECT 1 FROM oci_manifests m
                  WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = sqlc.arg(name)::text AND m.digest = f.blob_sha256)
ORDER BY f.path, f.trashed;

-- name: OCIRemoteHeldTags :many
-- The tags of an image name a remote repository holds: its stored tag documents (`<name>/_tags/<tag>`, R-OCI-007), also those whose
-- document the upstream deleted, which stay served (repositories-and-proxy.md R-REPO-029, Q-REPO-494). The tags list a remote serves
-- adds those the upstream's list lacks (R-OCI-024). The index remote_cache_entries_tag answers it.
SELECT e.tag::text AS tag
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text
   AND e.tag_name IS NOT NULL AND e.kind = 'metadata' AND e.variant = ''
 ORDER BY e.tag;

-- name: OCITagTargets :many
-- The manifests the tags at the paths point at: a local tag item's blob, or a remote's stored tag document (whose bytes are the
-- manifest). The removal of a manifest takes its attachment tags and the manifests they point at (signatures.md R-SIG-025).
SELECT i.path::text AS path, i.blob_sha256::bytea AS digest
  FROM items i
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.path = ANY(sqlc.arg(paths)::text[]) AND i.kind = 'file' AND i.trashed_at IS NULL
UNION ALL
SELECT e.path::text, e.blob_sha256::bytea
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = ANY(sqlc.arg(paths)::text[]) AND e.kind = 'metadata'
   AND e.blob_sha256 IS NOT NULL
   AND NOT EXISTS (SELECT 1 FROM items x WHERE x.repo_id = e.repo_id AND x.path = e.path AND x.kind = 'file' AND x.trashed_at IS NULL)
 ORDER BY 1;

-- name: OCIManifestTags :many
-- The live tags that lead to each given manifest (the three arrays name one each by their place: the repository's qualified name, the image
-- name and the digest): what a screen names a manifest by (R-OCI-007, R-UI-283). A row with an empty platform is a tag of the manifest
-- itself; one with a platform a tag of an index that lists it for that platform, left out where the index lists another manifest for the same
-- platform too, which the words would not tell apart. Local tags by the content of their items, a remote's by its stored tag documents; an
-- attachment tag names nothing. Of each manifest at most max_read tags are read, of at most as many indexes, its own before theirs, and only
-- these are ordered: numbered tags first, then the newest; at most max_tags of a manifest after the first skip and max_rows in all, the
-- first of each manifest before the second of any. Read by the digests (items_blob, remote_cache_entries_tag_digest,
-- oci_references_target) or by the name's tags (items_children).
WITH asked AS MATERIALIZED (
    SELECT DISTINCT k.repo, pr.id AS repo_id, k.name, k.digest
      FROM (SELECT unnest(sqlc.arg(repos)::text[]) AS repo, unnest(sqlc.arg(names)::text[]) AS name, unnest(sqlc.arg(digests)::bytea[]) AS digest) k
      JOIN project rp ON rp.key = split_part(k.repo, '/', 1)
      JOIN repositories pr ON pr.project_id = rp.id AND pr.key = split_part(k.repo, '/', 2)
     WHERE pr.format = 'oci'
), named AS (
    SELECT a.repo, a.name, a.digest, c.platform, c.tag, c.at
      FROM asked a
     CROSS JOIN LATERAL (
        SELECT h.platform, t.tag, t.at
          FROM (SELECT own.tagged::bytea AS tagged, ''::text AS platform FROM unnest(ARRAY[a.digest]) AS own (tagged)
                UNION ALL
                (SELECT r.manifest, r.platform
                   FROM oci_references r
                  WHERE r.repo_id = a.repo_id AND r.name = a.name AND r.target = a.digest AND r.kind = 'manifest'
                    AND r.platform <> '' AND r.platform <> 'unknown/unknown'
                    AND NOT EXISTS (SELECT 1 FROM oci_references t
                                     WHERE t.repo_id = r.repo_id AND t.name = r.name AND t.manifest = r.manifest AND t.platform = r.platform
                                       AND t.target <> r.target)
                  LIMIT sqlc.arg(max_read)::int)) h
         CROSS JOIN LATERAL (
            SELECT substr(i.path, length(a.name) + 8)::text AS tag, i.modified_at AS at
              FROM items i
             WHERE i.blob_sha256 = h.tagged AND i.repo_id = a.repo_id AND i.parent_path = a.name || '/_tags'
               AND i.kind = 'file' AND i.trashed_at IS NULL
            UNION ALL
            SELECT e.tag::text, e.fetched_at
              FROM remote_cache_entries e
             WHERE e.repo_id = a.repo_id AND e.tag_name = a.name AND e.blob_sha256 = h.tagged
               AND e.tag_name IS NOT NULL AND e.kind = 'metadata' AND e.variant = '') t
         WHERE t.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
         LIMIT sqlc.arg(max_read)::int) c
)
SELECT t.repo::text AS repo, t.name::text AS name, t.digest::bytea AS digest, t.platform::text AS platform, t.tag::text AS tag
  FROM (SELECT n.*, row_number() OVER (PARTITION BY n.repo, n.name, n.digest
                                       ORDER BY n.platform <> '', n.tag !~ '^v?[0-9]+(\.[0-9]+)*(-|$)', n.at DESC, n.tag, n.platform) AS place
          FROM named n) t
 WHERE t.place > sqlc.arg(skip)::bigint AND t.place <= sqlc.arg(skip)::bigint + sqlc.arg(max_tags)::bigint
 ORDER BY t.place, t.repo, t.name, t.digest
 LIMIT sqlc.arg(max_rows)::int;
