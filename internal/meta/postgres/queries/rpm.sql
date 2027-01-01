-- The statements of the rpm data port (internal/formatdata/rpm; formats/rpm.md R-RPM-009, R-RPM-010, R-RPM-013): the row of a package
-- file an upload writes with its frames, its move to the trash and back, the <NEVRA> of a root, the files of a version, a package's stored
-- versions, and the change mark of a key change. The triggers of migration 00412 mark a root changed with every change of its live rows and
-- keep the sums of what it lists.

-- name: RpmPackage :many
-- The row of a path, in any state, without its frames.
SELECT item_id, repo_id, version_id, path, root, name, evr, arch, nevra, source, source_rpm, sha256, size, state
FROM rpm_packages
WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text;

-- name: RpmPathVersions :many
-- The names and the <EVR>s the rows of a page of paths give (R-RPM-029): of a local repository's packages, in any state, of what the
-- parsed lists of a remote name, where a path can have a row per root, and of a live file without either, a package a remote stores and its
-- lists name no longer, the version it was stored with (Q-RPM-114800).
SELECT path, name, evr
  FROM rpm_packages
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = ANY(sqlc.arg(paths)::text[])
UNION ALL
SELECT path, name, evr
  FROM rpm_remote_packages
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = ANY(sqlc.arg(paths)::text[])
UNION ALL
SELECT i.path, k.name, v.version AS evr
  FROM items i
  JOIN package_versions v ON v.id = i.version_id
  JOIN packages k ON k.id = v.package_id
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.path = ANY(sqlc.arg(paths)::text[]) AND i.trashed_at IS NULL AND i.kind = 'file'
   AND NOT EXISTS (SELECT 1 FROM rpm_packages p WHERE p.repo_id = i.repo_id AND p.path = i.path)
   AND NOT EXISTS (SELECT 1 FROM rpm_remote_packages r WHERE r.repo_id = i.repo_id AND r.path = i.path);

-- name: RpmTrashedPackage :many
-- The row of an item in the trash, without its frames.
SELECT item_id, repo_id, version_id, path, root, name, evr, arch, nevra, source, source_rpm, sha256, size, state
FROM rpm_packages
WHERE repo_id = sqlc.arg(repo_id)::bigint AND item_id = sqlc.arg(item_id)::bigint AND state = 'trashed';

-- name: RpmNEVRAPath :many
-- The path of the live package with a <NEVRA> that lies in a root, or will once the move of a change of the folder depth has reached it
-- (R-RPM-010, Q-RPM-35380): a row below the root that still stands in a root of an earlier depth. Without such a move no other root of
-- the repository lies above or below this one, and the first arm of the array is all of it.
SELECT path
FROM rpm_packages
WHERE repo_id = sqlc.arg(repo_id)::bigint AND nevra = sqlc.arg(nevra)::text AND state = 'live'
  AND root = ANY(ARRAY(SELECT sqlc.arg(root)::text
                       UNION ALL
                       SELECT r.root FROM rpm_roots r
                        WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.packages > 0
                          AND (sqlc.arg(root)::text = '' OR r.root = '' OR starts_with(r.root, sqlc.arg(root)::text || '/')
                               OR starts_with(sqlc.arg(root)::text, r.root || '/'))))
  AND (sqlc.arg(root)::text = '' OR starts_with(path, sqlc.arg(root)::text || '/'));

-- name: RpmPutPackage :exec
-- Records a stored package file as live with its frames and the sizes of its entries (R-RPM-009, Q-RPM-4250).
INSERT INTO rpm_packages (item_id, repo_id, version_id, path, root, name, evr, arch, nevra, source, source_rpm, sha256, size,
                          primary_xml, filelists_xml, other_xml, primary_bytes, filelists_bytes, other_bytes, kept_bytes)
