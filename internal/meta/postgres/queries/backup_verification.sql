-- Queries of the record of `quader backup verify` (R-BAK-019, Q-BAK-85). The verify pod inserts one row at the end of a verification
-- with the replicas' runtime login and deletes the rows older than backup.run_history; the replicas read them for the API, the summary
-- and the gauges. The backup's own login may read the table, not write it (H-555): its INSERT fails with SQLSTATE 42501.

-- name: InsertBackupVerification :exec
-- Both times are the database's: finished_at is now(), started_at now() less the duration the pod measured, so a pod's clock never
-- decides and the order of the two holds.
INSERT INTO backup_verification (id, trigger, scope, deep, target, pod, job_name, quader_version, state, newest_backup_id,
                                 newest_snapshot_at, complete_backups, findings_count, result, error, started_at, finished_at)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(trigger)::text, sqlc.arg(scope)::text, sqlc.arg(deep)::boolean, sqlc.arg(target)::text,
        sqlc.arg(pod)::text, NULLIF(sqlc.arg(job_name)::text, ''), sqlc.arg(quader_version)::text, sqlc.arg(state)::text,
        NULLIF(sqlc.arg(newest_backup_id)::text, ''), NULLIF(sqlc.arg(newest_snapshot_at)::text, '')::timestamptz,
        sqlc.arg(complete_backups)::int, sqlc.arg(findings_count)::bigint, NULLIF(sqlc.arg(result)::text, '')::jsonb,
        NULLIF(sqlc.arg(error)::text, '')::jsonb, now() - make_interval(secs => sqlc.arg(duration_secs)::float8), now());

-- name: DeleteOldBackupVerifications :execrows
-- backup.run_history, the history of backup_run: the next verification deletes the rows older than it.
DELETE FROM backup_verification WHERE finished_at < now() - make_interval(secs => sqlc.arg(history_secs)::float8);

-- name: ListBackupVerifications :many
-- Newest first, keyset after (cursor_at, cursor_id) when has_cursor (R-API-050). The empty string is no filter.
SELECT * FROM backup_verification
 WHERE (sqlc.arg(state)::text = '' OR state = sqlc.arg(state)::text)
   AND (sqlc.arg(trigger)::text = '' OR trigger = sqlc.arg(trigger)::text)
   AND (NOT sqlc.arg(has_cursor)::boolean OR (finished_at, id) < (sqlc.arg(cursor_at)::text::timestamptz, sqlc.arg(cursor_id)::text::uuid))
 ORDER BY finished_at DESC, id DESC
 LIMIT sqlc.arg(row_limit)::int;

-- name: CountBackupVerifications :one
SELECT count(*)::bigint FROM backup_verification
 WHERE (sqlc.arg(state)::text = '' OR state = sqlc.arg(state)::text)
   AND (sqlc.arg(trigger)::text = '' OR trigger = sqlc.arg(trigger)::text);

-- name: LastBackupVerification :many
-- The newest verification that ended completed or failed, for the gauges and the summary (R-BAK-014, Q-BAK-85); an interrupted one
-- (a drain) says nothing about the target. One row of a small table, by its index.
SELECT * FROM backup_verification
 WHERE state IN ('completed', 'failed')
 ORDER BY finished_at DESC, id DESC
 LIMIT 1;

-- name: VerificationBlobHolders :many
-- The blobs a page of verifications names in its findings, as the installation holds them now (R-UI-283): a person knows a blob by the
-- files that hold it, never by its digest. Per digest its size (-1 when the installation no longer stores it), how many items hold it
-- and the first of them (project, repository, path; empty strings when none does).
SELECT d.sha256::bytea AS sha256,
       COALESCE(b.size, -1)::bigint AS size,
       (SELECT count(*) FROM items c WHERE c.blob_sha256 = d.sha256)::bigint AS item_count,
       COALESCE(f.project_key, '')::text AS project_key,
       COALESCE(f.repo_key, '')::text AS repo_key,
       COALESCE(f.path, '')::text AS path,
       COALESCE(f.trashed, false)::boolean AS trashed
  FROM unnest(sqlc.arg(digests)::bytea[]) AS d(sha256)
  LEFT JOIN blobs b ON b.sha256 = d.sha256
  LEFT JOIN LATERAL (
       SELECT p.key AS project_key, r.key AS repo_key, it.path, (it.trashed_at IS NOT NULL) AS trashed
         FROM items it
         JOIN repositories r ON r.id = it.repo_id
         JOIN project p ON p.id = r.project_id
        WHERE it.blob_sha256 = d.sha256
        ORDER BY (it.trashed_at IS NOT NULL), p.key, r.key, it.path
        LIMIT 1) f ON true
 ORDER BY 1;
