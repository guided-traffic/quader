-- Queries of virtual repositories (R-REPO-017, R-REPO-021, R-REPO-023): the
-- members, the deploy target and the pin rules, which are rows and not part of
-- the configuration document (Q-REPO-104). The repository package renders them
-- into the document on read and replaces them on write; the grant index reads
-- the members and the deploy target through the AuthzBuild* statements.

-- name: ListVirtualMembers :many
-- member_key is the member as the virtual repository's document writes it (R-REPO-017, R-REPO-071, Q-REPO-381): the bare key
-- of a repository of the virtual repository's own project, the qualified name upstream/<key> of a repository of the built-in
-- project, the only other project a member may belong to (the guard AI006).
SELECT m.virtual_id, m.position, m.member_id,
       (CASE WHEN r.project_id = v.project_id THEN r.key ELSE mp.key || '/' || r.key END)::text AS member_key
  FROM virtual_members m
  JOIN repositories r ON r.id = m.member_id
  JOIN repositories v ON v.id = m.virtual_id
  JOIN project mp ON mp.id = r.project_id
 WHERE m.virtual_id = ANY(sqlc.arg(ids)::bigint[])
 ORDER BY m.virtual_id, m.position;

-- name: VirtualRepositoryID :many
-- The id of the repository when it is a virtual one, read without a lock before the write locks anything: the class never changes,
-- so the write of a virtual repository takes the lock of virtual membership first (R-REPO-018, pg_advisory_xact_lock(4, 1)) and then
-- the repository locks of the repository and of the virtual repositories above it (Q-REPO-624). No row for any other repository.
SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id
 WHERE p.key = sqlc.arg(project)::text AND r.key = sqlc.arg(key)::text AND r.class = 'virtual';

-- name: ListVirtualEdgesBelow :many
-- The member rows of the virtual repositories ids and of every virtual repository reachable from them through virtual members
-- (R-REPO-018): what the expansion into the effective members and the checks of a nested member list read. The recursion keeps
-- each repository once (UNION), so it ends also on a cycle, which a save refuses. member_key is written as ListVirtualMembers
-- writes it; member_virtual says whether the member is a virtual repository itself.
WITH RECURSIVE reach(id) AS (
    SELECT r.id FROM repositories r WHERE r.id = ANY(sqlc.arg(ids)::bigint[]) AND r.class = 'virtual'
  UNION
    SELECT m.member_id
      FROM virtual_members m
      JOIN reach ON reach.id = m.virtual_id
      JOIN repositories r ON r.id = m.member_id
     WHERE r.class = 'virtual'
)
SELECT m.virtual_id, m.position, m.member_id, (r.class = 'virtual')::boolean AS member_virtual,
       (CASE WHEN r.project_id = v.project_id THEN r.key ELSE mp.key || '/' || r.key END)::text AS member_key
  FROM virtual_members m
  JOIN reach ON reach.id = m.virtual_id
  JOIN repositories r ON r.id = m.member_id
  JOIN repositories v ON v.id = m.virtual_id
  JOIN project mp ON mp.id = r.project_id
 ORDER BY m.virtual_id, m.position;

-- name: ListVirtualEdgesAbove :many
-- The member rows that lead to the repository id from the virtual repositories that contain it, directly or through other
-- virtual repositories (R-REPO-018): the chains above a virtual repository whose depth a save of its members checks.
WITH RECURSIVE up(id) AS (
    SELECT sqlc.arg(id)::bigint
  UNION
    SELECT m.virtual_id FROM virtual_members m JOIN up ON up.id = m.member_id
)
SELECT m.virtual_id, m.member_id
  FROM virtual_members m
  JOIN up ON up.id = m.member_id
 ORDER BY m.virtual_id, m.member_id;

-- name: ListVirtualDeployTargets :many
SELECT t.virtual_id, t.target_id, r.key AS target_key
  FROM virtual_deploy_targets t
  JOIN repositories r ON r.id = t.target_id
 WHERE t.virtual_id = ANY(sqlc.arg(ids)::bigint[]);

-- name: ListVirtualPinRules :many
SELECT virtual_id, position, package_patterns
  FROM virtual_pin_rules
 WHERE virtual_id = ANY(sqlc.arg(ids)::bigint[])
 ORDER BY virtual_id, position;

