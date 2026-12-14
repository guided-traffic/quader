-- Queries of the identity mappings (R-CI-009, R-CI-017, R-CI-019, Q-CI-10, Q-CI-15), the statements of
-- work package W3 (docs/developer/ci-federation.md). Identifiers are read as text and written through
-- text::uuid (R-ARCH-002). Every write runs on the caller's meta.Tx after CiIssuerLock took the
-- issuer's row FOR UPDATE; it increments the issuer's mappings_version (CiIssuerBumpMappings) and
-- notifies the area ci_mappings. The match, grants and options columns hold the wire form of
-- internal/ci/claims (lowerCamelCase JSON). W3 adds its further statements here.

-- name: CiMappingList :many
-- The mappings of an issuer in evaluation order: the system tier first, then the projects' tiers by key, each by ascending priority (R-CI-009).
SELECT m.id::text AS id, m.issuer_id::text AS issuer_id, i.name AS issuer, m.principal_id::text AS principal_id, m.tier, COALESCE(m.project_id::text, '')::text AS project_id,
       COALESCE(m.delegation_id::text, '')::text AS delegation_id, m.name, m.priority, m.enabled,
       m.match, m.grants, COALESCE(extract(epoch FROM m.max_ttl), 0)::bigint AS max_ttl_secs, m.options, m.labels, m.description, m.version, m.grant_version,
       m.created_by, (extract(epoch FROM m.created_at) * 1000000)::bigint AS created_us,
       (extract(epoch FROM m.updated_at) * 1000000)::bigint AS updated_us
  FROM ci_mappings m JOIN ci_issuers i ON i.id = m.issuer_id
 WHERE i.name = sqlc.arg(issuer)::text
 ORDER BY (m.tier <> 'system'), m.tier, m.priority;

-- name: CiMappingListAll :many
-- Every mapping of every issuer, by issuer name, then in evaluation order: the CI view groups them into pipelines and
-- resolves their grants in memory (R-CI-036), so a page of the view reads them in one statement.
SELECT m.id::text AS id, m.issuer_id::text AS issuer_id, i.name AS issuer, m.principal_id::text AS principal_id, m.tier, COALESCE(m.project_id::text, '')::text AS project_id,
       COALESCE(m.delegation_id::text, '')::text AS delegation_id, m.name, m.priority, m.enabled,
       m.match, m.grants, COALESCE(extract(epoch FROM m.max_ttl), 0)::bigint AS max_ttl_secs, m.options, m.labels, m.description, m.version, m.grant_version,
       m.created_by, (extract(epoch FROM m.created_at) * 1000000)::bigint AS created_us,
       (extract(epoch FROM m.updated_at) * 1000000)::bigint AS updated_us
  FROM ci_mappings m JOIN ci_issuers i ON i.id = m.issuer_id
 ORDER BY i.name, (m.tier <> 'system'), m.tier, m.priority;

-- name: CiMappingsOfIssuerID :many
-- The same rows by issuer ID, for the mapping set a replica caches (R-CI-009): the set and the
-- issuer's versions are read in one transaction by the caller.
SELECT m.id::text AS id, m.issuer_id::text AS issuer_id, i.name AS issuer, m.principal_id::text AS principal_id, m.tier, COALESCE(m.project_id::text, '')::text AS project_id,
       COALESCE(m.delegation_id::text, '')::text AS delegation_id, m.name, m.priority, m.enabled,
       m.match, m.grants, COALESCE(extract(epoch FROM m.max_ttl), 0)::bigint AS max_ttl_secs, m.options, m.labels, m.description, m.version, m.grant_version,
       m.created_by, (extract(epoch FROM m.created_at) * 1000000)::bigint AS created_us,
       (extract(epoch FROM m.updated_at) * 1000000)::bigint AS updated_us
  FROM ci_mappings m JOIN ci_issuers i ON i.id = m.issuer_id
 WHERE m.issuer_id = sqlc.arg(issuer_id)::text::uuid
 ORDER BY (m.tier <> 'system'), m.tier, m.priority;

