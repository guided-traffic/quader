-- The support bundles of R-OPS-027 (00269_support_bundles), read and written by internal/support only.

-- name: SupportBundleInsert :exec
-- A new bundle; collect_until and expires_at are written on the database's clock from support.collect_timeout and
-- support.bundle_retention_days.
INSERT INTO support_bundle (id, name, description, parameters, expected_parts, created_by, collect_until, expires_at)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(name)::text, sqlc.arg(description)::text, sqlc.arg(parameters)::jsonb,
        sqlc.arg(expected_parts)::text[], sqlc.arg(created_by)::text::uuid,
        now() + make_interval(secs => sqlc.arg(collect_secs)::float8),
        now() + make_interval(days => sqlc.arg(retention_days)::int));

-- name: SupportBundleList :many
-- Every bundle, newest first, with the bytes of its parts.
SELECT b.id::text AS id, b.name, b.description, b.state, b.created_at, b.created_by::text AS created_by, b.expires_at,
       b.completed_at, b.collect_until,
       COALESCE((SELECT sum(p.size_bytes) FROM support_bundle_part p WHERE p.bundle_id = b.id), 0)::int8 AS size_bytes
  FROM support_bundle b
 ORDER BY b.created_at DESC, b.id DESC;

-- name: SupportBundleGet :many
-- One bundle with its parameters and expected parts; no row for an unknown ID.
SELECT b.id::text AS id, b.name, b.description, b.parameters, b.expected_parts, b.state, b.created_at,
       b.created_by::text AS created_by, b.collect_until, b.completed_at, b.expires_at,
       (now() >= b.collect_until)::bool AS past_deadline
  FROM support_bundle b
 WHERE b.id = sqlc.arg(id)::text::uuid;

-- name: SupportBundleParts :many
-- The parts a bundle holds, by name.
SELECT p.name, p.blob_sha256, p.size_bytes, p.items, p.collected_at
  FROM support_bundle_part p
 WHERE p.bundle_id = sqlc.arg(bundle_id)::text::uuid
 ORDER BY p.name;

-- name: SupportBundlePartUpsert :execrows
-- Writes a part of a bundle that is still collecting; a part written again (a released collection job, a replica that heard the
-- change twice) replaces the one before, whose blob the update trigger releases. No row: the bundle is gone or no longer collecting.
INSERT INTO support_bundle_part (bundle_id, name, blob_sha256, size_bytes, items)
SELECT b.id, sqlc.arg(name)::text, sqlc.arg(blob_sha256)::bytea, sqlc.arg(size_bytes)::int8, sqlc.arg(items)::jsonb
  FROM support_bundle b
 WHERE b.id = sqlc.arg(bundle_id)::text::uuid AND b.state = 'collecting'
ON CONFLICT (bundle_id, name) DO UPDATE
   SET blob_sha256 = EXCLUDED.blob_sha256, size_bytes = EXCLUDED.size_bytes, items = EXCLUDED.items, collected_at = now();

-- name: SupportBundleCompleteIfReady :execrows
-- Turns a collecting bundle ready once the part cluster and every expected part exist.
UPDATE support_bundle b
   SET state = 'ready', completed_at = now()
 WHERE b.id = sqlc.arg(id)::text::uuid AND b.state = 'collecting'
   AND EXISTS (SELECT 1 FROM support_bundle_part p WHERE p.bundle_id = b.id AND p.name = 'cluster')
   AND NOT EXISTS (SELECT 1 FROM unnest(b.expected_parts) AS e(name)
                    WHERE NOT EXISTS (SELECT 1 FROM support_bundle_part p WHERE p.bundle_id = b.id AND p.name = e.name));

-- name: SupportBundleFinish :execrows
-- Ends a collecting bundle with the given state (partial after the deadline, failed when the cluster part could not be written).
UPDATE support_bundle
   SET state = sqlc.arg(state)::text, completed_at = now()
 WHERE id = sqlc.arg(id)::text::uuid AND state = 'collecting';

-- name: SupportBundleDelete :execrows
-- Deletes a bundle; its parts follow by the cascade, their blobs by the release trigger.
DELETE FROM support_bundle WHERE id = sqlc.arg(id)::text::uuid;

-- name: SupportBundleExpire :many
-- Deletes the bundles whose expiry has passed (the task support-bundle-expiry): the IDs deleted.
DELETE FROM support_bundle WHERE expires_at <= now()
RETURNING id::text AS id;

-- name: SupportBundleAwaiting :many
-- The collecting bundles that expect this replica's part and do not have it yet, before their deadline: the replica's catch-up after
-- the poll resynchronised the area support.
SELECT b.id::text AS id
  FROM support_bundle b
 WHERE b.state = 'collecting' AND now() < b.collect_until
   AND sqlc.arg(part)::text = ANY (b.expected_parts)
   AND NOT EXISTS (SELECT 1 FROM support_bundle_part p WHERE p.bundle_id = b.id AND p.name = sqlc.arg(part)::text);

-- name: SupportFailedJobs :many
-- The last 100 failed jobs for the cluster part: what ran and how it failed, never a job's arguments. The error is the worker's
-- scrubbed text (R-OPS-019).
SELECT j.id::text AS id, j.kind, j.queue, j.attempt, j.max_attempts, COALESCE(j.task, '')::text AS task,
       COALESCE(j.target_kind, '')::text AS target_kind, COALESCE(j.target_key, '')::text AS target_key,
       j.created_at, j.started_at, j.finished_at, j.error
  FROM job j
 WHERE j.state = 'failed'
 ORDER BY j.finished_at DESC NULLS LAST, j.id DESC
 LIMIT 100;

-- name: SupportTableSizes :many
-- The tables of Quader's schema with their bytes (indexes and TOAST included) and the planner's row estimate, largest first.
SELECT c.relname::text AS name, pg_catalog.pg_total_relation_size(c.oid)::int8 AS bytes, c.reltuples::float8 AS rows_estimate
  FROM pg_catalog.pg_class c
  JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = current_schema() AND c.relkind IN ('r', 'p') AND NOT c.relispartition
 ORDER BY 2 DESC, 1;

-- name: SupportSessions :many
-- Quader's sessions in this database (application_name quader:<replica>:<class>, R-ARCH-019): their state and what they wait for, with
-- the first 500 characters of the statement, which carries placeholders, never a bound value.
SELECT a.pid::int4 AS pid, a.application_name::text AS application_name, COALESCE(a.state, '')::text AS state,
       COALESCE(a.wait_event_type, '')::text AS wait_event_type, COALESCE(a.wait_event, '')::text AS wait_event,
       a.backend_start, a.xact_start, a.query_start, a.state_change, left(COALESCE(a.query, ''), 500)::text AS query
  FROM pg_catalog.pg_stat_activity a
 WHERE a.datname = current_database() AND a.application_name LIKE 'quader:%'
 ORDER BY a.application_name, a.pid;

-- name: SupportStatementsInstalled :one
-- Whether pg_stat_statements is installed in this database (the item slow-queries).
SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_extension WHERE extname = 'pg_stat_statements')::bool AS installed;
