-- The statements of the CRAN data port (internal/formatdata/cran; formats/cran.md R-CRAN-003, R-CRAN-008, R-CRAN-010 to R-CRAN-012): the
-- row of a package file an upload writes, the version a directory holds once, the one spelling of a name, the revision of a contrib
-- directory every commit raises, and a package's stored versions. Names, versions and file names are as the DESCRIPTION writes them; a
-- digest travels as bytea.

-- name: CranVersionFile :many
-- The row of the version a directory holds of a name that R holds equal to the one given, by its canonical form, in any state
-- (R-CRAN-012, Q-CRAN-15).
SELECT item_id, repo_id, dir, file, name, version, version_canon, sha256, md5, size, built, description, stored_at, state
FROM cran_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text AND name = sqlc.arg(name)::text
  AND version_canon = sqlc.arg(version_canon)::text;

-- name: CranPutFile :exec
-- Records a stored package file as live (R-CRAN-010, R-CRAN-011).
INSERT INTO cran_files (item_id, repo_id, dir, file, name, version, version_canon, sha256, md5, size, built, description)
VALUES (sqlc.arg(item_id)::bigint, sqlc.arg(repo_id)::bigint, sqlc.arg(dir)::text, sqlc.arg(file)::text, sqlc.arg(name)::text,
        sqlc.arg(version)::text, sqlc.arg(version_canon)::text, sqlc.arg(sha256)::bytea, sqlc.arg(md5)::bytea, sqlc.arg(size)::bigint,
        sqlc.arg(built)::text, sqlc.arg(description)::bytea);

-- name: CranLockName :one
-- Takes the row of a name's folded spelling (R's names are ASCII, which the data port folds to lower case), writing it with the
-- spelling given when the repository holds none, and returns the spelling it holds; the row lock it takes is held until the transaction
-- ends (R-CRAN-003).
INSERT INTO cran_names AS n (repo_id, name_fold, name)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name_fold)::text, sqlc.arg(name)::text)
ON CONFLICT (repo_id, name_fold) DO UPDATE SET name = n.name
RETURNING name;

-- name: CranSpelling :many
-- The spelling of a name, ignoring case, under which the repository keeps a file, live or in the trash (R-CRAN-003).
SELECT n.name
FROM cran_names n
WHERE n.repo_id = sqlc.arg(repo_id)::bigint AND n.name_fold = sqlc.arg(name_fold)::text
  AND EXISTS (SELECT 1 FROM cran_files f WHERE f.repo_id = n.repo_id AND f.name = n.name);

-- name: CranNameKept :one
-- Whether a file of the spelling is in the repository, live or in the trash.
SELECT EXISTS (SELECT 1 FROM cran_files WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text)::boolean;

-- name: CranRespell :exec
-- Gives a folded name the spelling given, for a name whose earlier spelling keeps no file.
UPDATE cran_names SET name = sqlc.arg(name)::text
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text;

-- name: CranRaiseRevision :one
-- Raises the revision of a contrib directory, creating its row at 1; the row lock it takes is held until the transaction ends
-- (R-CRAN-008).
INSERT INTO cran_directories AS d (repo_id, dir)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(dir)::text)
ON CONFLICT (repo_id, dir) DO UPDATE SET revision = d.revision + 1, changed_at = now()
RETURNING revision, changed_at;

-- name: CranStoredVersions :many
-- At most max_rows versions of a package that hold a live file, the newest upload first: of the versions R holds equal, the spelling of
-- the first file stored, which made the package version.
SELECT v.version::text AS version
FROM (SELECT (array_agg(version ORDER BY stored_at, item_id))[1] AS version, max(stored_at) AS stored_at
        FROM cran_files
       WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND state = 'live'
       GROUP BY version_canon) v
ORDER BY v.stored_at DESC, v.version
LIMIT sqlc.arg(max_rows)::bigint;

-- name: CranDirectoryRevision :many
-- The revision of a contrib directory (R-CRAN-008): no row for a directory nothing was ever written to.
SELECT revision, changed_at
FROM cran_directories
WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text;