-- name: ListVirtualPinMembers :many
-- A rule's members come back in the order of the virtual repository's member
-- list, so that a read is stable whatever order the write named them in. A
-- member is written as ListVirtualMembers writes it.
SELECT p.virtual_id, p.position, p.member_id,
       (CASE WHEN r.project_id = v.project_id THEN r.key ELSE mp.key || '/' || r.key END)::text AS member_key
  FROM virtual_pin_members p
  JOIN repositories r ON r.id = p.member_id
  JOIN repositories v ON v.id = p.virtual_id
  JOIN project mp ON mp.id = r.project_id
  LEFT JOIN virtual_members m ON m.virtual_id = p.virtual_id AND m.member_id = p.member_id
 WHERE p.virtual_id = ANY(sqlc.arg(ids)::bigint[])
 ORDER BY p.virtual_id, p.position, m.position NULLS LAST, r.key;

-- name: VirtualsAbove :many
-- The virtual repositories that contain each of the repositories, directly or through nested virtual repositories (R-REPO-018), of
-- every format, each with its format: the repository locks a first publish shares and a save of a virtual repository takes
-- (Q-REPO-624). Read without a lock; the pre-commit step of a first publish reads it again once it holds the locks, which every save
-- that changes it takes, and a save reads it under the lock of virtual membership. The recursion keeps each pair once (UNION), so it
-- ends also on a cycle, which a save refuses.
WITH RECURSIVE up(member_id, virtual_id) AS (
    SELECT m.member_id, m.virtual_id FROM virtual_members m WHERE m.member_id = ANY(sqlc.arg(ids)::bigint[])
  UNION
    SELECT up.member_id, m.virtual_id FROM up JOIN virtual_members m ON m.member_id = up.virtual_id
)
SELECT up.member_id, up.virtual_id, v.format AS virtual_format
  FROM up JOIN repositories v ON v.id = up.virtual_id
 ORDER BY up.member_id, up.virtual_id;

-- name: EffectiveLocalMembers :many
-- The local repositories of the format among the effective members of each of the virtual repositories of that format, nested ones
-- included (R-REPO-018): the repositories a claim of scope members of one of them is in effect for (R-REPO-023). The caller holds the
-- lock of virtual membership. The recursion keeps each pair once (UNION), so it ends also on a cycle, which a save refuses.
WITH RECURSIVE down(virtual_id, id) AS (
    SELECT v.id, v.id FROM repositories v WHERE v.id = ANY(sqlc.arg(ids)::bigint[]) AND v.class = 'virtual' AND v.format = sqlc.arg(format)::text
  UNION
    SELECT d.virtual_id, m.member_id FROM down d JOIN virtual_members m ON m.virtual_id = d.id
)
SELECT d.virtual_id, d.id AS member_id
  FROM down d JOIN repositories r ON r.id = d.id
 WHERE r.class = 'local' AND r.format = sqlc.arg(format)::text
 ORDER BY d.virtual_id, d.id;

-- name: RepositoryIDsByKeys :many
-- The ids of the repositories a virtual document names, read without a lock before the save takes their repository locks
-- (Q-REPO-624): keys of the own project and keys of the project upstream, as LockRepositoriesByKeys resolves them afterwards. A write of
-- several repositories of one project reads the keys of their settings' locks by it (lockRows).
SELECT r.id
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE (p.key = sqlc.arg(project)::text AND r.key = ANY(sqlc.arg(keys)::text[]))
    OR (p.key = sqlc.arg(upstream_project)::text AND r.key = ANY(sqlc.arg(upstream_keys)::text[]))
 ORDER BY r.id;

