-- The task remote-cache-cleanup (storage.md R-STOR-045): the cached files of a remote repository whose last use is older than the
-- repository's remote.cache.unusedRetentionHours.

-- name: RemoteCacheUnused :many
-- The cached file items of a remote repository whose last use is before the cut-off, in path order after a cursor. The last use is the
-- latest of the item's creation, its last download (R-STOR-015) and the creation of the repository's newest allowing delivery rule:
-- an allow is a use, so a file that waited for its decision is not removed just after it (remote-curation.md R-CUR-016). A file an
-- examination row names is left to the examination's own retention (R-CUR-016), and the layer that is the image scanning's database
-- in use is never a candidate (vuln_image_database_in_use, migration 00089, Q-VULN-190): the workers read it through the item store,
-- which is no download.
WITH allowed AS (
  SELECT COALESCE(max(r.created_at), '-infinity'::timestamptz) AS at
    FROM remote_delivery_rules r
   WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.effect = 'allow'
), examined AS (
  SELECT DISTINCT unnest(x.files) AS path
    FROM remote_examinations x
   WHERE x.repo_id = sqlc.arg(repo_id)::bigint
)
SELECT i.path::text AS path
  FROM items i
  CROSS JOIN allowed a
  LEFT JOIN item_download_stats s ON s.item_id = i.id
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NULL
   AND i.path > sqlc.arg(after_path)::text
   AND GREATEST(i.created_at, COALESCE(s.last_download_at, i.created_at), a.at) < sqlc.arg(before)::text::timestamptz
   AND NOT EXISTS (SELECT 1 FROM examined e WHERE e.path = i.path)
   AND NOT vuln_image_database_in_use(i.blob_sha256)
 ORDER BY i.path
 LIMIT sqlc.arg(max_rows)::int;
