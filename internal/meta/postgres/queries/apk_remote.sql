-- The statements of the remote class of the apk format (internal/formatdata/apk; formats/alpine.md R-APK-015 to R-APK-017): the record
-- of a stored upstream index with the keys that verified it, the rows of the packages it lists, what the check of a fetched package
-- reads and what the mirror lists.

-- name: ApkRemoteIndex :many
-- The record of a stored upstream index.
SELECT dir, doc_sha256, keys_sha256 FROM apk_remote_indexes
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text;

-- name: ApkRemotePutIndex :exec
-- Records a stored upstream index; its entries are written next, after the old ones went with ApkRemoteDropEntries.
INSERT INTO apk_remote_indexes (repo_id, path, dir, doc_sha256, keys_sha256)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(path)::text, sqlc.arg(dir)::text, sqlc.arg(doc_sha256)::bytea, sqlc.arg(keys_sha256)::bytea)
ON CONFLICT (repo_id, path) DO UPDATE SET dir = EXCLUDED.dir, doc_sha256 = EXCLUDED.doc_sha256, keys_sha256 = EXCLUDED.keys_sha256;

-- name: ApkRemoteSetIndexKeys :execrows
-- Records that the keys now in force verify the stored bytes of an index (R-APK-016): only while the record is of those bytes.
UPDATE apk_remote_indexes SET keys_sha256 = sqlc.arg(keys_sha256)::bytea
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text AND doc_sha256 = sqlc.arg(doc_sha256)::bytea;

-- name: ApkRemoteDropEntries :exec
-- Drops the entries of an index before its fill writes them again.
DELETE FROM apk_remote_entries WHERE repo_id = sqlc.arg(repo_id)::bigint AND index_path = sqlc.arg(index_path)::text;

-- name: ApkRemotePutEntries :exec
-- Writes the entries of an index, one statement for a batch of them.
INSERT INTO apk_remote_entries (repo_id, index_path, dir, name, version, package_arch, identity, size, origin)
SELECT sqlc.arg(repo_id)::bigint, sqlc.arg(index_path)::text, sqlc.arg(dir)::text, (sqlc.arg(names)::text[])[i],
       (sqlc.arg(versions)::text[])[i], (sqlc.arg(package_archs)::text[])[i], (sqlc.arg(identities)::bytea[])[i],
       (sqlc.arg(sizes)::bigint[])[i], (sqlc.arg(origins)::text[])[i]
  FROM generate_series(1, cardinality(sqlc.arg(names)::text[])) AS i
ON CONFLICT (repo_id, index_path, name, version) DO NOTHING;

-- name: ApkRemoteDropIndexes :exec
-- Drops the records of upstream indexes the cache cleanup removed, and with them their entries (R-STOR-045).
DELETE FROM apk_remote_indexes WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = ANY(sqlc.arg(paths)::text[]);

-- name: ApkRemoteFileEntries :many
-- The entries of a directory's stored indexes that name a package file, of the indexes the keys whose hash is keys_sha256 verified
-- (R-APK-015, R-APK-016).
SELECT e.index_path, e.package_arch, e.identity, e.size
  FROM apk_remote_entries e
  JOIN apk_remote_indexes i ON i.repo_id = e.repo_id AND i.path = e.index_path
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.dir = sqlc.arg(dir)::text AND e.name = sqlc.arg(name)::text
   AND e.version = sqlc.arg(version)::text AND i.keys_sha256 = sqlc.arg(keys_sha256)::bytea
 ORDER BY e.index_path;

-- name: ApkRemoteDirs :many
-- The directories of a remote's stored upstream indexes, by name: those whose index the remote read (remote-curation.md Q-UI-2394).
SELECT DISTINCT dir FROM apk_remote_indexes WHERE repo_id = sqlc.arg(repo_id)::bigint ORDER BY dir;

-- name: ApkRemoteIndexPaths :many
-- The paths of a remote's stored upstream indexes, by name: what the shadowing check goes by of a directory (R-APK-019).
SELECT path FROM apk_remote_indexes WHERE repo_id = sqlc.arg(repo_id)::bigint ORDER BY path;

-- name: ApkRemoteNames :many
-- A page of the package names the stored indexes of the directories list, after a name (R-APK-017).
SELECT DISTINCT name FROM apk_remote_entries
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = ANY(sqlc.arg(dirs)::text[]) AND name > sqlc.arg(after)::text
 ORDER BY name
 LIMIT sqlc.arg(page_size)::int;

-- name: ApkRemoteSearch :many
-- At most lim names after after, by name, that match every pattern, of the stored indexes of the directories, of every stored index
-- when none is named: the upstream catalogue's search (R-APK-017). A pattern is a word as textfold.Pattern writes it (R-HA-013).
SELECT DISTINCT e.name
FROM apk_remote_entries e
WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.name > sqlc.arg(after)::text COLLATE "C"
  AND (cardinality(sqlc.arg(dirs)::text[]) = 0 OR e.dir = ANY(sqlc.arg(dirs)::text[]))
  AND NOT EXISTS (SELECT 1 FROM unnest(sqlc.arg(patterns)::text[]) AS w(pattern) WHERE e.name !~ w.pattern)
ORDER BY e.name
LIMIT sqlc.arg(lim)::int;

-- name: ApkRemoteNameEntries :many
-- The entries of a package name in the stored indexes of the directories, every directory when none is named (R-APK-017).
SELECT dir, version, size FROM apk_remote_entries
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text
   AND (cardinality(sqlc.arg(dirs)::text[]) = 0 OR dir = ANY(sqlc.arg(dirs)::text[]))
 ORDER BY dir, version;

-- name: BackupApkDeleteRemoteRows :exec
-- The records of a remote's stored indexes, after a restore that left the remote caches out (R-BAK-008).
DELETE FROM apk_remote_indexes WHERE repo_id = sqlc.arg(repo_id)::bigint;
