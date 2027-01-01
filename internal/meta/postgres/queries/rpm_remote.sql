-- The statements of the remote class of the rpm format (internal/formatdata/rpm; formats/rpm.md R-RPM-015 to R-RPM-018): the snapshot
-- of a root's repomd.xml and its signature, the refusal of a pair the keys do not verify, the rows of the packages a root's primary
-- lists, what a fetched package is held to, the catalogue and the shadowing lookup, and the descriptions of the cached packages
-- (R-RPM-026).

-- name: RpmRemoteRoot :many
-- The stored snapshot of a root.
SELECT repomd, repomd_sha256, signature, signature_sha256, keys_sha256, signed_by, revision,
       (extract(epoch FROM fetched_at) * 1000000)::bigint AS fetched_us, parsed_sha256, packages,
       COALESCE((extract(epoch FROM refused_at) * 1000000)::bigint, 0)::bigint AS refused_us, refusal,
       refusal_code, refused_keys
  FROM rpm_remote_roots
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text;

-- name: RpmRemotePutRoot :many
-- Stores a verified pair as the root's snapshot, unless the stored pair was fetched later (R-REPO-026): a request that read an older
-- pair never overwrites a newer one. The refusal goes with the pair it was of; the rows stay until the parse of the new pair. A pair made
-- before newest_at dates went_back_at once, one made then or later ends it, one that names no time (made_us 0) leaves both (Q-RPM-60590).
-- No row for a pair not stored; went_back says whether this pair is the first older one, by the transaction's own time.
INSERT INTO rpm_remote_roots (repo_id, root, repomd, repomd_sha256, signature, signature_sha256, keys_sha256, signed_by, revision,
                              fetched_at, newest_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(root)::text, sqlc.arg(repomd)::bytea, sqlc.arg(repomd_sha256)::bytea,
        sqlc.narg(signature)::bytea, sqlc.narg(signature_sha256)::bytea, sqlc.arg(keys_sha256)::bytea, sqlc.arg(signed_by)::text,
        sqlc.arg(revision)::text, to_timestamp(sqlc.arg(fetched_us)::bigint / 1000000.0),
        to_timestamp(NULLIF(sqlc.arg(made_us)::bigint, 0) / 1000000.0))
ON CONFLICT (repo_id, root) DO UPDATE
   SET repomd = EXCLUDED.repomd, repomd_sha256 = EXCLUDED.repomd_sha256, signature = EXCLUDED.signature,
       signature_sha256 = EXCLUDED.signature_sha256, keys_sha256 = EXCLUDED.keys_sha256, signed_by = EXCLUDED.signed_by,
       revision = EXCLUDED.revision, fetched_at = EXCLUDED.fetched_at, refused_at = NULL, refusal = '',
       refusal_code = '', refused_keys = '{}', newest_at = GREATEST(rpm_remote_roots.newest_at, EXCLUDED.newest_at),
       went_back_at = CASE WHEN EXCLUDED.newest_at IS NULL THEN rpm_remote_roots.went_back_at
                           WHEN EXCLUDED.newest_at < rpm_remote_roots.newest_at THEN COALESCE(rpm_remote_roots.went_back_at, now()) END
 WHERE rpm_remote_roots.fetched_at <= EXCLUDED.fetched_at
RETURNING (went_back_at IS NOT DISTINCT FROM now())::boolean AS went_back;

-- name: RpmRemoteRefuseRoot :exec
-- Records why the last fetched pair of a root was not taken (R-RPM-017); the stored pair stays. refused_at is when the first of the
-- pairs refused since the stored one was.
UPDATE rpm_remote_roots
   SET refused_at = COALESCE(refused_at, now()), refusal = sqlc.arg(refusal)::text, refusal_code = sqlc.arg(refusal_code)::text,
       refused_keys = sqlc.arg(refused_keys)::text[]
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text;

