-- The task remote-cache-cleanup (storage.md R-STOR-045): the cached files and the metadata entries of a remote repository whose last use
-- is older than the repository's remote.cache.unusedRetentionHours.

-- name: RemoteCacheRetention :many
-- The period in hours after which a remote repository's unused content is removed (remote.cache.unusedRetentionHours; 0 for none); no row
-- when the repository is gone or being deleted. A run reads it when it starts with the repository, and each batch again in the statement after it shared the
-- lock of the repository's settings (cluster.LockSettings), so it is the saved one to the batch's commit.
SELECT COALESCE(CASE WHEN (r.config -> 'remote' -> 'cache' ->> 'unusedRetentionHours') ~ '^[0-9]{1,5}$'
                     THEN (r.config -> 'remote' -> 'cache' ->> 'unusedRetentionHours')::int END, 0)::int AS retention_hours
FROM repositories r
WHERE r.id = sqlc.arg(repo_id)::bigint AND r.class = 'remote' AND r.lifecycle = 'active';

-- name: RemoteCacheUnused :many
-- The cached file items of a remote repository whose last use is before the cut-off, in path order after a cursor. The last use is the
-- latest of the item's creation, its last download (R-STOR-015) and the creation of the repository's newest allowing delivery rule:
-- an allow is a use, so a file that waited for its decision is not removed just after it (remote-curation.md R-CUR-016). A file an
-- examination row names is left to the examination's own retention (R-CUR-016), and the layer that is the image scanning's database
-- in use is never a candidate (vuln_image_database_in_use, migrations 00089 and 00238, Q-VULN-190): the workers read it through the item store,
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

-- name: RemoteCacheUnusedEntriesDelete :many
-- Deletes up to max_rows metadata entries of a remote repository whose last use is before the cut-off (repositories-and-proxy.md
-- R-REPO-046) and returns their paths and variants, whose rows the format then drops in the same transaction (storage.md R-STOR-045,
-- Q-STOR-787). The last use is the later of the entry's recorded use (last_used_at, which the replicas write in
-- batches) and the creation of the repository's newest allowing delivery rule, as for files; the caller's cut-off already allows for the
-- lag of the recorded use (Q-REPO-600). An entry at a path an examination row names and one whose blob is the image scanning's database in
-- use stay, as files do. A row a fill holds is skipped and taken by a later run. The blob's reference is released by the table's trigger,
-- so R-STOR-024 collects it. Deleted rows leave the candidates, so the caller repeats it until it returns fewer rows than asked.
WITH allowed AS (
  SELECT COALESCE(max(r.created_at), '-infinity'::timestamptz) AS at
    FROM remote_delivery_rules r
   WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.effect = 'allow'
), examined AS (
  SELECT DISTINCT unnest(x.files) AS path
    FROM remote_examinations x
   WHERE x.repo_id = sqlc.arg(repo_id)::bigint
), doomed AS (
  SELECT e.path, e.variant
    FROM remote_cache_entries e
    CROSS JOIN allowed a
   WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.kind = 'metadata'
     AND GREATEST(e.last_used_at, a.at) < sqlc.arg(before)::text::timestamptz
     AND NOT EXISTS (SELECT 1 FROM examined x WHERE x.path = e.path)
     AND NOT vuln_image_database_in_use(e.blob_sha256)
   ORDER BY e.path, e.variant
   LIMIT sqlc.arg(max_rows)::int
     FOR UPDATE OF e SKIP LOCKED
)
DELETE FROM remote_cache_entries e
 USING doomed d
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = d.path AND e.variant = d.variant
RETURNING e.path::text AS path, e.variant::text AS variant;

-- name: RemoteCacheDeletable :many
-- The job remote-cache-delete (repositories-and-proxy.md Q-REPO-505): the cached file items of a remote repository that is disabled, in
-- path order after a cursor, whatever their last use. The repository's row is read FOR SHARE in the batch's transaction, so a switch-on
-- waits for the batch and the next batch finds none: a repository that serves again loses no file. The files an examination row names
-- and the layer that is the image scanning's database in use are left, as remote-cache-cleanup leaves them.
WITH examined AS (
  SELECT DISTINCT unnest(x.files) AS path
    FROM remote_examinations x
   WHERE x.repo_id = sqlc.arg(repo_id)::bigint
)
SELECT i.path::text AS path
  FROM items i
  JOIN repositories r ON r.id = i.repo_id
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NULL
   AND i.path > sqlc.arg(after_path)::text
   AND r.class = 'remote' AND r.lifecycle = 'active' AND COALESCE((r.config->>'disabled')::boolean, false)
   AND NOT EXISTS (SELECT 1 FROM examined e WHERE e.path = i.path)
   AND NOT vuln_image_database_in_use(i.blob_sha256)
 ORDER BY i.path
 LIMIT sqlc.arg(max_rows)::int
   FOR SHARE OF r;

-- name: RemoteCacheStored :one
-- What a repository holds when its cache's deletion is asked for (Q-REPO-505, the event repository.cache_deleted): its untrashed files
-- and their logical bytes, the folded counter of R-STOR-003 plus the deltas the fold has not taken yet, as UpstreamRepositoryStored
-- reads them for the project upstream.
SELECT (COALESCE((SELECT ru.files FROM repository_usage ru WHERE ru.repo_id = sqlc.arg(repo_id)::bigint), 0)
        + COALESCE((SELECT sum(d.files) FROM storage_usage_deltas d WHERE d.repo_id = sqlc.arg(repo_id)::bigint), 0))::bigint AS files,
       (COALESCE((SELECT ru.logical_bytes FROM repository_usage ru WHERE ru.repo_id = sqlc.arg(repo_id)::bigint), 0)
        + COALESCE((SELECT sum(d.logical_bytes) FROM storage_usage_deltas d WHERE d.repo_id = sqlc.arg(repo_id)::bigint), 0))::bigint AS logical_bytes;

-- name: RemoteCacheDocumentsDrop :many
-- Deletes every metadata entry of a remote repository in the transaction of an update that changed a setting its documents were checked
-- with (repositories-and-proxy.md R-REPO-011, Q-REPO-720, catalog.Facts.UpstreamEvidence) and returns their paths and variants, whose
-- rows the format then drops in the same transaction. Unlike the cleanup it skips no row: it waits for a fill that holds one, so that no
-- document checked with the old value outlives the update. The cached artifacts stay. The blob's reference is released by the table's
-- trigger.
DELETE FROM remote_cache_entries
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND kind = 'metadata'
RETURNING path::text AS path, variant::text AS variant;
