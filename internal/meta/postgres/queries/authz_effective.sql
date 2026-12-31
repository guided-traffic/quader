-- Queries of the effective read of a coordinate (R-AUTHZ-024, GET /api/v1/authz/effective). The holders come from the replica's
-- grant index; these statements add, in one read-only transaction, what the index does not hold: how a principal is shown, which
-- users are members of an owning group, and the inline grants of the CI mappings. Identifiers travel as text.

-- name: AuthzEffectivePrincipals :many
-- The rows of the principals the index named, as a member's row shows them (R-API-077): kind, stored name, status, a user's display
-- name and the digest of its avatar, the project of a project's service account; never an e-mail address or a sign-in time. The
-- local administrator is marked: an emergency sign-in, not a principal a grant names.
SELECT p.id::text AS id, p.kind, p.name, p.status,
       coalesce(u.display_name, '')::text AS display_name,
       coalesce(encode(a.blob_sha256, 'hex'), '')::text AS avatar_sha256,
       coalesce(u.is_break_glass, false)::boolean AS break_glass,
       coalesce(pr.key, '')::text AS project_key
  FROM principal p
  LEFT JOIN app_user u ON u.principal_id = p.id
  LEFT JOIN avatars a ON a.user_id = p.id AND a.part = 'icon'
  LEFT JOIN service_account s ON s.principal_id = p.id
  LEFT JOIN project pr ON pr.id = s.project_id
 WHERE p.id = ANY(sqlc.arg(ids)::text[]::uuid[])
 ORDER BY p.kind, p.name COLLATE "C";

-- name: AuthzEffectiveMemberships :many
-- Which of the members are in which of the groups (R-AUTH-018, every source): a user or a service account that holds deploy counts as
-- an owner of a name through an owning group it is a member of (R-AUTHZ-018).
SELECT DISTINCT member_id::text AS member_id, group_id::text AS group_id
  FROM group_membership
 WHERE member_id = ANY(sqlc.arg(member_ids)::text[]::uuid[]) AND group_id = ANY(sqlc.arg(group_ids)::text[]::uuid[]);

-- name: AuthzEffectiveCIMappings :many
-- The CI mappings whose tokens may carry inline grants on a repository of the project (R-CI-013, R-AUTHZ-024): enabled, with an
-- active principal, of the system tier or of the project's tier on an issuer available to projects (CiMappingsActive), with at least
-- one inline grant. The grants are the stored specification (claims.Spec), templates unrendered. The issuer's ID, its kind, recipe and
-- repository claim and the mapping's condition say which CI projects its jobs can come from (Q-AUTHZ-17000).
SELECT m.principal_id::text AS principal_id, coalesce(m.project_id::text, '')::text AS project_id,
       coalesce(pr.key, '')::text AS project_key, m.grants, m.match, i.id::text AS issuer_id, i.kind AS issuer_kind,
       coalesce(i.recipe, '')::text AS issuer_recipe, coalesce(i.repository_claim, '{}')::text[] AS repository_claim
  FROM ci_mappings m
  JOIN principal p ON p.id = m.principal_id
  JOIN ci_issuers i ON i.id = m.issuer_id
  LEFT JOIN project pr ON pr.id = m.project_id
 WHERE m.enabled AND p.status = 'active'
   AND (m.project_id IS NULL OR (i.available_to_projects AND m.project_id = sqlc.arg(project_id)::text::uuid))
   AND jsonb_typeof(m.grants -> 'inline') = 'array' AND jsonb_array_length(m.grants -> 'inline') > 0
 ORDER BY p.name COLLATE "C";

-- name: AuthzExplainCIMapping :many
-- The CI mapping of a principal, for the explanation of the mapping without a token (R-AUTHZ-024): its tier, the project of a
-- project's tier, whether it is enabled, its stored grants (claims.Spec: the groups by ID, the inline grants, templates
-- unrendered), whether its issuer is public (Q-CI-112: a public issuer's token is not internal) and, as AuthzEffectiveCIMappings, what
-- says which CI projects its jobs can come from. At most one row: a mapping has one principal of its own (principal_id is unique).
SELECT m.id::text AS id, m.tier, coalesce(m.project_id::text, '')::text AS project_id, coalesce(pr.key, '')::text AS project_key,
       m.enabled, m.grants, i.public_issuer, m.match, i.id::text AS issuer_id, i.kind AS issuer_kind,
       coalesce(i.recipe, '')::text AS issuer_recipe, coalesce(i.repository_claim, '{}')::text[] AS repository_claim
  FROM ci_mappings m
  JOIN ci_issuers i ON i.id = m.issuer_id
  LEFT JOIN project pr ON pr.id = m.project_id
 WHERE m.principal_id = sqlc.arg(principal_id)::text::uuid;
