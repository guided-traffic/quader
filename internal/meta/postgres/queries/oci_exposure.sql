-- The manifest graph of one image name as the exposure of an endpoint reads it (formats/oci.md R-OCI-057, internal/formatdata/oci
-- exposed.go): the manifests with their subjects, the references they name and the tags, each read bounded (H-3341).

-- name: OCIExposureManifests :many
-- The recorded manifests of an image name with their subject and whether Quader wrote them as its attestation of an image (receipt), at
-- most max_rows (the primary key answers it).
SELECT m.digest, m.subject, m.receipt
FROM oci_manifests m
WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = sqlc.arg(name)::text
LIMIT sqlc.arg(max_rows)::int;

-- name: OCIExposureReferences :many
-- The references of the manifests of an image name: an index's children and an image's config and layers, at most max_rows.
SELECT r.manifest, r.target, r.kind::text AS kind
FROM oci_references r
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text
LIMIT sqlc.arg(max_rows)::int;

-- name: OCIExposureLocalTags :many
-- The live tag items of an image name of a local repository, attachment tags included, with the digest each holds, at most max_rows.
SELECT substr(t.path, length(sqlc.arg(name)::text) + 8)::text AS tag, t.blob_sha256 AS digest
FROM items t
WHERE t.repo_id = sqlc.arg(repo_id)::bigint AND t.parent_path = sqlc.arg(name)::text || '/_tags'
  AND t.kind = 'file' AND t.trashed_at IS NULL
LIMIT sqlc.arg(max_rows)::int;

-- name: OCIExposureRemoteTags :many
-- The stored tag documents of an image name of a remote repository with the digest each holds, at most max_rows (the index
-- remote_cache_entries_tag answers it).
SELECT e.tag::text AS tag, e.blob_sha256 AS digest
FROM remote_cache_entries e
WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text
  AND e.kind = 'metadata' AND e.variant = '' AND e.blob_sha256 IS NOT NULL
LIMIT sqlc.arg(max_rows)::int;

-- name: OCIWithheldContent :many
-- The files of a remote's images that name no tag and that no delivered tag holds, by item path (remote-curation.md Q-CUR-108150): of the
-- names, the stored manifests and blobs, the recorded manifests and the attachment tags, without what a delivered tag holds. tag_names,
-- digests and withheld are parallel arrays, one entry per tag that is no attachment tag, with the manifest it names. A tag holds its
-- manifest, what an index lists, every configuration and layer, and what is attached to one of these manifests: a referrer by its subject,
-- and what an attachment tag (sha256-<hex of the subject>) names. What a withheld tag names itself is no attachment of another tag's
-- manifest. An attachment tag is shown with its subject and the manifest it names. The references and attachments of the names are read
-- once, whatever the depth of the walk.
WITH RECURSIVE tagged AS (
    SELECT unnest(sqlc.arg(tag_names)::text[]) AS name, unnest(sqlc.arg(digests)::bytea[]) AS digest, unnest(sqlc.arg(withheld)::boolean[]) AS withheld
), attached AS MATERIALIZED (
    SELECT m.name::text AS name, m.subject, m.digest, NULL::text AS path
      FROM oci_manifests m
     WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = ANY(sqlc.arg(names)::text[]) AND m.subject IS NOT NULL
    UNION ALL
    SELECT e.tag_name::text, decode(substr(e.tag, 8, 64), 'hex'), e.blob_sha256, e.path::text
      FROM remote_cache_entries e
     WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = ANY(sqlc.arg(names)::text[])
       AND e.kind = 'metadata' AND e.variant = '' AND e.blob_sha256 IS NOT NULL
       AND e.tag ~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
), edge AS MATERIALIZED (
    SELECT r.name::text AS name, r.manifest AS holder, r.target AS digest, r.kind::text AS kind
      FROM oci_references r
     WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = ANY(sqlc.arg(names)::text[])
    UNION ALL
    SELECT a.name, a.subject, a.digest, 'manifest'
      FROM attached a
     WHERE NOT EXISTS (SELECT 1 FROM tagged t WHERE t.withheld AND t.name = a.name AND t.digest = a.digest)
), shown AS (
    SELECT t.name, t.digest, 'manifest'::text AS kind FROM tagged t WHERE NOT t.withheld
    UNION
    SELECT s.name, e.digest, e.kind
      FROM shown s
      JOIN edge e ON e.name = s.name AND e.holder = s.digest
     WHERE s.kind = 'manifest'
), stored AS (
    SELECT n.name, i.path::text AS path
      FROM unnest(sqlc.arg(names)::text[]) AS n(name)
     CROSS JOIN unnest(ARRAY['/_manifests', '/_blobs']) AS f(folder)
      JOIN items i ON i.repo_id = sqlc.arg(repo_id)::bigint AND i.parent_path = n.name || f.folder AND i.kind = 'file' AND i.trashed_at IS NULL
    UNION
    SELECT m.name::text, m.name || '/_manifests/sha256:' || encode(m.digest, 'hex')
      FROM oci_manifests m
     WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = ANY(sqlc.arg(names)::text[])
)
SELECT c.name::text AS name, c.path::text AS path
  FROM stored c
 WHERE NOT EXISTS (
           SELECT 1 FROM shown s
            WHERE s.name || CASE s.kind WHEN 'manifest' THEN '/_manifests/sha256:' ELSE '/_blobs/sha256:' END || encode(s.digest, 'hex') = c.path)
UNION ALL
SELECT a.name, a.path
  FROM attached a
 WHERE a.path IS NOT NULL
   AND NOT (EXISTS (SELECT 1 FROM shown s WHERE s.kind = 'manifest' AND s.name = a.name AND s.digest = a.subject)
            AND EXISTS (SELECT 1 FROM shown s WHERE s.kind = 'manifest' AND s.name = a.name AND s.digest = a.digest))
 ORDER BY 1, 2;
