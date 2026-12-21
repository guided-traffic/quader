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