-- name: RpmRemoteClearRefusal :exec
-- Takes a refusal back once the upstream answers the stored pair again, only while the snapshot is of those bytes.
UPDATE rpm_remote_roots SET refused_at = NULL, refusal = '', refusal_code = '', refused_keys = '{}'
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text AND repomd_sha256 = sqlc.arg(repomd_sha256)::bytea;

-- name: RpmRemoteRootStates :many
-- What a remote holds of each root, by root, without the documents: the index state of a remote (api-and-ui.md R-API-090).
SELECT root, revision, (extract(epoch FROM fetched_at) * 1000000)::bigint AS fetched_us,
       COALESCE((extract(epoch FROM refused_at) * 1000000)::bigint, 0)::bigint AS refused_us, refusal, refusal_code, refused_keys,
       COALESCE((extract(epoch FROM went_back_at) * 1000000)::bigint, 0)::bigint AS went_back_us,
       COALESCE((extract(epoch FROM newest_at) * 1000000)::bigint, 0)::bigint AS newest_us
  FROM rpm_remote_roots
 WHERE repo_id = sqlc.arg(repo_id)::bigint
 ORDER BY root
 LIMIT sqlc.arg(lim)::int;

-- name: RpmRemoteRootKeys :exec
-- Records that the keys now in force verify the stored pair, only while the snapshot is of those bytes.
UPDATE rpm_remote_roots SET keys_sha256 = sqlc.arg(keys_sha256)::bytea, signed_by = sqlc.arg(signed_by)::text
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text AND repomd_sha256 = sqlc.arg(repomd_sha256)::bytea;

-- name: RpmRemoteUnparsed :many
-- The roots of a remote whose rows are not of their stored repomd.xml, for the job rpm-remote-parse (R-RPM-016). read_us is the time the
-- rows of a parse that starts now count for (rpm_remote_roots.parsed_at): the database's clock before the parse reads the primary, or,
-- where it is earlier, when the upstream confirmed the repomd.xml the root's snapshot is of, or that was fetched where the remote stores
-- another one by now, so that an invalidation of that document covers the rows too (R-REPO-048).
SELECT r.root, r.repomd, r.repomd_sha256,
       (extract(epoch FROM LEAST(clock_timestamp(), COALESCE((
         SELECT e.validated_at FROM remote_cache_entries e
          WHERE e.repo_id = r.repo_id AND e.kind = 'metadata' AND e.variant = '' AND e.blob_sha256 = r.repomd_sha256
            AND e.path = CASE WHEN r.root = '' THEN '' ELSE r.root || '/' END || 'repodata/repomd.xml'), r.fetched_at))) * 1000000)::bigint AS read_us
  FROM rpm_remote_roots r
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.parsed_sha256 IS DISTINCT FROM r.repomd_sha256
 ORDER BY r.root;

-- name: RpmRemoteDropPackages :exec
-- Drops the rows of a root before its parse writes them again.
DELETE FROM rpm_remote_packages WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text;

-- name: RpmRemotePutPackages :exec
-- Writes rows of a root, one statement for a batch of them; a path the batch lists twice keeps its first row.
INSERT INTO rpm_remote_packages (repo_id, root, path, name, evr, arch, size, checksum_type, checksum)
SELECT sqlc.arg(repo_id)::bigint, sqlc.arg(root)::text, (sqlc.arg(paths)::text[])[i], (sqlc.arg(names)::text[])[i],
       (sqlc.arg(evrs)::text[])[i], (sqlc.arg(archs)::text[])[i], (sqlc.arg(sizes)::bigint[])[i],
       (sqlc.arg(checksum_types)::text[])[i], (sqlc.arg(checksums)::bytea[])[i]
  FROM generate_series(1, cardinality(sqlc.arg(paths)::text[])) AS i
ON CONFLICT (repo_id, root, path) DO NOTHING;

