-- Queries of the Bastion revocation feed (R-BAS-015, Q-BAS-29, Q-BAS-49; work package 2). The feed reads the
-- journaled audit events (audit_event, keyed by (occurred_at, id)) and maps them to entries in Go
-- (internal/bastionmain.FeedMapper): the actions that carry an entry are passed as a text array, so the
-- registry of the audit package stays the one list of journaled actions. The cursor time travels as text
-- (RFC 3339 with fractions) like the audit queries', the cursor ID as a UUID text.
--
-- One poll is two reads, so that a page can never stall on the lookback: the entries behind the cursor
-- (late commits, at most the lookback window, re-sent for the Bastion to skip by ID) and the entries after
-- it, which max_rows cuts (the caller asks for the page size plus one to learn the value of more).

-- name: BastionFeedBehind :many
-- Entries within the lookback up to and including the cursor position: occurred_at > cursor_at - lookback and
-- (occurred_at, id) <= (cursor_at, cursor_id). An event is written in its transaction's last step, so what
-- shows up here late is an event whose commit became visible after a later one's (Q-BAS-52670). max_rows is a safety bound (a multiple of the page size), not a page.
SELECT id::text AS id, occurred_at, action, COALESCE(actor_id::text, '')::text AS actor_id,
       COALESCE(resource_type, '')::text AS resource_type, COALESCE(resource_id, '')::text AS resource_id,
       COALESCE(repository, '')::text AS repository, details
  FROM audit_event
 WHERE occurred_at > sqlc.arg(cursor_at)::text::timestamptz - make_interval(secs => sqlc.arg(lookback_secs)::float8)
   AND (occurred_at, id) <= (sqlc.arg(cursor_at)::text::timestamptz, sqlc.arg(cursor_id)::text::uuid)
   AND action = ANY(sqlc.arg(actions)::text[])
 ORDER BY occurred_at, id
 LIMIT sqlc.arg(max_rows)::int;

-- name: BastionFeedAhead :many
-- Entries after the cursor position, in order. For a synthetic cursor (no ID) the caller passes the nil UUID
-- as cursor_id, which sorts before every event of that instant.
SELECT id::text AS id, occurred_at, action, COALESCE(actor_id::text, '')::text AS actor_id,
       COALESCE(resource_type, '')::text AS resource_type, COALESCE(resource_id, '')::text AS resource_id,
       COALESCE(repository, '')::text AS repository, details
  FROM audit_event
 WHERE (occurred_at, id) > (sqlc.arg(cursor_at)::text::timestamptz, sqlc.arg(cursor_id)::text::uuid)
   AND action = ANY(sqlc.arg(actions)::text[])
 ORDER BY occurred_at, id
 LIMIT sqlc.arg(max_rows)::int;

