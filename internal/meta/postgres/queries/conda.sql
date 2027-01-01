-- The statements of the conda data port (internal/formatdata/conda; formats/conda.md R-CONDA-005, R-CONDA-008 to R-CONDA-011): the record
-- of a package file an upload writes, its move to the trash and back, the files of a version, a name's shard and the revision every
-- commit raises, and what the indexes read. Names, versions and file names are as the format read them; a digest travels as bytea.

-- name: CondaRecord :many
-- The record of a path, in any state.
SELECT item_id, repo_id, subdir, file, name, version, build, build_number, sha256, record, state
FROM conda_records
WHERE repo_id = sqlc.arg(repo_id)::bigint AND subdir = sqlc.arg(subdir)::text AND file = sqlc.arg(file)::text;

-- name: CondaPutRecord :exec
-- Records a stored package file as live (R-CONDA-008).
INSERT INTO conda_records (item_id, repo_id, subdir, file, name, version, build, build_number, sha256, record, facts)
VALUES (sqlc.arg(item_id)::bigint, sqlc.arg(repo_id)::bigint, sqlc.arg(subdir)::text, sqlc.arg(file)::text, sqlc.arg(name)::text,
        sqlc.arg(version)::text, sqlc.arg(build)::text, sqlc.arg(build_number)::bigint, sqlc.arg(sha256)::bytea,
        sqlc.arg(record)::bytea, sqlc.narg(facts)::bytea);

-- name: CondaCopyRecords :many
-- Records the files a copy linked into a repository as the source's live records describe them, facts included (R-CONDA-001): each target
-- item from the source item beside it in the lists, where the source's record names the file at the target's path with the same bytes. It
-- returns the items it recorded; one missing among them had no such record. All are stored now, a microsecond apart in the order the source
-- stored them, so that the file stored last is the same one in both repositories (CondaVersionFacts).
INSERT INTO conda_records (item_id, repo_id, subdir, file, name, version, build, build_number, sha256, record, facts, stored_at)
SELECT t.target, sqlc.arg(target_repo_id)::bigint, c.subdir, c.file, c.name, c.version, c.build, c.build_number, c.sha256, c.record, c.facts,
       now() + (row_number() OVER (ORDER BY c.stored_at, c.item_id) - 1) * interval '1 microsecond'
FROM (SELECT unnest(sqlc.arg(source_items)::bigint[]) AS source, unnest(sqlc.arg(target_items)::bigint[]) AS target,
             unnest(sqlc.arg(subdirs)::text[]) AS subdir, unnest(sqlc.arg(files)::text[]) AS file, unnest(sqlc.arg(sha256s)::bytea[]) AS sha256) t
JOIN conda_records c ON c.item_id = t.source
WHERE c.repo_id = sqlc.arg(source_repo_id)::bigint AND c.state = 'live' AND c.subdir = t.subdir AND c.file = t.file AND c.sha256 = t.sha256
RETURNING item_id;

-- name: CondaCopiedRecords :many
-- The records of items of a repository, which a copy has just written: what it holds them to (R-CONDA-005).
SELECT item_id, record FROM conda_records WHERE item_id = ANY(sqlc.arg(item_ids)::bigint[]) AND repo_id = sqlc.arg(repo_id)::bigint;

-- name: CondaSetState :many
-- Moves the record of an item to the trash or back (R-CONDA-011); returns the record it changed.
UPDATE conda_records
   SET state = sqlc.arg(state)::text
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND item_id = sqlc.arg(item_id)::bigint
RETURNING item_id, repo_id, subdir, file, name, version, build, build_number, sha256, record, state;

-- name: CondaRemoveRecords :exec
-- Drops the records of items removed for good; the items' foreign key has taken them already in the removal's transaction.
DELETE FROM conda_records WHERE repo_id = sqlc.arg(repo_id)::bigint AND item_id = ANY(sqlc.arg(item_ids)::bigint[]);

