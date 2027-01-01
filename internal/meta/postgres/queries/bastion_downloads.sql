-- name: BastionSpooledEventsInsert :many
-- Keep the IDs of spooled download events once (R-BAS-039, 00184): returns the IDs that were not held, whose events the intake records;
-- an ID that was held is an event already recorded. ids and keep_until are parallel arrays.
INSERT INTO bastion_spooled_event (id, keep_until)
SELECT e.id::uuid, e.keep_until::timestamptz
  FROM (SELECT unnest(sqlc.arg(ids)::text[]) AS id, unnest(sqlc.arg(keep_until)::text[]) AS keep_until) AS e
ON CONFLICT (id) DO NOTHING
RETURNING id::text AS id;

-- name: BastionSpooledEventsPrune :execrows
-- Drop the IDs whose events a delivery again would find expired (00184).
DELETE FROM bastion_spooled_event WHERE keep_until < now();

-- name: BastionServedStamp :execrows
-- One report of the downloads a Bastion served from its cache (bastion.md R-BAS-140, 00205): a JSON array of {"repository", "sha256",
-- "n", "at"}, at already the main installation's time. A row names the repository the downloads were addressed to by its qualified
-- name; it counts only where the registration distributes that repository, and for a virtual repository in every member, recursively,
-- that the registration distributes too, as the Bastion resolves through no other member (authorization.md R-AUTHZ-043). Every live item
-- of those repositories that holds the content takes the count and the time, in item id order as the statistics buffer writes
-- (R-STOR-015), so the two never deadlock on each other's rows. The downloader stays unknown: a download through a Bastion names none.
WITH RECURSIVE r AS (
    SELECT d ->> 'repository' AS name, decode(d ->> 'sha256', 'hex') AS sha256, (d ->> 'n')::bigint AS n, (d ->> 'at')::timestamptz AS at
      FROM jsonb_array_elements(sqlc.arg(rows)::text::jsonb) AS d
), named AS (
    SELECT DISTINCT x.name, repo.id
      FROM r x
      JOIN project p ON p.key = split_part(x.name, '/', 1)
      JOIN repositories repo ON repo.project_id = p.id AND repo.key = split_part(x.name, '/', 2)
      JOIN repository_bastion rb ON rb.repository_id = repo.id AND rb.bastion_id = sqlc.arg(bastion_id)::text::uuid
), down (name, id) AS (
    SELECT name, id FROM named
  UNION
    SELECT down.name, m.member_id
      FROM down
      JOIN virtual_members m ON m.virtual_id = down.id
      JOIN repository_bastion rb ON rb.repository_id = m.member_id AND rb.bastion_id = sqlc.arg(bastion_id)::text::uuid
)
INSERT INTO item_download_stats (item_id, downloads, last_download_at, last_downloader)
SELECT i.id, sum(r.n)::bigint, max(r.at), NULL::uuid
  FROM r
  JOIN down ON down.name = r.name
  JOIN items i ON i.blob_sha256 = r.sha256 AND i.repo_id = down.id AND i.trashed_at IS NULL
 GROUP BY i.id
 ORDER BY i.id
ON CONFLICT (item_id) DO UPDATE
   SET downloads = item_download_stats.downloads + EXCLUDED.downloads,
       last_download_at = greatest(item_download_stats.last_download_at, EXCLUDED.last_download_at),
       last_downloader = CASE WHEN item_download_stats.last_download_at IS NULL
                                OR EXCLUDED.last_download_at >= item_download_stats.last_download_at
                              THEN EXCLUDED.last_downloader ELSE item_download_stats.last_downloader END;

-- name: BastionServedNote :exec
-- A registration reported its served downloads at reported_at, the main installation's time of receipt, and lost one at lost_at, its
-- judgement of that time, or none (00205): the later of each stays. Times are RFC 3339 text, lost_at '' for none.
INSERT INTO bastion_served (bastion_id, reported_at, lost_at)
VALUES (sqlc.arg(bastion_id)::text::uuid, sqlc.arg(reported_at)::text::timestamptz, NULLIF(sqlc.arg(lost_at)::text, '')::timestamptz)
ON CONFLICT (bastion_id) DO UPDATE
   SET reported_at = greatest(bastion_served.reported_at, EXCLUDED.reported_at),
       lost_at = greatest(bastion_served.lost_at, EXCLUDED.lost_at);

-- name: BastionServedUnknown :many
-- The registrations that leave the downloads of a repository unknown to a rule of "not downloaded for N days" (R-BAS-140, storage.md
-- R-STOR-038): one that distributes the repository, is not disabled, has reported before, and last reported before overdue_before or lost
-- a download it served at or after window_start, the start of the rule's N days. A registration without a row never served from a cache.
-- The times are microseconds since the epoch, lost_us 0 for none.
SELECT pr.name::text AS bastion, (extract(epoch FROM bs.reported_at) * 1000000)::bigint AS reported_us,
       COALESCE((extract(epoch FROM bs.lost_at) * 1000000)::bigint, 0)::bigint AS lost_us
  FROM repository_bastion rb
  JOIN bastion b ON b.principal_id = rb.bastion_id
  JOIN principal pr ON pr.id = rb.bastion_id
  JOIN bastion_served bs ON bs.bastion_id = rb.bastion_id
 WHERE rb.repository_id = sqlc.arg(repo_id)::bigint
   AND b.disabled IS NULL
   AND (bs.reported_at < sqlc.arg(overdue_before)::text::timestamptz OR bs.lost_at >= sqlc.arg(window_start)::text::timestamptz)
 ORDER BY pr.name;

-- name: BastionUsageReportTake :many
-- Take the batch sequence of the stream of a registration's replica (R-BAS-016, 00382): one row, the time stored with it, when its number
-- is above the last one taken, none when the batch was taken before. Of two deliveries at the same moment the second waits for the first
-- and finds its number.
INSERT INTO bastion_usage_report AS r (bastion_id, stream, sequence, reported_at)
VALUES (sqlc.arg(bastion_id)::text::uuid, sqlc.arg(stream)::text::uuid, sqlc.arg(sequence)::bigint, now())
ON CONFLICT (bastion_id, stream) DO UPDATE
   SET sequence = EXCLUDED.sequence, reported_at = EXCLUDED.reported_at
 WHERE r.sequence < EXCLUDED.sequence
RETURNING r.reported_at::text AS stored_at;

-- name: BastionUsageReportStored :many
-- The stream's row when it is the one BastionUsageReportTake wrote with this number at this time: what a transaction whose commit got no
-- answer stored (Q-BAS-30161). The lock waits for that commit while it is under way.
SELECT r.sequence
  FROM bastion_usage_report r
 WHERE r.bastion_id = sqlc.arg(bastion_id)::text::uuid AND r.stream = sqlc.arg(stream)::text::uuid
   AND r.sequence = sqlc.arg(sequence)::bigint AND r.reported_at = sqlc.arg(stored_at)::text::timestamptz
   FOR SHARE;

-- name: BastionUsageReportPrune :execrows
-- Drop the streams without a batch for older_than_secs seconds (bastions.downloads.max_age, 00382).
DELETE FROM bastion_usage_report WHERE reported_at < now() - make_interval(secs => sqlc.arg(older_than_secs)::float8);