-- name: RpmRemoteParsed :execrows
-- Records that the rows of a root are of the repomd.xml with this SHA-256, only while the snapshot is still of it. read_us is the time
-- they count for (RpmRemoteUnparsed), left_out the names of the packages that have no row, left_out_more whether
-- there are more than it holds (Q-RPM-9710).
UPDATE rpm_remote_roots
   SET parsed_sha256 = sqlc.arg(repomd_sha256)::bytea, packages = sqlc.arg(packages)::int, left_out = sqlc.arg(left_out)::text[],
       left_out_more = sqlc.arg(left_out_more)::boolean, parsed_at = to_timestamp(sqlc.arg(read_us)::bigint / 1000000.0)
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text AND repomd_sha256 = sqlc.arg(repomd_sha256)::bytea;

-- name: RpmRemoteDropRoots :exec
-- Drops the snapshots of roots whose repomd.xml the cache cleanup removed, and with them their rows (R-STOR-045).
DELETE FROM rpm_remote_roots WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = ANY(sqlc.arg(roots)::text[]);

-- name: RpmRemotePackageAt :many
-- The rows that name a path of the remote, at most one per root (R-RPM-016).
SELECT root, name, evr, arch, size, checksum_type, checksum FROM rpm_remote_packages
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text
 ORDER BY root;

-- name: RpmRemoteNameRows :many
-- The rows of a package name, of the roots named, of every root when none is named: the catalogue and the shadowing lookup (R-RPM-016,
-- R-RPM-018).
SELECT root, path, evr, arch, size FROM rpm_remote_packages
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text
   AND (cardinality(sqlc.arg(roots)::text[]) = 0 OR root = ANY(sqlc.arg(roots)::text[]))
 ORDER BY root, path
 LIMIT sqlc.arg(page_size)::int;

-- name: RpmRemoteSearch :many
-- At most lim names after after, by name, that match every pattern, of the rows of the roots named, of every root when none is: the
-- catalogue's search and a root's listing (R-RPM-016, Q-UI-2394). A pattern is a word as textfold.Pattern writes it (R-HA-013).
SELECT DISTINCT p.name
FROM rpm_remote_packages p
WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name > sqlc.arg(after)::text COLLATE "C"
  AND (cardinality(sqlc.arg(roots)::text[]) = 0 OR p.root = ANY(sqlc.arg(roots)::text[]))
  AND NOT EXISTS (SELECT 1 FROM unnest(sqlc.arg(patterns)::text[]) AS w(pattern) WHERE p.name !~ w.pattern)
ORDER BY p.name
LIMIT sqlc.arg(lim)::int;

-- name: RpmRemoteSignatures :many
-- The stored repomd.xml.asc of the roots of a remote that have one, by root, for the notice of a remote whose upstream signs while it
-- holds no upstream keys (api-and-ui.md Q-UI-2379). Reads no upstream.
SELECT root, signature::bytea AS signature FROM rpm_remote_roots
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND signature IS NOT NULL
 ORDER BY root
 LIMIT sqlc.arg(lim)::int;