-- name: CondaFiles :one
-- The files of a package version in a repository, live and in the trash (R-CONDA-011).
SELECT count(*) FILTER (WHERE state = 'live')::bigint AS live, count(*) FILTER (WHERE state = 'trashed')::bigint AS trashed
FROM conda_records
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: CondaNameRecords :many
-- The live records of a name in a subdir, by file name: what the name's shard lists (R-CONDA-010).
SELECT item_id, repo_id, subdir, file, name, version, build, build_number, sha256, record, state
FROM conda_records
WHERE repo_id = sqlc.arg(repo_id)::bigint AND subdir = sqlc.arg(subdir)::text AND name = sqlc.arg(name)::text AND state = 'live'
ORDER BY file;

-- name: CondaNameSize :one
-- The live records of a name in a subdir, counted, and their bytes: what a commit of the name reads (R-CONDA-008).
SELECT count(*)::bigint AS files, coalesce(sum(octet_length(record)), 0)::bigint AS bytes
FROM conda_records
WHERE repo_id = sqlc.arg(repo_id)::bigint AND subdir = sqlc.arg(subdir)::text AND name = sqlc.arg(name)::text AND state = 'live';

-- name: CondaRaiseRevision :one
-- Raises the repository's index revision, creating its row at 1; the row lock it takes is held until the transaction ends. Its time is the
-- clock's under that lock, not the transaction's begin: a long copy raises it in its last step, and the time of a commit before it stays the
-- earlier one.
INSERT INTO conda_index_revisions AS r (repo_id, changed_at)
VALUES (sqlc.arg(repo_id)::bigint, clock_timestamp())
ON CONFLICT (repo_id) DO UPDATE SET revision = r.revision + 1, changed_at = clock_timestamp()
RETURNING revision, changed_at;

-- name: CondaRevision :many
-- The repository's index revision: no row for a repository that never stored a file.
SELECT revision, changed_at
FROM conda_index_revisions
WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: CondaReplaceShard :exec
-- Marks the current shard of a name replaced as of the revision's time, unless it is the shard of the given bytes (Q-CONDA-36).
UPDATE conda_shards
   SET replaced_at = timestamptz 'epoch' + sqlc.arg(at_us)::bigint * interval '1 microsecond'
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND subdir = sqlc.arg(subdir)::text AND name = sqlc.arg(name)::text
   AND replaced_at IS NULL AND sha256 <> sqlc.arg(keep)::bytea;

-- name: CondaPutShard :exec
-- Makes a shard the current one of its name (R-CONDA-010): a new row, or the row of the same bytes the subdir held before, current again.
INSERT INTO conda_shards (repo_id, subdir, sha256, name, body, written_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(subdir)::text, sqlc.arg(sha256)::bytea, sqlc.arg(name)::text, sqlc.arg(body)::bytea,
        timestamptz 'epoch' + sqlc.arg(at_us)::bigint * interval '1 microsecond')
ON CONFLICT (repo_id, subdir, sha256) DO UPDATE SET name = EXCLUDED.name, written_at = EXCLUDED.written_at, replaced_at = NULL;

-- name: CondaPruneShards :execrows
-- Removes the repository's shards replaced before the time given (Q-CONDA-36).
DELETE FROM conda_shards
WHERE repo_id = sqlc.arg(repo_id)::bigint AND replaced_at IS NOT NULL AND replaced_at < timestamptz 'epoch' + sqlc.arg(before_us)::bigint * interval '1 microsecond';

-- name: CondaShard :many
-- A shard of a subdir by its hash: the current one, or one replaced at or after the time given.
SELECT name, sha256, body
FROM conda_shards
WHERE repo_id = sqlc.arg(repo_id)::bigint AND subdir = sqlc.arg(subdir)::text AND sha256 = sqlc.arg(sha256)::bytea
  AND (replaced_at IS NULL OR replaced_at >= timestamptz 'epoch' + sqlc.arg(since_us)::bigint * interval '1 microsecond');

