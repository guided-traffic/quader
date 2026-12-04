-- Provider connections and connected accounts (ci-federation.md R-CI-037, identity-and-authentication.md R-AUTH-047).

-- name: CiProviderConnectionUpsert :exec
-- quader migrate: a connection of ci.providers, created or replaced by name.
INSERT INTO ci_provider_connections (name, kind, web_url, api_url, client_id, ca_bundle_ref, use_outbound_proxy)
VALUES (sqlc.arg(name)::text, sqlc.arg(kind)::text, sqlc.arg(web_url)::text, sqlc.arg(api_url)::text,
        nullif(sqlc.arg(client_id)::text, ''), nullif(sqlc.arg(ca_bundle_ref)::text, ''), sqlc.arg(use_outbound_proxy)::bool)
ON CONFLICT (name) DO UPDATE
   SET kind = EXCLUDED.kind, web_url = EXCLUDED.web_url, api_url = EXCLUDED.api_url, client_id = EXCLUDED.client_id,
       ca_bundle_ref = EXCLUDED.ca_bundle_ref, use_outbound_proxy = EXCLUDED.use_outbound_proxy, applied_at = now()
 WHERE (ci_provider_connections.kind, ci_provider_connections.web_url, ci_provider_connections.api_url,
        ci_provider_connections.client_id, ci_provider_connections.ca_bundle_ref, ci_provider_connections.use_outbound_proxy)
       IS DISTINCT FROM (EXCLUDED.kind, EXCLUDED.web_url, EXCLUDED.api_url, EXCLUDED.client_id, EXCLUDED.ca_bundle_ref,
                         EXCLUDED.use_outbound_proxy);

-- name: CiProviderConnectionsRemoved :many
-- quader migrate: the connections ci.providers no longer declares, with the accounts each held, before they are deleted.
SELECT c.name, coalesce(a.id::text, '')::text AS account_id, coalesce(a.principal_id::text, '')::text AS principal_id,
       coalesce(a.login, '')::text AS login
  FROM ci_provider_connections c
  LEFT JOIN user_ci_account a ON a.provider = c.name
 WHERE NOT (c.name = ANY (sqlc.arg(declared)::text[]))
 ORDER BY c.name, a.id;

-- name: CiProviderConnectionsDelete :execrows
-- The accounts and their access go with the cascades.
DELETE FROM ci_provider_connections WHERE NOT (name = ANY (sqlc.arg(declared)::text[]));

-- name: CiAccountsOfPrincipal :many
-- The accounts of a user with the access of one session: active_until is the end of that session's access, NULL when the session
-- holds none ("connects when you browse"). sessions counts the sessions that hold access now (the administrator's view).
SELECT a.id::text AS id, a.provider, a.provider_account_id, a.login, a.how, a.connected_at, a.last_used_at,
       t.expires_at AS active_until,
       (SELECT count(*) FROM user_ci_account_token x WHERE x.account_id = a.id AND x.expires_at > now())::bigint AS sessions
  FROM user_ci_account a
  LEFT JOIN user_ci_account_token t
         ON t.account_id = a.id AND t.session_id::text = sqlc.arg(session_id)::text AND t.expires_at > now()
 WHERE a.principal_id = sqlc.arg(principal_id)::text::uuid
 ORDER BY a.provider, a.login, a.id;

-- name: CiAccountCountOfPrincipal :one
SELECT count(*)::bigint FROM user_ci_account WHERE principal_id = sqlc.arg(principal_id)::text::uuid;

-- name: CiAccountUpsert :one
-- A connect: the account link of the user at that provider, created or brought up to date (login, how). Returns the row's ID.
INSERT INTO user_ci_account (id, principal_id, provider, provider_account_id, login, how)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(principal_id)::text::uuid, sqlc.arg(provider)::text,
        sqlc.arg(provider_account_id)::text, sqlc.arg(login)::text, sqlc.arg(how)::text)
ON CONFLICT (principal_id, provider, provider_account_id) DO UPDATE
   SET login = EXCLUDED.login, how = EXCLUDED.how
RETURNING id::text AS id, (xmax = 0)::bool AS created;

-- name: CiAccountTokenPut :exec
-- The access of one session to one account, sealed with the session's cookie; a new connect in the same session replaces it. It ends
-- with the provider's token or with the session's absolute end, whichever comes first.
INSERT INTO user_ci_account_token (session_id, account_id, sealed, expires_at)
SELECT s.id, sqlc.arg(account_id)::text::uuid, sqlc.arg(sealed)::text,
       least(now() + make_interval(secs => sqlc.arg(ttl_seconds)::float8), s.absolute_expires_at)
  FROM ui_session s
 WHERE s.id = sqlc.arg(session_id)::text::uuid AND s.ended_at IS NULL
ON CONFLICT (session_id, account_id) DO UPDATE SET sealed = EXCLUDED.sealed, expires_at = EXCLUDED.expires_at, created_at = now();

-- name: CiAccountTokenGet :many
-- The sealed access of one session to one account of the session's own principal; nothing once it expired.
SELECT a.provider, a.provider_account_id, t.sealed, t.expires_at
  FROM user_ci_account_token t
  JOIN user_ci_account a ON a.id = t.account_id
  JOIN ui_session s ON s.id = t.session_id
 WHERE t.session_id = sqlc.arg(session_id)::text::uuid AND t.account_id = sqlc.arg(account_id)::text::uuid
   AND a.principal_id = s.principal_id AND s.ended_at IS NULL AND t.expires_at > now();

-- name: CiAccountTokensOfSession :many
-- Every sealed access of one session, for the revocation at logout: the session's own accounts only.
SELECT a.id::text AS account_id, a.provider, a.provider_account_id, t.sealed
  FROM user_ci_account_token t
  JOIN user_ci_account a ON a.id = t.account_id
  JOIN ui_session s ON s.id = t.session_id
 WHERE t.session_id = sqlc.arg(session_id)::text::uuid AND a.principal_id = s.principal_id AND t.expires_at > now();

-- name: CiAccountTokenDelete :exec
DELETE FROM user_ci_account_token
 WHERE session_id = sqlc.arg(session_id)::text::uuid AND account_id = sqlc.arg(account_id)::text::uuid;

-- name: CiAccountUsed :exec
UPDATE user_ci_account SET last_used_at = now() WHERE id = sqlc.arg(id)::text::uuid;

-- name: CiAccountDelete :many
-- A disconnect by the user or an administrator: the account of that principal goes, its access in every session with it.
DELETE FROM user_ci_account
 WHERE id = sqlc.arg(id)::text::uuid AND principal_id = sqlc.arg(principal_id)::text::uuid
RETURNING provider, login, how;

-- name: DeleteExpiredCiAccountTokens :execrows
-- session-cleanup: the access whose time ran out, also of a session that expired without a request (R-AUTH-043).
DELETE FROM user_ci_account_token
 WHERE (session_id, account_id) IN (SELECT session_id, account_id FROM user_ci_account_token WHERE expires_at <= now() LIMIT 1000);

-- name: CiAccountsPerProvider :many
-- The administrator's list of the connections (GET /api/v1/ci/providers): how many accounts each holds.
SELECT provider, count(*)::bigint AS accounts FROM user_ci_account GROUP BY provider;
