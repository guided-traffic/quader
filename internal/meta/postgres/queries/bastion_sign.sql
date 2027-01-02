-- Queries of the signs of the Bastion registrations (bastion.md R-BAS-9350): one row per registration and rule, open while closed_at is
-- NULL. bastionmain.Signs is their one writer. The time of a case travels as its age and is placed by the database's clock.

-- name: BastionSignInsert :many
-- Open the sign of a rule that has no row yet. No row when there is one.
INSERT INTO bastion_sign (bastion_id, rule, kind, first_at, last_at, count, seen, expected, replica, address, event_at, event_count)
VALUES (sqlc.arg(bastion_id)::text::uuid, sqlc.arg(rule)::text, sqlc.arg(kind)::text,
        now() - make_interval(secs => sqlc.arg(first_age_secs)::float8), now() - make_interval(secs => sqlc.arg(last_age_secs)::float8),
        sqlc.arg(count)::bigint, sqlc.arg(seen)::text::jsonb, sqlc.arg(expected)::text::jsonb, sqlc.arg(replica)::text,
        NULLIF(sqlc.arg(address)::text, '')::inet, now(), sqlc.arg(count)::bigint)
ON CONFLICT (bastion_id, rule) DO NOTHING
RETURNING first_at;

-- name: BastionSignLock :many
-- The row of a rule, locked: whether it is open, whether what began age_secs ago (the last case, or the window of a rule that counts in
-- windows) began after its closing, whether the row was seen since then, whether its last event is an hour old, and what it shows.
SELECT (closed_at IS NULL)::boolean AS open,
       (closed_at IS NULL OR now() - make_interval(secs => sqlc.arg(age_secs)::float8) > closed_at)::boolean AS younger,
       (last_at >= now() - make_interval(secs => sqlc.arg(age_secs)::float8))::boolean AS seen_since, seen, expected,
       (event_at <= now() - make_interval(secs => sqlc.arg(event_secs)::float8))::boolean AS event_due
  FROM bastion_sign
 WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid AND rule = sqlc.arg(rule)::text
   FOR UPDATE;

-- name: BastionSignAdd :one
-- Add cases to an open sign, with replace also what it shows and the address that belongs to it. With event_due the row remembers the event the caller writes; since_event is
-- the count that event tells.
UPDATE bastion_sign s
   SET count = s.count + sqlc.arg(count)::bigint,
       last_at = greatest(s.last_at, now() - make_interval(secs => sqlc.arg(last_age_secs)::float8)),
       seen = CASE WHEN sqlc.arg(replace)::boolean THEN sqlc.arg(seen)::text::jsonb ELSE s.seen END,
       expected = CASE WHEN sqlc.arg(replace)::boolean THEN sqlc.arg(expected)::text::jsonb ELSE s.expected END,
       address = CASE WHEN sqlc.arg(replace)::boolean THEN NULLIF(sqlc.arg(address)::text, '')::inet ELSE s.address END,
       event_at = CASE WHEN sqlc.arg(event_due)::boolean THEN now() ELSE s.event_at END,
       event_count = CASE WHEN sqlc.arg(event_due)::boolean THEN s.count + sqlc.arg(count)::bigint ELSE s.event_count END
  FROM (SELECT o.event_count FROM bastion_sign o
         WHERE o.bastion_id = sqlc.arg(bastion_id)::text::uuid AND o.rule = sqlc.arg(rule)::text) before
 WHERE s.bastion_id = sqlc.arg(bastion_id)::text::uuid AND s.rule = sqlc.arg(rule)::text
RETURNING (s.count - before.event_count)::bigint AS since_event, s.last_at;

-- name: BastionSignReopen :one
-- Start a closed row anew with a case younger than its closing.
UPDATE bastion_sign
   SET kind = sqlc.arg(kind)::text, first_at = greatest(closed_at, now() - make_interval(secs => sqlc.arg(first_age_secs)::float8)),
       last_at = now() - make_interval(secs => sqlc.arg(last_age_secs)::float8), count = sqlc.arg(count)::bigint,
       seen = sqlc.arg(seen)::text::jsonb, expected = sqlc.arg(expected)::text::jsonb, replica = sqlc.arg(replica)::text,
       address = NULLIF(sqlc.arg(address)::text, '')::inet, event_at = now(), event_count = sqlc.arg(count)::bigint, closed_at = NULL
 WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid AND rule = sqlc.arg(rule)::text
RETURNING first_at;

-- name: BastionSignOpened :many
-- When the open sign of a rule was seen first, which names its opening, locked. No row when it is closed or there is none.
SELECT first_at FROM bastion_sign
 WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid AND rule = sqlc.arg(rule)::text AND closed_at IS NULL
   FOR UPDATE;

-- name: BastionSignAcknowledge :one
-- Close the open sign of a rule on an administrator's word.
UPDATE bastion_sign SET closed_at = now()
 WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid AND rule = sqlc.arg(rule)::text AND closed_at IS NULL
RETURNING count;

-- name: BastionSignCloseQuiet :many
-- Close every open sign that is not certain and was last seen quiet_secs ago. Of two replicas that run it at once the second waits for the
-- row and finds it closed.
UPDATE bastion_sign s SET closed_at = now()
  FROM principal p
 WHERE p.id = s.bastion_id AND s.kind <> 'certain' AND s.closed_at IS NULL
   AND s.last_at < now() - make_interval(secs => sqlc.arg(quiet_secs)::float8)
RETURNING s.bastion_id::text AS bastion_id, p.name, s.rule, s.count, s.first_at;

-- name: BastionSignList :many
-- The open signs of one registration, or of every registration for an empty bastion_id: certain first, then likely, then through, the one
-- seen last first within a kind.
SELECT s.bastion_id::text AS bastion_id, p.name, s.rule, s.kind, s.first_at, s.last_at, s.count, s.seen, s.expected, s.replica,
       coalesce(host(s.address), '')::text AS address
  FROM bastion_sign s JOIN principal p ON p.id = s.bastion_id
 WHERE s.closed_at IS NULL
   AND (sqlc.arg(bastion_id)::text = '' OR s.bastion_id = NULLIF(sqlc.arg(bastion_id)::text, '')::uuid)
 ORDER BY s.bastion_id, CASE s.kind WHEN 'certain' THEN 0 WHEN 'likely' THEN 1 ELSE 2 END, s.last_at DESC, s.rule;
