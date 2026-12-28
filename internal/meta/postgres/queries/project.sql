-- Queries of projects (R-AUTHZ-026). Identifiers are read as text and written
-- through text::uuid, so the domain package never imports the driver types
-- (R-ARCH-002). Statements that return at most one row are :many, so the caller
-- never meets the driver's no-rows error. Every write runs on the caller's
-- meta.Tx, in which it notifies the area authz (R-AUTHZ-028).

-- name: ProjectList :many
-- Every project with the counts the overview shows. A repository being deleted
-- still counts: it keeps its row until its content is gone (R-REPO-013). logical_bytes is
-- the project's charge (Q-STOR-155): the sum of the folded repository_usage rows of its
-- repositories, read by primary key, and of their unfolded deltas, one index probe each, the
-- number a quota is measured against (R-STOR-029); no item is scanned. quota_bytes is the
-- project's storage quota, 0 when it has none.
SELECT p.id::text AS id, p.key, p.display_name, p.description, p.version, p.visibility,
       (extract(epoch FROM p.created_at) * 1000000)::bigint AS created_us,
       (extract(epoch FROM p.updated_at) * 1000000)::bigint AS updated_us,
       COALESCE(cb.kind, '')::text AS created_by_kind, COALESCE(cb.name, '')::text AS created_by_name,
       COALESCE(ub.kind, '')::text AS updated_by_kind, COALESCE(ub.name, '')::text AS updated_by_name,
       (SELECT count(*) FROM repositories r WHERE r.project_id = p.id)::bigint AS repositories,
       (SELECT count(*) FROM service_account s WHERE s.project_id = p.id)::bigint AS service_accounts,
       (SELECT count(*) FROM authz_policy a WHERE a.project_id = p.id)::bigint AS policies,
       (SELECT count(*) FROM ci_mappings c WHERE c.project_id = p.id)::bigint AS ci_mappings,
       (SELECT COALESCE(sum(COALESCE(u.logical_bytes, 0)
             + COALESCE((SELECT sum(d.logical_bytes) FROM storage_usage_deltas d WHERE d.repo_id = r.id), 0)), 0)
          FROM repositories r LEFT JOIN repository_usage u ON u.repo_id = r.id
         WHERE r.project_id = p.id)::bigint AS logical_bytes,
       (SELECT count(*) FROM project_member m WHERE m.project_id = p.id)::bigint AS members,
       COALESCE((SELECT sq.quota_bytes FROM project_storage_quota sq WHERE sq.project_id = p.id), 0)::bigint AS quota_bytes,
       COALESCE((SELECT encode(a.blob_sha256, 'hex') FROM avatars a WHERE a.project_id = p.id AND a.part = 'icon'), '')::text AS avatar_sha256
  FROM project p
  LEFT JOIN principal cb ON cb.id = p.created_by
  LEFT JOIN principal ub ON ub.id = p.updated_by
 ORDER BY p.key;