-- name: CondaShardIndex :many
-- The current shards of a subdir with the revision they were read at, in one statement and so one snapshot (R-CONDA-006): no row for a
-- repository without a revision; one row without a name for a subdir without a current shard; else one row per name, by name byte for
-- byte.
WITH rev AS (
    SELECT revision, changed_at FROM conda_index_revisions WHERE repo_id = sqlc.arg(repo_id)::bigint
)
SELECT rev.revision, rev.changed_at, s.name, s.sha256
FROM rev
LEFT JOIN conda_shards s ON s.repo_id = sqlc.arg(repo_id)::bigint AND s.subdir = sqlc.arg(subdir)::text AND s.replaced_at IS NULL
ORDER BY s.name;

-- name: CondaListingPage :many
-- One page of the live files of a subdir after a name and a file of it, by name and file name, each with when its name's current shard was
-- written: what the caller's filter decides, and what an index of the names it lets pass is dated by (R-CONDA-010). The page is cut before
-- the shards are joined, so that only its own names' are read.
WITH page AS (
    SELECT r.name, r.file
    FROM conda_records r
    WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.subdir = sqlc.arg(subdir)::text AND r.state = 'live'
      AND (r.name, r.file) > (sqlc.arg(after_name)::text, sqlc.arg(after_file)::text)
    ORDER BY r.name, r.file
    LIMIT sqlc.arg(max_rows)::bigint
)
SELECT p.name, p.file, s.written_at
FROM page p
LEFT JOIN conda_shards s ON s.repo_id = sqlc.arg(repo_id)::bigint AND s.subdir = sqlc.arg(subdir)::text AND s.name = p.name
  AND s.replaced_at IS NULL
ORDER BY p.name, p.file;

-- name: CondaClassicPage :many
-- One page of the live records of a subdir's section (conda: the .conda files, else the .tar.bz2 ones) after a file name, by file name byte
-- for byte, with the revision they were read at, in one statement (R-CONDA-007): no row for a repository without a revision; one row
-- without a file for a page without a record. A page ends at max_rows records, or with the record that takes it to max_bytes; found is
-- how many records max_rows alone would have given it, so a page of fewer, or of max_rows, may have one after it.
WITH rev AS (
    SELECT revision, changed_at FROM conda_index_revisions WHERE repo_id = sqlc.arg(repo_id)::bigint
), candidates AS (
    SELECT c.name, c.file, c.record
    FROM conda_records c
    WHERE c.repo_id = sqlc.arg(repo_id)::bigint AND c.subdir = sqlc.arg(subdir)::text AND c.state = 'live'
      AND c.file > sqlc.arg(after)::text AND (c.file LIKE '%.conda') = sqlc.arg(conda)::boolean
    ORDER BY c.file
    LIMIT sqlc.arg(max_rows)::bigint
), sized AS (
    SELECT name, file, record, count(*) OVER () AS found,
           sum(octet_length(record)) OVER (ORDER BY file ROWS UNBOUNDED PRECEDING) - octet_length(record) AS before
    FROM candidates
)
SELECT rev.revision, rev.changed_at, s.name, s.file, s.record, COALESCE(s.found, 0)::bigint AS found
FROM rev
LEFT JOIN sized s ON s.before < sqlc.arg(max_bytes)::bigint
ORDER BY s.file;

-- name: CondaStoredVersions :many
-- The versions of a package with a live file, the newest publish first.
SELECT version
FROM conda_records
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND state = 'live'
GROUP BY version
ORDER BY max(stored_at) DESC, version
LIMIT sqlc.arg(max_rows)::bigint;

-- name: CondaRemoteIndexes :many
-- The indexes a remote stores, by path: each subdir's shard index and classic index, its blob, its size and whether a read found its bytes
-- lost (R-CONDA-016, the shadowing check). A document the upstream deleted is left out; an absence is no row of this table.
SELECT e.path, e.blob_sha256, b.size, (b.content_status <> 'ok')::boolean AS lost
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.variant = '' AND e.kind = 'metadata' AND e.upstream_gone_at IS NULL
   AND (right(e.path, 28) = '/repodata_shards.msgpack.zst' OR right(e.path, 18) = '/repodata.json.zst' OR right(e.path, 14) = '/repodata.json')
 ORDER BY e.path;

