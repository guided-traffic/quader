-- Queries of the job queue (R-ARCH-016). The jobs package is a domain package
-- and imports no driver, so every parameter is a plain Go type: identifiers
-- travel as text and are cast to uuid here, times are relative to the
-- database's clock (seconds from now()), and an optional value is the empty
-- string or zero. Statements that return at most one row are :many, so the
-- caller never meets the driver's no-rows error.

-- name: InsertJob :many
INSERT INTO job (id, kind, queue, args, priority, run_at, max_attempts, dedup_key, dedup_mode,
                 task, scheduled_for, target_kind, target_key, created_by, traceparent)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(kind)::text, sqlc.arg(queue)::text, sqlc.arg(args)::text::jsonb,
        sqlc.arg(priority)::smallint,
        now() + make_interval(secs => sqlc.arg(delay_secs)::float8),
        sqlc.arg(max_attempts)::int,
        NULLIF(sqlc.arg(dedup_key)::text, ''), NULLIF(sqlc.arg(dedup_mode)::text, ''),
        NULLIF(sqlc.arg(task)::text, ''),
        CASE WHEN sqlc.arg(scheduled_unix)::bigint = 0 THEN NULL ELSE to_timestamp(sqlc.arg(scheduled_unix)::bigint) END,
        NULLIF(sqlc.arg(target_kind)::text, ''), NULLIF(sqlc.arg(target_key)::text, ''),
        NULLIF(sqlc.arg(created_by)::text, '')::uuid, NULLIF(sqlc.arg(traceparent)::text, ''))
ON CONFLICT DO NOTHING
RETURNING *;

-- name: EnqueueCoalesced :many
-- The enqueue of a coalesce kind that merges no arguments, in one statement (Q-ARCH-384, Q-ARCH-1310): the insert of the key's waiting
-- job, or, when the key has one, that job FOR KEY SHARE with whether the enqueue asks for an earlier run time, whatever the waiting job's
-- mode. The run of a claimed job with a key takes its row FOR UPDATE first (AwaitJobEnqueuers, Q-ARCH-1313, Q-ARCH-1361), so it waits
-- for the enqueuer's commit and reads its change; enqueuers that share the row do not wait for each other, and only one that moves the
-- job updates it (AdjustWaitingJob). No row comes back when the insert met a waiting job that this statement's
-- snapshot does not hold yet; the caller runs it again, at last as InsertOrLockWaitingJob. A job that was claimed while the statement ran may
-- come back as queued: the caller asks JobIsQueued before it relies on the job.
WITH ins AS (
    INSERT INTO job (id, kind, queue, args, priority, run_at, max_attempts, dedup_key, dedup_mode,
                     task, scheduled_for, target_kind, target_key, created_by, traceparent)
    VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(kind)::text, sqlc.arg(queue)::text, sqlc.arg(args)::text::jsonb,
            sqlc.arg(priority)::smallint,
            now() + make_interval(secs => sqlc.arg(delay_secs)::float8),
            sqlc.arg(max_attempts)::int,
            sqlc.arg(dedup_key)::text, 'coalesce', NULL, NULL,
            NULLIF(sqlc.arg(target_kind)::text, ''), NULLIF(sqlc.arg(target_key)::text, ''),
            NULLIF(sqlc.arg(created_by)::text, '')::uuid, NULLIF(sqlc.arg(traceparent)::text, ''))
    ON CONFLICT DO NOTHING
    RETURNING *
), waiting AS (
    SELECT j.* FROM job j
     WHERE j.dedup_key = sqlc.arg(dedup_key)::text AND j.state = 'queued' AND NOT EXISTS (SELECT 1 FROM ins)
     LIMIT 1
       FOR KEY SHARE
)
SELECT ins.*, true AS created, false AS earlier FROM ins
UNION ALL
SELECT waiting.*, false AS created, waiting.run_at > now() + make_interval(secs => sqlc.arg(delay_secs)::float8) AS earlier FROM waiting;

-- name: FindActiveJobByKey :many
SELECT * FROM job
 WHERE dedup_key = sqlc.arg(dedup_key)::text AND state IN ('queued', 'running', 'cancelling')
 ORDER BY (state = 'queued') DESC, created_at
 LIMIT 1;