-- name: BastionFeedCursorState :one
-- What decides a reset (R-BAS-015) in one read: whether the event the cursor names exists (any action: the
-- journal is a filter, the cursor names an event that was returned), the database clock in Unix microseconds, and the audit
-- retention in days (0 keeps everything), and the time of the last restore in Unix microseconds (0 before the first): a cursor
-- older than the restore has not seen the narrowings the replay re-applied, which write no audit event (R-REPO-061).
SELECT EXISTS (SELECT 1 FROM audit_event WHERE occurred_at = sqlc.arg(cursor_at)::text::timestamptz
                                          AND id = sqlc.arg(cursor_id)::text::uuid)::boolean AS cursor_exists,
       (extract(epoch FROM now()) * 1000000)::bigint AS db_now_us,
       COALESCE((SELECT retention_days FROM audit_policy WHERE id = 1), 0)::int AS retention_days,
       COALESCE((SELECT (extract(epoch FROM (value #>> '{}')::timestamptz) * 1000000)::bigint
                   FROM system_state WHERE key = 'restored_at'), 0)::bigint AS restored_us;

-- name: BastionFeedNow :one
-- The feed position of the handshake: the newest journaled event, or none (R-BAS-010 feed.cursor). The caller
-- falls back to a synthetic cursor of the database clock when there is none.
SELECT id::text AS id, occurred_at
  FROM audit_event
 WHERE occurred_at > now() - make_interval(secs => sqlc.arg(window_secs)::float8)
   AND action = ANY(sqlc.arg(actions)::text[])
 ORDER BY occurred_at DESC, id DESC
 LIMIT 1;

-- name: BastionVirtualClosure :many
-- The repository and every virtual repository that includes it, recursively, at the time the feed is read
-- (the content entry of R-BAS-015), by their qualified names "<projectKey>/<repoKey>". Unknown names return no
-- rows; the caller then reports the name alone. A virtual repository lists only members of its own project (trigger AI006),
-- so the closure stays within the project of the repository.
WITH RECURSIVE up AS (
    SELECT r.id, p.key || '/' || r.key AS name
      FROM repositories r
      JOIN project p ON p.id = r.project_id
     WHERE p.key || '/' || r.key = ANY(sqlc.arg(names)::text[])
  UNION
    SELECT v.id, vp.key || '/' || v.key
      FROM up
      JOIN virtual_members m ON m.member_id = up.id
      JOIN repositories v ON v.id = m.virtual_id
      JOIN project vp ON vp.id = v.project_id
)
SELECT name::text AS name FROM up ORDER BY name;

-- name: BastionPrincipalKinds :many
-- The kinds of principals named by an event's details, for the entries that depend on the kind (a role
-- unbound from a group is grants, from a user or service account principal): ids that no longer exist return
-- no row.
SELECT id::text AS id, kind FROM principal WHERE id = ANY(sqlc.arg(ids)::text[]::uuid[]);

-- name: BastionBlobHolders :many
-- The repositories that hold an item over a blob when the feed is read, live or in their trash, by their qualified names: the content
-- entry of malware.found and malware.release.withdrawn (R-BAS-015, Q-BAS-164). A blob no item holds any more names none.
-- trash: a Bastion may keep an answer of a file that went to the trash (a removal reaches it by its revalidation), and a find in the
-- trash (malware-scanning.md Q-MAL-165) would otherwise reach no Bastion before a restore serves the file again (Q-BAS-581).
SELECT DISTINCT (p.key || '/' || r.key)::text AS name
  FROM items i
  JOIN repositories r ON r.id = i.repo_id
  JOIN project p ON p.id = r.project_id
 WHERE i.blob_sha256 = sqlc.arg(sha256)::bytea AND i.kind = 'file'
 ORDER BY 1;

-- name: BastionGatedRepositories :many
-- The repositories whose signature gate is on when the feed is read (signatures.md R-SIG-075, Q-SIG-94), by their qualified names: the
-- content entry of what narrows the anchors or blocks a signer.
SELECT (p.key || '/' || r.key)::text AS name
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE COALESCE((r.config -> 'signatures' ->> 'onlyVerified')::boolean, false)
 ORDER BY 1;

-- name: BastionBoundHostsEnsure :exec
-- The record of the default endpoint's host_roots (R-BAS-057, Q-BAS-579), created with no binding on the first start: two replicas
-- that start together wait for each other here, and the lock below then holds the one row both compare with.
INSERT INTO system_state (key, value) VALUES ('bound_hosts', '{}'::jsonb) ON CONFLICT (key) DO NOTHING;

-- name: BastionBoundHostsLock :one
-- The host_roots the database last recorded, locked for the comparison of a starting replica, so only the first replica that starts
-- with new host_roots records the change.
SELECT value::text AS value FROM system_state WHERE key = 'bound_hosts' FOR UPDATE;

-- name: BastionBoundHostsSet :exec
UPDATE system_state SET value = sqlc.arg(value)::text::jsonb, updated_at = now() WHERE key = 'bound_hosts';

-- name: BastionEndpointAccessEnsure :execrows
-- The record of whom the default endpoint answers (R-BAS-012), created with the values of the first replica that starts; no row is
-- written when one exists. Two replicas that start together wait for each other here, as with the bound hosts.
INSERT INTO system_state (key, value) VALUES ('default_endpoint_access', sqlc.arg(value)::text::jsonb) ON CONFLICT (key) DO NOTHING;

-- name: BastionEndpointAccessLock :one
-- The values the database last recorded, locked for the comparison of a replica that starts or stops.
SELECT value::text AS value FROM system_state WHERE key = 'default_endpoint_access' FOR UPDATE;

-- name: BastionEndpointAccessSet :exec
UPDATE system_state SET value = sqlc.arg(value)::text::jsonb, updated_at = now() WHERE key = 'default_endpoint_access';