-- name: CiProvisioningList :many
-- The provisioning choices of every issuer (R-CI-040), by issuer name and priority.
SELECT m.id::text AS id, m.issuer_id::text AS issuer_id, i.name AS issuer, m.principal_id::text AS principal_id, m.tier, COALESCE(m.project_id::text, '')::text AS project_id,
       COALESCE(m.delegation_id::text, '')::text AS delegation_id, m.name, m.priority, m.enabled,
       m.match, m.grants, COALESCE(extract(epoch FROM m.max_ttl), 0)::bigint AS max_ttl_secs, m.options, m.labels, m.description, m.version, m.grant_version,
       m.created_by, (extract(epoch FROM m.created_at) * 1000000)::bigint AS created_us,
       (extract(epoch FROM m.updated_at) * 1000000)::bigint AS updated_us
  FROM ci_mappings m JOIN ci_issuers i ON i.id = m.issuer_id
 WHERE m.tier = 'provisioning'
 ORDER BY i.name, m.priority;

-- name: CiProvisioningLastExchanges :many
-- The newest exchange each of the mappings contributed to (R-CI-040: the list of choices shows it), through the index
-- ci_issuances_contributions on the bundle's contributions; a mapping that never contributed has no row.
SELECT p.id::text AS mapping_id, l.issued_us
  FROM unnest(sqlc.arg(ids)::text[]) AS p(id)
 CROSS JOIN LATERAL (
       SELECT (extract(epoch FROM t.issued_at) * 1000000)::bigint AS issued_us
         FROM ci_token_issuances t
        WHERE t.grants -> 'contributions' @> jsonb_build_array(jsonb_build_object('id', p.id))
        ORDER BY t.issued_at DESC
        LIMIT 1) l;

-- name: CiProvisioningWriters :many
-- The user each of a project's provisioning choices acts for (R-CI-041): the one who last wrote it, by name, and whether that user is
-- active and an Owner of the choice's project now, directly or through a group. A choice whose writer is gone has no row.
SELECT m.id::text AS mapping_id, p.name,
       (p.status = 'active' AND EXISTS (
           SELECT 1 FROM project_member pm
            WHERE pm.project_id = m.project_id AND pm.role = 'owner'
              AND (pm.principal_id = m.written_by
                   OR pm.principal_id IN (SELECT gm.group_id FROM group_membership gm WHERE gm.member_id = m.written_by))))::boolean AS owner
  FROM ci_mappings m JOIN principal p ON p.id = m.written_by
 WHERE m.id = ANY(sqlc.arg(ids)::text[]::uuid[]);

-- name: CiMappingByName :many
-- A name is unique within the issuer's tier (R-CI-009): the same name may be a system mapping and one of each project.
SELECT m.id::text AS id, m.issuer_id::text AS issuer_id, i.name AS issuer, m.principal_id::text AS principal_id, m.tier, COALESCE(m.project_id::text, '')::text AS project_id,
       COALESCE(m.delegation_id::text, '')::text AS delegation_id, m.name, m.priority, m.enabled,
       m.match, m.grants, COALESCE(extract(epoch FROM m.max_ttl), 0)::bigint AS max_ttl_secs, m.options, m.labels, m.description, m.version, m.grant_version,
       m.created_by, (extract(epoch FROM m.created_at) * 1000000)::bigint AS created_us,
       (extract(epoch FROM m.updated_at) * 1000000)::bigint AS updated_us
  FROM ci_mappings m JOIN ci_issuers i ON i.id = m.issuer_id
 WHERE i.name = sqlc.arg(issuer)::text AND m.tier = sqlc.arg(tier)::text AND m.name = sqlc.arg(name)::text;

-- name: CiMappingCount :one
SELECT count(*) FROM ci_mappings WHERE issuer_id = sqlc.arg(issuer_id)::text::uuid;

