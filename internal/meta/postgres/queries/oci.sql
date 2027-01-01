-- The reads of the OCI format's data port (internal/formatdata/oci; R-OCI-007, R-OCI-016, R-OCI-018). The package is a domain
-- package and imports no driver types, so a digest travels as bytea and a time as text cast to timestamptz. The writes and the
-- listings of the tags, the catalog and the sweep are written by the work package that fills the port.

-- name: OCIGetManifest :one
-- The row of a manifest of an image name (R-OCI-007).
SELECT repo_id, name, digest, media_type, artifact_type, subject, size, content_size, annotations, annotations_cut, created_at, attachment, receipt, image, layers_unread
FROM oci_manifests
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND digest = sqlc.arg(digest)::bytea;

-- name: OCIServeFacts :one
-- The first layer an image manifest's row records whose media type is one of the given (R-OCI-056, Q-OCI-346), an empty digest for none: a
-- manifest stored with a foreign layer is served, copied and restored by no path; whether the manifest waits for its layers
-- (signatures.md R-SIG-063); and whether it is a remote's top-level manifest whose signatures are fetched (the format's fetchesSignatures,
-- read from the row) and no fetch was ever queued for (R-SIG-026). No row for a manifest that is not recorded.
SELECT m.layers_unread,
       (NOT m.attachment AND NOT m.layers_unread
        AND (m.subject IS NULL OR m.image OR m.config_digest IS NOT NULL
             OR m.media_type IN ('application/vnd.oci.image.index.v1+json', 'application/vnd.docker.distribution.manifest.list.v2+json'))
        AND EXISTS (SELECT 1 FROM repositories r WHERE r.id = m.repo_id AND r.class = 'remote')
        AND NOT EXISTS (SELECT 1 FROM signature_fetches s WHERE s.repo_id = m.repo_id AND s.target = m.name || '@sha256:' || encode(m.digest, 'hex'))
        AND NOT EXISTS (SELECT 1 FROM oci_references x WHERE x.repo_id = m.repo_id AND x.name = m.name AND x.target = m.digest))::boolean AS signatures_unasked,
       COALESCE(f.digest, '')::text AS digest, COALESCE(f.media_type, '')::text AS media_type
FROM oci_manifests m
LEFT JOIN LATERAL (
  SELECT l ->> 'digest' AS digest, l ->> 'mediaType' AS media_type
  FROM jsonb_array_elements(COALESCE(m.blobs -> 'layers', '[]'::jsonb)) AS l
  WHERE l ->> 'mediaType' = ANY (sqlc.arg(media_types)::text[])
  LIMIT 1) f ON true
WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = sqlc.arg(name)::text AND m.digest = sqlc.arg(digest)::bytea;

-- name: OCIListReferences :many
-- What a manifest names: its manifests and blobs (R-OCI-007).
SELECT target, kind, COALESCE(platform, '')::text AS platform
FROM oci_references
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND manifest = sqlc.arg(manifest)::bytea
ORDER BY kind, target;

-- name: OCIReferencedBy :many
-- The manifests of the name that name the target: the deletion of a manifest or a blob that another manifest still names is
-- refused (R-OCI-018).
SELECT manifest
FROM oci_references
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND target = sqlc.arg(target)::bytea
ORDER BY manifest;

-- name: OCISharedBlob :many
-- A live blob item of another image name of the repository with the content of the digest (Q-OCI-280): the item a remote links to a
-- name whose manifest names the digest, instead of fetching the blob again. items_blob finds the few items of one content; suffix is
-- "/_blobs/<digest>", own the requested name's own path.
SELECT path::text AS path
FROM items
WHERE blob_sha256 = sqlc.arg(blob)::bytea AND repo_id = sqlc.arg(repo_id)::bigint AND kind = 'file' AND trashed_at IS NULL
  AND right(path, char_length(sqlc.arg(suffix)::text)) = sqlc.arg(suffix)::text AND path <> sqlc.arg(own)::text
ORDER BY path
LIMIT 1;

-- name: OCIListReferrers :many
-- The manifests whose subject is the digest, in digest order after the cursor, optionally of one artifact type (R-OCI-016).
-- A NULL cursor starts at the first digest. A manifest in the trash can keeps its row (R-OCI-007) and is not listed.
SELECT repo_id, name, digest, media_type, artifact_type, subject, size, content_size, annotations, annotations_cut, created_at, attachment, receipt, image, layers_unread
FROM oci_manifests
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND subject = sqlc.arg(subject)::bytea
  AND (sqlc.arg(artifact_type)::text = '' OR artifact_type = sqlc.arg(artifact_type)::text)
  AND (sqlc.narg(after)::bytea IS NULL OR digest > sqlc.narg(after)::bytea)
  AND EXISTS (SELECT 1 FROM items i
              WHERE i.repo_id = oci_manifests.repo_id AND i.path = oci_manifests.name || '/_manifests/sha256:' || encode(oci_manifests.digest, 'hex')
                AND i.kind = 'file' AND i.trashed_at IS NULL)
ORDER BY digest
LIMIT sqlc.arg(max_rows)::int;