-- name: CranDirectoryFiles :many
-- The files of a contrib directory an index lists from, with the revision they were read at, in one statement (R-CRAN-008, R-CRAN-009):
-- no row for a directory without a revision; one row without a file for a directory without a live file; else one row per file whose
-- item is live in the repository (not in the trash, not moved away), by name and item. The row without a file has item 0, so every
-- column scans without a null type. Read as the rows arrive through CranDirectoryFilesSQL.
WITH rev AS (
    SELECT revision, changed_at FROM cran_directories WHERE repo_id = sqlc.arg(repo_id)::bigint AND dir = sqlc.arg(dir)::text
)
SELECT rev.revision, rev.changed_at, COALESCE(f.item_id, 0)::bigint AS item_id, COALESCE(f.file, '')::text AS file,
       COALESCE(f.name, '')::text AS name, COALESCE(f.version, '')::text AS version, f.sha256, f.md5,
       COALESCE(f.size, 0)::bigint AS size, COALESCE(f.built, '')::text AS built, f.description,
       COALESCE(f.stored_at, rev.changed_at)::timestamptz AS stored_at
FROM rev
LEFT JOIN (cran_files f JOIN items i ON i.id = f.item_id AND i.repo_id = f.repo_id AND i.trashed_at IS NULL)
       ON f.repo_id = sqlc.arg(repo_id)::bigint AND f.dir = sqlc.arg(dir)::text AND f.state = 'live'
ORDER BY f.name, f.item_id;

-- name: CranNameFiles :many
-- The files of a name in a contrib directory whose items are live, oldest first (R-CRAN-009): which of them is the newest decides
-- whether a file is served below Archive/.
SELECT f.item_id, f.file, f.version, f.size, f.stored_at
FROM cran_files f
JOIN items i ON i.id = f.item_id AND i.repo_id = f.repo_id AND i.trashed_at IS NULL
WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.dir = sqlc.arg(dir)::text AND f.name = sqlc.arg(name)::text AND f.state = 'live'
ORDER BY f.stored_at, f.item_id;

-- name: CranSetFileState :exec
-- Moves the rows of package files to the trash with their items, or brings them back with them (R-CRAN-014): the once-rule still holds
-- a version in the trash (Q-CRAN-15).
UPDATE cran_files SET state = sqlc.arg(state)::text
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND item_id = ANY(sqlc.arg(item_ids)::bigint[]);

-- name: CranRemoveFiles :exec
-- Removes the rows of package files removed for good (R-CRAN-014): the items' cascade takes them as well, so a row already gone is no
-- error. The version is free for an upload of any bytes again (R-CRAN-012).
DELETE FROM cran_files WHERE repo_id = sqlc.arg(repo_id)::bigint AND item_id = ANY(sqlc.arg(item_ids)::bigint[]);

-- name: CranVersionCounts :one
-- The files of a version in every directory, as R holds versions equal, live and in the trash (R-CRAN-014): a version without a live
-- file goes, to the trash while one of its files lies there.
SELECT count(*) FILTER (WHERE state = 'live')::bigint AS live, count(*) FILTER (WHERE state = 'trashed')::bigint AS trashed
FROM cran_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version_canon = sqlc.arg(version_canon)::text;

-- name: CranFileByItem :many
-- The row of a package file by its item, in any state: the source of a copy (R-CRAN-014).
SELECT item_id, repo_id, dir, file, name, version, version_canon, sha256, md5, size, built, description, stored_at, state
FROM cran_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND item_id = sqlc.arg(item_id)::bigint;

-- name: CranRemoteIndexes :many
-- The package lists a remote stores (R-CRAN-019, the shadowing check): one per contrib directory, its PACKAGES.gz, else its PACKAGES,
-- with the blob, its size and whether a read found its bytes lost; the source list first. A copy the upstream deleted is still served and
-- counts (R-REPO-029), but not one whose bytes are lost as well: no client gets it, nobody can store it again, and the directory's other
-- file takes its place. An absence is no row of this table.
SELECT DISTINCT ON (e.path NOT LIKE 'src/%', regexp_replace(e.path, '/[^/]*$', '')) e.path, e.blob_sha256, b.size,
       (b.content_status <> 'ok')::boolean AS lost
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.variant = '' AND e.kind = 'metadata'
   AND (e.upstream_gone_at IS NULL OR b.content_status = 'ok')
   AND e.path ~ '^(src/contrib|bin/.+/contrib/[^/]+)/PACKAGES(\.gz)?$'
 ORDER BY e.path NOT LIKE 'src/%', regexp_replace(e.path, '/[^/]*$', ''), e.path DESC;
