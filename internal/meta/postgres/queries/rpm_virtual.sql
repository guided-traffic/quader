-- The statements of the virtual class of the rpm format (internal/formatdata/rpm; formats/rpm.md R-RPM-019 to R-RPM-021): the roots a
-- virtual repository serves, the record of what a build merged, the virtual repositories a change of a member reaches, the periodic
-- refresh and the claims; and the record of a root a remote's upstream does not serve (R-RPM-018, Q-RPM-70).

-- name: RpmPublishedRoots :many
-- The roots of local repositories that have a published generation: the roots a virtual repository serves of its local members.
SELECT repo_id, root FROM rpm_roots
 WHERE repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND generation > 0 AND retired_at IS NULL
 ORDER BY repo_id, root;

-- name: RpmEnsureRoots :exec
-- Creates the rows of a virtual repository's roots; a root taken out before and served again is no longer retired, and its raised
-- change_seq keeps the end of its retirement from dropping it.
INSERT INTO rpm_roots (repo_id, root)
SELECT sqlc.arg(repo_id)::bigint, unnest(sqlc.arg(roots)::text[])
ON CONFLICT (repo_id, root) DO UPDATE
   SET retired_at = NULL, change_seq = rpm_roots.change_seq + 1, dirty_since = COALESCE(rpm_roots.dirty_since, now())
 WHERE rpm_roots.retired_at IS NOT NULL;

-- name: RpmMarkRoot :one
-- Marks a virtual repository's root changed when its inputs changed: the build then publishes under the new change_seq (R-REPO-081).
UPDATE rpm_roots SET change_seq = change_seq + 1, dirty_since = COALESCE(dirty_since, now())
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text
RETURNING change_seq;

-- name: RpmRaiseVirtualRoots :exec
-- Raises change_seq of the roots the virtual repositories have: a restore's replay withholds their merged metadata with the member's, and
-- their next build merges them again whatever its inputs are (Q-ARCH-1534).
UPDATE rpm_roots SET change_seq = change_seq + 1, dirty_since = COALESCE(dirty_since, now())
 WHERE repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND root = ANY(sqlc.arg(roots)::text[]);

-- name: RpmRecordInputs :exec
-- Records what a virtual repository's build of a root merged, in the transaction of its publication or of its check.
UPDATE rpm_roots SET inputs = sqlc.arg(inputs)::text, checked_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text;

-- name: RpmRecordCheck :exec
-- Records that a build looked at a virtual repository's root whose refused inputs are still the same (Q-RPM-114530): its state stays.
UPDATE rpm_roots SET checked_at = now() WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text;

-- name: RpmVirtualsOfMember :many
-- The virtual rpm repositories that contain a repository, directly or through nested virtual repositories (R-REPO-018). The recursion
-- keeps each repository once (UNION), so it ends also on a cycle, which a save refuses.
WITH RECURSIVE up(id) AS (
    SELECT vm.virtual_id FROM virtual_members vm WHERE vm.member_id = sqlc.arg(member_id)::bigint
  UNION
    SELECT vm.virtual_id FROM virtual_members vm JOIN up ON up.id = vm.member_id
)
SELECT v.id AS virtual_id FROM up JOIN repositories v ON v.id = up.id WHERE v.format = 'rpm' ORDER BY v.id;

-- name: RpmVirtualRepositories :many
-- Every virtual rpm repository, for a change of a global claim (R-REPO-023), which is in effect in each.
SELECT r.id FROM repositories r WHERE r.format = 'rpm' AND r.class = 'virtual' ORDER BY r.id;

-- name: RpmVirtualsDue :many
-- The virtual rpm repositories whose last build or check of a root is older than rpm.virtual_index_interval, or that have no root yet:
-- the periodic task rpm-index-refresh enqueues their builds (R-RPM-021).
SELECT r.id
  FROM repositories r
 WHERE r.format = 'rpm' AND r.class = 'virtual'
   AND COALESCE((SELECT max(GREATEST(s.published_at, s.checked_at)) FROM rpm_roots s WHERE s.repo_id = r.id), 'epoch'::timestamptz)
       < now() - make_interval(secs => sqlc.arg(interval_seconds)::double precision)
 ORDER BY r.id;

-- name: RpmClaimsFingerprint :one
-- A digest of the claim revisions of the rpm repositories: a change of a claim changes what a virtual repository's members may serve.
SELECT COALESCE(md5(string_agg(id::text || ':' || claims_version::text, ',' ORDER BY id)), '')::text
  FROM repositories WHERE format = 'rpm';