-- name: RpmRemoteRootsParsed :many
-- Whether each named root of a remote has a snapshot and rows of it: the shadowing lookup asks before it trusts an absence (R-RPM-018).
-- A root the upstream does not serve counts as parsed, with no rows, until its recheck (Q-RPM-70) or an invalidation of the remote's
-- missing files that is newer than the asking, such as that of another credential or header, less the 5 s a replica's clock may differ
-- (invalidation.NegativeAllowance, R-REPO-028, R-REPO-045); it stores no document. parsed_us is the
-- time the rows count for, 0 for a root that was never parsed, whose rows then say nothing. renewed says that the remote stores another
-- repomd.xml than the snapshot's which it did not refuse: a request fetched it and has not taken the snapshot yet, or was cut before.
-- serves says that a row lists the name asked about, or that the parse left out a package of it, which has no row, or may have: where it
-- left out more names than it kept, every name counts (Q-RPM-9710). The state and the rows are of one snapshot, so a parse that ends
-- beside the question is either seen whole or not at all. False for the name "", which is no package's.
SELECT r.root, (r.parsed_sha256 IS NOT DISTINCT FROM r.repomd_sha256)::boolean AS parsed, true AS snapshot,
       COALESCE((extract(epoch FROM r.parsed_at) * 1000000)::bigint, 0)::bigint AS parsed_us,
       (r.refused_at IS NULL AND EXISTS (
         SELECT 1 FROM remote_cache_entries e
          WHERE e.repo_id = r.repo_id AND e.kind = 'metadata' AND e.variant = '' AND e.blob_sha256 <> r.repomd_sha256
            AND e.path = CASE WHEN r.root = '' THEN '' ELSE r.root || '/' END || 'repodata/repomd.xml'))::boolean AS renewed,
       (sqlc.arg(name)::text <> '' AND (r.left_out_more OR sqlc.arg(name)::text = ANY(r.left_out) OR EXISTS (
         SELECT 1 FROM rpm_remote_packages p WHERE p.repo_id = r.repo_id AND p.root = r.root AND p.name = sqlc.arg(name)::text)))::boolean AS serves
  FROM rpm_remote_roots r
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND (cardinality(sqlc.arg(roots)::text[]) = 0 OR r.root = ANY(sqlc.arg(roots)::text[]))
UNION ALL
SELECT root, true AS parsed, false AS snapshot, 0::bigint AS parsed_us, false AS renewed, false AS serves
  FROM rpm_remote_absent_roots a
 WHERE a.repo_id = sqlc.arg(repo_id)::bigint AND (cardinality(sqlc.arg(roots)::text[]) = 0 OR a.root = ANY(sqlc.arg(roots)::text[]))
   AND a.recheck_at > now()
   AND NOT EXISTS (
         SELECT 1 FROM remote_cache_invalidations i
          WHERE i.repo_id = a.repo_id AND i.scope IN ('negative', 'all') AND i.created_at > a.checked_at - interval '5 seconds'
            AND (i.prefix = ''
                 OR starts_with((CASE WHEN a.root = '' THEN '' ELSE a.root || '/' END || 'repodata/repomd.xml/') COLLATE "C", i.prefix || '/')))
 ORDER BY root;

-- name: RpmRemoteStoresAny :one
-- Whether a remote stores a file at one of the paths, as an artifact or as a document of the period: the indexes a root's repomd.xml names,
-- for the shadowing lookup of an offline remote (R-RPM-018, Q-RPM-200).
SELECT (EXISTS (SELECT 1 FROM remote_cache_entries e
                 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.kind = 'metadata' AND e.path = ANY(sqlc.arg(paths)::text[]))
     OR EXISTS (SELECT 1 FROM items i
                 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.trashed_at IS NULL AND i.kind = 'file'
                   AND i.path = ANY(sqlc.arg(paths)::text[])))::boolean;

-- name: RpmRemoteHoldsName :one
-- Whether a remote holds a live package file of a name below one of the roots (an empty root is the whole tree), whether or not a
-- row names it (Q-RPM-201).
SELECT EXISTS (
  SELECT 1
    FROM packages p
    JOIN package_versions v ON v.package_id = p.id AND v.trashed_at IS NULL
    JOIN items i ON i.version_id = v.id AND i.trashed_at IS NULL AND i.kind = 'file'
   WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text
     AND EXISTS (SELECT 1 FROM unnest(sqlc.arg(roots)::text[]) AS r(root) WHERE r.root = '' OR starts_with(i.path, r.root || '/'))
)::boolean;

-- name: RpmRemoteStoredMismatches :many
-- The package files a remote stored below a root whose bytes are not what the root's rows name (R-RPM-016): the parse removes them.
SELECT i.path FROM items i
  JOIN rpm_remote_packages p ON p.repo_id = i.repo_id AND p.path = i.path
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND p.root = sqlc.arg(root)::text AND i.kind = 'file' AND i.trashed_at IS NULL
   AND p.checksum_type = 'sha256' AND i.blob_sha256 IS DISTINCT FROM p.checksum
 ORDER BY i.path;

