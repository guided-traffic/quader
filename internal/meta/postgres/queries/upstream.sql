-- Queries of the built-in project upstream (repositories-and-proxy.md R-REPO-066 to R-REPO-073): the rows of upstream_repository
-- beside the repository rows of the project. The repository package writes them in the transaction of the repository write they
-- belong to; the facts are read with every snapshot of the repositories (Repository.Upstream). Statements that return at most one
-- row are :many, so the caller never meets the driver's no-rows error.

-- name: ListUpstreamRepositoryFacts :many
-- Every row, for the snapshot and the lists: the facts a repository of the project carries (its kind and what its state is
-- derived from, Q-REPO-375).
SELECT * FROM upstream_repository ORDER BY repository_id;

-- name: GetUpstreamRepositoryFacts :many
SELECT * FROM upstream_repository WHERE repository_id = sqlc.arg(repository_id)::bigint;

-- name: InsertUpstreamRepository :exec
-- The row of a repository the reconcile creates (R-REPO-067 step 1), in the transaction of the repository row: the deferred guard
-- AI010 refuses the commit of a repository of the project without it.
INSERT INTO upstream_repository (repository_id, kind)
VALUES (sqlc.arg(repository_id)::bigint, sqlc.arg(kind)::text);

-- name: MarkUpstreamSwitchedOn :exec
-- Switching on (R-REPO-068): the first switch-on is kept, a later one changes nothing of it.
UPDATE upstream_repository
   SET first_switched_on_at = COALESCE(first_switched_on_at, now())
 WHERE repository_id = sqlc.arg(repository_id)::bigint AND kind = 'preset';

-- name: SetUpstreamClientsEnabled :exec
-- The switch "ClamAV definition updates" of a system repository (R-REPO-075, Q-REPO-414); the CHECK of migration 00094 keeps it to a
-- system row.
UPDATE upstream_repository
   SET clients_enabled = sqlc.arg(enabled)::boolean
 WHERE repository_id = sqlc.arg(repository_id)::bigint AND kind = 'system';

-- name: SetUpstreamRetired :exec
-- The product no longer declares the repository (R-REPO-067 step 5); the first retirement's time is kept.
UPDATE upstream_repository
   SET retired_at = COALESCE(retired_at, now())
 WHERE repository_id = sqlc.arg(repository_id)::bigint;

-- name: ClearUpstreamRetired :exec
-- The product declares the repository again (R-REPO-067 step 4).
UPDATE upstream_repository SET retired_at = NULL WHERE repository_id = sqlc.arg(repository_id)::bigint;

-- name: SetUpstreamAddressOverridden :exec
-- Whether the stored address differs from the product's (R-REPO-069, R-REPO-067 step 3).
UPDATE upstream_repository
   SET address_overridden = sqlc.arg(overridden)::boolean
 WHERE repository_id = sqlc.arg(repository_id)::bigint;

-- name: SetUpstreamAccountRemoved :exec
-- The reconcile removed the account when the product moved its hosts (Q-REPO-377).
UPDATE upstream_repository SET account_removed_at = now() WHERE repository_id = sqlc.arg(repository_id)::bigint;

-- name: ClearUpstreamAccountRemoved :exec
-- An administrator entered an account again (R-REPO-069).
UPDATE upstream_repository SET account_removed_at = NULL WHERE repository_id = sqlc.arg(repository_id)::bigint;

-- name: SetUpstreamAccountConfigured :exec
-- quader migrate applied a declared account (R-REPO-077); the first application's time is kept.
UPDATE upstream_repository
   SET account_configured_at = COALESCE(account_configured_at, now())
 WHERE repository_id = sqlc.arg(repository_id)::bigint;

-- name: ClearUpstreamAccountConfigured :exec
-- The configuration no longer declares the account (R-REPO-077).
UPDATE upstream_repository SET account_configured_at = NULL WHERE repository_id = sqlc.arg(repository_id)::bigint;

-- name: UpstreamRepositoryLastDownloads :many
-- The last completed download of a repository and its last failed one, from the installation's last 100 (R-OPS-051): the account
-- section of a well-known repository's page (R-REPO-073 account.lastDownloadAt and account.lastFailure). No row when none is recent.
SELECT (max(finished_at) FILTER (WHERE outcome = 'completed'))::timestamptz AS last_download_at,
       ((array_agg(finished_at ORDER BY finished_at DESC) FILTER (WHERE outcome = 'failed'))[1])::timestamptz AS last_failure_at,
       -- '' without a failed one: the aggregate of no row is NULL, which the row's string does not take (seen 2026-11-25: every read
       -- of a registry whose recent downloads all completed answered 500).
       COALESCE(((array_agg(COALESCE(failure ->> 'code', '') ORDER BY finished_at DESC) FILTER (WHERE outcome = 'failed'))[1]), '')::text
         AS last_failure_code
  FROM upstream_download_finished
 WHERE repo_id = sqlc.arg(repository_id)::bigint
HAVING count(*) > 0;

-- name: HoldRetiredUpstreamRepository :many
-- The question of each transaction of the purge that deletes, one row while the repository is retired, FOR SHARE: a release that
-- declares it again waits for that transaction, or this one waits for it and finds no row (R-REPO-067 step 5).
SELECT repository_id FROM upstream_repository
 WHERE repository_id = sqlc.arg(repository_id)::bigint AND retired_at IS NOT NULL
   FOR SHARE;

