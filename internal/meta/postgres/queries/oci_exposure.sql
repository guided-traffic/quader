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
