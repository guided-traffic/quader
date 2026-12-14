-- Queries of the token exchange (R-CI-007, R-CI-018, R-CI-020), the statements of work package W4
-- (docs/developer/ci-federation.md). They run on the exchange's one transaction: the re-read of the matched
-- mappings FOR SHARE (the issuer row is re-read by ci_issuers.sql CiIssuerByIDShare, the issuer service's
-- LockShareTx), the replay upsert, the restore cut-off, the issuance record. The token row is written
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

-- name: CiExchangeClaimJTI :one
-- The claim of a jti under single use (R-CI-018): a transaction-scoped advisory lock on the issuer and the jti, taken
-- without waiting before the upsert. false: another exchange of the jti is running, and the caller refuses at once instead
-- of waiting in the upsert for that exchange's outcome. The key space is the one-bigint form with a prefix of its own.
SELECT pg_try_advisory_xact_lock(hashtextextended('ci_jti:' || sqlc.arg(issuer_id)::text || ':' || sqlc.arg(jti)::text, 0))::boolean AS claimed;

-- name: CiExchangeUseJTI :one
-- The replay set (R-CI-018, Q-CI-13): the atomic upsert that serialises concurrent exchanges of one
-- jti on its row. exchange_count > 1 with single use on: the caller rolls back and rejects. Under single use the caller
-- holds the jti's claim (CiExchangeClaimJTI), so the upsert never waits for another exchange of it.
INSERT INTO ci_subject_token_uses AS u (issuer_id, jti, first_exchanged_at, last_exchanged_at, exchange_count, subject_expires_at)
VALUES (sqlc.arg(issuer_id)::text::uuid, sqlc.arg(jti)::text, now(), now(), 1, to_timestamp(sqlc.arg(expires_unix)::bigint))
ON CONFLICT (issuer_id, jti)
DO UPDATE SET exchange_count = u.exchange_count + 1, last_exchanged_at = now()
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
-- provider's ID is not compared; a pending link has no subject and matches nothing.
SELECT i.user_id::text AS user_id, p.status
  FROM user_identity i JOIN principal p ON p.id = i.user_id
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
