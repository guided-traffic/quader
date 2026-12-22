-- The statements of the apk index build (internal/formatdata/apk; formats/alpine.md R-APK-006 to R-APK-012): the architecture
-- directories of a repository with their sequences, the raise of a change, a build's snapshot and its record, the index state.

-- name: ApkRaiseDirs :many
-- Raises change_seq of the directories a change touched, creating a directory's row with its first package (R-APK-009); returns the
-- numbers after the raise. A raise keeps the first unpublished change's time.
INSERT INTO apk_index_dirs (repo_id, dir)
SELECT sqlc.arg(repo_id)::bigint, d FROM unnest(sqlc.arg(dirs)::text[]) AS d
ON CONFLICT (repo_id, dir) DO UPDATE
   SET change_seq = apk_index_dirs.change_seq + 1, dirty_since = COALESCE(apk_index_dirs.dirty_since, now())
RETURNING dir, change_seq, built_seq;

-- name: ApkRaiseAllDirs :execrows
-- A change of the repository's signing keys raises change_seq of every directory, so that the next build signs with the keys now in
-- force (R-APK-012, R-REPO-080): the format's hook of the key custody, also in a restore's replay.
UPDATE apk_index_dirs SET change_seq = change_seq + 1, dirty_since = COALESCE(dirty_since, now()) WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: ApkDatabaseNow :one
SELECT (extract(epoch FROM now()) * 1000000)::bigint;

-- name: ApkDueDirs :many
-- The directories a build reads: the ones with changes not yet built, or every directory of a full build.
SELECT dir, change_seq, built_seq, generation,
       COALESCE((extract(epoch FROM published_at) * 1000000)::bigint, 0)::bigint AS published_us,
       COALESCE((extract(epoch FROM dirty_since) * 1000000)::bigint, 0)::bigint AS dirty_us
  FROM apk_index_dirs
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND (sqlc.arg(every)::boolean OR change_seq > built_seq)
 ORDER BY dir;

-- name: ApkDirPackages :many
-- The live packages of the directories a build lists, from their rows: a build reads no package file (R-APK-009).
SELECT dir, name, version, package_arch, format, identity, size, installed_size, description, url, license, origin, maintainer,
       commit, build_time, provider_priority, depends, provides, install_if, replaces
  FROM apk_packages
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = ANY(sqlc.arg(dirs)::text[]) AND state = 'live'
 ORDER BY dir, name, version;

-- name: ApkApplyBuild :execrows
-- Records a published pair of indexes while built_seq is still below the change_seq the build read and the generation is the one it
-- started from: a slower build of an older snapshot changes nothing (R-REPO-081). A full build of rows that did not change (a reindex)
-- publishes again.
UPDATE apk_index_dirs
   SET built_seq = sqlc.arg(read_seq)::bigint, generation = generation + 1, published_at = to_timestamp(sqlc.arg(published_unix)::bigint),
       state = 'current', reason = NULL, signed_by = sqlc.arg(signed_by)::text[],
       dirty_since = CASE WHEN change_seq > sqlc.arg(read_seq)::bigint THEN now() ELSE NULL END
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND generation = sqlc.arg(prev_generation)::bigint
   AND (built_seq < sqlc.arg(read_seq)::bigint OR (sqlc.arg(rebuild)::boolean AND built_seq = sqlc.arg(read_seq)::bigint));

-- name: ApkDropDir :execrows
-- Drops the row of a directory without a live package, unless a change arrived after the build read it (R-APK-006).
DELETE FROM apk_index_dirs
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND change_seq <= sqlc.arg(read_seq)::bigint;

-- name: ApkFailDir :exec
-- A failed build keeps the directory's published pair and says why (R-REPO-081).
UPDATE apk_index_dirs SET state = 'failed', reason = left(sqlc.arg(reason)::text, 256)
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND built_seq < sqlc.arg(read_seq)::bigint;

-- name: ApkDirStates :many
-- The directories of a repository with their state: the index state of R-API-090, with the live packages each holds (Q-REPO-673).
SELECT dir, change_seq, built_seq, generation,
       COALESCE((extract(epoch FROM published_at) * 1000000)::bigint, 0)::bigint AS published_us, state,
       COALESCE(reason, '')::text AS reason, signed_by,
       (SELECT count(*) FROM apk_packages p
         WHERE p.repo_id = apk_index_dirs.repo_id AND p.dir = apk_index_dirs.dir AND p.state = 'live')::bigint AS packages
  FROM apk_index_dirs
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND (sqlc.narg(dir)::text IS NULL OR dir = sqlc.narg(dir)::text)
 ORDER BY dir;

-- name: ApkIndexRepository :many
-- The repository a build is for: its names and class; only an apk repository.
SELECT r.id, p.key AS project, r.key, r.class
  FROM repositories r JOIN project p ON p.id = r.project_id
 WHERE r.id = sqlc.arg(id)::bigint AND r.format = 'apk';

-- name: ApkIndexedRepositories :many
-- The local apk repositories, for the restore's full builds.
SELECT id FROM repositories WHERE format = 'apk' AND class = 'local' ORDER BY id;

-- name: ApkPendingDirs :many
-- The published directories with changes no build has published, for the fix-up of a restore, which withholds them (Q-ARCH-1535).
SELECT repo_id, dir FROM apk_index_dirs WHERE generation > 0 AND change_seq > built_seq ORDER BY repo_id, dir;