VALUES (sqlc.arg(item_id)::bigint, sqlc.arg(repo_id)::bigint, sqlc.arg(version_id)::bigint, sqlc.arg(path)::text,
        sqlc.arg(root)::text, sqlc.arg(name)::text, sqlc.arg(evr)::text, sqlc.arg(arch)::text, sqlc.arg(nevra)::text,
        sqlc.arg(source)::boolean, sqlc.arg(source_rpm)::text, sqlc.arg(sha256)::bytea, sqlc.arg(size)::bigint,
        sqlc.arg(primary_xml)::bytea, sqlc.arg(filelists_xml)::bytea, sqlc.arg(other_xml)::bytea,
        sqlc.arg(primary_bytes)::bigint, sqlc.arg(filelists_bytes)::bigint, sqlc.arg(other_bytes)::bigint, sqlc.arg(kept_bytes)::bigint);

-- name: RpmRootSums :many
-- What the live packages of a root list together, as the triggers of migration 00412 keep it, and what those of the roots above and below
-- it list: these hold packages only while the move of a change of the folder depth has not reached them, which it takes to this root
-- (Q-RPM-35380). One statement, so a package that moves meanwhile counts once.
SELECT root, packages, primary_bytes, filelists_bytes, other_bytes, kept_bytes, primary_frame_bytes, filelists_frame_bytes, other_frame_bytes
  FROM rpm_roots
 WHERE repo_id = sqlc.arg(repo_id)::bigint
   AND (root = sqlc.arg(root)::text
        OR packages > 0 AND (sqlc.arg(root)::text = '' OR root = '' OR starts_with(root, sqlc.arg(root)::text || '/')
                             OR starts_with(sqlc.arg(root)::text, root || '/')))
 ORDER BY root;

-- name: RpmRootSumsMoving :one
-- What a root will list once a move has ended, counted row by row: read only where RpmRootSums, which counts a root above this one whole,
-- would refuse a package. A row counts with the location it will have, longer or shorter by shift; its frame never as shorter.
SELECT count(*)::bigint AS packages, COALESCE(sum(m.primary_bytes + m.shift), 0)::bigint AS primary_bytes,
       COALESCE(sum(m.filelists_bytes), 0)::bigint AS filelists_bytes, COALESCE(sum(m.other_bytes), 0)::bigint AS other_bytes,
       COALESCE(sum(m.kept_bytes + m.shift), 0)::bigint AS kept_bytes,
       COALESCE(sum(m.primary_frame + GREATEST(m.shift, 0)), 0)::bigint AS primary_frame_bytes,
       COALESCE(sum(m.filelists_frame), 0)::bigint AS filelists_frame_bytes, COALESCE(sum(m.other_frame), 0)::bigint AS other_frame_bytes
  FROM (SELECT p.primary_bytes, p.filelists_bytes, p.other_bytes, p.kept_bytes, octet_length(p.primary_xml) AS primary_frame,
               octet_length(p.filelists_xml) AS filelists_frame, octet_length(p.other_xml) AS other_frame,
               CASE WHEN p.root = '' THEN 0 ELSE octet_length(p.root) + 1 END
                 - CASE WHEN sqlc.arg(root)::text = '' THEN 0 ELSE octet_length(sqlc.arg(root)::text) + 1 END AS shift
          FROM rpm_packages p
         WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.state = 'live'
           AND (sqlc.arg(root)::text = '' OR starts_with(p.path, sqlc.arg(root)::text || '/'))) m;

-- name: RpmSetState :many
-- Moves the row of an item to the trash or back (R-RPM-013); returns its root and what it counts there when it had one.
UPDATE rpm_packages
   SET state = sqlc.arg(state)::text
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND item_id = sqlc.arg(item_id)::bigint
RETURNING root, primary_bytes, filelists_bytes, other_bytes, kept_bytes, octet_length(primary_xml)::bigint AS primary_frame,
          octet_length(filelists_xml)::bigint AS filelists_frame, octet_length(other_xml)::bigint AS other_frame;

-- name: RpmDropPackages :exec
-- Drops the rows of items removed for good; the items' foreign key has taken them already in the removal's transaction.
DELETE FROM rpm_packages WHERE repo_id = sqlc.arg(repo_id)::bigint AND item_id = ANY(sqlc.arg(item_ids)::bigint[]);