-- name: PurgeUpstreamRepository :exec
-- The last transaction of the purge of a retired repository (R-REPO-067 step 5): what the removal of its row would have taken with
-- it, while the row stays (upstream_repository_purge, last replaced by 00096).
SELECT upstream_repository_purge(sqlc.arg(repository_id)::bigint);

-- name: DeleteUpstreamRepositoryRow :exec
-- The last transaction of the deletion of a system repository the catalog no longer declares (R-REPO-067 step 5, Q-REPO-490): its
-- row here goes before the repository's, whose foreign key ON DELETE RESTRICT keeps a stray deletion from taking a well-known
-- repository. A repository of another project has no row, and the statement deletes nothing.
DELETE FROM upstream_repository WHERE repository_id = sqlc.arg(repository_id)::bigint;

-- name: CountUpstreamListedBy :many
-- For each repository of the project, the number of virtual repositories that list it as a member, directly or through nested
-- virtual repositories (R-REPO-018), or name it in a pin rule, the number of their projects, and the qualified names of the first
-- shown_names of them in byte order (R-REPO-073 listedBy, listedByProjects and the list's listedByNames, Q-API-363, Q-REPO-590):
-- what the admin list's status hint names (R-UI-187). A repository nothing names has no row. The recursion keeps each pair once
-- (UNION), so it ends also on a cycle, which a save refuses. It walks up from each virtual repository, not from each pair of a listing,
-- so the planner costs it by the virtual repositories, far below jit_above_cost: the walk of every pair was costed past it and
-- compiled on every read of the list (Q-HA-574).
WITH RECURSIVE anc(virtual_id, ancestor) AS (
    SELECT r.id, r.id FROM repositories r WHERE r.class = 'virtual'
  UNION
    SELECT a.virtual_id, m.virtual_id FROM anc a JOIN virtual_members m ON m.member_id = a.ancestor
), direct AS (
    SELECT v.virtual_id, v.member_id FROM virtual_members v JOIN upstream_repository u ON u.repository_id = v.member_id
  UNION
    SELECT p.virtual_id, p.member_id FROM virtual_pin_members p JOIN upstream_repository u ON u.repository_id = p.member_id
), m AS (
    SELECT DISTINCT a.ancestor AS virtual_id, d.member_id FROM direct d JOIN anc a ON a.virtual_id = d.virtual_id
), named AS (
    SELECT m.member_id, v.project_id, (p.key || '/' || v.key) AS name,
           row_number() OVER (PARTITION BY m.member_id ORDER BY p.key COLLATE "C", v.key COLLATE "C") AS n
      FROM m
      JOIN repositories v ON v.id = m.virtual_id
      JOIN project p ON p.id = v.project_id
)
SELECT member_id::bigint AS repository_id, count(*)::bigint AS listed_by, count(DISTINCT project_id)::bigint AS listed_by_projects,
       COALESCE(array_agg(name ORDER BY n) FILTER (WHERE n <= sqlc.arg(shown_names)::int), '{}')::text[] AS first_names
  FROM named
 GROUP BY member_id;

-- name: UpstreamRepositoryStored :many
-- What each repository of the project holds (R-REPO-073 storedFiles and storedBytes): its untrashed files and their logical bytes, the
-- folded counter of R-STOR-003 plus the deltas the fold has not taken yet, in one statement over the project, so a remote's cache
-- shows its size the moment it is written. A repository that never held a file has no row.
WITH pending AS (
    SELECT d.repo_id, sum(d.files) AS files, sum(d.logical_bytes) AS logical_bytes
      FROM storage_usage_deltas d
      JOIN upstream_repository u ON u.repository_id = d.repo_id
     GROUP BY d.repo_id
)
SELECT u.repository_id::bigint AS repository_id,
       (COALESCE(ru.files, 0) + COALESCE(d.files, 0))::bigint AS files,
       (COALESCE(ru.logical_bytes, 0) + COALESCE(d.logical_bytes, 0))::bigint AS logical_bytes
  FROM upstream_repository u
  LEFT JOIN repository_usage ru ON ru.repo_id = u.repository_id
  LEFT JOIN pending d ON d.repo_id = u.repository_id
 WHERE ru.repo_id IS NOT NULL OR d.repo_id IS NOT NULL;

-- name: UpstreamListedByNames :many
-- The virtual repositories that list a repository as a member, directly or through nested virtual repositories (R-REPO-018), or
-- name it in a pin rule, by qualified name in byte order, at most limit of them (repository.disabled's listedBy, R-REPO-068,
-- Q-REPO-383, Q-REPO-590).
WITH RECURSIVE l(virtual_id) AS (
    SELECT virtual_id FROM virtual_members WHERE member_id = sqlc.arg(repository_id)::bigint
  UNION
    SELECT virtual_id FROM virtual_pin_members WHERE member_id = sqlc.arg(repository_id)::bigint
  UNION
    SELECT m.virtual_id FROM virtual_members m JOIN l ON l.virtual_id = m.member_id
)
SELECT p.key::text AS project_key, v.key::text AS repository_key
  FROM l
  JOIN repositories v ON v.id = l.virtual_id
  JOIN project p ON p.id = v.project_id
 ORDER BY p.key COLLATE "C", v.key COLLATE "C"
 LIMIT sqlc.arg(row_limit)::int;
