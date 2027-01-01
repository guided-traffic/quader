-- Statements of the Debian index builder (R-DEB-010, R-DEB-012, R-DEB-014, T-17 WP4). The local class's rows are
-- queries/deb_local.sql, the signing keys queries/deb_keys.sql.

-- name: DebSuiteStates :many
-- Every suite of a repository with the fingerprints of the keys that signed its current generation, the components that generation lists
-- (the first segment of each of its index files, `main/binary-amd64/Packages.gz`; the cached-only index below `_cached/` names the same
-- ones, and no component starts with `_`; Q-DEB-152) and, for a virtual repository, the inputs its last build recorded (the Date of each
-- remote member's merged release, H-727). A suite a recalculation took away is none (DebRestSuite): it was published and is not any more, and
-- nothing is due for it.
SELECT s.suite, s.change_seq, s.built_seq, s.generation, COALESCE((extract(epoch FROM s.release_date) * 1000000)::bigint, 0)::bigint AS release_us,
       COALESCE((extract(epoch FROM s.published_at) * 1000000)::bigint, 0)::bigint AS published_us, s.state, COALESCE(s.reason, '')::text AS reason,
       COALESCE(g.signed_by, '{}'::text[])::text[] AS signed_by, s.inputs,
       COALESCE((SELECT array_agg(DISTINCT split_part(f.path, '/', 1) ORDER BY split_part(f.path, '/', 1))
                   FROM jsonb_object_keys(g.files) AS f(path) WHERE f.path ~ '^[a-z0-9][^/]*/'), '{}'::text[])::text[] AS components
  FROM deb_suites s
  LEFT JOIN deb_generations g ON g.repo_id = s.repo_id AND g.suite = s.suite AND g.generation = s.generation
 WHERE s.repo_id = sqlc.arg(repo_id)::bigint AND (s.published_at IS NOT NULL OR s.change_seq > s.built_seq)
 ORDER BY s.suite;

-- name: DebSuiteState :many
SELECT s.suite, s.change_seq, s.built_seq, s.generation, COALESCE((extract(epoch FROM s.release_date) * 1000000)::bigint, 0)::bigint AS release_us,
       COALESCE((extract(epoch FROM s.published_at) * 1000000)::bigint, 0)::bigint AS published_us, s.state, COALESCE(s.reason, '')::text AS reason,
       COALESCE(g.signed_by, '{}'::text[])::text[] AS signed_by
  FROM deb_suites s
  LEFT JOIN deb_generations g ON g.repo_id = s.repo_id AND g.suite = s.suite AND g.generation = s.generation
 WHERE s.repo_id = sqlc.arg(repo_id)::bigint AND s.suite = sqlc.arg(suite)::text
   AND (s.published_at IS NOT NULL OR s.change_seq > s.built_seq);

-- name: DebDueSuites :many
-- The suites a build is for: the ones with changes not yet built, or every suite of a full build. The build reads each in a snapshot of its own.
SELECT suite FROM deb_suites
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND (sqlc.arg(every)::boolean OR change_seq > built_seq)
 ORDER BY suite;

-- name: DebBuildSuite :many
-- One suite in its build's snapshot, no row once another build published its changes.
SELECT change_seq, built_seq, generation, COALESCE((extract(epoch FROM release_date) * 1000000)::bigint, 0)::bigint AS release_us,
       COALESCE((extract(epoch FROM dirty_since) * 1000000)::bigint, 0)::bigint AS dirty_us
  FROM deb_suites
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND suite = sqlc.arg(suite)::text AND (sqlc.arg(every)::boolean OR change_seq > built_seq);

-- name: DebBuildKeys :many
-- The files listed in a suite, one row per coordinate: only live items, without their control data, which DebBuildEntries reads a batch at a
-- time (R-DEB-010, Q-DEB-53720). The build sorts them: dpkg's order of versions is not the database's.
SELECT b.item_id, c.component, b.architecture, b.package, b.version, i.path AS filename, b.index_bytes
  FROM deb_coordinates c
  JOIN deb_binaries b ON b.item_id = c.item_id
  JOIN items i ON i.id = b.item_id AND i.trashed_at IS NULL
 WHERE c.repo_id = sqlc.arg(repo_id)::bigint AND c.suite = sqlc.arg(suite)::text;

-- name: DebBuildEntries :many
-- The paragraphs of one batch of files and the digests of their blobs: only the items that are live now. A build reads no package file
-- (R-DEB-010).
SELECT b.item_id, b.architecture, b.package, b.version, b.control, i.path AS filename, i.size::bigint AS size,
       encode(bl.md5, 'hex')::text AS md5, encode(bl.sha256, 'hex')::text AS sha256
  FROM deb_binaries b
  JOIN items i ON i.id = b.item_id AND i.trashed_at IS NULL
  JOIN blobs bl ON bl.sha256 = i.blob_sha256
 WHERE b.repo_id = sqlc.arg(repo_id)::bigint AND b.item_id = ANY(sqlc.arg(items)::bigint[]);

-- name: DebGenerationsOf :many
SELECT suite, generation, COALESCE((extract(epoch FROM superseded_at) * 1000000)::bigint, 0)::bigint AS superseded_us, files
  FROM deb_generations
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND suite = ANY(sqlc.arg(suites)::text[])
 ORDER BY suite, generation;

-- name: DebDatabaseNow :one
SELECT (extract(epoch FROM now()) * 1000000)::bigint;

-- name: DebApplyGeneration :execrows
-- Sets the suite's published generation while its built_seq is still below the change_seq the build read and the generation is the one the
-- build started from: a slower build of an older snapshot changes nothing (R-DEB-010). A full build of rows that did not change (a reindex)
-- reads the number the suite has built already and publishes again.
UPDATE deb_suites
   SET built_seq = sqlc.arg(read_seq)::bigint, generation = sqlc.arg(generation)::bigint, release_date = to_timestamp(sqlc.arg(release_unix)::bigint),
       published_at = now(), state = 'current', reason = NULL,
       dirty_since = CASE WHEN change_seq > sqlc.arg(read_seq)::bigint THEN now() ELSE NULL END,
       inputs = COALESCE(sqlc.narg(inputs)::jsonb, inputs),
       checked_at = CASE WHEN sqlc.narg(inputs)::jsonb IS NULL THEN checked_at ELSE now() END
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND suite = sqlc.arg(suite)::text AND generation = sqlc.arg(prev_generation)::bigint
   AND (built_seq < sqlc.arg(read_seq)::bigint OR (sqlc.arg(every_suite)::boolean AND built_seq = sqlc.arg(read_seq)::bigint));

-- name: DebInsertGeneration :exec
INSERT INTO deb_generations (repo_id, suite, generation, built_seq, files, signed_by)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(suite)::text, sqlc.arg(generation)::bigint, sqlc.arg(built_seq)::bigint,
        sqlc.arg(files)::jsonb, sqlc.arg(signed_by)::text[]);