-- name: ProjectGet :many
SELECT p.id::text AS id, p.key, p.display_name, p.description, p.version, p.visibility,
       (extract(epoch FROM p.created_at) * 1000000)::bigint AS created_us,
       (extract(epoch FROM p.updated_at) * 1000000)::bigint AS updated_us,
       COALESCE(cb.kind, '')::text AS created_by_kind, COALESCE(cb.name, '')::text AS created_by_name,
       COALESCE(ub.kind, '')::text AS updated_by_kind, COALESCE(ub.name, '')::text AS updated_by_name,
       (SELECT count(*) FROM repositories r WHERE r.project_id = p.id)::bigint AS repositories,
       (SELECT count(*) FROM service_account s WHERE s.project_id = p.id)::bigint AS service_accounts,
       (SELECT count(*) FROM authz_policy a WHERE a.project_id = p.id)::bigint AS policies,
       (SELECT count(*) FROM ci_mappings c WHERE c.project_id = p.id)::bigint AS ci_mappings,
       (SELECT COALESCE(sum(COALESCE(u.logical_bytes, 0)
             + COALESCE((SELECT sum(d.logical_bytes) FROM storage_usage_deltas d WHERE d.repo_id = r.id), 0)), 0)
          FROM repositories r LEFT JOIN repository_usage u ON u.repo_id = r.id
         WHERE r.project_id = p.id)::bigint AS logical_bytes,
       (SELECT count(*) FROM project_member m WHERE m.project_id = p.id)::bigint AS members,
       COALESCE((SELECT sq.quota_bytes FROM project_storage_quota sq WHERE sq.project_id = p.id), 0)::bigint AS quota_bytes,
       COALESCE((SELECT encode(a.blob_sha256, 'hex') FROM avatars a WHERE a.project_id = p.id AND a.part = 'icon'), '')::text AS avatar_sha256
  FROM project p
  LEFT JOIN principal cb ON cb.id = p.created_by
  LEFT JOIN principal ub ON ub.id = p.updated_by
 WHERE p.key = sqlc.arg(key)::text;

-- name: ProjectLock :many
-- Serialises the writers of one project and of its members: a delete counts
-- repositories and accounts under this lock; a move into or out of the project and
-- every change of the members take it before they write. A repository create takes
-- it FOR SHARE. No row: no
-- project.
SELECT id::text AS id FROM project WHERE key = sqlc.arg(key)::text FOR UPDATE;

-- name: ProjectInsert :many
-- No row back means the key exists (409 already_exists).
INSERT INTO project (id, key, display_name, description, visibility, created_by, updated_by)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(key)::text, sqlc.arg(display_name)::text, sqlc.arg(description)::text, sqlc.arg(visibility)::text,
        NULLIF(sqlc.arg(actor)::text, '')::uuid, NULLIF(sqlc.arg(actor)::text, '')::uuid)
ON CONFLICT (key) DO NOTHING
RETURNING id::text AS id, version;

-- name: ProjectUpdate :many
-- The write that carries the optimistic check: a negative expected version is the
-- deliberate blind write (If-Match: *); a version that does not match returns no
-- row. The version covers the fields of the PUT only; members and
-- repositories do not move it (Q-AUTHZ-185).
UPDATE project
   SET display_name = sqlc.arg(display_name)::text, description = sqlc.arg(description)::text,
       version = version + 1, updated_at = now(), updated_by = NULLIF(sqlc.arg(actor)::text, '')::uuid
 WHERE key = sqlc.arg(key)::text
   AND (sqlc.arg(expected)::bigint < 0 OR version = sqlc.arg(expected)::bigint)
RETURNING id::text AS id, version;

-- name: ProjectDelete :many
-- The foreign keys of repositories and service_account refuse the delete while one
-- belongs to the project; the caller counts first and answers 409 project_not_empty. The
-- project's policies go with the row, after the caller deleted them one by one
-- through the policy store (Q-AUTHZ-185).
DELETE FROM project
 WHERE key = sqlc.arg(key)::text
   AND (sqlc.arg(expected)::bigint < 0 OR version = sqlc.arg(expected)::bigint)
RETURNING id::text AS id, version;

-- name: ProjectPolicyNames :many
-- The policies of a project by their stored name (<project key>/<name>,
-- Q-AUTHZ-209), for the delete that removes them through the policy store so that
-- each deletion is audited and journaled. The version comes with the name: the
-- delete passes it as If-Match, so a policy that changed since this read is not
-- removed (Q-AUTHZ-204).
SELECT name, version FROM authz_policy WHERE project_id = sqlc.arg(id)::text::uuid ORDER BY name;