-- name: CiMappingCountOfTier :one
-- The mappings of one tier of an issuer: a project's tier holds at most ci.mappings.max_per_project of them, so no
-- project fills the issuer's ci.mappings.max_per_issuer alone (Q-CI-49).
SELECT count(*) FROM ci_mappings WHERE issuer_id = sqlc.arg(issuer_id)::text::uuid AND tier = sqlc.arg(tier)::text;

-- name: CiMappingsActive :many
-- The mappings whose contributions a CI token still carries at use time (Q-CI-47): enabled, with an active principal, not
-- a project's mapping on an issuer that is not available to projects (R-CI-035), and the grant version a contribution must
-- carry to count (R-CI-017). Read by the build of the grant index in its snapshot (internal/authz); a contribution of a
-- mapping that is not listed, or listed at another grant version, is dropped by the evaluator once the index is at least as
-- fresh as the token's exchange.
SELECT m.id::text AS id, m.grant_version
  FROM ci_mappings m JOIN principal p ON p.id = m.principal_id JOIN ci_issuers i ON i.id = m.issuer_id
 WHERE m.enabled AND p.status = 'active' AND (m.project_id IS NULL OR i.available_to_projects)
 ORDER BY m.id;

-- name: CiIssuersNotAvailable :many
-- The issuers among the given IDs that are not available to projects (R-CI-035): their project-tier mappings are suspended.
SELECT id::text AS id FROM ci_issuers WHERE id = ANY(sqlc.arg(ids)::text[]::uuid[]) AND NOT available_to_projects;

-- name: CiMappingEndGrants :exec
-- Ends what the tokens already issued through a mapping hold of it (R-CI-013, R-CI-017): every edit of the mapping that is not a
-- pure widening moves the grant version, so the evaluator drops the mapping's contribution to a token that carries the old one.
-- version is not moved here: the write that called it moved it already.
UPDATE ci_mappings SET grant_version = grant_version + 1 WHERE id = sqlc.arg(id)::text::uuid;

-- name: CiMappingInsert :many
-- No row back means the name or the priority of the tier is taken; the caller tells them apart
-- (409 already_exists or priority_taken). written_by and writer_was_external are the user the mapping's tokens read their status by
-- (token.IssuerOf, authorization.md Q-AUTHZ-430).
INSERT INTO ci_mappings (id, issuer_id, principal_id, tier, project_id, delegation_id, name, priority, enabled, match, grants, max_ttl,
                         options, labels, description, created_by, written_by, writer_was_external)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(issuer_id)::text::uuid, sqlc.arg(principal_id)::text::uuid, sqlc.arg(tier)::text, NULLIF(sqlc.arg(project_id)::text, '')::uuid,
        NULLIF(sqlc.arg(delegation_id)::text, '')::uuid, sqlc.arg(name)::text,
        sqlc.arg(priority)::int, sqlc.arg(enabled)::boolean, sqlc.arg(match)::text::jsonb,
        sqlc.arg(grants)::text::jsonb,
        CASE WHEN sqlc.arg(max_ttl_secs)::bigint > 0 THEN make_interval(secs => sqlc.arg(max_ttl_secs)::bigint::float8) END,
        sqlc.arg(options)::text::jsonb, sqlc.arg(labels)::text::jsonb, sqlc.arg(description)::text, sqlc.arg(created_by)::text,
        NULLIF(sqlc.arg(written_by)::text, '')::uuid, sqlc.arg(writer_was_external)::boolean)
ON CONFLICT DO NOTHING
RETURNING id::text AS id, version;

-- name: CiMappingDelete :exec
DELETE FROM ci_mappings WHERE id = sqlc.arg(id)::text::uuid;

-- name: CiIssuerBumpMappings :one
-- Increments the issuer's mappings_version in the transaction of every mapping write (R-CI-009,
-- Q-CI-15); the exchange compares it under its FOR SHARE re-read.
UPDATE ci_issuers SET mappings_version = mappings_version + 1 WHERE id = sqlc.arg(id)::text::uuid
RETURNING mappings_version;

