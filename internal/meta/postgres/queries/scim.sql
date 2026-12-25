-- SCIM 2.0 provisioning (identity-and-authentication.md R-AUTH-039). The identity provider sees every user but the local
-- administrator and the system users, and only the groups of origin scim; it writes through principal.Manager, whose queries are
-- in identity.sql. These are the reads of the SCIM routes, the connector account and its declared token.

-- name: ScimConnector :many
-- The SCIM connector: the one service account quader migrate marked (Q-AUTH-660).
SELECT p.id::text AS id, p.name, p.status
  FROM service_account s JOIN principal p ON p.id = s.principal_id
 WHERE s.scim_connector;

-- name: ScimMarkConnector :many
-- Mark the instance service account as the SCIM connector. No row: the account belongs to a project or a repository.
UPDATE service_account SET scim_connector = true
 WHERE principal_id = sqlc.arg(id)::text::uuid AND project_id IS NULL AND repository_id IS NULL
RETURNING principal_id::text AS id;

-- name: ScimHoldsGrants :one
-- What keeps a service account from becoming the connector: a role or a group membership, an entry of a permission policy, and a
-- technical token of its own, which the SCIM routes would accept with the scope it has.
SELECT (EXISTS (SELECT 1 FROM authz_role_binding b WHERE b.principal_id = sqlc.arg(id)::text::uuid)
        OR EXISTS (SELECT 1 FROM group_membership m WHERE m.member_id = sqlc.arg(id)::text::uuid))::boolean AS roles_or_groups,
       (EXISTS (SELECT 1 FROM authz_policy_entry e WHERE e.principal_id = sqlc.arg(id)::text::uuid)
        OR EXISTS (SELECT 1 FROM authz_project_policy_entry e WHERE e.principal_id = sqlc.arg(id)::text::uuid))::boolean AS policies,
       EXISTS (SELECT 1 FROM technical_token t WHERE t.service_account_id = sqlc.arg(id)::text::uuid)::boolean AS tokens;

-- name: ScimIsConnector :one
SELECT EXISTS (SELECT 1 FROM service_account WHERE principal_id = sqlc.arg(id)::text::uuid AND scim_connector);

-- name: ScimConnectorSecrets :many
-- The live secrets of the connector's technical token scim, newest first: configuration says the values file declared it.
SELECT t.id::text AS id, t.secret_sha256, t.hint, t.created_via, t.created_at, t.expires_at, t.last_used_at
  FROM api_token t JOIN service_account s ON s.principal_id = t.principal_id AND s.scim_connector
  JOIN technical_token tt ON tt.id = t.technical_token_id AND tt.name = 'scim'
 WHERE t.revoked_at IS NULL AND (t.expires_at IS NULL OR t.expires_at > now())
 ORDER BY t.created_at DESC, t.id;

-- name: ScimLastRequest :one
-- When the connector's tokens were last used (R-AUTH-031): the last request of the identity provider, no write of its own.
SELECT max(t.last_used_at)::timestamptz AS last_used_at
  FROM api_token t JOIN service_account s ON s.principal_id = t.principal_id AND s.scim_connector;

-- name: ScimTokenDeclared :one
-- Whether the token is the connector's declared token (created_via configuration): the values file rules it (409 managed_by_config).
SELECT EXISTS (SELECT 1 FROM api_token t JOIN service_account s ON s.principal_id = t.principal_id AND s.scim_connector
                WHERE t.id = sqlc.arg(id)::text::uuid AND t.created_via = 'configuration');

-- name: ScimCounts :one
-- The users and groups SCIM provisioned, for the settings status.
SELECT (SELECT count(*) FROM app_user WHERE origin = 'scim') AS users,
       (SELECT count(*) FROM user_group WHERE origin = 'scim') AS groups;

-- name: ScimUsers :many
-- The users SCIM sees (every user but the local administrator and origin system), filtered by one attribute or none, in creation
-- order: SCIM pages by position (startIndex), so the order must not move when a user is renamed.
SELECT p.id::text AS id, p.name, p.status, p.created_at, p.revision,
       coalesce(u.email, '')::text AS email, coalesce(u.display_name, '')::text AS display_name, u.origin,
       coalesce(u.scim_external_id, '')::text AS external_id, coalesce(u.disabled_reason, '')::text AS disabled_reason
  FROM principal p JOIN app_user u ON u.principal_id = p.id
 WHERE p.kind = 'user' AND NOT u.is_break_glass AND u.origin <> 'system'
   AND (sqlc.arg(user_name)::text = '' OR p.name = sqlc.arg(user_name)::text)
   AND (sqlc.arg(external_id)::text = '' OR u.scim_external_id = sqlc.arg(external_id)::text)
   AND (sqlc.arg(id)::text = '' OR p.id::text = sqlc.arg(id)::text)
 ORDER BY p.created_at, p.id
 LIMIT sqlc.arg(max_rows)::int OFFSET sqlc.arg(skip)::int;