-- name: CountActiveJobsOfKindForTarget :one
-- The jobs of one kind for one target that are queued or running: the bound of the background downloads one remote repository has at
-- once (repositories-and-proxy.md R-REPO-065).
SELECT count(*)::int AS active FROM job
 WHERE kind = sqlc.arg(kind)::text AND target_key = sqlc.arg(target_key)::text AND state IN ('queued', 'running', 'cancelling');

-- name: FindRunningJobByKey :many
SELECT * FROM job
 WHERE dedup_key = sqlc.arg(dedup_key)::text AND state IN ('running', 'cancelling')
 LIMIT 1;

-- name: FindWaitingJobByKey :many
SELECT * FROM job
 WHERE dedup_key = sqlc.arg(dedup_key)::text AND state = 'queued'
 LIMIT 1;

-- name: JobKeyDue :one
-- Whether a job of the key runs, or waits to run within the given seconds (api-and-ui.md Q-API-28600). Each half reads one partial index
-- of the key.
SELECT (EXISTS (SELECT 1 FROM job
                 WHERE dedup_key = sqlc.arg(dedup_key)::text AND state IN ('running', 'cancelling'))
     OR EXISTS (SELECT 1 FROM job
                 WHERE dedup_key = sqlc.arg(dedup_key)::text AND state = 'queued'
                   AND run_at <= now() + make_interval(secs => sqlc.arg(within_secs)::float8)))::bool AS due;

-- name: InsertOrLockWaitingJob :many
-- The waiting job of a coalesce key, inserted, or the one that waits, locked until the transaction ends (Q-ARCH-131450). PostgreSQL inserts
-- or locks, whatever ends or is claimed meanwhile, so exactly one row comes back: the job of the given id when it was inserted. The claim
-- passes a locked job by. The update writes the row at every conflict, so any other enqueue of the key waits for this one's end, one that
-- only shares the job (EnqueueCoalesced) too.
INSERT INTO job (id, kind, queue, args, priority, run_at, max_attempts, dedup_key, dedup_mode,
                 target_kind, target_key, created_by, traceparent)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(kind)::text, sqlc.arg(queue)::text, sqlc.arg(args)::text::jsonb,
        sqlc.arg(priority)::smallint,
        now() + make_interval(secs => sqlc.arg(delay_secs)::float8),
        sqlc.arg(max_attempts)::int,
        sqlc.arg(dedup_key)::text, 'coalesce',
        NULLIF(sqlc.arg(target_kind)::text, ''), NULLIF(sqlc.arg(target_key)::text, ''),
        NULLIF(sqlc.arg(created_by)::text, '')::uuid, NULLIF(sqlc.arg(traceparent)::text, ''))
ON CONFLICT (dedup_key) WHERE dedup_key IS NOT NULL AND state = 'queued' DO UPDATE SET run_at = job.run_at
RETURNING *;

-- name: LastJobByKey :many
-- The newest job of a dedup key in any state: what an exclusive enqueue met when each job that refused it ended before it was read
-- (Q-ARCH-131450). A job stays for jobs.retention after its end, so the one that refused an insert is there.
SELECT * FROM job
 WHERE dedup_key = sqlc.arg(dedup_key)::text
 ORDER BY created_at DESC, id DESC
 LIMIT 1;

-- name: AdjustWaitingJob :many
-- Moves a waiting job to an earlier run time and replaces its arguments (Q-ARCH-384). LEAST keeps a run time that is earlier already;
-- with keep_retry a job that failed and waits for its retry, or for the object store with no attempt spent (WaitJob), keeps its run time,
-- its backoff (formats/debian.md Q-DEB-163); the arguments change only when set_args says so. A job that was claimed meanwhile is left
-- alone and no row comes back.
UPDATE job
   SET run_at = CASE WHEN sqlc.arg(keep_retry)::bool AND (attempt > 0 OR error IS NOT NULL) THEN run_at
                     ELSE LEAST(run_at, now() + make_interval(secs => sqlc.arg(delay_secs)::float8)) END,
       args = CASE WHEN sqlc.arg(set_args)::bool THEN sqlc.arg(args)::text::jsonb ELSE args END
 WHERE id = sqlc.arg(id)::text::uuid AND state = 'queued'
