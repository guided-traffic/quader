-- Queries of the authorization store (R-AUTHZ-021, R-AUTHZ-022, R-AUTHZ-028).
--
-- Identifiers are read as text and written through text::uuid, and instants are
-- read as microseconds since the epoch, so that the domain package never
-- imports the driver types (R-ARCH-002). The writes run on the caller's
-- meta.Tx; the statements that read the inputs of the grant index run inside
-- the one REPEATABLE READ READ ONLY transaction of the build (R-AUTHZ-028).

-- name: AuthzBuildPolicies :many
-- project_id is empty for a global policy; a project policy covers only the
-- repositories of its project (R-AUTHZ-026).
SELECT id::text AS id, name, resource_type, COALESCE(project_id::text, '')::text AS project_id FROM authz_policy ORDER BY name;

-- name: AuthzBuildStatementTimeout :one
-- The statement timeout of the build, SET LOCAL through set_config so that it
-- ends with the transaction and works behind a transaction-mode pooler. It is the
-- first statement of the build's pipeline: every later statement of the batch
-- starts its timer with it.
SELECT set_config('statement_timeout', sqlc.arg(millis)::text, true)::text AS statement_timeout;

-- name: AuthzBuildSelectors :many
SELECT policy_id::text AS policy_id, ordinal, kind, COALESCE(repository_id, 0)::bigint AS repository_id,
       COALESCE(key_pattern, '')::text AS key_pattern, COALESCE(repo_class, '')::text AS repo_class, COALESCE(format, '')::text AS format
  FROM authz_policy_selector ORDER BY policy_id, ordinal;

-- name: AuthzBuildPatterns :many
SELECT policy_id::text AS policy_id, dimension, mode, pattern
  FROM authz_policy_pattern ORDER BY policy_id, dimension, mode, pattern;

-- name: AuthzBuildEntries :many
-- The grants of global policies and, from the same statement, those of project
-- policies, which live in their own table (Q-AUTHZ-174).
-- principal_project is the ID of the project of a service account, empty for every
-- other principal: the build refuses a project account in a global policy and in
-- another project's policy (Q-AUTHZ-198); principal_auto_join is true for an
-- auto-join group, which a project policy never grants to (Q-AUTHZ-200).
SELECT e.policy_id::text AS policy_id, e.principal_id::text AS principal_id, p.kind AS principal_kind,
       p.name AS principal_name, e.actions, COALESCE(sa.project_id::text, '')::text AS principal_project,
       COALESCE(ug.auto_join, false)::boolean AS principal_auto_join
  FROM authz_policy_entry e
  JOIN principal p ON p.id = e.principal_id
  LEFT JOIN service_account sa ON sa.principal_id = e.principal_id
  LEFT JOIN user_group ug ON ug.principal_id = e.principal_id
UNION ALL
SELECT e.policy_id::text, e.principal_id::text, p.kind, p.name, e.actions, COALESCE(sa.project_id::text, '')::text,
       COALESCE(ug.auto_join, false)::boolean
  FROM authz_project_policy_entry e
  JOIN principal p ON p.id = e.principal_id
  LEFT JOIN service_account sa ON sa.principal_id = e.principal_id
  LEFT JOIN user_group ug ON ug.principal_id = e.principal_id
 ORDER BY 1, 2;

-- name: AuthzBuildProjects :many
SELECT id::text AS id, key, visibility FROM project ORDER BY key;

-- name: AuthzBuildProjectMembers :many
-- The members of every project with their role, users and groups (Q-AUTHZ-207).
-- A request's subject carries its groups, so a group's role reaches its members
-- without expanding it here. principal_auto_join is true for an auto-join group,
-- which the build skips: every user is in it, so it would give every user the
-- role (R-AUTHZ-026); the member write refuses one, this guards a group that
-- became auto-join later.
SELECT m.project_id::text AS project_id, m.principal_id::text AS principal_id, p.kind AS principal_kind,
       p.name AS principal_name, m.role, COALESCE(ug.auto_join, false)::boolean AS principal_auto_join
  FROM project_member m
  JOIN principal p ON p.id = m.principal_id
  LEFT JOIN user_group ug ON ug.principal_id = m.principal_id
 ORDER BY m.project_id, m.principal_id;

-- name: AuthzProjectByKey :many
-- The ID of a project by its key; no row when it does not exist (R-AUTHZ-026). The
-- row is taken FOR SHARE: a policy write of the project holds it until it commits,
-- so a move into or out of the project (ProjectLock, FOR UPDATE) runs before or
-- after the write and never between the binding of its key selectors and its
-- commit, and the lock comes before the repository rows AuthzBindRepository takes,
-- in the order the move takes them.
SELECT id::text AS id FROM project WHERE key = sqlc.arg(key)::text FOR SHARE;

