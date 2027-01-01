-- Statements of the build of a virtual Debian repository's indexes (R-DEB-025, R-DEB-026, T-17 WP8). The suite rows and the
-- generations are written by deb_build.sql; the remote members' rows are deb_remote.sql.

-- name: DebVirtualSuiteRows :many
-- The suites a virtual repository has, with the state its last build left, the inputs it compared and the time of the check.
SELECT suite, change_seq, built_seq, generation, state,
       COALESCE((extract(epoch FROM release_date) * 1000000)::bigint, 0)::bigint AS release_us,
       COALESCE((extract(epoch FROM checked_at) * 1000000)::bigint, 0)::bigint AS checked_us,
       COALESCE(inputs, '{}'::jsonb)::jsonb AS inputs
  FROM deb_suites
 WHERE repo_id = sqlc.arg(repo_id)::bigint
 ORDER BY suite;

-- name: DebLocalMemberSuites :many
-- The published generation of each published suite of the local members: its number, its Release Date, the index files it names and whether a
-- restore's replay withholds them until the member's next build (Q-ARCH-1534).
SELECT s.repo_id, s.suite, s.generation,
       EXISTS (SELECT 1 FROM index_holds h WHERE h.repo_id = s.repo_id AND h.unit = s.suite)::boolean AS withheld,
       COALESCE((extract(epoch FROM s.release_date) * 1000000)::bigint, 0)::bigint AS release_us,
       COALESCE(g.files, '{}'::jsonb)::jsonb AS files
  FROM deb_suites s
  LEFT JOIN deb_generations g ON g.repo_id = s.repo_id AND g.suite = s.suite AND g.generation = s.generation
 WHERE s.repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND s.published_at IS NOT NULL
 ORDER BY s.repo_id, s.suite;

-- name: DebRecordCheck :exec
-- A build that found its inputs unchanged records them and the time, and nothing else (R-DEB-026).
UPDATE deb_suites SET inputs = sqlc.arg(inputs)::jsonb, checked_at = to_timestamp(sqlc.arg(checked_unix)::bigint)
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND suite = sqlc.arg(suite)::text;

-- name: DebVirtualsOfMember :many
-- The virtual Debian repositories that contain a repository, directly or through nested virtual repositories (R-REPO-018): each
-- merges its effective members, so a change of the repository is due in every one of them. The recursion keeps each repository once
-- (UNION), so it ends also on a cycle, which a save refuses.
WITH RECURSIVE up(id) AS (
    SELECT vm.virtual_id FROM virtual_members vm WHERE vm.member_id = sqlc.arg(member_id)::bigint
  UNION
    SELECT vm.virtual_id FROM virtual_members vm JOIN up ON up.id = vm.member_id
)
SELECT v.id AS virtual_id FROM up JOIN repositories v ON v.id = up.id WHERE v.format = 'deb' ORDER BY v.id;

-- name: DebVirtualRepositories :many
-- Every virtual Debian repository, for a change of a global claim (R-REPO-023), which is in effect in each.
SELECT r.id FROM repositories r WHERE r.format = 'deb' AND r.class = 'virtual' ORDER BY r.id;

-- name: DebVirtualLastBuild :one
-- The time of the last build or check of a virtual repository, in microseconds since the epoch; 0 when it has none, and while one of its
-- indexes is withheld after a restore's replay: its build is due at once (Q-ARCH-1534).
SELECT CASE WHEN EXISTS (SELECT 1 FROM index_holds h WHERE h.repo_id = sqlc.arg(repo_id)::bigint) THEN 0
            ELSE COALESCE(max(extract(epoch FROM GREATEST(published_at, checked_at)) * 1000000)::bigint, 0) END::bigint
  FROM deb_suites WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: DebVirtualsDue :many
-- The virtual Debian repositories whose last check is older than their merged-metadata period, or that have no suite row yet (Q-DEB-21).
SELECT r.id
  FROM repositories r
 WHERE r.format = 'deb' AND r.class = 'virtual'
   AND COALESCE((SELECT max(GREATEST(s.published_at, s.checked_at)) FROM deb_suites s WHERE s.repo_id = r.id), 'epoch'::timestamptz)
       < now() - make_interval(secs => COALESCE((r.config -> 'virtual' ->> 'mergedMetadataTtlSeconds')::int, 300)::double precision)
 ORDER BY r.id;

-- name: DebClaimsFingerprint :one
-- A digest of the claim revisions of the Debian repositories: a change of a claim changes what a virtual repository's members may serve (R-DEB-025).
SELECT COALESCE(md5(string_agg(id::text || ':' || claims_version::text, ',' ORDER BY id)), '')::text
  FROM repositories WHERE format = 'deb';

-- name: DebVirtualHeldLive :many
-- Which package files of a remote member a virtual repository's previous index listed and no member's index lists now the member still
-- holds (R-DEB-025, Q-REPO-494): a live file at the path with the SHA-256 the paragraph names. The answer is the ordinals (from 1) of
-- the files held.
SELECT h.ord::bigint AS ord
  FROM unnest(sqlc.arg(paths)::text[]) WITH ORDINALITY AS h(path, ord)
 WHERE EXISTS (SELECT 1 FROM items i
                WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.path = h.path AND i.trashed_at IS NULL AND i.kind = 'file'
                  AND i.blob_sha256 = (sqlc.arg(sha256s)::bytea[])[h.ord])
 ORDER BY h.ord;