-- name: CondaIndexedNames :many
-- Every name a local repository lists or should list, by subdir: the names of its live records and of its current shards (R-REPO-016's
-- reindex of a local Conda repository, which writes each one's shard again).
SELECT subdir, name FROM conda_records WHERE repo_id = sqlc.arg(repo_id)::bigint AND state = 'live'
UNION
SELECT subdir, name FROM conda_shards WHERE repo_id = sqlc.arg(repo_id)::bigint AND replaced_at IS NULL
ORDER BY subdir, name;

-- name: CondaBuild :many
-- The built classic index of a subdir (R-CONDA-018): no row for a subdir never built.
SELECT fingerprint, members, blob_sha256, size, built_at, failed_fingerprint, failure
FROM conda_builds
WHERE repo_id = sqlc.arg(repo_id)::bigint AND subdir = sqlc.arg(subdir)::text;

-- name: CondaBuildSubdirs :many
-- The subdirs a repository has a build of or a failed one: what its reindex builds again.
SELECT subdir FROM conda_builds WHERE repo_id = sqlc.arg(repo_id)::bigint ORDER BY subdir;

-- name: CondaPutBuild :exec
-- Stores a build of a subdir: its blob, the state it was built from and the time; a failure recorded before is cleared.
INSERT INTO conda_builds (repo_id, subdir, fingerprint, members, blob_sha256, size, built_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(subdir)::text, sqlc.arg(fingerprint)::text, sqlc.arg(members)::bigint[],
        sqlc.arg(blob_sha256)::bytea, sqlc.arg(size)::bigint, now())
ON CONFLICT (repo_id, subdir) DO UPDATE
   SET fingerprint = EXCLUDED.fingerprint, members = EXCLUDED.members, blob_sha256 = EXCLUDED.blob_sha256, size = EXCLUDED.size,
       built_at = EXCLUDED.built_at, failed_fingerprint = '', failure = '';

-- name: CondaFailBuild :exec
-- Records that the build of a subdir failed for a state; the build stored before stays served.
INSERT INTO conda_builds (repo_id, subdir, failed_fingerprint, failure)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(subdir)::text, sqlc.arg(fingerprint)::text, left(sqlc.arg(failure)::text, 1024))
ON CONFLICT (repo_id, subdir) DO UPDATE SET failed_fingerprint = EXCLUDED.failed_fingerprint, failure = EXCLUDED.failure;

-- name: CondaBuildDelay :one
-- How long a build of a subdir waits so that two builds are at least the interval apart (R-CONDA-018): zero for a subdir never built.
SELECT COALESCE(GREATEST(0, (EXTRACT(EPOCH FROM (built_at - now())) * 1000000)::bigint + sqlc.arg(interval_us)::bigint), 0)::bigint
FROM (SELECT max(built_at) AS built_at FROM conda_builds WHERE repo_id = sqlc.arg(repo_id)::bigint AND subdir = sqlc.arg(subdir)::text) b;

-- name: CondaClaimsFingerprint :one
-- A digest of the claim revisions of the Conda repositories: a change of a claim changes which member a virtual repository takes a name
-- from (R-REPO-023, R-CONDA-017).
SELECT COALESCE(md5(string_agg(id::text || ':' || claims_version::text, ',' ORDER BY id)), '')::text
  FROM repositories WHERE format = 'conda';

-- name: CondaVersionRecords :many
-- The records of the live files of a package version in a repository: what the version declares, its runtime and its dependencies, is
-- read from them at a commit, a removal and a restore (formats/conda.md R-CONDA-023).
SELECT record
FROM conda_records
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text AND state = 'live'
ORDER BY subdir, file;