RETURNING *;

-- name: JobIsQueued :one
-- Whether a job still waits, in a statement of its own after EnqueueCoalesced shared its row (Q-ARCH-131440).
SELECT EXISTS (SELECT 1 FROM job WHERE id = sqlc.arg(id)::text::uuid AND state = 'queued') AS queued;

-- name: GetJob :many
SELECT * FROM job WHERE id = sqlc.arg(id)::text::uuid;

-- name: ClaimJobs :many
-- The claim of R-ARCH-016, one statement for every queue the replica has a free
-- worker slot in: queues[i] has slots[i] free slots. A job whose dedup key is held
-- by a running job stays queued (jobs with one key never run together). The rows are
-- taken FOR NO KEY UPDATE, which a coalesced enqueue's FOR KEY SHARE does not hold
-- back: a waiting job is claimed while enqueuers keep sharing it, and its run waits for
-- the ones that shared it before (AwaitJobEnqueuers, Q-ARCH-1313).
WITH next AS (
    SELECT picked.id
      FROM generate_series(1, cardinality(sqlc.arg(queues)::text[])) AS g(i)
     CROSS JOIN LATERAL (
        SELECT j.id FROM job j
         WHERE j.state = 'queued' AND j.queue = (sqlc.arg(queues)::text[])[g.i]
           AND j.kind = ANY(sqlc.arg(kinds)::text[])
           AND j.run_at <= now()
           AND (j.dedup_key IS NULL OR NOT EXISTS (
                  SELECT 1 FROM job r
                   WHERE r.dedup_key = j.dedup_key AND r.state IN ('running', 'cancelling')))
         ORDER BY j.priority, j.run_at
           FOR NO KEY UPDATE OF j SKIP LOCKED
         LIMIT (sqlc.arg(slots)::int[])[g.i]) AS picked
)
UPDATE job
   SET state = 'running', locked_by = sqlc.arg(locked_by)::text::uuid,
       locked_until = now() + make_interval(secs => sqlc.arg(lease_secs)::float8),
       attempt = job.attempt + 1, started_at = coalesce(job.started_at, now()),
       ran_by = sqlc.arg(locked_by)::text::uuid
  FROM next
 WHERE job.id = next.id
RETURNING job.*;

-- name: AwaitJobEnqueuers :exec
-- The start of a claimed job with a dedup key, whatever its mode (Q-ARCH-1313, Q-ARCH-1361): its row FOR UPDATE, which waits for every
-- coalesced enqueue that took the row FOR KEY SHARE before the claim and has not committed, so the run reads what each of them wrote.
-- The statement commits on its own; an enqueue that comes after the claim finds no waiting job and queues the next one.
SELECT id FROM job WHERE id = sqlc.arg(id)::text::uuid FOR UPDATE;

-- name: HeartbeatJobs :many
-- One statement extends the jobs the replica is running (R-ARCH-016): ids[i] is
-- a job it runs and attempts[i] the attempt it claimed. A row is extended only
-- while it is still that attempt, owned by the replica; rows the replica holds
-- but does not run (a claim whose result never arrived) are not extended and
-- expire to the reaper. The rows that come back are the jobs it still owns; a
-- listed job missing from them was lost, and one in state cancelling was
-- cancelled.
UPDATE job j
   SET locked_until = now() + make_interval(secs => sqlc.arg(lease_secs)::float8)
  FROM generate_series(1, cardinality(sqlc.arg(ids)::text[])) AS g(i)
 WHERE j.id = (sqlc.arg(ids)::text[])[g.i]::uuid AND j.attempt = (sqlc.arg(attempts)::int[])[g.i]
   AND j.locked_by = sqlc.arg(locked_by)::text::uuid AND j.state IN ('running', 'cancelling')
RETURNING j.id, j.state;