-- name: CiMappingPrincipalInsert :one
-- The mapping's principal (R-CI-009, Q-CI-10): kind ci_mapping, name <issuer>/<mapping>, or
-- <issuer>/<project key>/<mapping> for a mapping of a project's tier (Q-AUTHZ-214).
INSERT INTO principal (id, kind, name, created_by)
VALUES (sqlc.arg(id)::text::uuid, 'ci_mapping', sqlc.arg(name)::text, NULLIF(sqlc.arg(actor)::text, '')::uuid)
RETURNING id::text AS id;

-- name: CiMappingPrincipalSetStatus :exec
-- enabled mirrors to the principal's status (R-CI-017): active or disabled.
UPDATE principal SET status = sqlc.arg(status)::text WHERE id = sqlc.arg(id)::text::uuid AND kind = 'ci_mapping';

-- name: CiMappingPrincipalDelete :exec
-- Policy entries, role bindings and owner entries go with the principal through their foreign keys
-- (R-AUTHZ-002); a mapping created later under the same name is a new principal.
DELETE FROM principal WHERE id = sqlc.arg(id)::text::uuid AND kind = 'ci_mapping';

-- name: CiMappingListOfProject :many
-- The project's mappings of every issuer (Q-CI-26), in evaluation order of each issuer.
SELECT m.id::text AS id, m.issuer_id::text AS issuer_id, i.name AS issuer, m.principal_id::text AS principal_id, m.tier,
       COALESCE(m.project_id::text, '')::text AS project_id, COALESCE(m.delegation_id::text, '')::text AS delegation_id,
       m.name, m.priority, m.enabled, m.match, m.grants,
       COALESCE(extract(epoch FROM m.max_ttl), 0)::bigint AS max_ttl_secs, m.options, m.labels, m.description, m.version, m.grant_version,
       m.created_by, (extract(epoch FROM m.created_at) * 1000000)::bigint AS created_us,
       (extract(epoch FROM m.updated_at) * 1000000)::bigint AS updated_us
  FROM ci_mappings m JOIN ci_issuers i ON i.id = m.issuer_id
 WHERE m.tier = 'project:' || sqlc.arg(project_key)::text
 ORDER BY i.name, m.priority;

-- name: CiMappingCountOfProject :one
SELECT count(*) FROM ci_mappings WHERE project_id = sqlc.arg(project_id)::text::uuid;

-- name: CiMappingVersions :many
-- The issuer's two counters, read before the mapping rows of a set: a write that lands between the
-- two statements leaves the set newer than its label, so the exchange compares, finds a mismatch and
-- evaluates again from PostgreSQL (R-CI-009, Q-CI-15). The other order would label a set with a
-- counter newer than its content.
SELECT version, mappings_version FROM ci_issuers WHERE id = sqlc.arg(issuer_id)::text::uuid;

-- name: CiMappingsOfIssuerIDShare :many
-- The set the exchange re-reads inside its transaction (R-CI-007): every mapping row FOR SHARE, so a
-- concurrent write of one of them waits for the exchange.
SELECT m.id::text AS id, m.issuer_id::text AS issuer_id, i.name AS issuer, m.principal_id::text AS principal_id, m.tier, COALESCE(m.project_id::text, '')::text AS project_id,
       COALESCE(m.delegation_id::text, '')::text AS delegation_id, m.name, m.priority, m.enabled,
       m.match, m.grants, COALESCE(extract(epoch FROM m.max_ttl), 0)::bigint AS max_ttl_secs, m.options, m.labels, m.description, m.version, m.grant_version,
       m.created_by, (extract(epoch FROM m.created_at) * 1000000)::bigint AS created_us,
       (extract(epoch FROM m.updated_at) * 1000000)::bigint AS updated_us
  FROM ci_mappings m JOIN ci_issuers i ON i.id = m.issuer_id
 WHERE m.issuer_id = sqlc.arg(issuer_id)::text::uuid
 ORDER BY (m.tier <> 'system'), m.tier, m.priority
   FOR SHARE OF m;

