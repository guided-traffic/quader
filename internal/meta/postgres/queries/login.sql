-- Queries of the login area (WP1.1): UI sessions (R-AUTH-010 to R-AUTH-013),
-- browser login flows (R-AUTH-005, R-AUTH-006), the break-glass account and its
-- lockout (R-AUTH-014, R-AUTH-038) and the session-cleanup task (R-AUTH-043).
--
-- The session and oidc packages are domain packages and import no driver
-- (R-ARCH-002), so every parameter is a plain Go type: identifiers travel as
-- text and are cast to uuid here, durations as seconds. Times that a replica
-- compares are returned as ages relative to the database's now() (seconds), so a
-- replica turns them into deadlines on its own monotonic clock and no two clocks
-- are ever compared. Statements that return at most one row are :many, so the
-- caller never meets the driver's no-rows error.

-- name: LockPrincipal :many
-- The principal row lock of R-AUTH-006 step 10 and R-AUTH-010: logins of one
-- user and the session limit run one after the other on every replica. The status
-- comes back with the lock: a disable that committed while the caller waited has
-- ended the sessions it knew, and a session created after it would become valid
-- again on the re-enable. is_break_glass decides which sign-in method the session
-- may have (Q-AUTH-697).
SELECT p.id::text AS id, p.status, coalesce(u.is_break_glass, false)::bool AS is_break_glass
  FROM principal p LEFT JOIN app_user u ON u.principal_id = p.id
 WHERE p.id = sqlc.arg(id)::text::uuid
   FOR UPDATE OF p;

-- name: SessionBySecret :many
-- The validation read of R-AUTH-010 with the principal's status. Ages are in
-- seconds against the database clock. password_current is false for a break-glass
-- session opened with a password that is not the newest (Q-AUTH-610).
SELECT s.id::text AS id, s.csrf_sha256, s.principal_id::text AS principal_id,
       p.kind AS principal_kind, p.name AS principal_name, p.status AS principal_status,
       coalesce(u.is_break_glass, false)::bool AS is_break_glass,
       s.auth_method, coalesce(s.provider_id, '')::text AS provider_id,
       coalesce(s.break_glass_key, '')::text AS break_glass_key,
       s.authenticated_at, (s.ended_at IS NOT NULL)::bool AS ended,
       extract(epoch FROM now() - s.last_seen_at)::float8 AS seen_ago_s,
       extract(epoch FROM s.idle_timeout)::float8 AS idle_s,
       extract(epoch FROM s.absolute_expires_at - now())::float8 AS absolute_left_s,
       extract(epoch FROM now() - s.authenticated_at)::float8 AS authenticated_ago_s,
       (s.auth_method <> 'break_glass'
        OR coalesce(s.break_glass_generation = (SELECT max(generation) FROM break_glass_password), false))::bool AS password_current
  FROM ui_session s
  JOIN principal p ON p.id = s.principal_id
  LEFT JOIN app_user u ON u.principal_id = s.principal_id
 WHERE s.secret_sha256 = sqlc.arg(secret_sha256)::bytea;

-- name: SessionStandingChain :many
-- A session for a job that continues a request it authenticated (Q-AUTHZ-261, Q-AUTHZ-262), with the sessions that replaced it, in
-- order: each link's principal, whether and why it ended, whether a withdrawal reached it, and its successor. One statement follows
-- the chain up to max_links links past the first; a link whose row is gone comes back with found false. Read from the table and never
-- from the session cache, so an end or a withdrawal that committed before the read is seen.
WITH RECURSIVE chain(id, depth) AS (
    SELECT sqlc.arg(id)::text::uuid, 0
    UNION ALL
    SELECT s.successor_id, c.depth + 1
      FROM chain c JOIN ui_session s ON s.id = c.id
     WHERE s.successor_id IS NOT NULL AND s.withdrawn_at IS NULL AND c.depth < sqlc.arg(max_links)::int
)
SELECT c.depth::int AS depth, (s.id IS NOT NULL)::bool AS found, coalesce(s.principal_id::text, '')::text AS principal_id,
       (s.ended_at IS NOT NULL)::bool AS ended, coalesce(s.end_reason, '')::text AS end_reason,
       (s.withdrawn_at IS NOT NULL)::bool AS withdrawn, coalesce(s.successor_id::text, '')::text AS successor_id
  FROM chain c LEFT JOIN ui_session s ON s.id = c.id
 ORDER BY c.depth;

-- name: SessionHoldRows :many
-- Holds the rows of a job's session chain FOR SHARE until the transaction of a batch the job runs commits (file-transfer.md,
-- R-STOR-018): a withdrawal that reaches one of them waits for the batch. The chain is read again after this, so a withdrawal that
-- committed before is seen.
SELECT id::text AS id FROM ui_session WHERE id = ANY(sqlc.arg(ids)::text[]::uuid[]) ORDER BY id FOR SHARE;

-- name: TouchSession :many
-- The conditional touch of R-AUTH-010: at most one change per session and minute
-- whatever the number of replicas. It returns the row's last_seen_at age whether
-- or not it changed the row; the outer SELECT reads the snapshot before the
-- update, so the CTE's value wins when there is one.
WITH upd AS (
    UPDATE ui_session SET last_seen_at = now()
     WHERE id = sqlc.arg(id)::text::uuid AND ended_at IS NULL
       AND last_seen_at < now() - interval '60 seconds'
    RETURNING last_seen_at
)
SELECT extract(epoch FROM now() - coalesce((SELECT last_seen_at FROM upd), s.last_seen_at))::float8 AS seen_ago_s
  FROM ui_session s
 WHERE s.id = sqlc.arg(id)::text::uuid AND s.ended_at IS NULL;