-- name: LockRepositoriesByKeys :many
-- Resolves the repositories a virtual repository names and keeps the rows from
-- being marked for deletion, or switched, before the transaction ends: FOR SHARE
-- conflicts with the update that sets lifecycle = 'deleting' and with every write
-- of a repository row. The order by id is the lock order, one order for both
-- projects. keys are the bare keys of the virtual repository's own project,
-- upstream_keys the keys of the members written upstream/<key> (R-REPO-071,
-- Q-REPO-234); upstream says which project a row is of, and upstream_kind,
-- switched_on_before and retired are the row of upstream_repository a state is
-- derived from (Q-REPO-375), empty and false for a repository of the own project.
-- The same statement takes the effective members of the saved virtual repository
-- self (0 on a create), of every virtual repository that contains it and of every
-- virtual repository it names, as the stored rows hold them (R-REPO-018, Q-REPO-589).
-- A first publish into one of them confirms its exposure under the repository lock of
-- the saved virtual repository or of one above it, which its pre-commit step shares and
-- the caller holds, so it waits for the save or the save for it (Q-ARCH-1118, Q-REPO-624).
-- named is false for such a row (an empty key list is NULL, so it is coalesced). The caller holds the lock of virtual membership,
-- so the member rows the recursion reads do not change before the commit.
WITH RECURSIVE up(id) AS (
    SELECT sqlc.arg(self)::bigint
  UNION
    SELECT m.virtual_id FROM virtual_members m JOIN up ON up.id = m.member_id
), down(id) AS (
    SELECT id FROM up
  UNION
    SELECT r.id
      FROM repositories r
      JOIN project p ON p.id = r.project_id
     WHERE r.class = 'virtual' AND p.key = sqlc.arg(project)::text AND r.key = ANY(sqlc.arg(keys)::text[])
  UNION
    SELECT m.member_id FROM down JOIN virtual_members m ON m.virtual_id = down.id
)
SELECT r.id, r.key, (p.key = sqlc.arg(upstream_project)::text)::boolean AS upstream, r.class, r.format, r.lifecycle, r.config,
       COALESCE(u.kind, '')::text AS upstream_kind,
       (u.first_switched_on_at IS NOT NULL)::boolean AS switched_on_before,
       (u.retired_at IS NOT NULL)::boolean AS retired,
       COALESCE((p.key = sqlc.arg(project)::text AND r.key = ANY(sqlc.arg(keys)::text[]))
        OR (p.key = sqlc.arg(upstream_project)::text AND r.key = ANY(sqlc.arg(upstream_keys)::text[])), false)::boolean AS named
  FROM repositories r
  JOIN project p ON p.id = r.project_id
  LEFT JOIN upstream_repository u ON u.repository_id = r.id
 WHERE (p.key = sqlc.arg(project)::text AND r.key = ANY(sqlc.arg(keys)::text[]))
    OR (p.key = sqlc.arg(upstream_project)::text AND r.key = ANY(sqlc.arg(upstream_keys)::text[]))
    OR (r.class <> 'virtual' AND r.id IN (SELECT id FROM down))
 ORDER BY r.id
   FOR SHARE OF r;

-- name: DeleteVirtualMembers :exec
DELETE FROM virtual_members WHERE virtual_id = sqlc.arg(virtual_id)::bigint;

-- name: InsertVirtualMember :exec
INSERT INTO virtual_members (virtual_id, position, member_id)
VALUES (sqlc.arg(virtual_id)::bigint, sqlc.arg(position)::int, sqlc.arg(member_id)::bigint);

-- name: DeleteVirtualDeployTarget :exec
DELETE FROM virtual_deploy_targets WHERE virtual_id = sqlc.arg(virtual_id)::bigint;

-- name: InsertVirtualDeployTarget :exec
INSERT INTO virtual_deploy_targets (virtual_id, target_id)
VALUES (sqlc.arg(virtual_id)::bigint, sqlc.arg(target_id)::bigint);

-- name: DeleteVirtualPinRules :exec
-- The members of the rules go with them (ON DELETE CASCADE).
DELETE FROM virtual_pin_rules WHERE virtual_id = sqlc.arg(virtual_id)::bigint;

-- name: InsertVirtualPinRule :exec
INSERT INTO virtual_pin_rules (virtual_id, position, package_patterns)
VALUES (sqlc.arg(virtual_id)::bigint, sqlc.arg(position)::int, sqlc.arg(package_patterns)::text[]);

-- name: InsertVirtualPinMember :exec
INSERT INTO virtual_pin_members (virtual_id, position, member_id)
VALUES (sqlc.arg(virtual_id)::bigint, sqlc.arg(position)::int, sqlc.arg(member_id)::bigint);