-- name: AuthzBindRepository :many
-- The repository a key selector of a policy write names, by project and key, in the
-- transaction of the write and under a share lock of its row (R-AUTHZ-004,
-- R-REPO-060): a move of it (ProjectRepositoryLock, FOR UPDATE) waits for the write,
-- whose selector then keeps it from moving, or the write waits for the move and the
-- row no longer matches the project. No row when the project holds no such key.
SELECT r.id, r.class
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE p.key = sqlc.arg(project)::text AND r.key = sqlc.arg(key)::text
   FOR SHARE OF r;

-- name: AuthzServiceAccountProject :many
-- The key of the project a service account belongs to, empty for a global account;
-- no row for a principal that is no service account (Q-AUTHZ-175).
SELECT COALESCE(pr.key, '')::text AS project
  FROM service_account s
  LEFT JOIN project pr ON pr.id = s.project_id
 WHERE s.principal_id = sqlc.arg(principal_id)::text::uuid;

-- name: AuthzServiceAccountRepository :many
-- The repository of a repository's service account (R-AUTH-046) by its ID, 0 for any other account; no row for a principal
-- that is no service account. A repository's account owns packages in its repository only (R-AUTHZ-039).
SELECT COALESCE(s.repository_id, 0)::bigint AS repository_id
  FROM service_account s
 WHERE s.principal_id = sqlc.arg(principal_id)::text::uuid;

-- name: AuthzBuildAccountGrants :many
-- The actions of the repositories' service accounts on their repositories (R-AUTHZ-039, Q-AUTHZ-296), with the stored name the
-- explanation names as account:sa:<name>.
SELECT s.repository_id::bigint AS repository_id, s.principal_id::text AS principal_id, p.name AS principal_name, g.actions
  FROM service_account_repository_grant g
  JOIN service_account s ON s.principal_id = g.service_account_id
  JOIN principal p ON p.id = s.principal_id
 WHERE s.repository_id IS NOT NULL
 ORDER BY s.repository_id, p.name;

-- name: AuthzBuildBindings :many
-- principal_project: see AuthzBuildEntries (Q-AUTHZ-198).
SELECT b.role, b.principal_id::text AS principal_id, COALESCE(sa.project_id::text, '')::text AS principal_project
  FROM authz_role_binding b
  LEFT JOIN service_account sa ON sa.principal_id = b.principal_id
 ORDER BY b.role, b.principal_id;

-- name: AuthzBuildRepositories :many
-- Every repository belongs to a project (Q-AUTHZ-206): the row names it by id and key. clients_enabled is the switch of a system
-- repository of the project upstream that lets clients in (R-REPO-075), from which the index derives the certificate readers
-- (formats/clamav.md R-CLAMAV-010).
SELECT r.id, r.key, r.class, r.format, r.config, r.project_id::text AS project_id, p.key AS project_key,
       r.visibility_artifacts, r.visibility_wiki, COALESCE(u.clients_enabled, false)::boolean AS clients_enabled
  FROM repositories r
  JOIN project p ON p.id = r.project_id
  LEFT JOIN upstream_repository u ON u.repository_id = r.id
 WHERE r.lifecycle = 'active' ORDER BY r.id;

-- name: AuthzGetPolicy :many
SELECT p.id::text AS id, p.name, p.description, p.resource_type, p.version,
       COALESCE(p.project_id::text, '')::text AS project_id, COALESCE(pr.key, '')::text AS project_key,
       (extract(epoch FROM p.created_at) * 1000000)::bigint AS created_us,
       (extract(epoch FROM p.updated_at) * 1000000)::bigint AS updated_us,
       COALESCE(cb.kind, '')::text AS created_by_kind, COALESCE(cb.name, '')::text AS created_by_name,
       COALESCE(ub.kind, '')::text AS updated_by_kind, COALESCE(ub.name, '')::text AS updated_by_name
  FROM authz_policy p
  LEFT JOIN project pr ON pr.id = p.project_id
  LEFT JOIN principal cb ON cb.id = p.created_by
  LEFT JOIN principal ub ON ub.id = p.updated_by
 WHERE p.name = sqlc.arg(name)::text;