-- name: CiMappingUpdate :many
-- The full replacement of a mapping row after the issuer row was locked; name, tier and project are
-- immutable. version moves by one. set_writer: a caller's replace records its writer (Q-AUTHZ-430); a replay keeps the one there.
UPDATE ci_mappings
   SET priority = sqlc.arg(priority)::int, enabled = sqlc.arg(enabled)::boolean,
       written_by = CASE WHEN sqlc.arg(set_writer)::boolean THEN NULLIF(sqlc.arg(written_by)::text, '')::uuid ELSE written_by END,
       writer_was_external = CASE WHEN sqlc.arg(set_writer)::boolean THEN sqlc.arg(writer_was_external)::boolean ELSE writer_was_external END,
       match = sqlc.arg(match)::text::jsonb, grants = sqlc.arg(grants)::text::jsonb,
       max_ttl = CASE WHEN sqlc.arg(max_ttl_secs)::bigint > 0 THEN make_interval(secs => sqlc.arg(max_ttl_secs)::bigint::float8) END,
       options = sqlc.arg(options)::text::jsonb, labels = sqlc.arg(labels)::text::jsonb, description = sqlc.arg(description)::text,
       version = version + 1, updated_at = now()
 WHERE id = sqlc.arg(id)::text::uuid
RETURNING version;

-- name: CiMappingPriorityHolder :many
-- The mapping, other than id, that holds the priority in the issuer's tier: the 409 priority_taken.
SELECT name FROM ci_mappings
 WHERE issuer_id = sqlc.arg(issuer_id)::text::uuid AND tier = sqlc.arg(tier)::text AND priority = sqlc.arg(priority)::int
   AND id <> sqlc.arg(id)::text::uuid;

-- name: CiMappingHasIssuances :many
-- Whether an unexpired token was issued through the mapping: a token exists only with its issuance record
-- (R-CI-020), so no row means nothing to revoke. Bounded to the unexpired records (the index ci_issuances_expiry),
-- not to every record of the issuer within the retention, because the caller holds the issuer row FOR UPDATE; an
-- expired token is not revocable, so the rows left out are ones the revocation would skip (Q-CI-53).
SELECT 1::int AS one FROM ci_token_issuances
 WHERE issuer_id = sqlc.arg(issuer_id)::text::uuid AND expires_at > now() AND sqlc.arg(id)::text::uuid = ANY(mapping_ids) LIMIT 1;

-- name: CiMappingPolicyBindings :many
-- The policies whose principal list names one of the mapping principals (R-CI-013: the binding is
-- stored once, in the policy): the principal, the policy, the actions the entry gives it, the ID of
-- the policy and the key of its project (empty for a global policy).
SELECT e.principal_id::text AS principal_id, pol.name AS policy, e.actions, pol.id::text AS policy_id, COALESCE(pr.key, '')::text AS project
  FROM authz_policy_entry e
  JOIN authz_policy pol ON pol.id = e.policy_id
  LEFT JOIN project pr ON pr.id = pol.project_id
 WHERE e.principal_id = ANY(sqlc.arg(principal_ids)::text[]::uuid[])
UNION ALL
SELECT e.principal_id::text, pol.name, e.actions, pol.id::text, COALESCE(pr.key, '')::text
  FROM authz_project_policy_entry e
  JOIN authz_policy pol ON pol.id = e.policy_id
  LEFT JOIN project pr ON pr.id = pol.project_id
 WHERE e.principal_id = ANY(sqlc.arg(principal_ids)::text[]::uuid[])
 ORDER BY 1, 2;

-- name: CiPoliciesLock :many
-- The named policies, locked in name order so that two writers never wait for each other crosswise;
-- project is the key of the project of a project policy, empty for a global one.
SELECT p.id::text AS id, p.name, COALESCE(pr.key, '')::text AS project, COALESCE(p.project_id::text, '')::text AS project_id
  FROM authz_policy p LEFT JOIN project pr ON pr.id = p.project_id
 WHERE p.name = ANY(sqlc.arg(names)::text[])
 ORDER BY p.name
   FOR UPDATE OF p;