-- name: CompleteJob :execrows
UPDATE job
   SET state = 'succeeded', result = NULLIF(sqlc.arg(result)::text, '')::jsonb, error = NULL,
       locked_by = NULL, locked_until = NULL, finished_at = now()
 WHERE id = sqlc.arg(id)::text::uuid AND locked_by = sqlc.arg(locked_by)::text::uuid
   AND attempt = sqlc.arg(attempt)::int AND state IN ('running', 'cancelling');

-- name: EndJobCancelled :execrows
UPDATE job
   SET state = 'cancelled', error = NULLIF(sqlc.arg(error)::text, '')::jsonb,
       locked_by = NULL, locked_until = NULL, finished_at = now()
 WHERE id = sqlc.arg(id)::text::uuid AND locked_by = sqlc.arg(locked_by)::text::uuid
   AND attempt = sqlc.arg(attempt)::int AND state IN ('running', 'cancelling');

-- name: FailOrRetryJob :many
-- A handler failed. The job ends failed when the error is permanent or the
-- attempts are used up; otherwise it returns to queued after the backoff
-- min(2^attempt s, 1 h) +-20 % (R-ARCH-016). A coalesced job that would return
-- to queued while another waits ends cancelled, superseded; with hand_over the
-- waiting job gets its checkpoint (KindSpec.HandsOver). Handing over never waits
-- for a lock: a waiting job whose row an enqueue holds starts at the beginning.
-- A job in cancelling ends cancelled whatever the failure, as in ReleaseJob, and
-- hands nothing over (Q-ARCH-15530). outcome says which of these it was.
WITH cur AS (
    SELECT j.id, j.dedup_key, j.checkpoint,
           CASE WHEN j.state = 'cancelling' THEN 'cancelled'
                WHEN sqlc.arg(permanent)::bool OR j.attempt >= j.max_attempts THEN 'failed'
                WHEN j.dedup_key IS NOT NULL AND EXISTS (
                       SELECT 1 FROM job o WHERE o.dedup_key = j.dedup_key AND o.state = 'queued' AND o.id <> j.id)
                     THEN 'superseded'
                ELSE 'queued' END AS outcome
      FROM job j
     WHERE j.id = sqlc.arg(id)::text::uuid AND j.locked_by = sqlc.arg(locked_by)::text::uuid
       AND j.attempt = sqlc.arg(attempt)::int AND j.state IN ('running', 'cancelling')
       FOR UPDATE
), waiting AS (
    SELECT o.id, cur.checkpoint
      FROM cur JOIN job o ON o.dedup_key = cur.dedup_key AND o.state = 'queued' AND o.id <> cur.id
     WHERE sqlc.arg(hand_over)::bool AND cur.outcome = 'superseded' AND cur.checkpoint IS NOT NULL
       FOR NO KEY UPDATE OF o SKIP LOCKED
), handed AS (
    UPDATE job SET checkpoint = waiting.checkpoint FROM waiting WHERE job.id = waiting.id
)
UPDATE job
   SET state = CASE cur.outcome WHEN 'failed' THEN 'failed'::job_state WHEN 'superseded' THEN 'cancelled'::job_state
                                WHEN 'cancelled' THEN 'cancelled'::job_state ELSE 'queued'::job_state END,
       error = CASE cur.outcome WHEN 'superseded' THEN '{"code":"superseded"}'::jsonb
                                WHEN 'cancelled' THEN '{"code":"cancelled"}'::jsonb ELSE sqlc.arg(error)::text::jsonb END,
       run_at = CASE cur.outcome WHEN 'queued'
                  THEN now() + make_interval(secs => least(power(2, job.attempt)::float8, 3600) * (0.8 + 0.4 * random()))
                  ELSE job.run_at END,
       locked_by = NULL, locked_until = NULL,
       finished_at = CASE cur.outcome WHEN 'queued' THEN NULL ELSE now() END
  FROM cur
 WHERE job.id = cur.id
RETURNING job.state, job.attempt, cur.outcome::text AS outcome;