-- name: ProjectMembers :many
-- The members of one project with their role (Q-AUTHZ-207), as the project itself carries them (its Owners, their number).
SELECT p.id::text AS principal_id, p.kind AS principal_kind, p.name AS principal_name, m.role
  FROM project_member m
  JOIN project pr ON pr.id = m.project_id
  JOIN principal p ON p.id = m.principal_id
 WHERE pr.key = sqlc.arg(key)::text
 ORDER BY p.kind, p.name;

-- name: ProjectMemberPage :many
-- A page of the members of one project (R-AUTHZ-026, Q-AUTHZ-207). text (textfold.Fold, '' for every member) keeps those whose name or
-- display name holds it, text_pattern (textfold.Pattern) finds it in any case and word_start (textfold.WordStart) at the start of a word:
-- first who is named so (rank 0), then whose name starts with it (1), then a word of it (2), then the others (3); within a rank by kind
-- and by the name a list shows (a user's app_user.list_key, a group's name, Q-UI-2610). after_rank (-1 on the first page), after_kind and
-- after_key are those of the last member of the previous page.
SELECT m.principal_id, m.principal_kind, m.principal_name, m.role, m.display_name, m.avatar_sha256, m.list_key, m.rank
  FROM (
    SELECT p.id::text AS principal_id, p.kind AS principal_kind, p.name AS principal_name, pm.role,
           coalesce(u.display_name, '')::text AS display_name,
           coalesce(encode(a.blob_sha256, 'hex'), '')::text AS avatar_sha256,
           (coalesce(u.list_key, p.name) COLLATE "C")::text AS list_key,
           (CASE WHEN sqlc.arg(text)::text = '' OR p.name = sqlc.arg(text)::text OR u.display_fold = sqlc.arg(text)::text THEN 0
                 WHEN starts_with(p.name, sqlc.arg(text)::text) OR starts_with(coalesce(u.display_fold, ''), sqlc.arg(text)::text) THEN 1
                 WHEN p.name ~ sqlc.arg(word_start)::text OR coalesce(u.display_fold, '') ~ sqlc.arg(word_start)::text THEN 2
                 ELSE 3 END)::int AS rank
      FROM project_member pm
      JOIN principal p ON p.id = pm.principal_id
      LEFT JOIN app_user u ON u.principal_id = p.id
      LEFT JOIN avatars a ON a.user_id = p.id AND a.part = 'icon'
     WHERE pm.project_id = sqlc.arg(project_id)::text::uuid
       AND (sqlc.arg(text)::text = '' OR p.name ~ sqlc.arg(text_pattern)::text OR coalesce(u.display_name, '') ~ sqlc.arg(text_pattern)::text)
  ) m
 WHERE (m.rank, m.principal_kind, m.list_key COLLATE "C") > (sqlc.arg(after_rank)::int, sqlc.arg(after_kind)::text, sqlc.arg(after_key)::text)
 ORDER BY m.rank, m.principal_kind, m.list_key COLLATE "C"
 LIMIT sqlc.arg(max_rows)::int;

-- name: ProjectMembersOfAll :many
-- The members of every project, for the overview.
SELECT pr.key AS project_key, p.id::text AS principal_id, p.kind AS principal_kind, p.name AS principal_name, m.role
  FROM project_member m
  JOIN project pr ON pr.id = m.project_id
  JOIN principal p ON p.id = m.principal_id
 ORDER BY pr.key, p.kind, p.name;

-- name: ProjectMemberAdd :execrows
-- Adds a user or a group (the trigger of 00019 refuses every other kind) as a
-- member with the role (Q-AUTHZ-207). The caller holds ProjectLock and read
-- ProjectMemberRole before, so 0 rows does not happen.
INSERT INTO project_member (project_id, principal_id, role)
VALUES (sqlc.arg(project_id)::text::uuid, sqlc.arg(principal_id)::text::uuid, sqlc.arg(role)::text)
ON CONFLICT DO NOTHING;

-- name: ProjectMemberSetRole :execrows
-- 0 rows: the principal is no member.
UPDATE project_member
   SET role = sqlc.arg(role)::text
 WHERE project_id = sqlc.arg(project_id)::text::uuid
   AND principal_id = sqlc.arg(principal_id)::text::uuid;