-- name: CiPolicyEntryDelete :exec
-- Removes the entry of a principal from a policy of either kind.
WITH g AS (DELETE FROM authz_policy_entry WHERE policy_id = sqlc.arg(policy_id)::text::uuid AND principal_id = sqlc.arg(principal_id)::text::uuid)
DELETE FROM authz_project_policy_entry WHERE policy_id = sqlc.arg(policy_id)::text::uuid AND principal_id = sqlc.arg(principal_id)::text::uuid;

-- name: CiPolicyTouch :exec
-- Moves the version of a policy whose principal list changed, so its ETag changes (R-AUTHZ-028).
UPDATE authz_policy SET version = version + 1, updated_at = now() WHERE id = sqlc.arg(id)::text::uuid;

-- name: CiGroupsByName :many
-- The groups a save names, by name, with their principal IDs: a mapping stores its groups by ID (R-CI-013, R-AUTHZ-002).
SELECT p.id::text AS id, p.name FROM principal p JOIN user_group g ON g.principal_id = p.id
 WHERE p.kind = 'group' AND p.name = ANY(sqlc.arg(names)::text[]);

-- name: CiGroupsByID :many
-- The groups of the IDs that still exist, with their names: a read shows a mapping's groups by name, and a deleted group drops
-- out of the list (R-CI-013). A value that is no ID names no group.
SELECT p.id::text AS id, p.name FROM principal p JOIN user_group g ON g.principal_id = p.id
 WHERE p.kind = 'group' AND p.id::text = ANY(sqlc.arg(ids)::text[]);

-- name: CiServiceAccountsByName :many
-- The service accounts a save names, by name without the sa: prefix, with their principal IDs: a mapping stores them by ID
-- (R-CI-024, Q-CI-101). A disabled account exists; what it gives is the use time's question.
SELECT p.id::text AS id, p.name FROM principal p JOIN service_account a ON a.principal_id = p.id
 WHERE p.kind = 'service_account' AND p.name = ANY(sqlc.arg(names)::text[]);

-- name: CiServiceAccountsByID :many
-- The service accounts of the IDs that still exist, with their names: a read shows a mapping's service accounts by name, and a
-- deleted account drops out of the list (Q-CI-101). A value that is no ID names no account.
SELECT p.id::text AS id, p.name FROM principal p JOIN service_account a ON a.principal_id = p.id
 WHERE p.kind = 'service_account' AND p.id::text = ANY(sqlc.arg(ids)::text[]);

-- name: CiGroupActions :many
-- Every action the groups (by principal ID) hold in any policy, for the write rules of R-CI-010 and R-CI-011.
SELECT DISTINCT x.action::text AS action FROM (
    SELECT unnest(e.actions) AS action FROM authz_policy_entry e
     WHERE e.principal_id::text = ANY(sqlc.arg(ids)::text[])
    UNION ALL
    SELECT unnest(e.actions) FROM authz_project_policy_entry e
     WHERE e.principal_id::text = ANY(sqlc.arg(ids)::text[])
) x ORDER BY 1;

-- name: CiPrincipalsLock :many
-- The principal rows of a mapping and of the groups it lists, locked in ID order before the save reads what policies give them
-- (R-CI-010, R-CI-011). A policy write that adds or changes an entry of one of them takes the row's key-share lock through the
-- entry's foreign key, so the save and the policy write run one after the other and the later one sees the other's result: the
-- save counts the new entry, or the policy write's check (CiMappingsOfPolicy) sees the saved mapping.
SELECT id::text AS id FROM principal WHERE id::text = ANY(sqlc.arg(ids)::text[]) ORDER BY id FOR UPDATE;