-- name: WaitJob :many
-- A handler failed for a reason that is the installation's and not the job's (KindSpec.Waits, Q-STOR-15330). The job returns to queued
-- with the attempts it had before the run, after a quarter of the time since the first such failure, at least 15 s and at most 10 min,
-- +-20 %, and at least four times the run's own duration, so that a waiting job holds a worker for a fifth of the time at most. Its error
-- says what it waits for, since when and how often it was tried; both go on from the error of the last try. Once at_most_secs (0: no
-- bound) have passed since then, the attempt counts as in FailOrRetryJob, and since and tries stay, so the bound does not begin anew.
-- A coalesced job behind which another waits ends superseded and hands its checkpoint over as there; a job in cancelling ends cancelled
-- as in ReleaseJob. was is the error the job was claimed
-- with: a write repeated after a lost answer meets another one and leaves the next run, which has the same attempt number, alone.
WITH cur AS (
    SELECT j.id, j.dedup_key, j.checkpoint, j.state, w.since, w.tries,
           sqlc.arg(at_most_secs)::float8 > 0 AND w.since <= now() - make_interval(secs => sqlc.arg(at_most_secs)::float8) AS counts,
           j.attempt >= j.max_attempts AS last,
           j.dedup_key IS NOT NULL AND EXISTS (
                  SELECT 1 FROM job o WHERE o.dedup_key = j.dedup_key AND o.state = 'queued' AND o.id <> j.id) AS behind
      FROM job j
     CROSS JOIN LATERAL (SELECT coalesce((j.error ->> 'since')::timestamptz, now()) AS since, coalesce((j.error ->> 'tries')::int, 0) + 1 AS tries) AS w
     WHERE j.id = sqlc.arg(id)::text::uuid AND j.locked_by = sqlc.arg(locked_by)::text::uuid
       AND j.attempt = sqlc.arg(attempt)::int AND j.state IN ('running', 'cancelling')
       AND j.error IS NOT DISTINCT FROM NULLIF(sqlc.arg(was)::text, '')::jsonb
       FOR UPDATE OF j
), decided AS (
    SELECT cur.*, CASE WHEN state = 'cancelling' THEN 'cancelled' WHEN counts AND last THEN 'failed' WHEN behind THEN 'superseded' WHEN counts THEN 'retried' ELSE 'waited' END AS outcome
      FROM cur
), waiting AS (
    SELECT o.id, decided.checkpoint
      FROM decided JOIN job o ON o.dedup_key = decided.dedup_key AND o.state = 'queued' AND o.id <> decided.id
     WHERE sqlc.arg(hand_over)::bool AND decided.outcome = 'superseded' AND decided.checkpoint IS NOT NULL
       FOR NO KEY UPDATE OF o SKIP LOCKED
), handed AS (
    UPDATE job SET checkpoint = waiting.checkpoint FROM waiting WHERE job.id = waiting.id
)
UPDATE job
   SET state = CASE decided.outcome WHEN 'failed' THEN 'failed'::job_state WHEN 'superseded' THEN 'cancelled'::job_state
                                    WHEN 'cancelled' THEN 'cancelled'::job_state ELSE 'queued'::job_state END,
       attempt = CASE decided.outcome WHEN 'waited' THEN job.attempt - 1 ELSE job.attempt END,
       error = CASE decided.outcome
                 WHEN 'superseded' THEN '{"code":"superseded"}'::jsonb
                 WHEN 'cancelled' THEN '{"code":"cancelled"}'::jsonb
                 ELSE CASE decided.outcome WHEN 'waited' THEN sqlc.arg(waiting_error)::text::jsonb ELSE sqlc.arg(failed_error)::text::jsonb END
                      || jsonb_build_object('since', to_char(decided.since AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), 'tries', decided.tries) END,
       run_at = CASE decided.outcome
                  WHEN 'waited' THEN now() + make_interval(secs => greatest(
                       least(greatest(extract(epoch FROM now() - decided.since)::float8 / 4, 15), 600) * (0.8 + 0.4 * random()),
                       4 * sqlc.arg(took_secs)::float8 * (1 + 0.2 * random())))
                  WHEN 'retried' THEN now() + make_interval(secs => least(power(2, job.attempt)::float8, 3600) * (0.8 + 0.4 * random()))
                  ELSE job.run_at END,
       locked_by = NULL, locked_until = NULL,
       finished_at = CASE WHEN decided.outcome IN ('waited', 'retried') THEN NULL ELSE now() END
  FROM decided
 WHERE job.id = decided.id
