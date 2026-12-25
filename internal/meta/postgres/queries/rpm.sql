-- The statements of the rpm data port (internal/formatdata/rpm; formats/rpm.md R-RPM-009, R-RPM-010, R-RPM-013): the row of a package
-- file an upload writes with its frames, its move to the trash and back, the <NEVRA> of a root, the files of a version, a package's stored
-- versions, and the change mark of a key change. The triggers of migration 00361 mark a root changed with every change of its live rows and
-- keep the sums of what it lists.

-- name: RpmPackage :many
-- The row of a path, in any state, without its frames.
SELECT item_id, repo_id, version_id, path, root, name, evr, arch, nevra, source, source_rpm, sha256, size, state
FROM rpm_packages
WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text;

-- name: RpmTrashedPackage :many
-- The row of an item in the trash, without its frames.
SELECT item_id, repo_id, version_id, path, root, name, evr, arch, nevra, source, source_rpm, sha256, size, state
FROM rpm_packages
WHERE repo_id = sqlc.arg(repo_id)::bigint AND item_id = sqlc.arg(item_id)::bigint AND state = 'trashed';

-- name: RpmNEVRAPath :many
-- The path of the live package of a root with a <NEVRA> (R-RPM-010).
SELECT path
FROM rpm_packages
WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text AND nevra = sqlc.arg(nevra)::text AND state = 'live';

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
-- What the live packages of a repository's roots list together, as the triggers of migration 00361 keep it: of one root, or of all.
SELECT root, packages, primary_bytes, filelists_bytes, other_bytes, kept_bytes, primary_frame_bytes, filelists_frame_bytes, other_frame_bytes
  FROM rpm_roots
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND (sqlc.narg(root)::text IS NULL OR root = sqlc.narg(root)::text)
 ORDER BY root;

-- name: RpmSetState :many
-- Moves the row of an item to the trash or back (R-RPM-013); returns its root when it had one.
UPDATE rpm_packages
   SET state = sqlc.arg(state)::text
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND item_id = sqlc.arg(item_id)::bigint
RETURNING root;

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
-- The live rows of package versions with the frames the version screens read (R-RPM-026), by version, architecture and path.
SELECT version_id, path, root, arch, source, sha256, size, primary_xml, other_xml
FROM rpm_packages
WHERE version_id = ANY(sqlc.arg(version_ids)::bigint[]) AND state = 'live'
ORDER BY version_id, arch, path;

-- name: RpmRaiseChangeSeq :exec
-- Marks every root of a repository changed: its keys changed, so the next build signs with the keys now in force (R-RPM-007).
UPDATE rpm_roots SET change_seq = change_seq + 1, dirty_since = COALESCE(dirty_since, now()) WHERE repo_id = sqlc.arg(repo_id)::bigint;