-- name: AuthzListPolicies :many
SELECT p.id::text AS id, p.name, p.description, p.resource_type, p.version,
       COALESCE(p.project_id::text, '')::text AS project_id, COALESCE(pr.key, '')::text AS project_key,
       (extract(epoch FROM p.created_at) * 1000000)::bigint AS created_us,
       (extract(epoch FROM p.updated_at) * 1000000)::bigint AS updated_us,
       COALESCE(cb.kind, '')::text AS created_by_kind, COALESCE(cb.name, '')::text AS created_by_name,
       COALESCE(ub.kind, '')::text AS updated_by_kind, COALESCE(ub.name, '')::text AS updated_by_name
  FROM authz_policy p
  LEFT JOIN project pr ON pr.id = p.project_id
  LEFT JOIN principal cb ON cb.id = p.created_by
  LEFT JOIN principal ub ON ub.id = p.updated_by
 ORDER BY p.name;

-- name: AuthzPolicySelectors :many
SELECT s.ordinal, s.kind, COALESCE(s.repository_id, 0)::bigint AS repository_id, COALESCE(rp.key, '')::text AS repository_project_key,
       COALESCE(r.key, '')::text AS repository_key,
       COALESCE(s.key_pattern, '')::text AS key_pattern, COALESCE(s.repo_class, '')::text AS repo_class, COALESCE(s.format, '')::text AS format
  FROM authz_policy_selector s
  LEFT JOIN repositories r ON r.id = s.repository_id
  LEFT JOIN project rp ON rp.id = r.project_id
 WHERE s.policy_id = sqlc.arg(policy_id)::text::uuid
 ORDER BY s.ordinal;

-- name: AuthzPolicyPatterns :many
SELECT dimension, mode, pattern FROM authz_policy_pattern
 WHERE policy_id = sqlc.arg(policy_id)::text::uuid
 ORDER BY dimension, mode, pattern;

-- name: AuthzPolicyEntries :many
-- The entries of a policy of either kind: a global policy has its rows in
-- authz_policy_entry, a project policy in authz_project_policy_entry.
SELECT e.principal_id::text AS principal_id, p.kind AS principal_kind, p.name AS principal_name, e.actions
  FROM authz_policy_entry e
  JOIN principal p ON p.id = e.principal_id
 WHERE e.policy_id = sqlc.arg(policy_id)::text::uuid
UNION ALL
SELECT e.principal_id::text, p.kind, p.name, e.actions
  FROM authz_project_policy_entry e
  JOIN principal p ON p.id = e.principal_id
 WHERE e.policy_id = sqlc.arg(policy_id)::text::uuid
 ORDER BY 2, 3;

-- name: AuthzDelegatedPolicies :many
-- The project policies whose entries give one of the principals manage: the policies a caller with that principal
-- set manages as a delegated manager (R-AUTHZ-025). An empty project lists those of every project. The name is the
-- stored one, "<project>/<name>".
SELECT DISTINCT pr.key AS project_key, p.name
  FROM authz_project_policy_entry e
  JOIN authz_policy p ON p.id = e.policy_id
  JOIN project pr ON pr.id = e.project_id
 WHERE e.principal_id = ANY(sqlc.arg(principals)::text[]::uuid[])
   AND 'manage' = ANY(e.actions)
   AND (sqlc.arg(project)::text = '' OR pr.key = sqlc.arg(project)::text)
 ORDER BY pr.key, p.name;

-- name: AuthzInsertPolicy :many
-- No row back means the name exists (409). project_id is empty for a global policy;
-- it is never changed afterwards.
INSERT INTO authz_policy (id, name, description, resource_type, project_id, created_by, updated_by)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(name)::text, sqlc.arg(description)::text, sqlc.arg(resource_type)::text,
        NULLIF(sqlc.arg(project_id)::text, '')::uuid, NULLIF(sqlc.arg(actor)::text, '')::uuid, NULLIF(sqlc.arg(actor)::text, '')::uuid)
ON CONFLICT (name) DO NOTHING
RETURNING version;

-- name: AuthzUpdatePolicy :many
-- The update that carries the optimistic check: a negative expected version is the
-- deliberate blind write (If-Match: *); a version that does not match returns no row.
UPDATE authz_policy
   SET description = sqlc.arg(description)::text, resource_type = sqlc.arg(resource_type)::text,
       version = version + 1, updated_at = now(), updated_by = NULLIF(sqlc.arg(actor)::text, '')::uuid
 WHERE name = sqlc.arg(name)::text
   AND (sqlc.arg(expected)::bigint < 0 OR version = sqlc.arg(expected)::bigint)
RETURNING id::text AS id, version;