-- name: ScimCountUsers :one
SELECT count(*)
  FROM principal p JOIN app_user u ON u.principal_id = p.id
 WHERE p.kind = 'user' AND NOT u.is_break_glass AND u.origin <> 'system'
   AND (sqlc.arg(user_name)::text = '' OR p.name = sqlc.arg(user_name)::text)
   AND (sqlc.arg(external_id)::text = '' OR u.scim_external_id = sqlc.arg(external_id)::text)
   AND (sqlc.arg(id)::text = '' OR p.id::text = sqlc.arg(id)::text);

-- name: ScimUserGroups :many
-- The SCIM groups a user is a member of, for the read-only groups attribute of a user.
SELECT g.id::text AS id, g.name
  FROM group_membership m JOIN principal g ON g.id = m.group_id JOIN user_group ug ON ug.principal_id = m.group_id
 WHERE m.member_id = sqlc.arg(id)::text::uuid AND ug.origin = 'scim' AND m.source = 'scim'
 ORDER BY g.name;

-- name: ScimGroups :many
-- The groups of origin scim, filtered by one attribute or none, in creation order.
SELECT p.id::text AS id, p.name, p.created_at, p.revision, coalesce(g.scim_external_id, '')::text AS external_id
  FROM principal p JOIN user_group g ON g.principal_id = p.id
 WHERE p.kind = 'group' AND g.origin = 'scim'
   AND (sqlc.arg(display_name)::text = '' OR p.name = sqlc.arg(display_name)::text)
   AND (sqlc.arg(external_id)::text = '' OR g.scim_external_id = sqlc.arg(external_id)::text)
   AND (sqlc.arg(id)::text = '' OR p.id::text = sqlc.arg(id)::text)
 ORDER BY p.created_at, p.id
 LIMIT sqlc.arg(max_rows)::int OFFSET sqlc.arg(skip)::int;

-- name: ScimCountGroups :one
SELECT count(*)
  FROM principal p JOIN user_group g ON g.principal_id = p.id
 WHERE p.kind = 'group' AND g.origin = 'scim'
   AND (sqlc.arg(display_name)::text = '' OR p.name = sqlc.arg(display_name)::text)
   AND (sqlc.arg(external_id)::text = '' OR g.scim_external_id = sqlc.arg(external_id)::text)
   AND (sqlc.arg(id)::text = '' OR p.id::text = sqlc.arg(id)::text);

-- name: ScimGroupMembers :many
-- The members SCIM gave a group (source scim), for the members attribute.
SELECT p.id::text AS id, p.name
  FROM group_membership m JOIN principal p ON p.id = m.member_id
 WHERE m.group_id = sqlc.arg(group_id)::text::uuid AND m.source = 'scim'
 ORDER BY p.name;

-- name: ScimSetUser :exec
-- A user's SCIM attributes: origin scim (the adoption of a jit or admin user, R-AUTH-039) and its externalId.
UPDATE app_user SET origin = 'scim', scim_external_id = NULLIF(sqlc.arg(external_id)::text, '')
 WHERE principal_id = sqlc.arg(id)::text::uuid;

-- name: ScimSetGroupExternalID :exec
UPDATE user_group SET scim_external_id = NULLIF(sqlc.arg(external_id)::text, '')
 WHERE principal_id = sqlc.arg(id)::text::uuid;

-- name: ScimExternalIDTaken :one
-- Whether another user, or another group, holds the externalId (409 uniqueness).
SELECT (EXISTS (SELECT 1 FROM app_user WHERE scim_external_id = sqlc.arg(external_id)::text
                AND principal_id <> sqlc.arg(id)::text::uuid AND sqlc.arg(kind)::text = 'user')
        OR EXISTS (SELECT 1 FROM user_group WHERE scim_external_id = sqlc.arg(external_id)::text
                   AND principal_id <> sqlc.arg(id)::text::uuid AND sqlc.arg(kind)::text = 'group'))::boolean AS taken;

-- name: ScimClaimPendingLink :many
-- The first login of the SCIM login provider claims the pending link of the SCIM user whose externalId equals the configured claim
-- (auth.scim.link_by external_id_claim, R-AUTH-039): each pending link is used once, as by name.
UPDATE user_identity SET subject = sqlc.arg(subject)::text, issuer = sqlc.arg(issuer)::text, linked_at = now()
 WHERE id = (SELECT i.id FROM user_identity i JOIN app_user u ON u.principal_id = i.user_id
              WHERE i.provider_id = sqlc.arg(provider_id)::text AND i.subject IS NULL
                AND u.origin = 'scim' AND u.scim_external_id = sqlc.arg(external_id)::text
              LIMIT 1)
   AND subject IS NULL
RETURNING user_id::text AS user_id;

-- name: ScimUserState :many
-- A user's origin and disabled reason: an administrator's change of what SCIM owns is refused (409 managed_by_scim).
SELECT u.origin, coalesce(u.disabled_reason, '')::text AS disabled_reason, u.is_break_glass, p.name, p.status
  FROM app_user u JOIN principal p ON p.id = u.principal_id
 WHERE u.principal_id = sqlc.arg(id)::text::uuid;

-- name: ScimTokenHashUsed :one
-- Whether a token row holds the value's hash, whatever its state: a declared value that was revoked is not stored again.
SELECT EXISTS (SELECT 1 FROM api_token WHERE secret_sha256 = sqlc.arg(secret_sha256)::bytea);