-- name: ReferencingVirtualIDs :many
-- The virtual repositories that list the repository project/key as a member, a deploy target or a pin-rule member, read without a lock
-- before its delete locks anything: the detach of R-REPO-013 rewrites them, so the delete takes the locks of their saves first
-- (Q-REPO-624), and ListReferencingVirtuals reads them again under the repository's row.
SELECT DISTINCT x.virtual_id::bigint AS virtual_id
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 CROSS JOIN LATERAL (SELECT virtual_id FROM virtual_members WHERE member_id = r.id
                     UNION SELECT virtual_id FROM virtual_deploy_targets WHERE target_id = r.id
                     UNION SELECT virtual_id FROM virtual_pin_members WHERE member_id = r.id) x
 WHERE p.key = sqlc.arg(project)::text AND r.key = sqlc.arg(key)::text
 ORDER BY 1;

-- name: ListReferencingVirtuals :many
-- The virtual repositories that list a repository as a member, a deploy target
-- or a pin-rule member (R-REPO-013). The rows are locked: a detach rewrites them.
SELECT r.id, r.key, r.format
  FROM repositories r
 WHERE r.id IN (SELECT virtual_id FROM virtual_members WHERE member_id = sqlc.arg(id)::bigint
                UNION SELECT virtual_id FROM virtual_deploy_targets WHERE target_id = sqlc.arg(id)::bigint
                UNION SELECT virtual_id FROM virtual_pin_members WHERE member_id = sqlc.arg(id)::bigint)
 ORDER BY r.key
   FOR UPDATE;

-- name: VirtualsListing :many
-- The virtual repositories that list a repository as a member, a deploy target or a pin-rule member, with their formats, for the check
-- of a Debian member's upstream keys (formats/debian.md R-DEB-020, Q-REPO-543). It locks nothing: the caller holds the repository's own
-- row, which a save that adds it as a member takes FOR SHARE (LockRepositoriesByKeys) before it reads the keys.
SELECT r.id, r.key, r.format
  FROM repositories r
 WHERE r.id IN (SELECT virtual_id FROM virtual_members WHERE member_id = sqlc.arg(id)::bigint
                UNION SELECT virtual_id FROM virtual_deploy_targets WHERE target_id = sqlc.arg(id)::bigint
                UNION SELECT virtual_id FROM virtual_pin_members WHERE member_id = sqlc.arg(id)::bigint)
 ORDER BY r.key;

-- name: DetachMember :exec
-- The detach of R-REPO-013: the repository leaves every member list, deploy
-- target and pin rule in the transaction that marks it for deletion.
DELETE FROM virtual_members WHERE member_id = sqlc.arg(id)::bigint;

-- name: DetachDeployTarget :exec
DELETE FROM virtual_deploy_targets WHERE target_id = sqlc.arg(id)::bigint;

-- name: DetachPinMember :exec
DELETE FROM virtual_pin_members WHERE member_id = sqlc.arg(id)::bigint;

-- name: TouchConfigVersions :exec
-- A virtual repository whose member list changed under a detach is a changed
-- document: its ETag moves (R-REPO-011).
UPDATE repositories
   SET config_version = config_version + 1, serving_version = serving_version + 1, updated_at = now()
 WHERE id = ANY(sqlc.arg(ids)::bigint[]);

-- name: AuthzBuildVirtualMembers :many
-- The member lists the grant index compiles (R-AUTHZ-009), in the snapshot of
-- the index build, each member with the key of its own project: the virtual
-- repository's, or the built-in project upstream (R-REPO-071, the guard AI006).
SELECT m.virtual_id, mp.key::text AS member_project, r.key AS member_key
  FROM virtual_members m
  JOIN repositories r ON r.id = m.member_id
  JOIN project mp ON mp.id = r.project_id
 ORDER BY m.virtual_id, m.position;

-- name: AuthzBuildDeployTargets :many
SELECT t.virtual_id, r.key AS target_key
  FROM virtual_deploy_targets t
  JOIN repositories r ON r.id = t.target_id
 ORDER BY t.virtual_id;
