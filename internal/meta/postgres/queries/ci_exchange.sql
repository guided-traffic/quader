-- Queries of the token exchange (R-CI-007, R-CI-018, R-CI-020), the statements of work package W4
-- (docs/developer/ci-federation.md). They run on the exchange's one transaction: the re-read of the matched
-- mappings FOR SHARE (the issuer row is re-read by ci_issuers.sql CiIssuerByIDShare, the issuer service's
-- LockShareTx), the replay upsert, the restore cut-off, the issuance record; and, in a short transaction before it, the
-- row of a single-use jti (CiExchangePrepareJTI). The token row is written
-- through internal/auth/token (IssueCITx), not from here.

-- name: CiExchangeLockMappings :many
-- The matched mappings, re-read FOR SHARE: still enabled, still at the version the evaluation used; and the user each was last
-- written by, which a user's deletion changes without moving the version (authorization.md Q-AUTHZ-430). writer_owns says whether
-- that user is active and an Owner of the mapping's project, directly or through a group: a project's provisioning choice gives
-- nothing once its writer is no Owner (R-CI-041); false for a mapping of no project.
SELECT m.id::text AS id, m.enabled, m.version, coalesce(m.written_by::text, '')::text AS written_by, m.writer_was_external,
       (m.project_id IS NOT NULL AND EXISTS (
           SELECT 1 FROM principal w JOIN project_member pm ON pm.project_id = m.project_id AND pm.role = 'owner'
            WHERE w.id = m.written_by AND w.status = 'active'
              AND (pm.principal_id = w.id
                   OR pm.principal_id IN (SELECT gm.group_id FROM group_membership gm WHERE gm.member_id = w.id))))::boolean AS writer_owns
  FROM ci_mappings m WHERE m.id = ANY(sqlc.arg(ids)::text[]::uuid[]) FOR SHARE OF m;

-- name: CiExchangePrepareJTI :exec
-- The row of a jti under single use (R-CI-018), written with count 0 in a short transaction of its own before the exchange's, so that
-- the exchange's transaction finds a committed row to lock (CiExchangeLockJTI) and never waits for another one's insert. Nothing when
-- the row exists, or when the issuer is gone (the exchange's transaction then refuses the token as unknown_issuer). The row's
-- existence is read first: ON CONFLICT alone would wait for an exchange that holds the row and has counted in it, whose update the
-- unique index cannot judge before that exchange ends. Two exchanges that prepare a new jti at once wait only for each other's
-- insert, which commits at once.
INSERT INTO ci_subject_token_uses (issuer_id, jti, first_exchanged_at, last_exchanged_at, exchange_count, subject_expires_at)
SELECT i.id, sqlc.arg(jti)::text, now(), now(), 0, to_timestamp(sqlc.arg(expires_unix)::bigint)
  FROM ci_issuers i
 WHERE i.id = sqlc.arg(issuer_id)::text::uuid
   AND NOT EXISTS (SELECT 1 FROM ci_subject_token_uses u WHERE u.issuer_id = i.id AND u.jti = sqlc.arg(jti)::text)
ON CONFLICT (issuer_id, jti) DO NOTHING;

-- name: CiExchangeLockJTI :one
-- The claim of a jti under single use (R-CI-018): its row FOR UPDATE, taken without waiting. locked: this transaction holds the row,
-- and the upsert after it waits for no one. present and not locked: another exchange of the jti holds the row, and the caller refuses
-- at once instead of waiting for that exchange's outcome. Neither: the row was not prepared (the replica's copy of the issuer did not
-- have single use yet), and the upsert inserts it.
WITH mine AS (
    SELECT 1 FROM ci_subject_token_uses
     WHERE issuer_id = sqlc.arg(issuer_id)::text::uuid AND jti = sqlc.arg(jti)::text
       FOR UPDATE SKIP LOCKED
)
SELECT EXISTS (SELECT 1 FROM mine)::boolean AS locked,
       EXISTS (SELECT 1 FROM ci_subject_token_uses
                WHERE issuer_id = sqlc.arg(issuer_id)::text::uuid AND jti = sqlc.arg(jti)::text)::boolean AS present;

-- name: CiExchangeUseJTI :one
-- The replay set (R-CI-018, Q-CI-13): the atomic upsert that serialises concurrent exchanges of one
-- jti on its row. exchange_count > 1 with single use on: the caller rolls back and rejects. Under single use the caller
-- holds the jti's row (CiExchangeLockJTI), so the upsert never waits for another exchange of it. A row prepared with count 0
-- was never exchanged: its first exchange sets first_exchanged_at.
INSERT INTO ci_subject_token_uses AS u (issuer_id, jti, first_exchanged_at, last_exchanged_at, exchange_count, subject_expires_at)
VALUES (sqlc.arg(issuer_id)::text::uuid, sqlc.arg(jti)::text, now(), now(), 1, to_timestamp(sqlc.arg(expires_unix)::bigint))
ON CONFLICT (issuer_id, jti)
DO UPDATE SET exchange_count = u.exchange_count + 1, last_exchanged_at = now(),
              first_exchanged_at = CASE WHEN u.exchange_count = 0 THEN now() ELSE u.first_exchanged_at END