RETURNING decided.outcome::text AS outcome;

-- name: ReleaseJob :many
-- Release on shutdown (R-ARCH-016): the job returns to queued without counting
-- the interrupted attempt, keeping its checkpoint. A job in cancelling ends
-- cancelled instead. hand_over as in FailOrRetryJob.
WITH cur AS (
    SELECT j.id, j.dedup_key, j.checkpoint,
           CASE WHEN j.state = 'cancelling' THEN 'cancelled'
                WHEN j.dedup_key IS NOT NULL AND EXISTS (
                       SELECT 1 FROM job o WHERE o.dedup_key = j.dedup_key AND o.state = 'queued' AND o.id <> j.id)
                     THEN 'superseded'
                ELSE 'queued' END AS outcome
      FROM job j
     WHERE j.id = sqlc.arg(id)::text::uuid AND j.locked_by = sqlc.arg(locked_by)::text::uuid
       AND j.attempt = sqlc.arg(attempt)::int AND j.state IN ('running', 'cancelling')
       FOR UPDATE
), waiting AS (
    SELECT o.id, cur.checkpoint
      FROM cur JOIN job o ON o.dedup_key = cur.dedup_key AND o.state = 'queued' AND o.id <> cur.id
     WHERE sqlc.arg(hand_over)::bool AND cur.outcome = 'superseded' AND cur.checkpoint IS NOT NULL
       FOR NO KEY UPDATE OF o SKIP LOCKED
), handed AS (
    UPDATE job SET checkpoint = waiting.checkpoint FROM waiting WHERE job.id = waiting.id
)
UPDATE job
   SET state = CASE cur.outcome WHEN 'queued' THEN 'queued'::job_state ELSE 'cancelled'::job_state END,
       attempt = CASE cur.outcome WHEN 'queued' THEN job.attempt - 1 ELSE job.attempt END,
       error = CASE cur.outcome WHEN 'superseded' THEN '{"code":"superseded"}'::jsonb
                                WHEN 'cancelled' THEN '{"code":"cancelled"}'::jsonb ELSE job.error END,
       run_at = now(), locked_by = NULL, locked_until = NULL,
       finished_at = CASE cur.outcome WHEN 'queued' THEN NULL ELSE now() END
  FROM cur
 WHERE job.id = cur.id
RETURNING job.state;

-- name: ReapJobs :many
-- The reaper (R-ARCH-016): jobs whose lease ran out on the database's clock. The rows go to the hook of their kind (KindSpec.Reaped).
-- A superseded job of one of hand_over_kinds hands its checkpoint over as in FailOrRetryJob.
WITH expired AS (
    SELECT j.id, j.kind, j.dedup_key, j.checkpoint,
           CASE WHEN j.state = 'cancelling' THEN 'cancelled'
                WHEN j.attempt >= j.max_attempts THEN 'failed'
                WHEN j.dedup_key IS NOT NULL AND EXISTS (
                       SELECT 1 FROM job o WHERE o.dedup_key = j.dedup_key AND o.state = 'queued' AND o.id <> j.id)
                     THEN 'superseded'
                ELSE 'queued' END AS outcome
      FROM job j
     WHERE j.state IN ('running', 'cancelling') AND j.locked_until < now()
     ORDER BY j.locked_until
       FOR UPDATE SKIP LOCKED
     LIMIT sqlc.arg(batch)::int
), waiting AS (
    SELECT o.id, expired.checkpoint
      FROM expired JOIN job o ON o.dedup_key = expired.dedup_key AND o.state = 'queued' AND o.id <> expired.id
     WHERE expired.kind = ANY (sqlc.arg(hand_over_kinds)::text[]) AND expired.outcome = 'superseded' AND expired.checkpoint IS NOT NULL
       FOR NO KEY UPDATE OF o SKIP LOCKED
), handed AS (
    UPDATE job SET checkpoint = waiting.checkpoint FROM waiting WHERE job.id = waiting.id
)
UPDATE job
   SET state = CASE expired.outcome WHEN 'queued' THEN 'queued'::job_state WHEN 'failed' THEN 'failed'::job_state
                                    ELSE 'cancelled'::job_state END,
       error = CASE expired.outcome
                 WHEN 'failed' THEN '{"code":"attempts_exhausted","detail":"the lease expired on the last attempt"}'::jsonb
                 WHEN 'superseded' THEN '{"code":"superseded"}'::jsonb
                 WHEN 'cancelled' THEN '{"code":"cancelled"}'::jsonb
                 ELSE job.error END,
       run_at = CASE expired.outcome WHEN 'queued'
                  THEN now() + make_interval(secs => least(power(2, job.attempt)::float8, 3600) * (0.8 + 0.4 * random()))
                  ELSE job.run_at END,
       locked_by = NULL, locked_until = NULL,
       finished_at = CASE expired.outcome WHEN 'queued' THEN NULL ELSE now() END
  FROM expired
 WHERE job.id = expired.id
