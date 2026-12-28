-- Queries of the marker of what a provisioning pipeline writes (terraform-provider.md R-TFP-013): one upsert per kind of object, on
-- the transaction of the write that marks, and one read of the markers of a set of objects. Identifiers are read as text and written
-- through text::uuid (R-ARCH-002); the time of the last write is read in microseconds since the epoch.

-- name: ManagedMarkProject :exec
INSERT INTO managed_marker (project_id, writer_id) VALUES (sqlc.arg(project_id)::text::uuid, sqlc.arg(writer_id)::text::uuid)
ON CONFLICT (project_id) WHERE project_id IS NOT NULL DO UPDATE SET writer_id = EXCLUDED.writer_id, written_at = now();

-- name: ManagedMarkMember :exec
INSERT INTO managed_marker (member_project_id, member_principal_id, writer_id)
VALUES (sqlc.arg(project_id)::text::uuid, sqlc.arg(principal_id)::text::uuid, sqlc.arg(writer_id)::text::uuid)
ON CONFLICT (member_project_id, member_principal_id) WHERE member_project_id IS NOT NULL
DO UPDATE SET writer_id = EXCLUDED.writer_id, written_at = now();

-- name: ManagedMarkRepository :exec
INSERT INTO managed_marker (repository_id, writer_id) VALUES (sqlc.arg(repository_id)::bigint, sqlc.arg(writer_id)::text::uuid)
ON CONFLICT (repository_id) WHERE repository_id IS NOT NULL DO UPDATE SET writer_id = EXCLUDED.writer_id, written_at = now();

-- name: ManagedMarkPolicy :exec
INSERT INTO managed_marker (policy_id, writer_id) VALUES (sqlc.arg(policy_id)::text::uuid, sqlc.arg(writer_id)::text::uuid)
ON CONFLICT (policy_id) WHERE policy_id IS NOT NULL DO UPDATE SET writer_id = EXCLUDED.writer_id, written_at = now();

-- name: ManagedMarkCiMapping :exec
INSERT INTO managed_marker (ci_mapping_id, writer_id) VALUES (sqlc.arg(ci_mapping_id)::text::uuid, sqlc.arg(writer_id)::text::uuid)
ON CONFLICT (ci_mapping_id) WHERE ci_mapping_id IS NOT NULL DO UPDATE SET writer_id = EXCLUDED.writer_id, written_at = now();

-- name: ManagedMarkTheme :exec
INSERT INTO managed_marker (theme, writer_id) VALUES (true, sqlc.arg(writer_id)::text::uuid)
ON CONFLICT (theme) WHERE theme IS NOT NULL DO UPDATE SET writer_id = EXCLUDED.writer_id, written_at = now();

-- name: ManagedMarkers :many
-- The markers of the projects, repositories, policies and CI mappings named, and the theme's when it is asked for; each row names its object by kind and key as
-- internal/managed keys it, and its writer by kind and name.
SELECT (CASE WHEN m.project_id IS NOT NULL THEN 'project'
             WHEN m.repository_id IS NOT NULL THEN 'repository'
             WHEN m.policy_id IS NOT NULL THEN 'policy'
             WHEN m.theme THEN 'theme'
             ELSE 'ci_mapping' END)::text AS kind,
       COALESCE(m.project_id::text, m.repository_id::text, m.policy_id::text, m.ci_mapping_id::text, '')::text AS object_key,
       p.kind AS writer_kind, p.name AS writer_name,
       (extract(epoch FROM m.written_at) * 1000000)::bigint AS written_us
  FROM managed_marker m JOIN principal p ON p.id = m.writer_id
 WHERE m.project_id = ANY(sqlc.arg(projects)::text[]::uuid[])
    OR m.repository_id = ANY(sqlc.arg(repositories)::bigint[])
    OR m.policy_id = ANY(sqlc.arg(policies)::text[]::uuid[])
    OR m.ci_mapping_id = ANY(sqlc.arg(ci_mappings)::text[]::uuid[])
    OR (sqlc.arg(theme)::boolean AND m.theme);

-- name: ManagedMemberMarkers :many
-- The markers of the members of a project, by the member's principal ID.
SELECT m.member_principal_id::text AS principal_id, p.kind AS writer_kind, p.name AS writer_name,
       (extract(epoch FROM m.written_at) * 1000000)::bigint AS written_us
  FROM managed_marker m
  JOIN principal p ON p.id = m.writer_id
  JOIN project pr ON pr.id = m.member_project_id
 WHERE pr.key = sqlc.arg(project_key)::text;