-- name: ProjectMemberRemove :execrows
-- 0 rows: the principal is no member.
DELETE FROM project_member
 WHERE project_id = sqlc.arg(project_id)::text::uuid
   AND principal_id = sqlc.arg(principal_id)::text::uuid;

-- name: ProjectMemberRole :many
-- The role of one principal in one project; no row: no member.
SELECT role
  FROM project_member
 WHERE project_id = sqlc.arg(project_id)::text::uuid AND principal_id = sqlc.arg(principal_id)::text::uuid;

-- name: ProjectLookupUsers :many
-- The users of the principal lookup of a project (Q-AUTHZ-182, R-API-077): the active users, without the break-glass account,
-- whose username starts with the text, or one of whose words (the display name split at white space, the username split at every
-- character that is no letter or digit) starts with it; the text is folded by the caller (textfold.Fold, Q-HA-511) and compared with
-- the username, which holds no capital letter (R-AUTH-007), and text_pattern (textfold.Pattern of the text, each of its code points a
-- bracket of escapes, so nothing of it is an operator) finds a word of the display name in any case. rank 0 the username equals the
-- text, 1 it starts with it, 2 a word does; within a rank by the name a match shows (app_user.list_key, Q-UI-2610). The answer holds what
-- a member's row shows: the ID (the seed of the generated avatar), the username, the display name and the avatar's digest; never
-- the e-mail address, the status, the origin or a sign-in time (H-392). At most max_rows; the caller asks for one more.
SELECT p.id::text AS id, p.name, coalesce(u.display_name, '')::text AS display_name,
       coalesce(encode(a.blob_sha256, 'hex'), '')::text AS avatar_sha256,
       (CASE WHEN p.name = sqlc.arg(text)::text THEN 0
             WHEN starts_with(p.name, sqlc.arg(text)::text) THEN 1
             ELSE 2 END)::int AS rank
  FROM principal p
  JOIN app_user u ON u.principal_id = p.id
  LEFT JOIN avatars a ON a.user_id = p.id AND a.part = 'icon'
 WHERE p.kind = 'user' AND p.status = 'active' AND NOT u.is_break_glass
   AND (starts_with(p.name, sqlc.arg(text)::text)
        OR coalesce(u.display_name, '') ~ ('(^|[\u0020\u0009\u000a\u000d])' || sqlc.arg(text_pattern)::text)
        OR strpos(' ' || regexp_replace(p.name, '[^a-z0-9]+', ' ', 'g'), ' ' || sqlc.arg(text)::text) > 0)
 ORDER BY rank, u.list_key
 LIMIT sqlc.arg(max_rows)::int;

-- name: ProjectLookupGroups :many
-- The groups of the principal lookup of a project (Q-AUTHZ-182): the active groups whose name, or one of its words (split at
-- every character that is no letter or digit), starts with the text; rank as for the users. The auto-join groups are left out:
-- a project neither takes one as a member nor names one in a policy (R-AUTHZ-026). The name is all the answer holds.
SELECT p.name,
       (CASE WHEN p.name = sqlc.arg(text)::text THEN 0
             WHEN starts_with(p.name, sqlc.arg(text)::text) THEN 1
             ELSE 2 END)::int AS rank
  FROM principal p
  JOIN user_group g ON g.principal_id = p.id
 WHERE p.kind = 'group' AND p.status = 'active' AND NOT g.auto_join
   AND (starts_with(p.name, sqlc.arg(text)::text)
        OR strpos(' ' || regexp_replace(p.name, '[^a-z0-9]+', ' ', 'g'), ' ' || sqlc.arg(text)::text) > 0)
 ORDER BY rank, p.name COLLATE "C"
 LIMIT sqlc.arg(max_rows)::int;