-- name: DebRecordHeldCoordinates :execrows
-- The suite and component a virtual repository keeps listing files of a remote member in, recorded for the files as the index that listed
-- them first would have been (R-DEB-025, Q-DEB-105270): a file the member cached while only another suite listed it counts there too for
-- the check of names. The rows of items are held to the commit, in one order, so that no file goes meanwhile.
WITH held AS (
  SELECT i.id, i.repo_id FROM items i
   WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.trashed_at IS NULL AND i.kind = 'file' AND i.path = ANY(sqlc.arg(paths)::text[])
     AND EXISTS (SELECT 1 FROM unnest(sqlc.arg(paths)::text[]) WITH ORDINALITY AS h(path, ord)
                  WHERE h.path = i.path AND i.blob_sha256 = (sqlc.arg(sha256s)::bytea[])[h.ord])
     AND NOT EXISTS (SELECT 1 FROM deb_remote_coordinates c
                      WHERE c.item_id = i.id AND c.suite = sqlc.arg(suite)::text AND c.component = sqlc.arg(component)::text)
   ORDER BY i.id
     FOR KEY SHARE OF i
)
INSERT INTO deb_remote_coordinates (item_id, repo_id, suite, component)
SELECT id, repo_id, sqlc.arg(suite)::text, sqlc.arg(component)::text FROM held
ON CONFLICT DO NOTHING;

-- name: DebVirtualRecordedCandidates :many
-- The package files a remote member holds that an index of the suite and component listed when the member cached them (R-DEB-025,
-- Q-DEB-13): the live files with their described row, of the architectures given, after the cursor in item order. The rows are small;
-- the merge leaves out what a member lists now and reads the paragraphs of the rest (DebVirtualRecordedFiles).
SELECT c.item_id, b.package, b.version, b.architecture
  FROM deb_remote_coordinates c
  JOIN items i ON i.id = c.item_id AND i.trashed_at IS NULL AND i.kind = 'file'
  JOIN deb_binaries b ON b.item_id = c.item_id
 WHERE c.repo_id = sqlc.arg(repo_id)::bigint AND c.suite = sqlc.arg(suite)::text AND c.component = sqlc.arg(component)::text
   AND b.architecture = ANY(sqlc.arg(architectures)::text[]) AND c.item_id > sqlc.arg(after)::bigint
 ORDER BY c.item_id
 LIMIT sqlc.arg(row_limit)::int;

-- name: DebVirtualRecordedFiles :many
-- The paragraph of each file DebVirtualRecordedCandidates named that the merge keeps: the control paragraph of its row, its path, size
-- and the digests of its blob, in item order (R-DEB-025).
SELECT i.id AS item_id, i.path::text AS path, b.control, i.size::bigint AS size, encode(bl.md5, 'hex')::text AS md5,
       encode(bl.sha256, 'hex')::text AS sha256
  FROM items i
  JOIN deb_binaries b ON b.item_id = i.id
  JOIN blobs bl ON bl.sha256 = i.blob_sha256
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.id = ANY(sqlc.arg(item_ids)::bigint[]) AND i.trashed_at IS NULL AND i.kind = 'file'
 ORDER BY i.id;
-- name: DebVirtualCacheState :one
-- What a remote member's cache holds, as two numbers that change whenever a package file enters or leaves it: the count of its live files
-- and the highest id among them. The build of a virtual repository's cached-only index compares them (R-DEB-025, Q-DEB-148), so a file a
-- caller who may fill brought into the cache reaches that index at the next check, and one that left it leaves the index. An index the
-- member stored by hash is no package file: the build reads it after it took the state, so counting it would make the next check publish a
-- new generation with nothing changed.
SELECT count(*)::bigint AS files, COALESCE(max(i.id), 0)::bigint AS last_id
  FROM items i
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.trashed_at IS NULL AND i.kind = 'file' AND i.path NOT LIKE 'dists/%/by-hash/%';

-- name: DebPendingSuites :many
-- The published suites whose build a restore finds outstanding (Q-ARCH-1535): a local repository's with changes no build has published, and
-- a virtual repository's whose merge recorded a generation of a local member, direct or nested, that is not the member's any more. The
-- record names a member as the member list does: by its key, with its project in front when that is another one.
WITH RECURSIVE below(virtual_id, member_id) AS (
    SELECT vm.virtual_id, vm.member_id
      FROM virtual_members vm JOIN repositories v ON v.id = vm.virtual_id WHERE v.format = 'deb'
  UNION
    SELECT b.virtual_id, vm.member_id FROM below b JOIN virtual_members vm ON vm.virtual_id = b.member_id
)
SELECT s.repo_id, s.suite, (r.class = 'virtual')::boolean AS merge
  FROM deb_suites s JOIN repositories r ON r.id = s.repo_id
 WHERE s.published_at IS NOT NULL AND CASE WHEN r.class = 'virtual' THEN EXISTS (
         SELECT 1
           FROM jsonb_each(CASE jsonb_typeof(s.inputs -> 'members') WHEN 'object' THEN s.inputs -> 'members' ELSE '{}'::jsonb END) AS m(name, record)
          WHERE m.record ? 'generation' AND NOT EXISTS (
                SELECT 1
                  FROM below b
                  JOIN repositories l ON l.id = b.member_id AND l.class = 'local'
                  JOIN project p ON p.id = l.project_id
                  JOIN deb_suites ls ON ls.repo_id = l.id AND ls.suite = s.suite
                 WHERE b.virtual_id = s.repo_id AND ls.generation = (m.record ->> 'generation')::bigint AND ls.published_at IS NOT NULL
                   AND m.name = CASE WHEN l.project_id = r.project_id THEN l.key ELSE p.key || '/' || l.key END))
       ELSE s.change_seq > s.built_seq END
 ORDER BY s.repo_id, s.suite;