-- name: RpmRemoteRepo :many
-- The class, format, key and project of a repository, for the job rpm-remote-parse.
SELECT r.class::text AS class, r.format::text AS format, r.key::text AS key, p.key::text AS project
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE r.id = sqlc.arg(repo_id)::bigint;

-- name: RpmRemoteDropRepo :exec
-- A restore without the remote caches drops the snapshots of a remote, and with them their rows (R-BAK-008); so does another upstream
-- address (R-RPM-018).
DELETE FROM rpm_remote_roots WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: RpmDescribeFiles :many
-- The live package files a remote repository cached of a package that the reader has not read (R-RPM-026): the files of its live versions
-- without a row of their bytes, for the job rpm-remote-describe.
SELECT i.id AS item_id, i.path::text AS path, i.blob_sha256::bytea AS sha256, i.size::bigint AS size
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id AND r.class = 'remote' AND r.format = 'rpm'
  JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
  JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NULL AND i.kind = 'file' AND i.blob_sha256 IS NOT NULL
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(package)::text
   AND NOT EXISTS (SELECT 1 FROM rpm_remote_descriptions d
                    WHERE d.item_id = i.id AND d.sha256 = i.blob_sha256 AND d.reader = sqlc.arg(reader)::int)
 ORDER BY i.id;

-- name: RpmPutDescription :execrows
-- The description of the bytes of a cached package file (R-RPM-026), NULL entries for a header Quader does not read. A file that was
-- removed meanwhile gets none.
INSERT INTO rpm_remote_descriptions (item_id, repo_id, sha256, reader, arch, source, primary_xml, other_xml)
SELECT i.id, i.repo_id, sqlc.arg(sha256)::bytea, sqlc.arg(reader)::int, sqlc.arg(arch)::text, sqlc.arg(source)::boolean,
       sqlc.narg(primary_xml)::bytea, sqlc.narg(other_xml)::bytea
  FROM items i WHERE i.id = sqlc.arg(item_id)::bigint AND i.trashed_at IS NULL
ON CONFLICT (item_id) DO UPDATE
   SET sha256 = EXCLUDED.sha256, reader = EXCLUDED.reader, arch = EXCLUDED.arch, source = EXCLUDED.source,
       primary_xml = EXCLUDED.primary_xml, other_xml = EXCLUDED.other_xml;

-- name: RpmForgetUnreadDescription :exec
-- Drops the row without entries of a file that is stored again, or read again by another release (storage.md Q-STOR-8750), so that the
-- job reads its header again.
DELETE FROM rpm_remote_descriptions WHERE item_id = sqlc.arg(item_id)::bigint AND primary_xml IS NULL;

-- name: RpmUndescribedPackages :many
-- The packages of rpm remote repositories after the cursor (by package id) that hold a live package file the reader has not read
-- (R-RPM-026): what the task describe queues the job rpm-remote-describe for, at most row_limit of them.
SELECT p.id, p.repo_id, p.name
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id AND r.class = 'remote' AND r.format = 'rpm'
 WHERE p.id > sqlc.arg(after)::bigint
   AND EXISTS (SELECT 1
                 FROM package_versions pv
                 JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NULL AND i.kind = 'file' AND i.blob_sha256 IS NOT NULL
                WHERE pv.package_id = p.id AND pv.trashed_at IS NULL
                  AND NOT EXISTS (SELECT 1 FROM rpm_remote_descriptions d
                                   WHERE d.item_id = i.id AND d.sha256 = i.blob_sha256 AND d.reader = sqlc.arg(reader)::int))
 ORDER BY p.id
 LIMIT sqlc.arg(row_limit)::int;
