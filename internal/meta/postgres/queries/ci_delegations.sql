-- Queries of the delegations of CI mappings (R-CI-023, Q-CI-94 to Q-CI-96). A delegation belongs to one issuer and names its
-- delegate, a user or a group, by principal ID; its mappings are those of the tier 'delegation:<id>' of that issuer. Every write
-- runs on the caller's meta.Tx after CiIssuerLock took the issuer's row FOR UPDATE, so a delegation and the mappings of its tier
-- change one after the other.

-- name: CiDelegationList :many
-- The delegations of an issuer, oldest first, with the delegate's kind and stored name and the number of mappings of each tier.
SELECT d.id::text AS id, d.issuer_id::text AS issuer_id, i.name AS issuer, d.principal_kind, COALESCE(d.principal_id::text, '')::text AS principal_id,
       COALESCE(p.name, '')::text AS principal_name, d.allowed_repository_ids, d.allowed_tenant_ids, d.allowed_repositories, d.allowed_actions,
       COALESCE(extract(epoch FROM d.max_ttl), 0)::bigint AS max_ttl_secs, d.description, d.version, d.created_by,
       (extract(epoch FROM d.created_at) * 1000000)::bigint AS created_us, (extract(epoch FROM d.updated_at) * 1000000)::bigint AS updated_us,
       (SELECT count(*) FROM ci_mappings m WHERE m.delegation_id = d.id)::bigint AS mapping_count
  FROM ci_delegations d JOIN ci_issuers i ON i.id = d.issuer_id LEFT JOIN principal p ON p.id = d.principal_id
 WHERE i.name = sqlc.arg(issuer)::text
 ORDER BY d.created_at, d.id;

-- name: CiDelegationByID :many
-- One delegation of an issuer; a delegation of another issuer is no row.
SELECT d.id::text AS id, d.issuer_id::text AS issuer_id, i.name AS issuer, d.principal_kind, COALESCE(d.principal_id::text, '')::text AS principal_id,
       COALESCE(p.name, '')::text AS principal_name, d.allowed_repository_ids, d.allowed_tenant_ids, d.allowed_repositories, d.allowed_actions,
       COALESCE(extract(epoch FROM d.max_ttl), 0)::bigint AS max_ttl_secs, d.description, d.version, d.created_by,
       (extract(epoch FROM d.created_at) * 1000000)::bigint AS created_us, (extract(epoch FROM d.updated_at) * 1000000)::bigint AS updated_us,
       (SELECT count(*) FROM ci_mappings m WHERE m.delegation_id = d.id)::bigint AS mapping_count
  FROM ci_delegations d JOIN ci_issuers i ON i.id = d.issuer_id LEFT JOIN principal p ON p.id = d.principal_id
 WHERE i.name = sqlc.arg(issuer)::text AND d.id::text = sqlc.arg(id)::text;

-- name: CiDelegationLock :many
-- The delegation's row FOR UPDATE under the issuer's lock: a save of one of its mappings takes it FOR SHARE (CiDelegationShare),
-- so a change of the bounds and a save of a mapping run one after the other.
SELECT id::text AS id, version FROM ci_delegations
 WHERE id::text = sqlc.arg(id)::text AND issuer_id = sqlc.arg(issuer_id)::text::uuid FOR UPDATE;

-- name: CiDelegationShare :many
-- The delegation's row FOR SHARE in the transaction of a save of one of its mappings.
SELECT id::text AS id FROM ci_delegations
 WHERE id::text = sqlc.arg(id)::text AND issuer_id = sqlc.arg(issuer_id)::text::uuid FOR SHARE;