-- name: CondaVersionFacts :many
-- The facts a package version has: those of the file stored last among its live files that have any (R-CONDA-023, Q-CONDA-52490). No row
-- for a version without facts.
SELECT facts
FROM conda_records
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text AND state = 'live'
  AND facts IS NOT NULL
ORDER BY stored_at DESC, item_id DESC
LIMIT 1;

-- name: CondaVersionsRecords :many
-- The records of the live files of the given package versions, for the task describe's reading of their runtime and dependencies
-- (R-API-086, R-VULN-038): the version's repository, name and version. A version without a live file is absent.
SELECT pv.id, c.record
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN conda_records c ON c.repo_id = p.repo_id AND c.name = p.name AND c.version = pv.version
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]) AND c.state = 'live'
 ORDER BY pv.id, c.subdir, c.file;

-- name: CondaVersionAttributes :many
-- The attributes of the given versions: the facts of about.json the version's files brought (formats/conda.md R-CONDA-023).
SELECT pv.id, COALESCE(pv.attributes, '{}'::jsonb)::text AS attributes
FROM package_versions pv
WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: CondaViewFiles :many
-- The live files of the given package versions with their records, the time each was stored and whether a remote stored it unverified
-- (R-CONDA-023, R-CONDA-015): what the version page lists, by subdir and file name.
SELECT pv.id AS version_id, c.subdir, c.file, c.record, c.stored_at,
       EXISTS (SELECT 1 FROM item_properties ip WHERE ip.item_id = c.item_id AND ip.key = 'conda.unverified')::boolean AS unverified
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN conda_records c ON c.repo_id = p.repo_id AND c.name = p.name AND c.version = pv.version
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]) AND c.state = 'live'
 ORDER BY pv.id, c.subdir, c.file;

-- name: CondaViewFind :many
-- Versions of the given conda repositories (qualified names, <project>/<key>) whose summary contains the text in any case (text is
-- textfold.Pattern of it, Q-HA-511; R-CONDA-023). At most max_rows rows; the caller asks for one more than it accepts and intersects the
-- ids with what the subject may read.
SELECT pv.id
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project rp ON rp.id = r.project_id
 WHERE pv.trashed_at IS NULL AND r.format = 'conda'
   AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND COALESCE(pv.attributes ->> 'summary', '') ~ sqlc.arg(text)::text
 ORDER BY pv.id
 LIMIT sqlc.arg(max_rows)::int;

-- name: CondaLinkScriptFiles :many
-- The package files of a name in a repository with a link script whose text waits to be read (formats/conda.md R-CONDA-11570), with the
-- paths of all their link scripts and the blob: what the job conda-link-scripts reads.
-- trash: a file in the trash can is read too, so that a restore shows its scripts.
SELECT c.item_id, c.file, i.blob_sha256::bytea AS sha256, i.size::bigint AS size,
       ARRAY(SELECT s.name FROM item_scripts s WHERE s.item_id = c.item_id ORDER BY s.position)::text[] AS scripts
  FROM conda_records c
  JOIN items i ON i.id = c.item_id AND i.blob_sha256 IS NOT NULL
 WHERE c.repo_id = sqlc.arg(repo_id)::bigint AND c.name = sqlc.arg(name)::text
   AND EXISTS (SELECT 1 FROM item_scripts s WHERE s.item_id = c.item_id AND s.kind = 'pending')
 ORDER BY c.item_id;

-- name: CondaPendingLinkScripts :many
-- The packages of Conda repositories after the cursor (by package id) that hold a file with a link script whose text waits to be read
-- (R-CONDA-11570): what the task describe queues the job conda-link-scripts for, at most row_limit of them.
SELECT DISTINCT p.id, p.repo_id, p.name
  FROM item_scripts s
  JOIN conda_records c ON c.item_id = s.item_id
  JOIN packages p ON p.repo_id = c.repo_id AND p.name = c.name
 WHERE s.kind = 'pending' AND p.id > sqlc.arg(after)::bigint
 ORDER BY p.id
 LIMIT sqlc.arg(row_limit)::int;