-- name: EndSessionIfIdle :many
-- Ends a session whose idle deadline has passed according to the row
-- (R-AUTH-010, Q-AUTH-13). No row back: another replica touched it meanwhile.
UPDATE ui_session SET ended_at = now(), end_reason = 'idle'
 WHERE id = sqlc.arg(id)::text::uuid AND ended_at IS NULL AND last_seen_at + idle_timeout <= now()
RETURNING id::text AS id;

-- name: EndSessionIfAbsolute :many
UPDATE ui_session SET ended_at = now(), end_reason = 'absolute'
 WHERE id = sqlc.arg(id)::text::uuid AND ended_at IS NULL AND absolute_expires_at <= now()
RETURNING id::text AS id;

-- name: LiveSessionsOfPrincipal :many
-- The sessions that count against max_per_user, oldest first (R-AUTH-010).
SELECT id::text AS id
  FROM ui_session
 WHERE principal_id = sqlc.arg(principal_id)::text::uuid AND ended_at IS NULL
   AND absolute_expires_at > now() AND last_seen_at + idle_timeout > now()
 ORDER BY created_at, id;

-- name: EndSessionsByID :many
-- Ends live sessions with a reason; withdrawn says whether the reason withdraws them (a sign-out does, an eviction does not), which
-- stops a delete job they queued (Q-AUTHZ-261, Q-AUTHZ-262).
UPDATE ui_session SET ended_at = now(), end_reason = sqlc.arg(reason)::text,
                      withdrawn_at = CASE WHEN sqlc.arg(withdrawn)::bool THEN now() END
 WHERE id = ANY(sqlc.arg(ids)::text[]::uuid[]) AND ended_at IS NULL
RETURNING id::text AS id, encode(secret_sha256, 'hex')::text AS secret_sha256_hex;

-- name: EndSessionReplaced :many
-- The session a re-authentication replaces ends with reason reauth_rotated and names its successor, so that a withdrawal of the
-- successor reaches a delete job the replaced session queued (Q-AUTHZ-262). A re-authentication withdraws nothing.
UPDATE ui_session SET ended_at = now(), end_reason = 'reauth_rotated', successor_id = sqlc.arg(successor_id)::text::uuid
 WHERE id = sqlc.arg(id)::text::uuid AND principal_id = sqlc.arg(principal_id)::text::uuid AND ended_at IS NULL
RETURNING id::text AS id, encode(secret_sha256, 'hex')::text AS secret_sha256_hex;

-- name: EndSessionBySecret :many
-- The fixation rule of R-AUTH-010: the cookie presented at sign-in is ended, and names the new session as its successor. A sign-in
-- of the same principal in the same browser continues the session, as a re-authentication does, so a delete job it queued goes on
-- (Q-AUTHZ-262); the session of another principal, one that was planted in the browser, is withdrawn.
UPDATE ui_session SET ended_at = now(), end_reason = sqlc.arg(reason)::text, successor_id = sqlc.arg(successor_id)::text::uuid,
                      withdrawn_at = CASE WHEN principal_id = sqlc.arg(principal_id)::text::uuid THEN NULL ELSE now() END
 WHERE secret_sha256 = sqlc.arg(secret_sha256)::bytea AND ended_at IS NULL
RETURNING id::text AS id, encode(secret_sha256, 'hex')::text AS secret_sha256_hex;

-- name: InsertSession :exec
INSERT INTO ui_session (id, secret_sha256, csrf_sha256, principal_id, auth_method, provider_id, idp_sid, id_token,
                        authenticated_at, idle_timeout, absolute_expires_at, created_addr, user_agent, break_glass_generation,
                        break_glass_key)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(secret_sha256)::bytea, sqlc.arg(csrf_sha256)::bytea,
        sqlc.arg(principal_id)::text::uuid, sqlc.arg(auth_method)::text,
        NULLIF(sqlc.arg(provider_id)::text, ''), NULLIF(sqlc.arg(idp_sid)::text, ''), NULLIF(sqlc.arg(id_token)::text, ''),
        now(), make_interval(secs => sqlc.arg(idle_s)::float8), now() + make_interval(secs => sqlc.arg(absolute_s)::float8),
        NULLIF(sqlc.arg(created_addr)::text, '')::inet, NULLIF(sqlc.arg(user_agent)::text, ''),
        NULLIF(sqlc.arg(break_glass_generation)::bigint, 0), NULLIF(sqlc.arg(break_glass_key)::text, ''));

-- name: SessionForLogout :many
-- Logout reads the row in any state: it is idempotent (R-AUTH-013). The principal is the actor of its events (R-OPS-016).
SELECT s.id::text AS id, s.csrf_sha256, s.principal_id::text AS principal_id, p.name AS principal_name,
       coalesce(u.is_break_glass, false)::bool AS is_break_glass,
       coalesce(s.provider_id, '')::text AS provider_id, coalesce(s.id_token, '')::text AS id_token,
       (s.ended_at IS NULL AND s.absolute_expires_at > now() AND s.last_seen_at + s.idle_timeout > now())::bool AS live
  FROM ui_session s
  JOIN principal p ON p.id = s.principal_id
  LEFT JOIN app_user u ON u.principal_id = s.principal_id
 WHERE s.secret_sha256 = sqlc.arg(secret_sha256)::bytea;