-- name: CiMappingsOfPolicy :many
-- The mappings a policy write can widen (R-CI-010, R-CI-011, R-CI-039): those whose principal an entry of the policy names, and the system
-- and every-job mappings that list a group an entry of the policy names. A project's mapping lists no groups (Q-CI-26).
WITH named AS (
    SELECT e.principal_id::text AS id FROM authz_policy_entry e WHERE e.policy_id = sqlc.arg(policy_id)::text::uuid
    UNION
    SELECT e.principal_id::text FROM authz_project_policy_entry e WHERE e.policy_id = sqlc.arg(policy_id)::text::uuid
)
SELECT m.id::text AS id, m.issuer_id::text AS issuer_id, i.name AS issuer, m.principal_id::text AS principal_id, m.tier, COALESCE(m.project_id::text, '')::text AS project_id,
       COALESCE(m.delegation_id::text, '')::text AS delegation_id, m.name, m.priority, m.enabled,
       m.match, m.grants, COALESCE(extract(epoch FROM m.max_ttl), 0)::bigint AS max_ttl_secs, m.options, m.labels, m.description, m.version, m.grant_version,
       m.created_by, (extract(epoch FROM m.created_at) * 1000000)::bigint AS created_us,
       (extract(epoch FROM m.updated_at) * 1000000)::bigint AS updated_us
  FROM ci_mappings m JOIN ci_issuers i ON i.id = m.issuer_id
 WHERE m.principal_id::text IN (SELECT id FROM named)
    OR (m.tier IN ('system', 'every-job') AND m.grants->'groups' ?| ARRAY(SELECT id FROM named))
 ORDER BY i.name, (m.tier <> 'system'), m.tier, m.priority;

-- name: CiProjectLock :many
-- The project row, locked: a project delete counts the project's CI mappings under the same lock, so a
-- create and a delete never miss each other. No row back means the project does not exist.
SELECT id::text AS id FROM project WHERE key = sqlc.arg(key)::text FOR UPDATE;

-- name: CiProjectID :many
SELECT id::text AS id FROM project WHERE key = sqlc.arg(key)::text;

-- name: CiProjectRepositories :many
-- Which of the keys are active repositories of the project.
SELECT key FROM repositories
 WHERE project_id = sqlc.arg(project_id)::text::uuid AND lifecycle = 'active' AND key = ANY(sqlc.arg(keys)::text[]);

-- name: CiIssuerAudiences :many
-- The first allowed audience and the kind of an issuer, for the snippet.
SELECT i.id::text AS id, i.allowed_audiences, i.kind, i.enabled FROM ci_issuers i WHERE i.name = sqlc.arg(name)::text;

-- name: CiMappingByID :many
SELECT m.id::text AS id, m.issuer_id::text AS issuer_id, i.name AS issuer, m.principal_id::text AS principal_id, m.tier, COALESCE(m.project_id::text, '')::text AS project_id,
       COALESCE(m.delegation_id::text, '')::text AS delegation_id, m.name, m.priority, m.enabled,
       m.match, m.grants, COALESCE(extract(epoch FROM m.max_ttl), 0)::bigint AS max_ttl_secs, m.options, m.labels, m.description, m.version, m.grant_version,
       m.created_by, (extract(epoch FROM m.created_at) * 1000000)::bigint AS created_us,
       (extract(epoch FROM m.updated_at) * 1000000)::bigint AS updated_us
  FROM ci_mappings m JOIN ci_issuers i ON i.id = m.issuer_id
 WHERE m.id = sqlc.arg(id)::text::uuid;

-- name: CiRepositoryFormats :many
-- The format of each of the repositories (named <project>/<key>) that is active, for the snippet: it configures
-- the repositories of the client's format only.
SELECT (p.key || '/' || r.key)::text AS name, r.format
  FROM repositories r JOIN project p ON p.id = r.project_id
 WHERE r.lifecycle = 'active' AND (p.key || '/' || r.key) = ANY(sqlc.arg(names)::text[]);
