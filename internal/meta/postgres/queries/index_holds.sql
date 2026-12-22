-- Statements of the withheld indexes (Q-ARCH-1534, repositories-and-proxy.md R-REPO-081, migration 00343), for every format whose index
-- a job builds. internal/formatdata/indexjob runs them; the item lookup of a download reads the table in its own statement (live_item).

-- name: IndexHoldPut :exec
-- Withholds units of repositories until a build that read this row has published: the replay of a restore, or a deletion no build had
-- followed when the backup was taken, took a file out that the published index names. A unit withheld before gets a new token, so a build that read the earlier row does not lift it.
INSERT INTO index_holds (repo_id, unit)
SELECT r.id, u.unit
  FROM unnest(sqlc.arg(repo_ids)::bigint[]) AS r(id) CROSS JOIN unnest(sqlc.arg(units)::text[]) AS u(unit)
ON CONFLICT (repo_id, unit) DO UPDATE SET token = excluded.token, reason = '';

-- name: IndexHoldVirtuals :many
-- The virtual repositories above a repository, directly or through nested ones: their merged indexes name what the repository's does. The
-- recursion keeps each repository once (UNION), so it ends also on a cycle, which a save refuses.
WITH RECURSIVE up(id) AS (
    SELECT vm.virtual_id FROM virtual_members vm WHERE vm.member_id = sqlc.arg(repo_id)::bigint
  UNION
    SELECT vm.virtual_id FROM virtual_members vm JOIN up ON up.id = vm.member_id
)
SELECT up.id::bigint AS id FROM up ORDER BY up.id;

-- name: IndexHolds :many
-- The withheld units of a repository with their tokens, read in a build's snapshot.
SELECT unit, token::text AS token FROM index_holds WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: IndexHold :many
-- The row of one unit, for the answer that refuses it; no row for a unit that is served.
SELECT reason FROM index_holds WHERE repo_id = sqlc.arg(repo_id)::bigint AND unit = sqlc.arg(unit)::text;

-- name: IndexHoldLift :exec
-- Lifts a hold in the transaction of the publication, when it is still the one the build read.
DELETE FROM index_holds
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND unit = sqlc.arg(unit)::text AND token = sqlc.arg(token)::text::uuid;

-- name: IndexHoldFailed :exec
-- Records why the build of a withheld unit failed; a unit that is not withheld has no row.
UPDATE index_holds SET reason = sqlc.arg(reason)::text WHERE repo_id = sqlc.arg(repo_id)::bigint AND unit = sqlc.arg(unit)::text;