-- name: EndSessionsOfPrincipal :many
-- Every live session of a principal ends with a reason that withdraws it (an administrator's end, a disable, a deletion);
-- WithdrawEndedSessionsOfPrincipal then marks the ones that had ended already (Q-AUTHZ-262).
UPDATE ui_session SET ended_at = now(), end_reason = sqlc.arg(reason)::text, withdrawn_at = now()
 WHERE principal_id = sqlc.arg(principal_id)::text::uuid AND ended_at IS NULL
RETURNING id::text AS id, encode(secret_sha256, 'hex')::text AS secret_sha256_hex;

-- name: WithdrawEndedSessionsOfPrincipal :many
-- The second statement of a withdrawal of every session of a principal, after the end of the live ones in the same transaction: under
-- READ COMMITTED it sees a session that ended concurrently, by a deadline, an eviction or a re-authentication, while the first
-- statement waited for it, and marks it with the rest of the ended ones, so that a delete job one of them queued stops (Q-AUTHZ-262).
UPDATE ui_session SET withdrawn_at = now()
 WHERE principal_id = sqlc.arg(principal_id)::text::uuid AND ended_at IS NOT NULL AND withdrawn_at IS NULL
RETURNING id::text AS id;

-- name: EndAllSessions :many
-- quader admin sessions end --all (R-AUTH-015), in batches; WithdrawEndedSessions then marks the sessions that had ended already.
UPDATE ui_session SET ended_at = now(), end_reason = 'revoked', withdrawn_at = now()
 WHERE id IN (SELECT id FROM ui_session WHERE ended_at IS NULL LIMIT 1000)
RETURNING id::text AS id, encode(secret_sha256, 'hex')::text AS secret_sha256_hex;

-- name: WithdrawEndedSessions :execrows
-- The second half of ending every session: the sessions that had ended before are withdrawn too, in batches, so that no delete job
-- one of them queued goes on (Q-AUTHZ-262).
UPDATE ui_session SET withdrawn_at = now()
 WHERE id IN (SELECT id FROM ui_session WHERE withdrawn_at IS NULL AND ended_at IS NOT NULL LIMIT 1000);

-- name: EndBreakGlassSessions :many
-- Every open break-glass session (R-AUTH-014: rotation, disabled account, quader admin break-glass end-sessions) ends with a reason
-- that withdraws it; WithdrawEndedBreakGlassSessions then marks the ones that had ended already (Q-AUTHZ-262).
UPDATE ui_session SET ended_at = now(), end_reason = sqlc.arg(reason)::text, withdrawn_at = now()
 WHERE auth_method = 'break_glass' AND ended_at IS NULL
RETURNING id::text AS id, encode(secret_sha256, 'hex')::text AS secret_sha256_hex;

-- name: WithdrawEndedBreakGlassSessions :many
-- The second statement of the end of every break-glass session, in the same transaction after the first: it marks the ones that had
-- ended already, also one that ended while the first statement waited for it (Q-AUTHZ-262).
UPDATE ui_session SET withdrawn_at = now()
 WHERE auth_method = 'break_glass' AND ended_at IS NOT NULL AND withdrawn_at IS NULL
RETURNING id::text AS id;

-- name: EndBreakGlassSessionsOfUndeclaredKeys :many
-- Every open break-glass session that the declared security keys no longer admit (R-AUTH-048) ends with reason revoked, which
-- withdraws it: one opened with a key that is not declared, and one opened with the password alone while any key is. A replica runs
-- it at start, after the break-glass principal's row lock; WithdrawEndedBreakGlassSessionsOfUndeclaredKeys then marks the ones that
-- had ended already (Q-AUTHZ-262). A session without a key is decided by the list's length alone: x = ANY of an empty array is
-- false even for a null x, so a password session would otherwise end at every start of a replica that declares no key.
UPDATE ui_session SET ended_at = now(), end_reason = 'revoked', withdrawn_at = now()
 WHERE auth_method = 'break_glass' AND ended_at IS NULL
   AND CASE WHEN break_glass_key IS NULL THEN cardinality(sqlc.arg(keys)::text[]) > 0
            ELSE NOT (break_glass_key = ANY(sqlc.arg(keys)::text[])) END
RETURNING id::text AS id, encode(secret_sha256, 'hex')::text AS secret_sha256_hex;

-- name: WithdrawEndedBreakGlassSessionsOfUndeclaredKeys :many
-- The second statement of that end, in the same transaction after the first (Q-AUTHZ-262).
UPDATE ui_session SET withdrawn_at = now()
 WHERE auth_method = 'break_glass' AND ended_at IS NOT NULL AND withdrawn_at IS NULL
   AND CASE WHEN break_glass_key IS NULL THEN cardinality(sqlc.arg(keys)::text[]) > 0
            ELSE NOT (break_glass_key = ANY(sqlc.arg(keys)::text[])) END
RETURNING id::text AS id;

-- name: EndSessionsOfRemovedProviders :many
-- Every open session of a login provider the configuration no longer lists ends with a reason that withdraws it, as the sessions of a
-- disabled break-glass account do (R-AUTH-003, quader migrate); WithdrawEndedSessionsOfRemovedProviders then marks the ones that had
-- ended already (Q-AUTHZ-262).
UPDATE ui_session SET ended_at = now(), end_reason = 'revoked', withdrawn_at = now()
 WHERE auth_method = 'oidc' AND ended_at IS NULL AND NOT (provider_id = ANY(sqlc.arg(providers)::text[]))
RETURNING id::text AS id, encode(secret_sha256, 'hex')::text AS secret_sha256_hex, provider_id::text AS provider_id;

-- name: WithdrawEndedSessionsOfRemovedProviders :many
-- The second statement of the end of a removed provider's sessions, in the same transaction after the first (Q-AUTHZ-262).
UPDATE ui_session SET withdrawn_at = now()
 WHERE auth_method = 'oidc' AND ended_at IS NOT NULL AND withdrawn_at IS NULL AND NOT (provider_id = ANY(sqlc.arg(providers)::text[]))
RETURNING id::text AS id, provider_id::text AS provider_id;

-- name: ListLiveSessionsOfPrincipal :many
-- The session list of R-AUTH-010 (wave 2 API) and of quader admin.
SELECT id::text AS id, created_at, last_seen_at, coalesce(host(created_addr), '')::text AS created_addr,
       coalesce(user_agent, '')::text AS user_agent, auth_method, coalesce(provider_id, '')::text AS provider_id
  FROM ui_session
 WHERE principal_id = sqlc.arg(principal_id)::text::uuid AND ended_at IS NULL
   AND absolute_expires_at > now() AND last_seen_at + idle_timeout > now()
 ORDER BY created_at DESC, id;

-- name: CountLiveBreakGlassSessions :many
SELECT count(*)::bigint AS n
  FROM ui_session
 WHERE auth_method = 'break_glass' AND ended_at IS NULL
   AND absolute_expires_at > now() AND last_seen_at + idle_timeout > now();

-- name: UserIDByName :many
SELECT id::text AS id FROM principal WHERE kind = 'user' AND name = sqlc.arg(name)::text;

-- name: DeleteOldSessions :execrows
-- session-cleanup (R-AUTH-043): rows 30 days after their end; a session that
-- expired without a request ends at the earlier of its two deadlines (R-AUTH-010).
DELETE FROM ui_session
 WHERE id IN (
    SELECT id FROM ui_session
     WHERE (ended_at IS NOT NULL AND ended_at < now() - interval '30 days')
        OR (ended_at IS NULL AND least(absolute_expires_at, last_seen_at + idle_timeout) < now() - interval '30 days')
     LIMIT 1000);

-- name: DeleteExpiredCLILogins :execrows
DELETE FROM cli_login
 WHERE id IN (SELECT id FROM cli_login WHERE expires_at <= now() LIMIT 1000);

-- name: UserByIdentity :many
-- The re-authentication check of R-AUTH-011: whose identity the ID token proves.
SELECT user_id::text AS user_id FROM user_identity
 WHERE issuer = sqlc.arg(issuer)::text AND subject = sqlc.arg(subject)::text;

-- name: GetLockout :many
-- Every local-login attempt reads the row; no replica caches it (R-AUTH-038). One row, also before the lockout row exists.
-- locked_for_s is the seconds left of a lock, 0 when none is in force. newest_generation is the newest break-glass password
-- any replica has recorded (Q-AUTH-610), 0 before the first; a replica that holds another one refuses the local login.
SELECT coalesce(l.failures, 0)::int AS failures,
       CASE WHEN l.locked_until > now() THEN extract(epoch FROM l.locked_until - now()) ELSE 0 END::float8 AS locked_for_s,
       l.locked_until,
       coalesce(p.generation, 0)::bigint AS newest_generation, p.first_seen_at AS newest_first_seen_at
  FROM (SELECT 1) AS one
  LEFT JOIN auth_lockout l ON l.account_key = sqlc.arg(account_key)::text
  LEFT JOIN LATERAL (SELECT generation, first_seen_at FROM break_glass_password ORDER BY generation DESC LIMIT 1) p ON true;

-- name: ReserveLockoutAttempt :many
-- One attempt, counted atomically on any replica before its password is verified
-- (R-AUTH-038): attempts that run in parallel are counted before any of them is
-- verified, so no more than the threshold are ever verified before a lock can
-- stand. A window that has passed, or a lock that has expired, starts the count
-- again; an attempt during a lock is not counted. The caller admits the attempt
-- while failures <= threshold.
INSERT INTO auth_lockout AS l (account_key, failures, window_started_at)
VALUES (sqlc.arg(account_key)::text, 1, now())
ON CONFLICT (account_key) DO UPDATE SET
    failures = CASE WHEN l.locked_until > now() THEN l.failures
                    WHEN l.window_started_at <= now() - make_interval(secs => sqlc.arg(window_s)::float8)
                          OR l.locked_until <= now() THEN 1 ELSE l.failures + 1 END,
    window_started_at = CASE WHEN l.locked_until > now() THEN l.window_started_at
                             WHEN l.window_started_at <= now() - make_interval(secs => sqlc.arg(window_s)::float8)
                                   OR l.locked_until <= now() THEN now() ELSE l.window_started_at END,
    locked_until = CASE WHEN l.locked_until <= now() THEN NULL ELSE l.locked_until END
RETURNING failures, (locked_until IS NOT NULL AND locked_until > now())::bool AS locked;

-- name: ReleaseLockoutAttempt :exec
-- Takes back a reserved attempt that was never verified (no verification slot,
-- a cancelled request).
UPDATE auth_lockout SET failures = greatest(failures - 1, 0)
 WHERE account_key = sqlc.arg(account_key)::text AND (locked_until IS NULL OR locked_until <= now());

-- name: LockOnLockoutFailure :many
-- A verified failure: the attempt that brings the count to the threshold locks the
-- account. Concurrent failures serialize on the row, so exactly one of them gets a
-- row back (locked_now) and writes the event.
UPDATE auth_lockout l SET locked_until = now() + make_interval(secs => sqlc.arg(duration_s)::float8)
 WHERE l.account_key = sqlc.arg(account_key)::text AND l.failures >= sqlc.arg(threshold)::int
   AND (l.locked_until IS NULL OR l.locked_until <= now())
RETURNING l.failures, l.locked_until;

-- name: ResetLockoutFailures :exec
UPDATE auth_lockout SET failures = 0, window_started_at = now()
 WHERE account_key = sqlc.arg(account_key)::text AND failures > 0;

-- name: Unlock :many
-- quader admin break-glass unlock (R-AUTH-015); was_locked is the state before.
WITH old AS (
    SELECT account_key, (locked_until > now())::bool AS was_locked
      FROM auth_lockout WHERE account_key = sqlc.arg(account_key)::text FOR UPDATE
)
UPDATE auth_lockout l SET locked_until = NULL, failures = 0, window_started_at = now()
  FROM old WHERE l.account_key = old.account_key
RETURNING coalesce(old.was_locked, false)::bool AS was_locked;

-- name: BreakGlassFingerprintKey :many
-- The sealed key of the break-glass password fingerprints (Q-AUTH-610); no row before the first replica records a password.
SELECT sealed_key FROM break_glass_fingerprint_key;

-- name: InsertBreakGlassFingerprintKey :exec
-- The first replica that records a password writes the key; a concurrent one keeps the key that committed first.
INSERT INTO break_glass_fingerprint_key (sealed_key) VALUES (sqlc.arg(sealed_key)::text) ON CONFLICT (singleton) DO NOTHING;

-- name: UpdateBreakGlassFingerprintKey :exec
-- secrets-reencrypt seals the same key under the active key of the ring (R-ARCH-021 rotation step 3).
UPDATE break_glass_fingerprint_key SET sealed_key = sqlc.arg(sealed_key)::text WHERE singleton;

-- name: NewestBreakGlassGeneration :one
-- The newest break-glass password any replica has recorded, 0 before the first (Q-AUTH-610).
SELECT coalesce(max(generation), 0)::bigint AS generation FROM break_glass_password;

-- name: InsertBreakGlassPassword :many
-- A replica records the fingerprint of its password file (Q-AUTH-610). A row back means no replica had recorded it: it is the
-- newest password now. The caller holds the break-glass principal's row lock, so records and sign-ins are serialized and the
-- generations follow the order of their commits.
INSERT INTO break_glass_password (fingerprint) VALUES (sqlc.arg(fingerprint)::bytea)
ON CONFLICT (fingerprint) DO NOTHING
RETURNING generation;

-- name: BreakGlassPasswordGeneration :one
SELECT generation FROM break_glass_password WHERE fingerprint = sqlc.arg(fingerprint)::bytea;

-- name: LockBreakGlassPrincipal :many
-- The row lock of the break-glass principal, taken before its sessions end, as a sign-in takes it (LockPrincipal), so no break-glass
-- session starts while they do (Q-AUTHZ-262).
SELECT p.id::text AS id
  FROM app_user u JOIN principal p ON p.id = u.principal_id
 WHERE u.is_break_glass
   FOR UPDATE OF p;

-- name: BreakGlassUser :many
SELECT p.id::text AS id, p.name, p.status
  FROM app_user u JOIN principal p ON p.id = u.principal_id
 WHERE u.is_break_glass;

-- name: InsertBreakGlassPrincipal :many
-- The break-glass user row (R-AUTH-014): a user with origin system. A name taken
-- by another user leaves no row; the caller reports it.
INSERT INTO principal (id, kind, name) VALUES (sqlc.arg(id)::text::uuid, 'user', sqlc.arg(name)::text)
ON CONFLICT (kind, name) DO NOTHING
RETURNING id::text AS id;

-- name: InsertBreakGlassUser :exec
INSERT INTO app_user (principal_id, origin, is_break_glass, display_name, display_fold)
VALUES (sqlc.arg(principal_id)::text::uuid, 'system', true, sqlc.arg(display_name)::text, sqlc.arg(display_fold)::text)
ON CONFLICT DO NOTHING;

-- name: SetBreakGlassDisplayName :exec
-- The product's name for its own system account (R-AUTH-014), written at every start, so a renamed product name reaches a row
-- written before; no change when it is the name already.
UPDATE app_user SET display_name = sqlc.arg(display_name)::text, display_fold = sqlc.arg(display_fold)::text
 WHERE principal_id = sqlc.arg(principal_id)::text::uuid AND is_break_glass
   AND display_name IS DISTINCT FROM sqlc.arg(display_name)::text;

-- name: RenameBreakGlassUser :execrows
UPDATE principal SET name = sqlc.arg(name)::text WHERE id = sqlc.arg(id)::text::uuid AND name <> sqlc.arg(name)::text;

-- name: PrincipalKindByName :many
SELECT p.id::text AS id, coalesce(u.is_break_glass, false)::bool AS is_break_glass
  FROM principal p LEFT JOIN app_user u ON u.principal_id = p.id
 WHERE p.kind = 'user' AND p.name = sqlc.arg(name)::text;

-- name: EndSessionOfPrincipal :many
-- One live session of a principal (DELETE /users/me/sessions/{id}, R-AUTH-010) ends with a reason that withdraws it; a session of
-- another principal matches nothing. WithdrawEndedSessionOfPrincipal then marks it when it had ended already (Q-AUTHZ-262).
UPDATE ui_session SET ended_at = now(), end_reason = sqlc.arg(reason)::text, withdrawn_at = now()
 WHERE id = sqlc.arg(id)::text::uuid AND principal_id = sqlc.arg(principal_id)::text::uuid AND ended_at IS NULL
RETURNING id::text AS id, encode(secret_sha256, 'hex')::text AS secret_sha256_hex;

-- name: WithdrawEndedSessionOfPrincipal :many
-- The second statement of the end of one session: a session of the principal that had ended already, or ended while the first
-- statement waited for it, is withdrawn all the same, so that a delete job it queued stops (Q-AUTHZ-262).
UPDATE ui_session SET withdrawn_at = now()
 WHERE id = sqlc.arg(id)::text::uuid AND principal_id = sqlc.arg(principal_id)::text::uuid
   AND ended_at IS NOT NULL AND withdrawn_at IS NULL
RETURNING id::text AS id;

-- name: EndSessionsOfPrincipalExcept :many
-- Every open session of a principal but one (DELETE /users/me/sessions?keepCurrent=true) ends with a reason that withdraws it;
-- WithdrawEndedSessionsOfPrincipalExcept then marks the ones that had ended already (Q-AUTHZ-262).
UPDATE ui_session SET ended_at = now(), end_reason = sqlc.arg(reason)::text, withdrawn_at = now()
 WHERE principal_id = sqlc.arg(principal_id)::text::uuid AND ended_at IS NULL AND id <> sqlc.arg(keep_id)::text::uuid
RETURNING id::text AS id, encode(secret_sha256, 'hex')::text AS secret_sha256_hex;

-- name: WithdrawEndedSessionsOfPrincipalExcept :many
-- The second statement of the end of the other sessions, in the same transaction after the first: every session of the principal that
-- had ended already, or ended while the first statement waited for it, is withdrawn, the sessions the kept one replaced by a sign-in or
-- a re-authentication included. Only the kept session itself stays: an ended predecessor authenticates nothing, and keeping it would
-- keep only the delete jobs queued with it, which is what a stolen copy of the browser's earlier session carries (Q-AUTHZ-262).
UPDATE ui_session SET withdrawn_at = now()
 WHERE principal_id = sqlc.arg(principal_id)::text::uuid AND ended_at IS NOT NULL AND withdrawn_at IS NULL
   AND id <> sqlc.arg(keep_id)::text::uuid
RETURNING id::text AS id;

-- name: ClaimBreakGlassChallenge :many
-- A local administrator sign-in whose security-key assertion was accepted claims its challenge (R-AUTH-048, Q-AUTH-618): one row
-- comes back for the first claim, none for an assertion that was used already, on whichever replica. The expired claims are
-- deleted in the same statement, so the table holds at most the challenges of the last few minutes. keep_s is how long the claim
-- outlives the statement on the database's clock: the challenge's remaining life plus a margin for the replica's clock.
WITH expired AS (
    DELETE FROM break_glass_challenge_used WHERE expires_at < now()
)
INSERT INTO break_glass_challenge_used (challenge_sha256, expires_at)
VALUES (sqlc.arg(challenge_sha256)::bytea, now() + make_interval(secs => sqlc.arg(keep_s)::float8))
ON CONFLICT (challenge_sha256) DO NOTHING
RETURNING challenge_sha256;

-- name: CLILoginInsert :many
-- A pending command-line login of npm's web login, of the device grant or of Terraform's login (R-AUTH-034, R-AUTH-036). A device login's user code is
-- unique among the pending logins: the statement inserts nothing while a pending login holds the code, and the caller draws another.
INSERT INTO cli_login (id, public_id_sha256, poll_secret_sha256, client_kind, client_name, repository_key, user_code,
                       requested_addr, requested_ua, status, token_scope, token_self_rotatable, redirect_uri, code_challenge,
                       oauth_state, login_host, expires_at)
SELECT sqlc.arg(id)::text::uuid, sqlc.arg(public_id_sha256)::bytea, sqlc.arg(poll_secret_sha256)::bytea, sqlc.arg(client_kind)::text,
       NULLIF(sqlc.arg(client_name)::text, ''), NULLIF(sqlc.arg(repository_key)::text, ''), NULLIF(sqlc.arg(user_code)::text, ''),
       NULLIF(sqlc.arg(requested_addr)::text, '')::inet, NULLIF(sqlc.arg(requested_ua)::text, ''), 'pending',
       NULLIF(sqlc.arg(token_scope)::text, '')::jsonb, sqlc.arg(self_rotatable)::boolean,
       NULLIF(sqlc.arg(redirect_uri)::text, ''), NULLIF(sqlc.arg(code_challenge)::text, ''), NULLIF(sqlc.arg(oauth_state)::text, ''),
       NULLIF(sqlc.arg(login_host)::text, ''), now() + make_interval(secs => sqlc.arg(ttl_secs)::float8)
 WHERE sqlc.arg(user_code)::text = ''
    OR NOT EXISTS (SELECT 1 FROM cli_login
                    WHERE user_code = sqlc.arg(user_code)::text AND status = 'pending' AND expires_at > now())
RETURNING created_at, expires_at;

-- name: CLILoginByPublicID :many
-- The record the approval page shows (R-AUTH-034 step 2). An expired login is not found: it can no longer be decided or polled.
SELECT c.id::text AS id, c.client_kind, coalesce(c.client_name, '')::text AS client_name,
       coalesce(c.repository_key, '')::text AS repository_key, coalesce(c.user_code, '')::text AS user_code,
       coalesce(host(c.requested_addr), '')::text AS requested_addr, coalesce(c.requested_ua, '')::text AS requested_ua, c.status,
       coalesce(d.name, '')::text AS decided_by_name, coalesce(c.token_scope::text, '')::text AS token_scope,
       coalesce(extract(epoch FROM c.token_ttl), 0)::bigint AS token_ttl_secs, c.token_self_rotatable, c.refused_poll_count,
       coalesce(host(c.last_refused_addr), '')::text AS last_refused_addr, c.last_refused_at, c.created_at, c.expires_at,
       coalesce(c.login_host, '')::text AS login_host
  FROM cli_login c LEFT JOIN principal d ON d.id = c.decided_by
 WHERE c.public_id_sha256 = sqlc.arg(public_id_sha256)::bytea AND c.expires_at > now();

-- name: CLILoginClaimUserCode :many
-- The device page's lookup by the typed user code (R-AUTH-036): the pending device login of the code gets the new public ID that
-- the page addresses it by from now on; a public ID handed out before stops working.
UPDATE cli_login SET public_id_sha256 = sqlc.arg(public_id_sha256)::bytea
 WHERE id = (SELECT id FROM cli_login
              WHERE user_code = sqlc.arg(user_code)::text AND client_kind = 'device' AND status = 'pending' AND expires_at > now()
              ORDER BY created_at LIMIT 1)
RETURNING id::text AS id;

-- name: CLILoginApprove :many
-- The approval (R-AUTH-034 step 2, R-AUTH-036): final and bound to the deciding user. A scope the approver names replaces the
-- requested one; the self-rotation a device asked for stays only while the approver keeps it.
UPDATE cli_login
   SET status = 'approved', decided_by = sqlc.arg(decided_by)::text::uuid,
       token_scope = coalesce(NULLIF(sqlc.arg(token_scope)::text, '')::jsonb, token_scope),
       token_ttl = make_interval(secs => sqlc.arg(ttl_secs)::float8),
       token_self_rotatable = token_self_rotatable AND sqlc.arg(keep_self_rotation)::boolean
 WHERE public_id_sha256 = sqlc.arg(public_id_sha256)::bytea AND status = 'pending' AND expires_at > now()
RETURNING id::text AS id, client_kind, coalesce(client_name, '')::text AS client_name,
          coalesce(repository_key, '')::text AS repository_key, coalesce(host(requested_addr), '')::text AS requested_addr,
          coalesce(token_scope::text, '')::text AS token_scope, token_self_rotatable;

-- name: CLILoginDeny :many
UPDATE cli_login SET status = 'denied', decided_by = sqlc.arg(decided_by)::text::uuid
 WHERE public_id_sha256 = sqlc.arg(public_id_sha256)::bytea AND status = 'pending' AND expires_at > now()
RETURNING id::text AS id, client_kind, coalesce(client_name, '')::text AS client_name,
          coalesce(repository_key, '')::text AS repository_key, coalesce(host(requested_addr), '')::text AS requested_addr;

-- name: CLILoginLockByPollSecret :many
-- One poll of npm's web login (R-AUTH-034 step 3) under the row's lock: the refused-poll record and its event are decided here,
-- and the approved login is consumed in the same transaction that mints its token.
SELECT c.id::text AS id, c.status, (c.expires_at <= now())::boolean AS expired,
       coalesce(host(c.requested_addr), '')::text AS requested_addr, coalesce(host(c.last_refused_addr), '')::text AS last_refused_addr,
       coalesce(c.decided_by::text, '')::text AS decided_by, coalesce(c.repository_key, '')::text AS repository_key,
       coalesce(c.token_scope::text, '')::text AS token_scope, coalesce(extract(epoch FROM c.token_ttl), 0)::bigint AS token_ttl_secs,
       c.token_self_rotatable
  FROM cli_login c
 WHERE c.poll_secret_sha256 = sqlc.arg(poll_secret_sha256)::bytea AND c.client_kind = 'npm'
   FOR UPDATE OF c;

-- name: CLILoginRefusePoll :exec
-- A poll from outside the network that started the login (R-AUTH-034 address binding), under the row's lock.
UPDATE cli_login
   SET refused_poll_count = refused_poll_count + 1, last_refused_addr = NULLIF(sqlc.arg(addr)::text, '')::inet, last_refused_at = now()
 WHERE id = sqlc.arg(id)::text::uuid;

-- name: CLILoginDevicePoll :many
-- One poll of the device grant (R-AUTH-036): it reads and sets last_polled_at in one statement under the row's lock, so a poll that
-- follows the previous one by less than the interval is known on whichever replica it arrives. since_ms is -1 for the first poll.
WITH prev AS (
    SELECT id, last_polled_at FROM cli_login
     WHERE poll_secret_sha256 = sqlc.arg(poll_secret_sha256)::bytea AND client_kind = 'device'
       FOR UPDATE
)
UPDATE cli_login c SET last_polled_at = clock_timestamp()
  FROM prev
 WHERE c.id = prev.id
RETURNING c.id::text AS id, c.status, (c.expires_at <= now())::boolean AS expired,
          coalesce((extract(epoch FROM (clock_timestamp() - prev.last_polled_at)) * 1000)::bigint, -1)::bigint AS since_ms,
          coalesce(c.decided_by::text, '')::text AS decided_by, coalesce(c.client_name, '')::text AS client_name,
          coalesce(c.token_scope::text, '')::text AS token_scope, coalesce(extract(epoch FROM c.token_ttl), 0)::bigint AS token_ttl_secs,
          c.token_self_rotatable;

-- name: CLILoginConsume :execrows
-- The one consumption of an approved login (R-AUTH-034): in the transaction that inserts the token, so two polls of one approval on
-- two replicas mint one token.
UPDATE cli_login SET status = 'consumed'
 WHERE id = sqlc.arg(id)::text::uuid AND status = 'approved' AND expires_at > now();

-- name: CLILoginDecider :many
-- The approver of a login as the actor of the token it mints.
SELECT id::text AS id, kind, name FROM principal WHERE id = sqlc.arg(id)::text::uuid;
-- name: CLILoginIssueCode :many
-- The authorization code of an approved Terraform login (R-AUTH-036, Q-AUTH-689): in the transaction of the approval, its SHA-256 takes
-- the place of the random poll secret no one knew, and the redirect the browser follows comes back with the client's state.
UPDATE cli_login SET poll_secret_sha256 = sqlc.arg(code_sha256)::bytea
 WHERE id = sqlc.arg(id)::text::uuid AND client_kind = 'terraform' AND status = 'approved' AND expires_at > now()
RETURNING coalesce(redirect_uri, '')::text AS redirect_uri, coalesce(oauth_state, '')::text AS oauth_state;
-- name: CLILoginLockByCode :many
-- One exchange of a Terraform login's authorization code (R-AUTH-036) under the row's lock: the checks of the exchange read what the
-- authorization request named, and the approved login is consumed in the transaction that mints its token.
SELECT c.id::text AS id, c.status, (c.expires_at <= now())::boolean AS expired, coalesce(c.redirect_uri, '')::text AS redirect_uri,
       coalesce(c.code_challenge, '')::text AS code_challenge, coalesce(c.decided_by::text, '')::text AS decided_by,
       coalesce(c.token_scope::text, '')::text AS token_scope, coalesce(extract(epoch FROM c.token_ttl), 0)::bigint AS token_ttl_secs,
       c.token_self_rotatable
  FROM cli_login c
 WHERE c.poll_secret_sha256 = sqlc.arg(code_sha256)::bytea AND c.client_kind = 'terraform'
   FOR UPDATE OF c;
-- name: CLILoginEnd :exec
-- A refused exchange of a known code ends its login (Q-AUTH-689): the code is spent, the record is gone, and session-cleanup deletes the row.
-- The expiry goes back to the start of the login for the reason at CLILoginWithdraw.
UPDATE cli_login SET expires_at = created_at WHERE id = sqlc.arg(id)::text::uuid;

-- name: CLILoginWithdraw :exec
-- Withdrawing a person's credentials ends the logins the person approved and no tool collected (R-AUTH-034, Q-AUTH-701): the revocation of
-- all tokens, the end of sessions and the disable run it first in their transaction, before they lock or write the principal's row, since a
-- poll locks the login's row first and its owner's second. The expiry goes back to the start of the login, not to now(): a poll compares it
-- with the start of its own transaction, which may be older than this one.
UPDATE cli_login SET expires_at = created_at
 WHERE decided_by = sqlc.arg(principal_id)::text::uuid AND status = 'approved';

-- name: CLILoginWithdrawAll :exec
-- CLILoginWithdraw for everybody, with the end of every session (R-AUTH-015).
UPDATE cli_login SET expires_at = created_at WHERE status = 'approved';

-- name: AdvanceBreakGlassKeyCounter :many
-- The signature counter of an accepted security-key assertion (R-AUTH-048, Q-AUTH-20124): one row comes back when it is the
-- credential's first or grew, or when the authenticator keeps none (0 after 0); none when it did not grow, and then the stored value,
-- the highest seen, stays.
INSERT INTO break_glass_key_counter AS c (credential_id, sign_count)
VALUES (sqlc.arg(credential_id)::bytea, sqlc.arg(sign_count)::bigint)
ON CONFLICT (credential_id) DO UPDATE SET sign_count = EXCLUDED.sign_count, updated_at = now()
 WHERE c.sign_count < EXCLUDED.sign_count OR (c.sign_count = 0 AND EXCLUDED.sign_count = 0)
RETURNING c.sign_count;