-- name: CiDelegationInsert :one
INSERT INTO ci_delegations (id, issuer_id, principal_kind, principal_id, allowed_repository_ids, allowed_tenant_ids,
                            allowed_repositories, allowed_actions, max_ttl, description, created_by)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(issuer_id)::text::uuid, sqlc.arg(principal_kind)::text, sqlc.arg(principal_id)::text::uuid,
        sqlc.arg(allowed_repository_ids)::text[], sqlc.arg(allowed_tenant_ids)::text[], sqlc.arg(allowed_repositories)::text[],
        sqlc.arg(allowed_actions)::text[],
        CASE WHEN sqlc.arg(max_ttl_secs)::bigint > 0 THEN make_interval(secs => sqlc.arg(max_ttl_secs)::bigint::float8) END,
        sqlc.arg(description)::text, sqlc.arg(created_by)::text)
RETURNING id::text AS id;

-- name: CiDelegationUpdate :exec
-- The full replacement of a delegation (R-CI-023, R-CI-002): the bounds and the delegate; version moves.
UPDATE ci_delegations
   SET principal_kind = sqlc.arg(principal_kind)::text, principal_id = sqlc.arg(principal_id)::text::uuid,
       allowed_repository_ids = sqlc.arg(allowed_repository_ids)::text[], allowed_tenant_ids = sqlc.arg(allowed_tenant_ids)::text[],
       allowed_repositories = sqlc.arg(allowed_repositories)::text[], allowed_actions = sqlc.arg(allowed_actions)::text[],
       max_ttl = CASE WHEN sqlc.arg(max_ttl_secs)::bigint > 0 THEN make_interval(secs => sqlc.arg(max_ttl_secs)::bigint::float8) END,
       description = sqlc.arg(description)::text, version = version + 1, updated_at = now()
 WHERE id::text = sqlc.arg(id)::text;

-- name: CiDelegationDelete :exec
DELETE FROM ci_delegations WHERE id::text = sqlc.arg(id)::text;

-- name: CiDelegationPrincipal :many
-- The principal a delegation names, a user or a group, by its kind and stored name.
SELECT id::text AS id FROM principal WHERE kind = sqlc.arg(kind)::text AND name = sqlc.arg(name)::text;

-- name: CiDelegationsOfPrincipals :many
-- The delegations whose delegate is one of the principals (a caller's user and groups), with their issuer: the admission of a
-- delegate (R-CI-023) and its list in /authz/me.
SELECT d.id::text AS id, i.name AS issuer FROM ci_delegations d JOIN ci_issuers i ON i.id = d.issuer_id
 WHERE d.principal_id::text = ANY(sqlc.arg(principals)::text[])
 ORDER BY i.name, d.created_at, d.id;

-- name: CiDelegatedMappingPrincipals :many
-- The principals of the mappings of the delegations whose delegate is one of the principals: the credentials a delegated
-- manager of a policy controls through its CI delegations (authorization.md R-AUTHZ-025, R-CI-023).
SELECT m.principal_id::text AS id FROM ci_mappings m JOIN ci_delegations d ON d.id = m.delegation_id
 WHERE d.principal_id::text = ANY(sqlc.arg(principals)::text[]);

-- name: CiMappingListOfTier :many
-- The mappings of one tier of an issuer in priority order: a delegation's (R-CI-023).
SELECT m.id::text AS id, m.issuer_id::text AS issuer_id, i.name AS issuer, m.principal_id::text AS principal_id, m.tier, COALESCE(m.project_id::text, '')::text AS project_id,
       COALESCE(m.delegation_id::text, '')::text AS delegation_id, m.name, m.priority, m.enabled,
       m.match, m.grants, COALESCE(extract(epoch FROM m.max_ttl), 0)::bigint AS max_ttl_secs, m.options, m.labels, m.description, m.version, m.grant_version,
       m.created_by, (extract(epoch FROM m.created_at) * 1000000)::bigint AS created_us,
       (extract(epoch FROM m.updated_at) * 1000000)::bigint AS updated_us
  FROM ci_mappings m JOIN ci_issuers i ON i.id = m.issuer_id
 WHERE i.name = sqlc.arg(issuer)::text AND m.tier = sqlc.arg(tier)::text
 ORDER BY m.priority;