-- name: RpmRemoteAbsent :exec
-- Records that a remote's upstream has no repomd.xml in a root (Q-RPM-70), as of the time it was asked and never later than now: the
-- shadowing lookup counts the root as serving nothing until the remote's period of a missing file has passed since, at least 60 s. Of two
-- records the one asked later stays. Nothing is recorded where the repository has left the address that was
-- asked: the statement before it shared the lock of the repository's settings (cluster.LockSettings), so a change of the address that has
-- not committed was waited for (R-RPM-018).
INSERT INTO rpm_remote_absent_roots (repo_id, root, checked_at, recheck_at)
SELECT r.id, sqlc.arg(root)::text, a.at,
       a.at + make_interval(secs => GREATEST(COALESCE((r.config -> 'remote' -> 'cache' ->> 'notFoundTtlSeconds')::int, 0), 60)::double precision)
  FROM repositories r
 CROSS JOIN (SELECT LEAST(timestamptz 'epoch' + sqlc.arg(asked_us)::bigint * interval '1 microsecond', now()) AS at) AS a
 WHERE r.id = sqlc.arg(repo_id)::bigint AND COALESCE(r.config -> 'remote' ->> 'url', '') = sqlc.arg(upstream)::text
   FOR KEY SHARE OF r
ON CONFLICT (repo_id, root) DO UPDATE SET checked_at = EXCLUDED.checked_at, recheck_at = EXCLUDED.recheck_at
 WHERE rpm_remote_absent_roots.checked_at <= EXCLUDED.checked_at;

-- name: RpmRemoteClearAbsent :exec
-- A root whose snapshot is stored is served by the upstream.
DELETE FROM rpm_remote_absent_roots WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text;

-- name: RpmRemoteDropAbsent :exec
-- Another upstream address: what the one before does not serve says nothing about it (R-RPM-018).
DELETE FROM rpm_remote_absent_roots WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: RpmMembersCacheState :many
-- What remote members cache of a root, as two numbers per member that change whenever a package file below the root enters or leaves its
-- cache: the count of its live package files and the sum of their ids. An endpoint that does not fill keys its cut of a virtual
-- repository's metadata on them (formats/rpm.md R-RPM-029, Q-RPM-96), so a file a filling caller brought into the cache, or one a cleanup
-- took out, gives a new cut at the next request. The sum and not the highest id, since a file restored from the trash keeps its id.
SELECT i.repo_id, count(*)::bigint AS files, COALESCE(sum(i.id), 0)::text AS id_sum
  FROM items i
 WHERE i.repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND i.trashed_at IS NULL AND i.kind = 'file'
   AND starts_with(i.path, sqlc.arg(prefix)::text) AND right(i.path, 4) = '.rpm'
 GROUP BY i.repo_id
 ORDER BY i.repo_id;

-- name: RpmMembersCached :many
-- The package files remote members cache below a root, each with its SHA-256: what the cut of a virtual repository's metadata on an
-- endpoint that does not fill lists of them (formats/rpm.md R-RPM-029, Q-RPM-96). One statement for every remote member of the root.
SELECT i.repo_id, i.path::text AS path, i.blob_sha256
  FROM items i
 WHERE i.repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND i.trashed_at IS NULL AND i.kind = 'file'
   AND starts_with(i.path, sqlc.arg(prefix)::text) AND right(i.path, 4) = '.rpm';

-- name: RpmMemberGenerations :many
-- What a virtual repository's merge of each root reads of its local members, direct and nested: a digest of the members that publish the
-- root and their generations. A build records it with its inputs, and a restore compares it (Q-RPM-204); virtual_id 0 is every virtual.
WITH RECURSIVE below(virtual_id, member_id) AS (
    SELECT vm.virtual_id, vm.member_id
      FROM virtual_members vm JOIN repositories v ON v.id = vm.virtual_id
     WHERE v.format = 'rpm' AND (sqlc.arg(virtual_id)::bigint = 0 OR vm.virtual_id = sqlc.arg(virtual_id)::bigint)
  UNION
    SELECT b.virtual_id, vm.member_id FROM below b JOIN virtual_members vm ON vm.virtual_id = b.member_id
)
SELECT b.virtual_id::bigint AS virtual_id, s.root,
       md5(string_agg(s.repo_id::text || ':' || s.generation::text, ',' ORDER BY s.repo_id))::text AS members
  FROM below b
  JOIN repositories l ON l.id = b.member_id AND l.class = 'local'
  JOIN rpm_roots s ON s.repo_id = l.id AND s.generation > 0 AND s.retired_at IS NULL
 GROUP BY b.virtual_id, s.root
 ORDER BY b.virtual_id, s.root;

-- name: RpmPendingRoots :many
-- The published roots a restore checks (Q-ARCH-1535): a local repository's with changes no build has published, and every virtual
-- repository's with the inputs its merge recorded, which the caller compares with RpmMemberGenerations.
SELECT s.repo_id, s.root, (r.class = 'virtual')::boolean AS merge, s.inputs
  FROM rpm_roots s JOIN repositories r ON r.id = s.repo_id
 WHERE s.generation > 0 AND (r.class = 'virtual' OR s.change_seq > s.built_seq)
 ORDER BY s.repo_id, s.root;