-- name: ProjectLookupServiceAccounts :many
-- The service accounts of the principal lookup of a project (Q-AUTHZ-182): the active accounts of the project project_key, and
-- the instance-wide ones when instance is set (the caller holds identities:read). A project's account is stored as
-- <project key>/<name> (Q-AUTHZ-209) and matches by its name within the project as well; rank as for the users. project_key of
-- the row is empty for an instance-wide account.
SELECT p.name, coalesce(pr.key, '')::text AS project_key,
       (CASE WHEN p.name = sqlc.arg(text)::text OR split_part(p.name, '/', 2) = sqlc.arg(text)::text THEN 0
             WHEN starts_with(p.name, sqlc.arg(text)::text) OR starts_with(split_part(p.name, '/', 2), sqlc.arg(text)::text) THEN 1
             ELSE 2 END)::int AS rank
  FROM principal p
  JOIN service_account s ON s.principal_id = p.id
  LEFT JOIN project pr ON pr.id = s.project_id
 WHERE p.kind = 'service_account' AND p.status = 'active'
   AND ((sqlc.arg(instance)::boolean AND s.project_id IS NULL) OR pr.key = sqlc.arg(project_key)::text)
   AND (starts_with(p.name, sqlc.arg(text)::text)
        OR starts_with(split_part(p.name, '/', 2), sqlc.arg(text)::text)
        OR strpos(' ' || regexp_replace(p.name, '[^a-z0-9]+', ' ', 'g'), ' ' || sqlc.arg(text)::text) > 0)
 ORDER BY rank, p.name COLLATE "C"
 LIMIT sqlc.arg(max_rows)::int;

-- name: ProjectPrincipalByRef :many
-- The user or group a member reference names, read in the writer's
-- transaction (the cached principal store may lag a user created a moment ago).
-- auto_join is true for an auto-join group, which is never a member: every user is
-- in one, so it would make every user a member (R-AUTHZ-026, 422
-- principal_not_allowed).
SELECT p.id::text AS id, p.kind, p.name, p.status, COALESCE(g.auto_join, false)::boolean AS auto_join
  FROM principal p
  LEFT JOIN user_group g ON g.principal_id = p.id
 WHERE p.kind = sqlc.arg(kind)::text AND p.name = sqlc.arg(name)::text;

-- name: ProjectGroupAutoJoinShare :many
-- The auto-join flag of a group under a shared row lock. Turning the flag on takes the
-- same row FOR UPDATE (IdentityLockGroup) and then looks for project memberships, so
-- the member write and that change run one after the other and the second sees what
-- the first left (R-AUTH-019, R-AUTHZ-026). No row for a principal that is no group.
SELECT auto_join FROM user_group WHERE principal_id = sqlc.arg(id)::text::uuid FOR SHARE;

-- name: ProjectRepositoryLock :many
-- The repository a move takes (R-REPO-060), by its project and key, under its row
-- lock: the move changes its project_id in the same transaction. Every lifecycle
-- state is returned; the caller answers a repository being deleted as missing.
SELECT r.id, r.key, r.class, r.format, r.lifecycle, r.config_version
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE p.key = sqlc.arg(project)::text AND r.key = sqlc.arg(key)::text
   FOR UPDATE OF r;

-- name: ProjectRepositoryKeyTaken :one
-- Whether the project holds a repository with the key in any lifecycle state: a move
-- into it answers 409 already_exists (R-REPO-060). The caller holds ProjectLock of
-- the project, which a create in it takes FOR SHARE, so the answer holds until the
-- move commits.
SELECT EXISTS (SELECT 1 FROM repositories WHERE project_id = sqlc.arg(project_id)::text::uuid AND key = sqlc.arg(key)::text);