-- name: DebSupersedeGenerations :exec
UPDATE deb_generations SET superseded_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND suite = sqlc.arg(suite)::text AND superseded_at IS NULL AND generation <> sqlc.arg(generation)::bigint;

-- name: DebDeleteGenerations :exec
DELETE FROM deb_generations
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND suite = sqlc.arg(suite)::text AND generation = ANY(sqlc.arg(generations)::bigint[]);

-- name: DebFailSuite :exec
-- A failed build keeps the suite's generation and says why (R-DEB-010).
UPDATE deb_suites SET state = 'failed', reason = left(sqlc.arg(reason)::text, 256)
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND suite = sqlc.arg(suite)::text AND built_seq < sqlc.arg(read_seq)::bigint;

-- name: DebDropSuite :execrows
-- A full build drops a suite that has no files (R-DEB-014); its generations go with it. One that a file in the trash can names stays
-- (DebRestSuite).
DELETE FROM deb_suites s
 WHERE s.repo_id = sqlc.arg(repo_id)::bigint AND s.suite = sqlc.arg(suite)::text AND s.change_seq <= sqlc.arg(read_seq)::bigint
   AND NOT EXISTS (SELECT 1 FROM deb_coordinates c WHERE c.repo_id = s.repo_id AND c.suite = s.suite);

-- name: DebRestSuite :exec
-- A full build takes away a suite whose files all lie in the trash can (R-DEB-014): its generations go, it is published no more and
-- nothing is due for it. The row stays with the files' coordinates, so that a restored file raises it and is listed where it was; it keeps
-- the number and the date of its last generation, which the next one follows.
WITH rested AS (
  UPDATE deb_suites SET built_seq = change_seq, published_at = NULL, state = 'pending', reason = NULL, dirty_since = NULL
   WHERE repo_id = sqlc.arg(repo_id)::bigint AND suite = sqlc.arg(suite)::text AND change_seq <= sqlc.arg(read_seq)::bigint
  RETURNING repo_id, suite
)
DELETE FROM deb_generations g USING rested r WHERE g.repo_id = r.repo_id AND g.suite = r.suite;

-- name: DebRepositoryOf :many
-- The repository a build is for: key, class, format and the stored document.
SELECT r.id, p.key AS project, r.key, r.class, r.format, r.config
  FROM repositories r JOIN project p ON p.id = r.project_id
 WHERE r.id = sqlc.arg(id)::bigint;

-- name: DebIndexedRepositories :many
-- The local and virtual Debian repositories, for the restore's full builds (R-DEB-032).
SELECT id FROM repositories WHERE format = 'deb' AND class IN ('local', 'virtual') ORDER BY id;

-- name: DebRetentionDue :many
-- The local repositories with a superseded generation older than the keep time beyond the three newest: the task enqueues a build for them
-- (Q-DEB-33); the build itself decides what to remove.
SELECT DISTINCT g.repo_id
  FROM deb_generations g
  JOIN repositories r ON r.id = g.repo_id AND r.class = 'local'
 WHERE g.superseded_at IS NOT NULL AND g.superseded_at < now() - make_interval(secs => sqlc.arg(keep_seconds)::double precision)
   AND (SELECT count(*) FROM deb_generations n
         WHERE n.repo_id = g.repo_id AND n.suite = g.suite AND n.generation > g.generation AND n.superseded_at IS NOT NULL) >= 3;

-- name: DebChangedRepositories :many
-- The local repositories with a suite that has changes no build has published yet: the task's safety net (R-DEB-010).
SELECT DISTINCT s.repo_id FROM deb_suites s JOIN repositories r ON r.id = s.repo_id AND r.class = 'local'
 WHERE s.change_seq > s.built_seq AND s.state <> 'failed';

-- name: DebRaiseChangeSeq :execrows
-- A change of the repository's signing keys raises change_seq of every suite, so that the next build re-signs (R-DEB-017,
-- R-REPO-080): the format's hook of the key custody, also in a restore's replay. A suite a recalculation took away has nothing to sign
-- (DebRestSuite).
UPDATE deb_suites SET change_seq = change_seq + 1, dirty_since = COALESCE(dirty_since, now())
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND (published_at IS NOT NULL OR change_seq > built_seq);