-- name: AuthzDeletePolicy :many
DELETE FROM authz_policy
 WHERE name = sqlc.arg(name)::text
   AND (sqlc.arg(expected)::bigint < 0 OR version = sqlc.arg(expected)::bigint)
RETURNING id::text AS id, version;

-- name: AuthzLockPolicy :exec
-- Locks the row before the before-state is read, so that the state the revocation
-- journal records is the one the write replaces (R-AUTHZ-031): two blind writes
-- (If-Match: *) run one after the other.
SELECT 1 FROM authz_policy WHERE name = sqlc.arg(name)::text FOR UPDATE;

-- name: AuthzPolicyVersion :many
SELECT version FROM authz_policy WHERE name = sqlc.arg(name)::text;

-- name: AuthzInsertSelector :exec
INSERT INTO authz_policy_selector (policy_id, ordinal, kind, repository_id, key_pattern, repo_class, format)
VALUES (sqlc.arg(policy_id)::text::uuid, sqlc.arg(ordinal)::smallint, sqlc.arg(kind)::text, NULLIF(sqlc.arg(repository_id)::bigint, 0),
        NULLIF(sqlc.arg(key_pattern)::text, ''), NULLIF(sqlc.arg(repo_class)::text, ''), NULLIF(sqlc.arg(format)::text, ''));

-- name: AuthzInsertProjectEntry :exec
-- The entry of a project policy; the foreign key to (policy, project) refuses a
-- project that is not the policy's.
INSERT INTO authz_project_policy_entry (policy_id, project_id, principal_id, actions)
VALUES (sqlc.arg(policy_id)::text::uuid, sqlc.arg(project_id)::text::uuid, sqlc.arg(principal_id)::text::uuid, sqlc.arg(actions)::text[]);

-- name: AuthzInsertPattern :exec
INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern)
VALUES (sqlc.arg(policy_id)::text::uuid, sqlc.arg(dimension)::text, sqlc.arg(mode)::text, sqlc.arg(pattern)::text);

-- name: AuthzCountProjectPolicies :one
-- The policies of a project and the package and path patterns they hold together (R-AUTHZ-021), as the transaction sees them.
SELECT count(*)::bigint AS policies,
       COALESCE(sum((SELECT count(*) FROM authz_policy_pattern pt WHERE pt.policy_id = p.id)), 0)::bigint AS patterns
  FROM authz_policy p
 WHERE p.project_id = sqlc.arg(project_id)::text::uuid;

-- name: AuthzInsertEntry :exec
INSERT INTO authz_policy_entry (policy_id, principal_id, actions)
VALUES (sqlc.arg(policy_id)::text::uuid, sqlc.arg(principal_id)::text::uuid, sqlc.arg(actions)::text[]);

-- name: AuthzClearPolicyChildren :exec
-- The children of an updated policy are replaced as a whole (R-AUTHZ-021: updates are full replacements).
WITH s AS (DELETE FROM authz_policy_selector WHERE policy_id = sqlc.arg(policy_id)::text::uuid),
     p AS (DELETE FROM authz_policy_pattern WHERE policy_id = sqlc.arg(policy_id)::text::uuid),
     pe AS (DELETE FROM authz_project_policy_entry WHERE policy_id = sqlc.arg(policy_id)::text::uuid)
DELETE FROM authz_policy_entry WHERE policy_id = sqlc.arg(policy_id)::text::uuid;

-- name: AuthzInsertBinding :execrows
INSERT INTO authz_role_binding (role, principal_id, granted_by)
VALUES (sqlc.arg(role)::text, sqlc.arg(principal_id)::text::uuid, NULLIF(sqlc.arg(actor)::text, '')::uuid)
ON CONFLICT (role, principal_id) DO NOTHING;

-- name: AuthzDeleteBinding :execrows
DELETE FROM authz_role_binding WHERE role = sqlc.arg(role)::text AND principal_id = sqlc.arg(principal_id)::text::uuid;

-- name: AuthzDeleteAPIBinding :execrows
-- The API's unbind: a binding the configuration keeps stays (R-AUTHZ-010,
-- Q-AUTHZ-170), so the source is part of the condition and a concurrent quader
-- migrate that takes the binding over cannot lose it.
DELETE FROM authz_role_binding
 WHERE role = sqlc.arg(role)::text AND principal_id = sqlc.arg(principal_id)::text::uuid AND source = 'api';

-- name: AuthzBindingSource :many
-- The source of one binding; no row when it does not exist.
SELECT source FROM authz_role_binding WHERE role = sqlc.arg(role)::text AND principal_id = sqlc.arg(principal_id)::text::uuid;

