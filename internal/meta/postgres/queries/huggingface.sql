-- The Hugging Face side of the package view (formats/huggingface.md R-HF-014): the statements behind
-- internal/formatdata/huggingface. The format has no side tables; its screens read the metadata documents a remote stored
-- (the refs, the model infos, the pages of a commit's listing) from the remote's cache entries.

-- name: HuggingFaceStoredDocuments :many
-- The metadata documents the repository of the given version stores whose path lies in [lower, upper), with the blob of each, in the
-- order of their path and variant, at most max_rows. A document the upstream deleted stays stored and is listed (R-REPO-029).
SELECT e.path::text AS path,
       e.variant::text AS variant,
       e.validated_at,
       e.blob_sha256,
       b.size
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN remote_cache_entries e ON e.repo_id = p.repo_id
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE pv.id = sqlc.arg(version_id)::bigint AND e.kind = 'metadata'
   AND e.path >= sqlc.arg(lower)::text COLLATE "C" AND e.path < sqlc.arg(upper)::text COLLATE "C"
 ORDER BY e.path, e.variant
 LIMIT sqlc.arg(max_rows)::int;

-- name: HuggingFaceVersionFile :many
-- The live file of the given version at the given path, with its blob and size: a commit's model card (formats/huggingface.md
-- R-HF-018). At most one row: a version holds one item per path.
SELECT i.blob_sha256, b.size
  FROM items i
  JOIN blobs b ON b.sha256 = i.blob_sha256
 WHERE i.version_id = sqlc.arg(version_id)::bigint AND i.path = sqlc.arg(path)::text AND i.kind = 'file' AND i.trashed_at IS NULL
 LIMIT 1;

-- name: HuggingFaceRepoDocuments :many
-- The metadata documents the repository repo_id stores whose path lies in [lower, upper), as HuggingFaceStoredDocuments lists them: the
-- commit of a commit's first file reads what the remote stored before it (R-HF-014).
SELECT e.path::text AS path,
       e.variant::text AS variant,
       e.validated_at,
       e.blob_sha256,
       b.size
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.kind = 'metadata'
   AND e.path >= sqlc.arg(lower)::text COLLATE "C" AND e.path < sqlc.arg(upper)::text COLLATE "C"
 ORDER BY e.path, e.variant
 LIMIT sqlc.arg(max_rows)::int;

-- name: HuggingFaceVersionAttributes :many
-- The attributes of the given versions as the format recorded them: a commit's origin (R-HF-014).
SELECT pv.id, COALESCE(pv.attributes, '{}'::jsonb)::text AS attributes
  FROM package_versions pv
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);
