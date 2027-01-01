-- The statements of the built index of a virtual RubyGems repository and of a remote with delivery rules (internal/formatdata/rubygems;
-- formats/rubygems.md R-GEMS-020): the build's row and its files, a failed build, the delay that keeps rubygems.virtual_index_interval
-- between two builds, the pause after a long one, the claims a build depends on, and a member's state a build is made from; the member each name of a build was taken
-- from, and the virtual repositories a change of a member reaches.

-- name: RubyGemsBuild :many
-- The build of a repository (R-GEMS-020): no row for a repository never built.
SELECT fingerprint, config, members, created_at, cursors::text AS cursors, built_at, failed_fingerprint, failure
FROM rubygems_builds
WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: RubyGemsBuildFiles :many
-- The files of a repository's build with their blobs.
SELECT file, blob_sha256, size
FROM rubygems_build_files
WHERE repo_id = sqlc.arg(repo_id)::bigint
ORDER BY file;

-- name: RubyGemsPutBuild :exec
-- Stores the row of a build: the state it was built from, the versions file's created_at (in seconds, as its header writes it), the
-- members' cursors, the time and how long the run took; a failure recorded before is cleared. Its files are written beside it (RubyGemsPutBuildFile) in the same transaction.
INSERT INTO rubygems_builds (repo_id, fingerprint, config, members, created_at, cursors, built_at, took_ms)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(fingerprint)::text, sqlc.arg(config)::text, sqlc.arg(members)::bigint[],
        to_timestamp(sqlc.arg(created_unix)::bigint), sqlc.arg(cursors)::jsonb, now(), sqlc.arg(took_ms)::bigint)
ON CONFLICT (repo_id) DO UPDATE
   SET fingerprint = EXCLUDED.fingerprint, config = EXCLUDED.config, members = EXCLUDED.members, created_at = EXCLUDED.created_at,
       cursors = EXCLUDED.cursors, built_at = EXCLUDED.built_at, took_ms = EXCLUDED.took_ms, failed_fingerprint = '', failure = '';

-- name: RubyGemsPutBuildFile :exec
-- Writes one file of a build.
INSERT INTO rubygems_build_files (repo_id, file, blob_sha256, size)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(file)::text, sqlc.arg(blob_sha256)::bytea, sqlc.arg(size)::bigint)
ON CONFLICT (repo_id, file) DO UPDATE SET blob_sha256 = EXCLUDED.blob_sha256, size = EXCLUDED.size;

-- name: RubyGemsFailBuild :exec
-- Records that the build of a state failed; the build stored before stays served.
INSERT INTO rubygems_builds (repo_id, failed_fingerprint, failure)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(fingerprint)::text, left(sqlc.arg(failure)::text, 1024))
ON CONFLICT (repo_id) DO UPDATE SET failed_fingerprint = EXCLUDED.failed_fingerprint, failure = EXCLUDED.failure;

-- name: RubyGemsBuildDelay :one
-- How long a build waits so that two builds of a repository are at least the interval apart (R-GEMS-020): zero for one never built.
SELECT COALESCE(GREATEST(0, (EXTRACT(EPOCH FROM (built_at - now())) * 1000000)::bigint + sqlc.arg(interval_us)::bigint), 0)::bigint
FROM (SELECT max(built_at) AS built_at FROM rubygems_builds WHERE repo_id = sqlc.arg(repo_id)::bigint) b;

-- name: RubyGemsBuildPause :one
-- How long a build that a changed gem asks for still waits (R-GEMS-020, Q-GEMS-38890): as long after the last build as that one took, at
-- most the interval; zero where that has passed and for a repository never built.
SELECT COALESCE(GREATEST(0, (EXTRACT(EPOCH FROM (built_at - now())) * 1000000)::bigint + LEAST(took_ms * 1000, sqlc.arg(interval_us)::bigint)), 0)::bigint
FROM (SELECT max(built_at) AS built_at, max(took_ms) AS took_ms FROM rubygems_builds WHERE repo_id = sqlc.arg(repo_id)::bigint) b;

-- name: RubyGemsClaimsFingerprint :one
-- A digest of the claim revisions that can change which member a virtual repository takes a name from (R-REPO-023, R-GEMS-019,
-- Q-GEMS-38880): those of the repositories given, which are the virtual repository, its nested ones and their members, and those of every
-- RubyGems repository with a global claim. A global claim is a manual one (a check of namespace_claims), so the index of the manual claims
-- answers and no automatic claim is read.
SELECT COALESCE(md5(string_agg(r.id::text || ':' || r.claims_version::text, ',' ORDER BY r.id)), '')::text
  FROM repositories r
 WHERE r.format = 'rubygems'
   AND (r.id = ANY(sqlc.arg(repos)::bigint[])
        OR EXISTS (SELECT 1 FROM namespace_claims c WHERE c.repo_id = r.id AND c.source = 'manual' AND c.scope = 'global'));

-- name: RubyGemsBuildNameMember :many
-- The member a name of a repository's build was taken from (R-GEMS-019), 0 for a name its versions still names and nobody serves any more
-- (Q-GEMS-66970): no row for a name the build does not list.
SELECT member_id FROM rubygems_build_names WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;

-- name: RubyGemsDropBuildNames :exec
-- Removes every name of a build, before a run that knows no build before it writes them all.
DELETE FROM rubygems_build_names WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: RubyGemsRemoveUnservedBuildNames :exec
-- Removes the names of a build that nobody serves any more, with a run that wrote versions without them (formats/rubygems.md Q-GEMS-66970).
DELETE FROM rubygems_build_names WHERE repo_id = sqlc.arg(repo_id)::bigint AND member_id = 0;

-- name: RubyGemsPutBuildNames :exec
-- Writes the members of names of a build, the n-th member that of the n-th name, 0 for a name nobody serves any more; each name is given once.
INSERT INTO rubygems_build_names (repo_id, name, member_id)
SELECT sqlc.arg(repo_id)::bigint, unnest(sqlc.arg(names)::text[]), unnest(sqlc.arg(members)::bigint[])
ON CONFLICT (repo_id, name) DO UPDATE SET member_id = EXCLUDED.member_id;

-- name: RubyGemsVirtualsOfMember :many
-- The virtual rubygems repositories that contain a repository, directly or through nested virtual repositories (R-REPO-018). The
-- recursion keeps each repository once (UNION), so it ends also on a cycle, which a save refuses.
WITH RECURSIVE up(id) AS (
    SELECT vm.virtual_id FROM virtual_members vm WHERE vm.member_id = sqlc.arg(member_id)::bigint
  UNION
    SELECT vm.virtual_id FROM virtual_members vm JOIN up ON up.id = vm.member_id
)
SELECT v.id AS virtual_id FROM up JOIN repositories v ON v.id = up.id WHERE v.format = 'rubygems' ORDER BY v.id;

-- name: RubyGemsVirtualRepositories :many
-- Every virtual rubygems repository, for a change of a global claim (R-REPO-023), which is in effect in each.
SELECT r.id FROM repositories r WHERE r.format = 'rubygems' AND r.class = 'virtual' ORDER BY r.id;