-- name: ProjectRepositoryMove :many
-- Moves a repository to another project (R-REPO-060, Q-REPO-217): its project_id
-- changes, its id and its content do not, and config_version moves on, because the
-- addresses its documents carry change. The condition names the source project and
-- an active repository, so two concurrent moves cannot both win; the callers hold
-- ProjectLock of both projects and ProjectRepositoryLock. A target that holds the
-- key answers SQLSTATE 23505 on repositories_project_key.
UPDATE repositories
   SET project_id = sqlc.arg(to_project_id)::text::uuid,
       config_version = config_version + 1,
       serving_version = serving_version + 1,
       updated_at = now(),
       updated_by = NULLIF(sqlc.arg(actor)::text, '')::uuid
 WHERE id = sqlc.arg(id)::bigint AND project_id = sqlc.arg(from_project_id)::text::uuid AND lifecycle = 'active'
RETURNING config_version;

-- name: ProjectRepositoryReferences :many
-- What of the repository's own project names it, and keeps it from moving (R-REPO-060,
-- 409 repository_in_use): the virtual repositories that list it as a member, pin a
-- rule to it or deploy into it, and the policies of the project with a key selector
-- on it (by stored name). A virtual repository moves only without members of its
-- project and without a deployment target: they are listed as `member` and
-- `deployment_target`. A member of the built-in project upstream is valid in every
-- project and moves with it (R-REPO-071, Q-REPO-389), so it is no reference. Every
-- virtual repository that lists a repository of another project than upstream is of
-- the same project (trigger AI006 of 00024 and 00086). The inline grants of the
-- project's CI mappings are a JSON document; ProjectCIMappingGrants reads them for
-- the caller.
SELECT 'virtual_member'::text AS kind, v.key::text AS name
  FROM virtual_members m JOIN repositories v ON v.id = m.virtual_id
 WHERE m.member_id = sqlc.arg(id)::bigint
UNION
SELECT 'pin_rule', v.key
  FROM virtual_pin_members m JOIN repositories v ON v.id = m.virtual_id
 WHERE m.member_id = sqlc.arg(id)::bigint
UNION
SELECT 'virtual_deployment_target', v.key
  FROM virtual_deploy_targets t JOIN repositories v ON v.id = t.virtual_id
 WHERE t.target_id = sqlc.arg(id)::bigint
UNION
SELECT 'policy', a.name
  FROM authz_policy_selector s JOIN authz_policy a ON a.id = s.policy_id
 WHERE s.repository_id = sqlc.arg(id)::bigint AND a.project_id = sqlc.arg(project_id)::text::uuid
UNION
SELECT 'member', r.key
  FROM virtual_members m JOIN repositories r ON r.id = m.member_id
 WHERE m.virtual_id = sqlc.arg(id)::bigint AND r.project_id = sqlc.arg(project_id)::text::uuid
UNION
SELECT 'deployment_target', r.key
  FROM virtual_deploy_targets t JOIN repositories r ON r.id = t.target_id
 WHERE t.virtual_id = sqlc.arg(id)::bigint
ORDER BY 1, 2;

-- name: ProjectRepositoryGlobalPolicies :many
-- The global policies with a key selector on the repository (Q-REPO-232): their grant
-- is held by the repository's ID and would follow it into the target project, so an
-- Owner who moves it without repositories:write-config is refused while one exists
-- (409 repository_in_use, kind global_policy). A pattern or class selector matches by
-- address and is not stored with the ID.
SELECT DISTINCT a.name
  FROM authz_policy_selector s JOIN authz_policy a ON a.id = s.policy_id
 WHERE s.repository_id = sqlc.arg(id)::bigint AND a.project_id IS NULL
 ORDER BY a.name;

-- name: ProjectCIMappingGrants :many
-- The grant documents of the CI mappings of a project's tier, for the move, which
-- refuses a repository that an inline grant names by key (R-REPO-060). name is the
-- mapping's name as stored.
SELECT name, grants::text AS grants
  FROM ci_mappings
 WHERE project_id = sqlc.arg(project_id)::text::uuid
 ORDER BY name;
