-- Statements of the workers' load (operations-and-observability.md R-OPS-003) and of the background share across workers
-- (repositories-and-proxy.md R-REPO-055). Plain Go types only.

-- name: WorkerLoadReplicas :many
-- The live replicas that run jobs of a long queue, with their maximum per queue and the speed of their downloads. The heartbeat's age
-- and the age of the published speed are on PostgreSQL's clock; a speed older than fresh_secs is a replica that runs no download or
-- publishes none, and reads as 0.
SELECT r.instance_uid::text AS instance_uid, r.name, COALESCE(r.node, '')::text AS node, COALESCE(r.pool, '')::text AS pool,
       r.state, r.job_slots::text AS job_slots, COALESCE(d.bytes_per_second, 0)::bigint AS bytes_per_second,
       (COALESCE(jsonb_array_length(d.downloads), 0) + COALESCE(d.omitted, 0))::int AS downloads
  FROM replica r
  LEFT JOIN upstream_download_live d ON d.instance_uid = r.instance_uid
                                    AND d.written_at >= now() - make_interval(secs => sqlc.arg(fresh_secs)::float8)
 WHERE r.heartbeat_at >= now() - make_interval(secs => sqlc.arg(stale_secs)::float8) AND r.job_slots <> '{}'::jsonb
 ORDER BY r.started_at, r.name;

-- name: WorkerLoadBusy :many
-- The jobs each replica runs of the named queues, which are its busy slots: a claim sets locked_by before the run begins.
SELECT locked_by::text AS instance_uid, queue, count(*)::int AS busy
  FROM job
 WHERE state IN ('running', 'cancelling') AND queue = ANY(sqlc.arg(queues)::text[]) AND locked_by IS NOT NULL
 GROUP BY locked_by, queue;

-- name: WorkerLoadWaiting :many
-- The jobs of the named queues that wait for a slot: queued, and their time has come. A retry whose back-off runs waits for the clock,
-- not for a slot.
SELECT queue, count(*)::bigint AS waiting
  FROM job
 WHERE state = 'queued' AND queue = ANY(sqlc.arg(queues)::text[]) AND run_at <= now()
 GROUP BY queue;

-- name: BackgroundRuns :many
-- The running jobs of the named queues that work on a repository another replica works on too, by repository: own are the caller's, runs
-- are everybody's (R-REPO-055, Q-HA-585). A mirror's pass names its repository in its arguments, every other job by its target's id. The
-- partial index job_lease holds the running jobs alone, so the statement reads a few dozen rows.
SELECT b.repo_id::bigint AS repo_id, count(*) FILTER (WHERE b.locked_by = sqlc.arg(instance_uid)::text::uuid)::int AS own,
       count(*)::int AS runs
  FROM (SELECT COALESCE((j.args ->> 'repositoryId')::bigint, CASE WHEN j.target_key ~ '^[0-9]{1,18}$' THEN j.target_key::bigint END) AS repo_id,
               j.locked_by
          FROM job j
         WHERE j.state IN ('running', 'cancelling') AND j.queue = ANY(sqlc.arg(queues)::text[]) AND j.target_kind = 'repository') b
 WHERE b.repo_id IS NOT NULL
 GROUP BY b.repo_id
HAVING count(DISTINCT b.locked_by) FILTER (WHERE b.locked_by <> sqlc.arg(instance_uid)::text::uuid) > 0;
