-- The statements of the Debian format's remote class (R-DEB-019 to R-DEB-023, Q-DEB-35, Q-DEB-36, Q-DEB-41, Q-DEB-42): the stored
-- release documents with the verdict of their verification, the files they list, the parsed indexes and their entries, which are cache
-- rows a restore without remote caches deletes (R-BAK-008), and the rollback floors, which it keeps (Q-DEB-37510). Nullable times are read as a time and a flag, because the data
-- port may not import the driver's types (R-ARCH-002).

-- name: DebRemoteReleases :many
-- The stored documents of a release directory, each with whether its cache entry is stored: the cache cleanup removes the entry and
-- keeps the record (storage.md R-STOR-045, Q-STOR-788).
SELECT document, COALESCE(sha256, ''::bytea)::bytea AS sha256,
       (release_date IS NOT NULL)::boolean AS has_date, to_char(COALESCE(release_date, 'epoch'::timestamptz) AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')::text AS release_date,
       COALESCE(by_hash, false)::boolean AS by_hash, COALESCE(verified_by, '')::text AS verified_by,
       to_char(stored_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')::text AS stored_at, COALESCE(upstream, '')::text AS upstream,
       EXISTS (SELECT 1 FROM remote_cache_entries e
                WHERE e.repo_id = r.repo_id AND e.kind = 'metadata'
                  AND e.path = CASE WHEN r.dir = '' THEN r.document ELSE r.dir || '/' || r.document END)::boolean AS doc_stored
  FROM deb_remote_releases r
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.dir = sqlc.arg(dir)::text
 ORDER BY r.document;

-- name: DebRemoteReleasesOfDirs :many
-- The stored documents of several directories (the candidates of a path, the suites of a scope), 'absent' records included, each with
-- whether its cache entry is stored, as DebRemoteReleases says it. An 'absent' record whose 404s were asked before an invalidation of the
-- remote's missing files, such as that of another credential or header, is left out, as a negative entry of the time is: with the same 5 s
-- between a replica's clock and the database's (invalidation.NegativeAllowance, R-REPO-028, R-REPO-045).
SELECT dir, document, COALESCE(sha256, ''::bytea)::bytea AS sha256,
       (release_date IS NOT NULL)::boolean AS has_date, to_char(COALESCE(release_date, 'epoch'::timestamptz) AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')::text AS release_date,
       COALESCE(by_hash, false)::boolean AS by_hash, COALESCE(verified_by, '')::text AS verified_by,
       to_char(stored_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')::text AS stored_at, COALESCE(upstream, '')::text AS upstream,
       EXISTS (SELECT 1 FROM remote_cache_entries e
                WHERE e.repo_id = r.repo_id AND e.kind = 'metadata'
                  AND e.path = CASE WHEN r.dir = '' THEN r.document ELSE r.dir || '/' || r.document END)::boolean AS doc_stored
  FROM deb_remote_releases r
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.dir = ANY(sqlc.arg(dirs)::text[])
   AND NOT (r.document = 'absent' AND EXISTS (
         SELECT 1 FROM remote_cache_invalidations i
          WHERE i.repo_id = r.repo_id AND i.scope IN ('negative', 'all') AND i.created_at > r.stored_at - interval '5 seconds'
            AND (i.prefix = '' OR starts_with(r.dir COLLATE "C" || '/InRelease/', i.prefix || '/')
                 OR starts_with(r.dir COLLATE "C" || '/Release/', i.prefix || '/'))))
 ORDER BY r.dir, r.document;

-- name: DebRemoteStoredReleases :many
-- The release directories of which a remote holds a release document now, each with the document that names its index files (the
-- InRelease before the Release), its Date and when it was stored (R-DEB-014). A record whose document the cache cleanup removed, and an
-- 'absent' one, is none.
SELECT DISTINCT ON (r.dir) r.dir, r.document,
       (r.release_date IS NOT NULL)::boolean AS has_date, to_char(COALESCE(r.release_date, 'epoch'::timestamptz) AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')::text AS release_date,
       to_char(r.stored_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')::text AS stored_at
  FROM deb_remote_releases r
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.document <> 'absent'
   AND EXISTS (SELECT 1 FROM remote_cache_entries e
                WHERE e.repo_id = r.repo_id AND e.kind = 'metadata'
                  AND e.path = CASE WHEN r.dir = '' THEN r.document ELSE r.dir || '/' || r.document END)
 ORDER BY r.dir, r.document
 LIMIT sqlc.arg(lim)::int;

-- name: DebRemoteUpstreamShared :one
-- The address, deb.upstreamKeys, deb.acceptExpiredKeys and deb.acceptExpiredReleases of a remote repository under a share lock of its row
-- (R-DEB-019, R-DEB-020, Q-DEB-133, Q-DEB-45090): a fill or a re-verification that is about to record a release waits for a change of them that is not committed
-- yet and reads what it committed; a change that starts later waits for the record and clears what it recorded.
SELECT COALESCE(config -> 'remote' ->> 'url', '')::text AS url, COALESCE(config -> 'deb' ->> 'upstreamKeys', '')::text AS upstream_keys,
       COALESCE((config -> 'deb' ->> 'acceptExpiredKeys')::boolean, false)::boolean AS accept_expired,
       COALESCE((config -> 'deb' ->> 'acceptExpiredReleases')::boolean, false)::boolean AS accept_expired_releases
  FROM repositories
 WHERE id = sqlc.arg(repo_id)::bigint
   FOR SHARE;

-- name: DebRemoteFloor :one
-- The newest Date of any release of the address verified for the directory (Q-DEB-42), the epoch when none was: a floor of another address
-- says nothing about this one (Q-DEB-45090).
SELECT to_char(COALESCE(max(floor_date), 'epoch'::timestamptz) AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')::text AS floor_date, (max(floor_date) IS NOT NULL)::boolean AS has_floor
  FROM deb_remote_floors
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND upstream = sqlc.arg(upstream)::text;

-- name: DebRemoteRaiseFloor :exec
-- A release of the address was verified for the directory: its floor is that release's Date unless it is newer already. The floor of an
-- address only rises; the first release of another address writes it anew (Q-DEB-45090).
INSERT INTO deb_remote_floors (repo_id, dir, upstream, floor_date)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(dir)::text, sqlc.arg(upstream)::text, sqlc.arg(release_date)::text::timestamptz)
ON CONFLICT (repo_id, dir) DO UPDATE SET upstream = EXCLUDED.upstream, floor_date = EXCLUDED.floor_date
 WHERE deb_remote_floors.upstream <> EXCLUDED.upstream OR deb_remote_floors.floor_date < EXCLUDED.floor_date;

-- name: DebRemoteUpsertRelease :exec
INSERT INTO deb_remote_releases (repo_id, dir, document, sha256, release_date, by_hash, verified_by, upstream, stored_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(dir)::text, sqlc.arg(document)::text, sqlc.arg(sha256)::bytea, sqlc.arg(release_date)::text::timestamptz,
        sqlc.arg(by_hash)::boolean, NULLIF(sqlc.arg(verified_by)::text, ''), NULLIF(sqlc.arg(upstream)::text, ''), now())
ON CONFLICT (repo_id, dir, document) DO UPDATE
   SET sha256 = EXCLUDED.sha256, release_date = EXCLUDED.release_date, by_hash = EXCLUDED.by_hash,
       verified_by = EXCLUDED.verified_by, upstream = EXCLUDED.upstream, stored_at = now();

-- name: DebRemoteUpsertAbsent :exec
-- The upstream at the address has no such suite (Q-DEB-41), as of the time it was asked and never later than now. Of two records of one
-- address the one asked later stays.
INSERT INTO deb_remote_releases (repo_id, dir, document, upstream, stored_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(dir)::text, 'absent', NULLIF(sqlc.arg(upstream)::text, ''),
        LEAST(sqlc.arg(asked_at)::text::timestamptz, now()))
ON CONFLICT (repo_id, dir, document) DO UPDATE SET upstream = EXCLUDED.upstream, stored_at = EXCLUDED.stored_at
 WHERE deb_remote_releases.upstream IS DISTINCT FROM EXCLUDED.upstream OR deb_remote_releases.stored_at < EXCLUDED.stored_at;

-- name: DebRemoteDeleteOtherReleases :exec
-- A release of the address the repository has now is recorded for the directory: the records of the documents of another address go, so
-- that one address's documents name the directory's indexes (Q-DEB-41, Q-DEB-45090).
DELETE FROM deb_remote_releases
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text
   AND upstream IS DISTINCT FROM NULLIF(sqlc.arg(upstream)::text, '');

-- name: DebRemoteDeleteAbsent :exec
DELETE FROM deb_remote_releases WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND document = 'absent';

-- name: DebRemoteClearVerifiedBy :many
-- A change of the keys removed fingerprints: the releases they verified are unverified until a key of the new set verifies them
-- (R-DEB-020, Q-DEB-42). The floor stays.
UPDATE deb_remote_releases SET verified_by = NULL
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND verified_by = ANY(sqlc.arg(fingerprints)::text[])
RETURNING dir, document;

-- name: DebRemoteVerified :many
-- The stored documents a key verifies now, for the pass over their dates once deb.acceptExpiredReleases is off (Q-DEB-91000).
SELECT dir, document, sha256
  FROM deb_remote_releases
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND document <> 'absent' AND verified_by IS NOT NULL
 ORDER BY dir, document;

-- name: DebRemoteUnverify :exec
-- Takes the mark from one stored document whose Valid-Until has passed or cannot be read, while the record is still that of the same bytes
-- (Q-DEB-91000). The caller holds the repository's row shared and read deb.acceptExpiredReleases off. The floor stays.
UPDATE deb_remote_releases SET verified_by = NULL
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND document = sqlc.arg(document)::text
   AND sha256 = sqlc.arg(sha256)::bytea;

-- name: DebRemoteUnverified :many
-- The stored documents that no key verifies now, for the re-verification of a remote that has keys.
SELECT dir, document
  FROM deb_remote_releases
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND document <> 'absent' AND verified_by IS NULL
 ORDER BY dir, document;

-- name: DebRemoteVerify :execrows
UPDATE deb_remote_releases SET verified_by = sqlc.arg(verified_by)::text
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND document = sqlc.arg(document)::text;

-- name: DebRemoteSupersedeFiles :exec
-- The files of the release that is replaced stay for deb.by_hash_keep (R-DEB-021).
UPDATE deb_remote_files SET current = false, superseded_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND current;

-- name: DebRemoteInsertFiles :exec
INSERT INTO deb_remote_files (repo_id, dir, path, sha256, size, current, superseded_at)
SELECT sqlc.arg(repo_id)::bigint, sqlc.arg(dir)::text, f.p, f.s, f.z, true, NULL
  FROM (SELECT unnest(sqlc.arg(paths)::text[]) AS p, unnest(sqlc.arg(sha256s)::bytea[]) AS s, unnest(sqlc.arg(sizes)::bigint[]) AS z) AS f
ON CONFLICT (repo_id, dir, path, sha256) DO UPDATE SET current = true, superseded_at = NULL, size = EXCLUDED.size;

-- name: DebRemoteFileOf :one
-- The SHA-256 and size the current release of the directory lists for a path; no row when it lists none.
SELECT sha256, size FROM deb_remote_files
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND path = sqlc.arg(path)::text AND current;

-- name: DebRemoteFilesOfDir :many
SELECT path, sha256, size FROM deb_remote_files
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND current
 ORDER BY path;

-- name: DebRemoteHasFiles :one
SELECT EXISTS (SELECT 1 FROM deb_remote_files WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND current)::boolean;

-- name: DebRemoteIndexRows :many
-- The parsed indexes of a directory: those with a live generation (Q-DEB-175).
SELECT path, sha256, entries, skipped FROM deb_remote_indexes
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND generation > 0
 ORDER BY path;

-- name: DebRemoteIndexesOfDirs :many
-- The parsed indexes of several directories, each with the file its rows are of and the time they count for (DebRemoteReadAt).
SELECT dir, path, sha256, (extract(epoch FROM parsed_at) * 1000000)::bigint AS parsed_us FROM deb_remote_indexes
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = ANY(sqlc.arg(dirs)::text[]) AND generation > 0;

-- name: DebRemoteReadAt :one
-- The time the rows of a parse that starts now count for (deb_remote_indexes.parsed_at), in microseconds: the database's clock before the
-- parse reads the release and the list, or, where it is earlier, when the upstream confirmed the release that names the list, so that an
-- invalidation of that release covers the rows too (R-REPO-048).
SELECT (extract(epoch FROM LEAST(clock_timestamp(), (
         SELECT e.validated_at FROM remote_cache_entries e
          WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.kind = 'metadata' AND e.variant = '' AND e.path = ANY (sqlc.arg(documents)::text[])
          ORDER BY e.path COLLATE "C"
          LIMIT 1))) * 1000000)::bigint AS read_us;

-- name: DebRemoteIndexSha :one
-- The digest of the file the live generation of an index path was parsed from; no row while none is live.
SELECT sha256 FROM deb_remote_indexes
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND path = sqlc.arg(path)::text AND generation > 0;

-- name: DebRemoteClaimIndex :one
-- A parse numbers its new generation of an index path (R-DEB-023, Q-DEB-175): the index row is written when the path has none (no live
-- generation yet) and locked, and its last_generation is raised; the answer is the new number and the live generation with its digest.
INSERT INTO deb_remote_indexes (repo_id, dir, path, sha256, entries, skipped, generation, last_generation)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(dir)::text, sqlc.arg(path)::text, NULL, 0, 0, 0, 1)
ON CONFLICT (repo_id, dir, path) DO UPDATE SET last_generation = deb_remote_indexes.last_generation + 1
RETURNING last_generation::bigint AS next, generation::bigint AS live, COALESCE(sha256, ''::bytea)::bytea AS live_sha256;

-- name: DebRemotePendingGeneration :many
-- The generation a parse of the index path is writing or left behind, if any, with its writer and cursor, and whether its last batch
-- committed within the seconds given (Q-DEB-176): a parse that wrote nothing for longer has stopped.
SELECT generation, sha256, file, paragraphs, writer, (updated_at > now() - make_interval(secs => sqlc.arg(alive_seconds)::double precision))::boolean AS alive
  FROM deb_remote_index_generations
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND path = sqlc.arg(path)::text AND state = 'pending';

-- name: DebRemoteRetirePending :execrows
-- The pending generation of an index path is retired: a newer parse supersedes it, or its own parse failed. Its rows stay invisible
-- and are deleted in batches (DebRemoteDeleteGenerationEntries). generation 0 retires whichever generation is pending; a parse that
-- failed retires its own, and only while it is the writer.
UPDATE deb_remote_index_generations SET state = 'retired', updated_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND path = sqlc.arg(path)::text AND state = 'pending'
   AND (sqlc.arg(generation)::bigint = 0 OR (generation = sqlc.arg(generation)::bigint AND writer = sqlc.arg(writer)::text));

-- name: DebRemoteTakeGeneration :one
-- A parse continues the pending generation of an index path (Q-DEB-179): it is the writer from here on, and the run that wrote it before
-- finds no row for its next batch. The cursor is read under the row's lock, after a batch of that run that commits now.
UPDATE deb_remote_index_generations SET writer = sqlc.arg(writer)::text, updated_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND path = sqlc.arg(path)::text
   AND generation = sqlc.arg(generation)::bigint AND state = 'pending'
RETURNING paragraphs;

-- name: DebRemoteReleaseGeneration :execrows
-- A parse that was cut lets its pending generation go: the next parse of the same file takes it over at once (Q-DEB-179).
UPDATE deb_remote_index_generations SET writer = '', updated_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND path = sqlc.arg(path)::text
   AND generation = sqlc.arg(generation)::bigint AND writer = sqlc.arg(writer)::text AND state = 'pending';

-- name: DebRemoteStartGeneration :exec
INSERT INTO deb_remote_index_generations (repo_id, dir, path, generation, state, sha256, file, writer)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(dir)::text, sqlc.arg(path)::text, sqlc.arg(generation)::bigint, 'pending',
        sqlc.arg(sha256)::bytea, sqlc.arg(file)::text, sqlc.arg(writer)::text);

-- name: DebRemoteGenerationProgress :execrows
-- A batch of a pending generation commits with its progress: the paragraphs its batches cover, the rows and the skipped paragraphs,
-- and the long descriptions' bytes kept. No row: the generation was retired, a newer parse supersedes it (Q-DEB-176), or another run took
-- it over (Q-DEB-179).
UPDATE deb_remote_index_generations
   SET paragraphs = sqlc.arg(paragraphs)::bigint, entries = sqlc.arg(entries)::integer, skipped = sqlc.arg(skipped)::integer,
       description_bytes = sqlc.arg(description_bytes)::bigint, updated_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND path = sqlc.arg(path)::text
   AND generation = sqlc.arg(generation)::bigint AND writer = sqlc.arg(writer)::text AND state = 'pending';

-- name: DebRemoteSwapGeneration :execrows
-- The swap (Q-DEB-175): the pending generation becomes the live one of its index path, the one it replaces is retired for the deletion of
-- its rows, and the pending row goes. parsed_at is the time the rows count for (DebRemoteReadAt), not the time of the swap. No row: the
-- generation was retired or taken over meanwhile, and nothing changes.
WITH pending AS (
  DELETE FROM deb_remote_index_generations
   WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND path = sqlc.arg(path)::text
     AND generation = sqlc.arg(generation)::bigint AND writer = sqlc.arg(writer)::text AND state = 'pending'
  RETURNING repo_id, dir, path, generation, sha256
), old AS (
  INSERT INTO deb_remote_index_generations (repo_id, dir, path, generation, state, sha256, file)
  SELECT i.repo_id, i.dir, i.path, i.generation, 'retired', i.sha256, ''
    FROM deb_remote_indexes i JOIN pending p ON p.repo_id = i.repo_id AND p.dir = i.dir AND p.path = i.path
   WHERE i.generation > 0
)
UPDATE deb_remote_indexes i
   SET generation = p.generation, sha256 = p.sha256, entries = sqlc.arg(entries)::integer, skipped = sqlc.arg(skipped)::integer,
       parsed_at = to_timestamp(sqlc.arg(read_us)::bigint / 1000000.0)
  FROM pending p
 WHERE i.repo_id = p.repo_id AND i.dir = p.dir AND i.path = p.path;

-- name: DebRemoteRetiredGenerations :many
-- The retired generations of a remote, of one index path when path is not empty, oldest first: what the deletion of their rows works
-- through. With stale_seconds above 0 a pending generation nobody continues is retired first (Q-DEB-176, Q-DEB-180): its last batch is
-- older than stale_seconds and the directory's release does not list its file any more, or it is older than keep_seconds.
WITH stale AS (
  UPDATE deb_remote_index_generations g SET state = 'retired', updated_at = now()
   WHERE g.repo_id = sqlc.arg(repo_id)::bigint AND g.state = 'pending' AND sqlc.arg(stale_seconds)::double precision > 0
     AND g.updated_at < now() - make_interval(secs => sqlc.arg(stale_seconds)::double precision)
     AND (g.updated_at < now() - make_interval(secs => sqlc.arg(keep_seconds)::double precision)
          OR NOT EXISTS (SELECT 1 FROM deb_remote_files f
                          WHERE f.repo_id = g.repo_id AND f.dir = g.dir AND f.path = g.file AND f.sha256 = g.sha256 AND f.current))
     AND (sqlc.arg(path)::text = '' OR (g.dir = sqlc.arg(dir)::text AND g.path = sqlc.arg(path)::text))
  RETURNING g.dir, g.path, g.generation
)
SELECT dir, path, generation FROM deb_remote_index_generations
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND state = 'retired'
   AND (sqlc.arg(path)::text = '' OR (dir = sqlc.arg(dir)::text AND path = sqlc.arg(path)::text))
UNION
SELECT dir, path, generation FROM stale
 ORDER BY 3, 1, 2;

-- name: DebRemoteDeleteGenerationEntries :execrows
-- At most batch rows of one generation of an index path, in a transaction of their own.
DELETE FROM deb_remote_entries
 WHERE ctid = ANY (ARRAY(SELECT e.ctid FROM deb_remote_entries e
                          WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.dir = sqlc.arg(dir)::text
                            AND e.index_path = sqlc.arg(path)::text AND e.generation = sqlc.arg(generation)::bigint
                          LIMIT sqlc.arg(batch)::integer));

-- name: DebRemoteDeleteGenerationDescriptions :execrows
DELETE FROM deb_remote_descriptions
 WHERE ctid = ANY (ARRAY(SELECT d.ctid FROM deb_remote_descriptions d
                          WHERE d.repo_id = sqlc.arg(repo_id)::bigint AND d.dir = sqlc.arg(dir)::text
                            AND d.index_path = sqlc.arg(path)::text AND d.generation = sqlc.arg(generation)::bigint
                          LIMIT sqlc.arg(batch)::integer));

-- name: DebRemoteForgetGeneration :exec
-- A retired generation whose rows are deleted goes.
DELETE FROM deb_remote_index_generations
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND path = sqlc.arg(path)::text
   AND generation = sqlc.arg(generation)::bigint AND state = 'retired';

-- name: DebRemoteGenerationsDue :many
-- Remote repositories with a retired generation whose rows are left (the parse that retired it did not delete them) or a pending one
-- nobody continues (as DebRemoteRetiredGenerations judges it), for the periodic task: their housekeeping deletes the rows (Q-DEB-176).
SELECT DISTINCT g.repo_id FROM deb_remote_index_generations g
 WHERE g.updated_at < now() - make_interval(secs => sqlc.arg(stale_seconds)::double precision)
   AND (g.state = 'retired'
        OR g.updated_at < now() - make_interval(secs => sqlc.arg(keep_seconds)::double precision)
        OR NOT EXISTS (SELECT 1 FROM deb_remote_files f
                        WHERE f.repo_id = g.repo_id AND f.dir = g.dir AND f.path = g.file AND f.sha256 = g.sha256 AND f.current))
 ORDER BY g.repo_id;

-- name: DebRemoteInsertEntries :exec
-- The Provides, the short description and the Description-md5 of a binary row are what the upstream catalogue searches (R-DEB-036), its
-- Source field what the vulnerability scanning matches it by (Q-DEB-149); a row of a Sources index carries them empty. The rows belong to
-- the generation a parse writes; a reader sees them once it is swapped in (Q-DEB-175).
INSERT INTO deb_remote_entries (repo_id, dir, index_path, generation, package, version, architecture, path, sha256, size, provides, description, description_md5, source)
SELECT sqlc.arg(repo_id)::bigint, sqlc.arg(dir)::text, sqlc.arg(index_path)::text, sqlc.arg(generation)::bigint, e.pk, e.v, e.a, e.p, e.s, e.z, e.pr, e.d, NULLIF(e.m, ''), e.src
  FROM (SELECT unnest(sqlc.arg(packages)::text[]) AS pk, unnest(sqlc.arg(versions)::text[]) AS v,
               unnest(sqlc.arg(architectures)::text[]) AS a, unnest(sqlc.arg(paths)::text[]) AS p,
               unnest(sqlc.arg(sha256s)::bytea[]) AS s, unnest(sqlc.arg(sizes)::bigint[]) AS z,
               unnest(sqlc.arg(provides)::text[]) AS pr, unnest(sqlc.arg(descriptions)::text[]) AS d,
               unnest(sqlc.arg(description_md5s)::text[]) AS m, unnest(sqlc.arg(sources)::text[]) AS src) AS e;

-- name: DebRemoteInsertDescriptions :exec
-- The long descriptions of a parsed index (R-DEB-036, Q-CUR-269): an English translation's, or the continuation lines of a Packages
-- record's Description, each under the Description-md5 a row of a Packages index names it by. A description an index repeats is kept
-- once in a generation.
INSERT INTO deb_remote_descriptions (repo_id, dir, index_path, generation, md5, text)
SELECT sqlc.arg(repo_id)::bigint, sqlc.arg(dir)::text, sqlc.arg(index_path)::text, sqlc.arg(generation)::bigint, d.m, d.t
  FROM (SELECT unnest(sqlc.arg(md5s)::text[]) AS m, unnest(sqlc.arg(texts)::text[]) AS t) AS d
ON CONFLICT (repo_id, dir, index_path, generation, md5) DO NOTHING;

-- name: DebRemoteDeleteIndex :exec
DELETE FROM deb_remote_indexes WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND path = sqlc.arg(path)::text;

-- name: DebRemoteDropIndexes :execrows
-- The rows of the indexes whose removed copies the arrays name and of which no other copy is stored (storage.md R-STOR-045,
-- Q-STOR-788), in the transaction that removes the copies: a plain copy by the canonical path of the index without its compression
-- suffix (bases, folders '' and sha256s empty), a by-hash copy by the directory that holds by-hash/ ('' at the root of a flat
-- repository) and the SHA-256 the parse read the index by (bases ''), or the SHA-256 of a removed SHA-512 copy's bytes. Another copy is a
-- metadata entry of the index under any of the suffixes, the live by-hash item of the SHA-256 the rows were parsed from, or a live item of
-- the folder's by-hash/SHA512 whose bytes have that SHA-256 (formats/debian.md Q-DEB-165: its fill verified them against the digest of its
-- path, as the housekeeping matches it, Q-DEB-164). The entries and the descriptions of an index go with it (ON DELETE CASCADE). Few rows:
-- a remote holds an index per suite, component and architecture.
WITH x AS (
  SELECT i.dir, i.path, i.sha256,
         CASE WHEN i.dir = '' THEN i.path ELSE i.dir || '/' || i.path END AS full_path,
         CASE WHEN strpos(i.path, '/') = 0 THEN i.dir
              WHEN i.dir = '' THEN regexp_replace(i.path, '/[^/]*$', '')
              ELSE i.dir || '/' || regexp_replace(i.path, '/[^/]*$', '') END AS folder
    FROM deb_remote_indexes i
   WHERE i.repo_id = sqlc.arg(repo_id)::bigint
), gone AS (
  SELECT DISTINCT x.dir, x.path
    FROM x
    JOIN (SELECT (sqlc.arg(bases)::text[])[n] AS base, (sqlc.arg(folders)::text[])[n] AS folder, (sqlc.arg(sha256s)::bytea[])[n] AS sha256
            FROM generate_series(1, cardinality(sqlc.arg(bases)::text[])) AS n) AS c
      ON (c.base <> '' AND x.full_path = c.base) OR (c.base = '' AND x.folder = c.folder AND x.sha256 = c.sha256)
   WHERE NOT EXISTS (SELECT 1 FROM remote_cache_entries e
                      WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.kind = 'metadata'
                        AND e.path = ANY (SELECT x.full_path || s FROM unnest(sqlc.arg(suffixes)::text[]) AS s))
     AND NOT EXISTS (SELECT 1 FROM items it
                      WHERE it.repo_id = sqlc.arg(repo_id)::bigint AND it.trashed_at IS NULL
                        AND it.path = CASE WHEN x.folder = '' THEN '' ELSE x.folder || '/' END
                                      || 'by-hash/SHA256/' || encode(x.sha256, 'hex'))
     AND NOT EXISTS (SELECT 1 FROM items it
                      WHERE it.repo_id = sqlc.arg(repo_id)::bigint AND it.trashed_at IS NULL
                        AND it.parent_path = CASE WHEN x.folder = '' THEN '' ELSE x.folder || '/' END || 'by-hash/SHA512'
                        AND it.blob_sha256 = x.sha256)
)
DELETE FROM deb_remote_indexes i
 USING gone g
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.dir = g.dir AND i.path = g.path;

-- name: DebRemoteEntryDigest :many
-- What the newest parsed index lists for a path (R-DEB-022): the same ordering as the serve-facts kind deb_remote. Every reader of the
-- rows takes those of an index's live generation only (Q-DEB-175).
SELECT e.sha256, e.size, e.dir, e.index_path, e.package, e.version, e.architecture
  FROM deb_remote_entries e
  JOIN deb_remote_indexes x ON x.repo_id = e.repo_id AND x.dir = e.dir AND x.path = e.index_path AND x.generation = e.generation
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text
 ORDER BY x.parsed_at DESC, x.dir, x.path
 LIMIT 1;

-- name: DebRemoteNameLocations :many
-- The indexes that list a package or source name.
SELECT DISTINCT e.dir, e.index_path FROM deb_remote_entries e
  JOIN deb_remote_indexes x ON x.repo_id = e.repo_id AND x.dir = e.dir AND x.path = e.index_path AND x.generation = e.generation
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.package = sqlc.arg(name)::text;

-- name: DebRemoteFilesOfDirs :many
-- The current files of several directories, for the settled-ness of a scope: which indexes the releases list.
SELECT dir, path, sha256 FROM deb_remote_files
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = ANY(sqlc.arg(dirs)::text[]) AND current
 ORDER BY dir, path;

-- name: DebRemotePendingIndexes :many
-- The indexes of several directories whose parse has begun and not ended (a pending generation, Q-DEB-175): the shadowing check of an
-- offline remote waits for them (Q-DEB-300).
SELECT dir, path FROM deb_remote_index_generations
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = ANY(sqlc.arg(dirs)::text[]) AND state = 'pending'
 ORDER BY dir, path;

-- name: DebRemoteStoredCopies :many
-- The stored copies an index may have (Q-DEB-300), each with the SHA-256 of its bytes: the metadata entries at the plain paths, and the
-- live files of the by-hash directories (place is the path or the directory).
SELECT e.path::text AS place, e.blob_sha256 AS sha256 FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.kind = 'metadata' AND e.path = ANY(sqlc.arg(paths)::text[])
UNION ALL
SELECT i.parent_path::text AS place, i.blob_sha256 AS sha256 FROM items i
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.trashed_at IS NULL AND i.kind = 'file'
   AND i.parent_path = ANY(sqlc.arg(folders)::text[]);

-- name: DebRemoteHoldsName :one
-- Whether a remote holds a live file of a package in a scope (Q-DEB-301): one whose recorded suite and component the scope serves, or,
-- unless recorded_only, of which none is recorded, and whose described architecture the scope serves, or that is not described yet. A
-- virtual repository lists such a file whatever the upstream's index lists now (R-DEB-025), one without a record in no suite.
SELECT EXISTS (
  SELECT 1
    FROM packages p
    JOIN package_versions v ON v.package_id = p.id AND v.trashed_at IS NULL
    JOIN items i ON i.version_id = v.id AND i.trashed_at IS NULL AND i.kind = 'file'
   WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text
     AND (NOT sqlc.arg(recorded_only)::boolean AND NOT EXISTS (SELECT 1 FROM deb_remote_coordinates c WHERE c.item_id = i.id)
          OR EXISTS (SELECT 1 FROM deb_remote_coordinates c
                      WHERE c.item_id = i.id AND c.suite = ANY(sqlc.arg(suites)::text[]) AND c.component = ANY(sqlc.arg(components)::text[])))
     AND NOT EXISTS (SELECT 1 FROM deb_binaries b
                      WHERE b.item_id = i.id AND b.architecture <> 'all' AND b.architecture <> ALL(sqlc.arg(architectures)::text[]))
)::boolean;

-- name: DebRemoteFilesOfComponent :many
-- The current files the releases of every directory of a remote list below a component, or at the top of a directory for a flat
-- repository (component ''), or all of them (any_component): the indexes that could list a package file whose rows the gate misses
-- (R-DEB-022, Q-DEB-160, Q-DEB-17210).
SELECT dir, path, sha256, size FROM deb_remote_files
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND current
   AND CASE WHEN sqlc.arg(any_component)::boolean THEN true
            WHEN sqlc.arg(component)::text = '' THEN strpos(path, '/') = 0
            ELSE starts_with(path, sqlc.arg(component)::text || '/') END
 ORDER BY dir, path;

-- name: DebRemoteParseStates :many
-- Where the parse of each key that has a job queued or running stands (R-DEB-022, Q-DEB-160, Q-DEB-163). runs: a job runs, waits for its
-- first attempt, or is due for a retry. retries: a job failed and waits for its retry's later run time; the gate of a package file
-- neither queues it, which would move the retry to now, nor waits for it. A key with neither has no row.
SELECT dedup_key::text AS key,
       bool_or(state IN ('running', 'cancelling') OR (state = 'queued' AND (attempt = 0 OR run_at <= now())))::boolean AS runs,
       bool_or(state = 'queued' AND attempt > 0 AND run_at > now())::boolean AS retries
  FROM job
 WHERE dedup_key = ANY (sqlc.arg(keys)::text[]) AND state IN ('queued', 'running', 'cancelling')
 GROUP BY dedup_key;

-- name: DebRemotePruneFiles :execrows
-- The files of releases that were replaced longer ago than deb.by_hash_keep go.
DELETE FROM deb_remote_files
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND NOT current AND superseded_at < sqlc.arg(before)::text::timestamptz;

-- name: DebRemoteOrphanByHash :many
-- By-hash files of the repository, of SHA256 and SHA512, whose bytes no release it still remembers lists, older than the grace (R-DEB-021,
-- Q-DEB-33): below dists/, and in the by-hash directories of each flat directory the repository holds a release of, found by their parent
-- path (formats/debian.md Q-DEB-162). A copy is matched by its blob's SHA-256 against the SHA-256 the releases list (Q-DEB-164): its fill
-- verified the bytes against the digest of its path, so a SHA-512 copy is the file the release lists by that digest without
-- deb_remote_files keeping the SHA512 field.
SELECT i.path
  FROM items i
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NULL
   AND (i.path LIKE 'dists/%/by-hash/SHA256/%' OR i.path LIKE 'dists/%/by-hash/SHA512/%'
        OR i.parent_path IN (SELECT CASE WHEN r.dir = '' THEN '' ELSE r.dir || '/' END || 'by-hash/' || a.algo
                               FROM deb_remote_releases r
                              CROSS JOIN unnest('{SHA256,SHA512}'::text[]) AS a (algo)
                              WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND NOT starts_with(r.dir, 'dists/')))
   AND i.path > sqlc.arg(after)::text AND i.created_at < sqlc.arg(before)::text::timestamptz
   AND NOT EXISTS (SELECT 1 FROM deb_remote_files f WHERE f.repo_id = i.repo_id AND f.sha256 = i.blob_sha256)
 ORDER BY i.path
 LIMIT sqlc.arg(batch)::integer;

-- name: DebRemoteHousekeepingDue :many
-- Remote repositories with replaced releases whose files are past deb.by_hash_keep, for the periodic task.
SELECT DISTINCT repo_id FROM deb_remote_files WHERE NOT current AND superseded_at < sqlc.arg(before)::text::timestamptz;

-- name: DebRemoteDatesUnjudged :many
-- Remote repositories that refuse releases past their Valid-Until and whose last job asked to judge the stored ones (indexjob.Args.Dates)
-- ended failed or cancelled, for the periodic task, which asks again (Q-DEB-105950). Only jobs that ended since the task last succeeded
-- are read, by job_finished: an earlier run asked for the others. The five minutes before it cover an end that committed after that run
-- read. No job with the request was created after it, so that a second one is never asked for.
SELECT r.id
  FROM job j
  JOIN repositories r ON r.id::text = j.target_key
 WHERE j.finished_at > COALESCE((SELECT max(t.scheduled_for) FROM job t
                                  WHERE t.task = sqlc.arg(task)::text AND t.state = 'succeeded'), '-infinity'::timestamptz) - interval '5 minutes'
   AND j.kind = sqlc.arg(kind)::text AND j.state IN ('failed', 'cancelled') AND j.args @> '{"dates": true}'
   AND r.format = 'deb' AND r.class = 'remote' AND NOT COALESCE((r.config -> 'deb' ->> 'acceptExpiredReleases')::boolean, false)
   AND NOT EXISTS (SELECT 1 FROM job n
                    WHERE n.kind = j.kind AND n.target_key = j.target_key AND n.args @> '{"dates": true}' AND n.created_at > j.created_at)
 ORDER BY r.id;

-- name: DebRemoteRepoMeta :one
-- The class, format, key and configuration document of a repository, for the jobs.
SELECT r.class::text AS class, r.format::text AS format, r.config AS config, r.key::text AS key, p.key::text AS project
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE r.id = sqlc.arg(repo_id)::bigint;

-- name: DebRemotePurgeEntries :exec
-- A restore without remote caches deletes the cache rows of the remote (R-BAK-008): the entries first. Its floors stay (Q-DEB-37510).
DELETE FROM deb_remote_entries WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: DebRemotePurgeIndexes :exec
DELETE FROM deb_remote_indexes WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: DebRemotePurgeFiles :exec
DELETE FROM deb_remote_files WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: DebRemotePurgeReleases :exec
DELETE FROM deb_remote_releases WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: DebRemoteCovering :many
-- The stored release documents whose parsed indexes list a file at the path with the digest (signatures.md R-SIG-030): the releases
-- that cover the package, with their signer as the fill's verification recorded it.
SELECT DISTINCT r.dir, r.document, r.sha256, r.release_date, COALESCE(r.verified_by, '')::text AS verified_by
  FROM deb_remote_entries e
  JOIN deb_remote_indexes x ON x.repo_id = e.repo_id AND x.dir = e.dir AND x.path = e.index_path AND x.generation = e.generation
  JOIN deb_remote_releases r ON r.repo_id = e.repo_id AND r.dir = e.dir AND r.document <> 'absent'
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.sha256 = sqlc.arg(sha256)::bytea
 ORDER BY r.dir, r.document;

-- name: DebDescribeFiles :many
-- The live package files a remote repository cached of a package that have no row of deb_binaries yet (R-DEB-037): the files of its
-- live versions, with their blobs, for the job deb-remote-describe to read the control paragraph of, and what the parsed index row of
-- the file's path says, its Source included (the paragraph of a file whose control archive Quader refuses is made from it).
SELECT i.id AS item_id, i.path::text AS path, COALESCE(i.blob_sha256, ''::bytea)::bytea AS sha256, COALESCE(i.size, 0)::bigint AS size,
       p.name::text AS package, pv.version::text AS version,
       COALESCE(e.architecture, '')::text AS architecture, COALESCE(e.description, '')::text AS description,
       COALESCE(e.source, '')::text AS source
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id AND r.class = 'remote' AND r.format = 'deb'
  JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
  JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NULL AND i.kind = 'file'
  LEFT JOIN LATERAL (SELECT x.architecture, x.description, x.source FROM deb_remote_entries x
                       JOIN deb_remote_indexes l ON l.repo_id = x.repo_id AND l.dir = x.dir AND l.path = x.index_path AND l.generation = x.generation
                      WHERE x.repo_id = p.repo_id AND x.path = i.path::text
                      ORDER BY x.dir, x.index_path LIMIT 1) e ON true
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(package)::text
   AND NOT EXISTS (SELECT 1 FROM deb_binaries b WHERE b.item_id = i.id)
 ORDER BY i.id;

-- name: DebHoldCachedFile :many
-- Holds a live package file of a remote repository while its row is written (R-DEB-037), before the package's row: a removal of the file
-- holds the item first too. No row for a file that is gone.
SELECT id FROM items WHERE id = sqlc.arg(item_id)::bigint AND repo_id = sqlc.arg(repo_id)::bigint AND trashed_at IS NULL FOR SHARE;

-- name: DebForgetCachedRow :execrows
-- Drops the rows of other files of the same package, version and architecture a remote repository holds no more (a file fetched again
-- is a new item). A file it still holds keeps its row: an upstream may list one version at two paths (R-DEB-037).
DELETE FROM deb_binaries b
 WHERE b.repo_id = sqlc.arg(repo_id)::bigint AND b.package = sqlc.arg(package)::text AND b.version = sqlc.arg(version)::text
   AND b.architecture = sqlc.arg(architecture)::text AND b.item_id <> sqlc.arg(item_id)::bigint
   AND NOT EXISTS (SELECT 1 FROM items i WHERE i.id = b.item_id AND i.trashed_at IS NULL);

-- name: DebPutCachedRow :execrows
-- The row of a package file a remote repository cached (R-DEB-037): its normalized control paragraph, as a local file's (R-DEB-007).
-- A remote file has no row of deb_coordinates: the suites and components of a cached file are the indexes that list it
-- (DebViewRemoteCoordinates), and nothing builds an index of a remote. A file gone or trashed meanwhile gets no row.
INSERT INTO deb_binaries (item_id, repo_id, cached_item, package, version, architecture, source, control)
SELECT i.id, i.repo_id, i.id, sqlc.arg(package)::text, sqlc.arg(version)::text, sqlc.arg(architecture)::text, sqlc.arg(source)::text,
       sqlc.arg(control)::text
  FROM items i
 WHERE i.id = sqlc.arg(item_id)::bigint AND i.repo_id = sqlc.arg(repo_id)::bigint AND i.trashed_at IS NULL
ON CONFLICT (item_id) DO NOTHING;

-- name: DebDeleteCachedRows :execrows
-- The rows of package files a remote repository removed from its cache (R-DEB-037): they go with the file, in the removal's transaction.
DELETE FROM deb_binaries WHERE repo_id = sqlc.arg(repo_id)::bigint AND item_id = ANY(sqlc.arg(item_ids)::bigint[]);

-- name: DebRemotePackagesOfVersions :many
-- The packages the versions of a remote's removed files belong to, in the order their rows are locked in (Q-DEB-17230): the file's name
-- need not say its package.
SELECT DISTINCT p.name
  FROM package_versions v
  JOIN packages p ON p.id = v.package_id
 WHERE v.id = ANY(sqlc.arg(version_ids)::bigint[]) AND p.repo_id = sqlc.arg(repo_id)::bigint
 ORDER BY p.name;

-- name: DebUndescribedPackages :many
-- The packages of Debian remote repositories after the cursor (by package id) that hold a live package file of a live version without a
-- row of deb_binaries (R-DEB-037): what the task describe queues the job deb-remote-describe for, at most row_limit of them.
SELECT p.id, p.repo_id, p.name
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id AND r.class = 'remote' AND r.format = 'deb'
 WHERE p.id > sqlc.arg(after)::bigint
   AND EXISTS (SELECT 1
                 FROM package_versions pv
                 JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NULL AND i.kind = 'file'
                WHERE pv.package_id = p.id AND pv.trashed_at IS NULL
                  AND NOT EXISTS (SELECT 1 FROM deb_binaries b WHERE b.item_id = i.id))
 ORDER BY p.id
 LIMIT sqlc.arg(row_limit)::int;

-- name: DebRemoteClaimSignatureEvent :execrows
-- One row when deb.upstream_signature_invalid may be written now for the directory: at most once an hour per repository and directory
-- for the cluster (R-DEB-020, Q-DEB-146). The upsert takes the row's lock, so of two replicas that meet the failure at once one claims it.
INSERT INTO deb_remote_signature_events (repo_id, dir) VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(dir)::text)
ON CONFLICT (repo_id, dir) DO UPDATE SET written_at = now()
 WHERE deb_remote_signature_events.written_at < now() - interval '1 hour';

-- name: DebRecordCachedCoordinates :execrows
-- The suites and components the parsed indexes list a package file in with the digest it was stored with, written in the fill's
-- transaction (R-DEB-025, Q-DEB-13): a virtual repository that never listed the file finds here where to list it after the upstream
-- dropped it. Only a dists/<suite> directory's binary Packages index names a suite and a component a virtual repository serves.
INSERT INTO deb_remote_coordinates (item_id, repo_id, suite, component)
SELECT DISTINCT i.id, i.repo_id, substr(e.dir, 7), split_part(e.index_path, '/binary-', 1)
  FROM items i
  JOIN deb_remote_entries e ON e.repo_id = i.repo_id AND e.path = i.path::text AND e.sha256 = i.blob_sha256
  JOIN deb_remote_indexes x ON x.repo_id = e.repo_id AND x.dir = e.dir AND x.path = e.index_path AND x.generation = e.generation
 WHERE i.id = sqlc.arg(item_id)::bigint AND i.repo_id = sqlc.arg(repo_id)::bigint AND i.trashed_at IS NULL
   AND e.dir LIKE 'dists/%' AND e.index_path LIKE '%/binary-%/Packages' AND e.architecture <> 'source'
ON CONFLICT DO NOTHING;

-- name: DebRecordParsedCoordinates :execrows
-- The same record for the files a remote cached before the index that lists them was parsed, written by the parse in the transaction
-- that swaps its generation in (R-DEB-025, Q-DEB-13, Q-DEB-175): a client may fetch a package file before the parse of its index ends. A
-- record stays when a later index drops the file; it goes with the file.
INSERT INTO deb_remote_coordinates (item_id, repo_id, suite, component)
SELECT DISTINCT i.id, i.repo_id, substr(e.dir, 7), split_part(e.index_path, '/binary-', 1)
  FROM deb_remote_entries e
  JOIN items i ON i.repo_id = e.repo_id AND i.path = e.path AND i.trashed_at IS NULL AND i.kind = 'file' AND i.blob_sha256 = e.sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.dir = sqlc.arg(dir)::text AND e.index_path = sqlc.arg(index_path)::text
   AND e.generation = sqlc.arg(generation)::bigint AND e.dir LIKE 'dists/%' AND e.index_path LIKE '%/binary-%/Packages' AND e.architecture <> 'source'
ON CONFLICT DO NOTHING;

-- name: DebRemoteRepositoryName :one
-- The qualified name of a repository, project and repository: what the rescan a parse queues names (R-VULN-011, Q-DEB-149).
SELECT (p.key || '/' || r.key)::text AS name
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE r.id = sqlc.arg(repo_id)::bigint;