-- name: RpmVersionFiles :one
-- The files of a package version, live and in the trash (R-RPM-013).
SELECT count(*) FILTER (WHERE state = 'live')::bigint AS live, count(*) FILTER (WHERE state = 'trashed')::bigint AS trashed
FROM rpm_packages
WHERE version_id = sqlc.arg(version_id)::bigint;

-- name: RpmStoredVersions :many
-- The versions of a package with a live file, the newest upload first.
SELECT evr
FROM rpm_packages
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND state = 'live'
GROUP BY evr
ORDER BY max(stored_at) DESC, evr
LIMIT sqlc.arg(max_rows)::bigint;

-- name: RpmDescribe :many
-- The live files of package versions the version screens describe (R-RPM-026), by version, architecture and path: a local repository's
-- from its packages, a remote's from the descriptions of the files it cached. A cached file without entries is none.
SELECT item_id, version_id, path, root, arch, source, sha256, size
  FROM rpm_packages
 WHERE version_id = ANY(sqlc.arg(version_ids)::bigint[]) AND state = 'live'
UNION ALL
SELECT i.id, i.version_id, i.path::text, ''::text, d.arch, d.source, d.sha256, COALESCE(i.size, 0)
  FROM items i
  JOIN rpm_remote_descriptions d ON d.item_id = i.id AND d.sha256 = i.blob_sha256 AND d.primary_xml IS NOT NULL
 WHERE i.version_id = ANY(sqlc.arg(version_ids)::bigint[]) AND i.trashed_at IS NULL
 ORDER BY version_id, arch, path;

-- name: RpmDescribeFrames :many
-- The primary frames of the files that describe a version, by their items (R-RPM-026), and the other frames where they are asked for: a
-- version's page alone shows the changelog.
SELECT item_id, primary_xml, (CASE WHEN sqlc.arg(other)::boolean THEN other_xml END)::bytea AS other_xml
  FROM rpm_packages
 WHERE item_id = ANY(sqlc.arg(item_ids)::bigint[]) AND state = 'live'
UNION ALL
SELECT d.item_id, d.primary_xml, (CASE WHEN sqlc.arg(other)::boolean THEN d.other_xml END)::bytea
  FROM rpm_remote_descriptions d
 WHERE d.item_id = ANY(sqlc.arg(item_ids)::bigint[]) AND d.primary_xml IS NOT NULL;

-- name: RpmScriptFiles :many
-- The live package files of a version of a local or a remote repository by their path, with the architecture the header of each says, empty
-- for a cached file whose header is not described, and whether its scripts are read and it has none (R-RPM-8530).
SELECT i.path::text AS path, COALESCE(p.arch, d.arch, '')::text AS arch, COALESCE(p.source, d.source, false)::boolean AS source,
       (COALESCE(sr.state = 'read', false) AND NOT EXISTS (SELECT 1 FROM item_scripts s WHERE s.item_id = i.id))::boolean AS no_scripts
  FROM packages k
  JOIN package_versions v ON v.package_id = k.id AND v.version = sqlc.arg(version)::text AND v.trashed_at IS NULL
  JOIN items i ON i.version_id = v.id AND i.trashed_at IS NULL AND i.kind = 'file'
  LEFT JOIN rpm_packages p ON p.item_id = i.id
  LEFT JOIN rpm_remote_descriptions d ON d.item_id = i.id AND d.sha256 = i.blob_sha256
  LEFT JOIN item_script_reads sr ON sr.item_id = i.id AND sr.sha256 IS NOT DISTINCT FROM i.blob_sha256
 WHERE k.repo_id = sqlc.arg(repo_id)::bigint AND k.name = sqlc.arg(package)::text
 ORDER BY i.path;

-- name: RpmRaiseChangeSeq :exec
-- Marks every root of a repository changed: its keys changed, so the next build signs with the keys now in force (R-RPM-007).
UPDATE rpm_roots SET change_seq = change_seq + 1, dirty_since = COALESCE(dirty_since, now()) WHERE repo_id = sqlc.arg(repo_id)::bigint;