RETURNING job.*;

-- name: CancelJob :many
-- A queued job is cancelled at once; a running one is marked cancelling and its
-- handler ends it at its next checkpoint (R-ARCH-016).
UPDATE job
   SET state = CASE WHEN state = 'queued' THEN 'cancelled'::job_state ELSE 'cancelling'::job_state END,
       error = CASE WHEN state = 'queued' THEN '{"code":"cancelled"}'::jsonb ELSE error END,
       finished_at = CASE WHEN state = 'queued' THEN now() ELSE finished_at END
 WHERE id = sqlc.arg(id)::text::uuid AND state IN ('queued', 'running')
RETURNING *;

-- name: SaveJobCheckpoint :execrows
UPDATE job SET checkpoint = sqlc.arg(checkpoint)::text::jsonb
 WHERE id = sqlc.arg(id)::text::uuid AND locked_by = sqlc.arg(locked_by)::text::uuid
   AND attempt = sqlc.arg(attempt)::int AND state IN ('running', 'cancelling');

-- name: SaveJobProgress :execrows
UPDATE job SET progress_done = sqlc.arg(done)::bigint, progress_total = NULLIF(sqlc.arg(total)::bigint, 0),
               progress_unit = NULLIF(sqlc.arg(unit)::text, '')
 WHERE id = sqlc.arg(id)::text::uuid AND locked_by = sqlc.arg(locked_by)::text::uuid
   AND attempt = sqlc.arg(attempt)::int AND state IN ('running', 'cancelling');

-- name: DeleteFinishedJobs :execrows
-- Retention (R-ARCH-016): finished jobs older than jobs.retention, except the
-- job of each task's most recent slot, which keeps job_task_slot refusing it.
WITH old AS (
    SELECT j.id FROM job j
     WHERE j.finished_at < now() - make_interval(secs => sqlc.arg(retention_secs)::float8)
       AND NOT (j.task IS NOT NULL
                AND j.scheduled_for IS NOT DISTINCT FROM (SELECT max(l.scheduled_for) FROM job l WHERE l.task = j.task))
     ORDER BY j.finished_at
       FOR UPDATE SKIP LOCKED
     LIMIT sqlc.arg(batch)::int
)
DELETE FROM job USING old WHERE job.id = old.id;

-- name: DatabaseNow :one
SELECT now()::timestamptz AS now;

-- name: JobQueueGauges :many
-- quader_jobs_queued and quader_jobs_oldest_queued_age_seconds (R-OPS-007, R-HA-045): per kind the queued jobs and the age of
-- the oldest that is due. A job whose run_at lies ahead (a retry back-off, a delayed start) is queued but not waiting, so
-- its time counts for nothing.
SELECT kind::text AS kind, count(*)::bigint AS queued,
       COALESCE(max(EXTRACT(EPOCH FROM now() - run_at)) FILTER (WHERE run_at <= now()), 0)::float8 AS oldest_age_seconds
  FROM job
 WHERE state = 'queued'
 GROUP BY kind;