RETURNING exchange_count;

-- name: CiExchangeInsertIssuance :exec
-- The issuance record (R-CI-020), in the transaction that inserts the token row. claims and grants
-- are the allowlisted snapshot and the frozen bundle (internal/ci/claims.Frozen).
INSERT INTO ci_token_issuances (token_id, issuer_id, mapping_ids, mapping_names, jti, repository_id, repository_path,
                                tenant_id, run_id, job_id, ref, ref_type, ref_protected, event, environment,
                                sha, actor_id, actor_login, workflow, claims, grants, requested_scope, granted_scope,
                                issued_at, expires_at, client_ip, user_agent, claim_groups_ignored)
VALUES (sqlc.arg(token_id)::text::uuid, sqlc.arg(issuer_id)::text::uuid, sqlc.arg(mapping_ids)::text[]::uuid[], sqlc.arg(mapping_names)::text[],
        NULLIF(sqlc.arg(jti)::text, ''), NULLIF(sqlc.arg(repository_id)::text, ''), NULLIF(sqlc.arg(repository_path)::text, ''),
        NULLIF(sqlc.arg(tenant_id)::text, ''), NULLIF(sqlc.arg(run_id)::text, ''), NULLIF(sqlc.arg(job_id)::text, ''), NULLIF(sqlc.arg(ref)::text, ''),
        NULLIF(sqlc.arg(ref_type)::text, ''), NULLIF(sqlc.arg(ref_protected)::text, '')::boolean, NULLIF(sqlc.arg(event)::text, ''),
        NULLIF(sqlc.arg(environment)::text, ''), NULLIF(sqlc.arg(sha)::text, ''), NULLIF(sqlc.arg(actor_id)::text, ''),
        NULLIF(sqlc.arg(actor_login)::text, ''), NULLIF(sqlc.arg(workflow)::text, ''), sqlc.arg(claims)::text::jsonb, sqlc.arg(grants)::text::jsonb,
        NULLIF(sqlc.arg(requested_scope)::text, ''), sqlc.arg(granted_scope)::text, now(),
        to_timestamp(sqlc.arg(expires_us)::bigint / 1000000.0), NULLIF(sqlc.arg(client_ip)::text, '')::inet,
        NULLIF(sqlc.arg(user_agent)::text, ''), NULLIF(sqlc.arg(claim_groups_ignored)::text, '')::jsonb);

-- name: CiExchangeTriggeringUser :many
-- The user who triggered the job (R-CI-024, Q-CI-105): the user whose login identity is (the login provider's issuer, the job's
-- actor ID), with the status of its principal; no row when no user has that identity. (issuer, subject) is unique, so the
-- provider's ID is not compared; a pending link has no subject and matches nothing. is_break_glass marks the local administrator,
-- which holds no login identity and bounds no job (Q-AUTH-698).
SELECT i.user_id::text AS user_id, p.status, u.is_break_glass
  FROM user_identity i JOIN principal p ON p.id = i.user_id JOIN app_user u ON u.principal_id = i.user_id
 WHERE i.issuer = sqlc.arg(issuer)::text AND i.subject = sqlc.arg(subject)::text;

-- name: CiExchangeServiceAccounts :many
-- The active service accounts among a bundle's (R-CI-024, Q-CI-108), each with the groups it is a member of: the exchange's
-- scope counts what they give now. A disabled or deleted account is not returned and gives nothing.
SELECT p.id::text AS id,
       COALESCE(array_agg(DISTINCT g.group_id::text) FILTER (WHERE g.group_id IS NOT NULL), '{}')::text[] AS groups
  FROM principal p
  LEFT JOIN group_membership g ON g.member_id = p.id
 WHERE p.kind = 'service_account' AND p.status = 'active' AND p.id::text = ANY(sqlc.arg(ids)::text[])
 GROUP BY p.id;

-- name: CiExchangeClock :one
-- The database clock of the transaction and the authorization epoch (Q-CI-47): now() is the instant the token row's
-- expiry counts from (CiTokenInsert), so a contribution's own expiry, now() plus its window, never lies after the
-- token's; the epoch is what the evaluator compares its grant index with before it drops the contribution of a
-- mapping the index does not hold as active. Read after the issuer row FOR SHARE: every mapping write of the issuer
-- committed before it, with its notification of the area authz.
SELECT (extract(epoch FROM now()) * 1000000)::bigint AS now_us,
       COALESCE((SELECT epoch FROM cluster_epoch WHERE area = 'authz'), 0)::bigint AS authz_epoch;

-- name: CiExchangeRestoredAt :one
-- The restore cut-off of a single-use issuer (R-CI-018, Q-CI-13): the time the last restore finished, the
-- system_state key restored_at (R-BAK-022), in microseconds; 0 before the first restore. Read in the exchange's
-- transaction, never kept by a replica, so it holds on a replica that outlived a post-restore.
SELECT COALESCE((SELECT (extract(epoch FROM (value #>> '{}')::timestamptz) * 1000000)::bigint
                   FROM system_state WHERE key = 'restored_at'), 0)::bigint AS restored_us;
