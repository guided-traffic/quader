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