-- name: AuthzInsertDeclaredBinding :execrows
-- A binding of authz.role_bindings that does not exist yet (Q-AUTHZ-170), with the
-- name it was declared for. It has no granting principal: the configuration granted it.
INSERT INTO authz_role_binding (role, principal_id, source, declared_name)
VALUES (sqlc.arg(role)::text, sqlc.arg(principal_id)::text::uuid, 'configuration', sqlc.arg(declared_name)::text)
ON CONFLICT (role, principal_id) DO NOTHING;

-- name: AuthzAdoptBinding :execrows
-- A declared binding that the API made earlier: the configuration keeps it from
-- now on, with its grant time and granting principal (Q-AUTHZ-170).
UPDATE authz_role_binding SET source = 'configuration', declared_name = sqlc.arg(declared_name)::text
 WHERE role = sqlc.arg(role)::text AND principal_id = sqlc.arg(principal_id)::text::uuid AND source <> 'configuration';

-- name: AuthzDeclaredBindingElsewhere :many
-- The principals other than principal_id that the configuration bound the role to for the same declaration, a principal of the
-- kind declared by the name: a declaration whose name now resolves to another principal (R-AUTHZ-010, Q-AUTHZ-235).
SELECT b.principal_id::text AS principal_id, p.name AS principal_name
  FROM authz_role_binding b
  JOIN principal p ON p.id = b.principal_id
 WHERE b.source = 'configuration' AND b.role = sqlc.arg(role)::text AND b.declared_name = sqlc.arg(declared_name)::text
   AND p.kind = sqlc.arg(kind)::text AND b.principal_id <> sqlc.arg(principal_id)::text::uuid
 ORDER BY p.name;

-- name: AuthzDeclaredBindings :many
-- The bindings the configuration keeps, for quader migrate to remove the ones no
-- longer declared (Q-AUTHZ-170).
SELECT b.role, b.principal_id::text AS principal_id, p.kind AS principal_kind, p.name AS principal_name
  FROM authz_role_binding b
  JOIN principal p ON p.id = b.principal_id
 WHERE b.source = 'configuration'
 ORDER BY b.role, p.kind, p.name;

-- name: AuthzListBindings :many
SELECT b.role, b.principal_id::text AS principal_id, p.kind AS principal_kind, p.name AS principal_name,
       b.source,
       (extract(epoch FROM b.granted_at) * 1000000)::bigint AS granted_us,
       COALESCE(gb.kind, '')::text AS granted_by_kind, COALESCE(gb.name, '')::text AS granted_by_name
  FROM authz_role_binding b
  JOIN principal p ON p.id = b.principal_id
  LEFT JOIN principal gb ON gb.id = b.granted_by
 WHERE (sqlc.arg(role)::text = '' OR b.role = sqlc.arg(role)::text)
   AND (sqlc.arg(principal_id)::text = '' OR b.principal_id = NULLIF(sqlc.arg(principal_id)::text, '')::uuid)
 ORDER BY b.role, p.kind, p.name;

-- name: AuthzGroupAutoJoin :many
-- Whether a group is an auto-join group (R-AUTHZ-022: such a group takes no role);
-- no row for a principal that is not a group.
SELECT auto_join FROM user_group WHERE principal_id = sqlc.arg(principal_id)::text::uuid;

-- name: AuthzTouchPoliciesOfPrincipal :many
-- Moves the version of every policy whose entries name the principal, so that the
-- ETag of the representation changes when the principal is renamed or deleted
-- (R-AUTHZ-028); the principal's own rows are removed or renamed by the caller.
UPDATE authz_policy SET version = version + 1
 WHERE id IN (SELECT policy_id FROM authz_policy_entry WHERE principal_id = sqlc.arg(principal_id)::text::uuid
              UNION SELECT policy_id FROM authz_project_policy_entry WHERE principal_id = sqlc.arg(principal_id)::text::uuid)
RETURNING id::text AS id;

-- name: AuthzPrincipalHasBinding :one
SELECT EXISTS (SELECT 1 FROM authz_role_binding WHERE principal_id = sqlc.arg(principal_id)::text::uuid);

-- name: AuthzTouchPoliciesOfRepository :many
-- Moves the version of every policy with a key selector on the repository, which
-- goes with the repository row (R-AUTHZ-028).
UPDATE authz_policy SET version = version + 1
 WHERE id IN (SELECT policy_id FROM authz_policy_selector WHERE repository_id = sqlc.arg(repository_id)::bigint)
RETURNING id::text AS id;
