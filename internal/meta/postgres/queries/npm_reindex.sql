-- The reindex of an npm repository (internal/formatdata/npm/reindex.go; formats/npm.md R-NPM-035, R-REPO-016): the job npm-reindex walks
-- the packages of a local repository in packages.id order, reads the stored tarball of every live version outside a transaction and
-- rewrites what a publish read from it where it differs. A step's writes are one short transaction under the packages' row locks; its
-- checkpoint is the last package ID it wrote.

-- name: NPMReindexRepository :many
-- The class of the npm repository a reindex names; another format's repository finds nothing.
SELECT r.class::text AS class
  FROM repositories r
 WHERE r.id = sqlc.arg(repo_id)::bigint AND r.format = 'npm';

-- name: NPMReindexCount :one
-- The packages of a repository that have their npm row: the total of the job's progress.
SELECT count(*)::bigint
  FROM npm_packages n
 WHERE n.repo_id = sqlc.arg(repo_id)::bigint;

-- name: NPMReindexPackages :many
-- The next packages of a repository after the cursor, in packages.id order, at most row_limit: the walk of the job.
SELECT p.id, p.name
  FROM packages p
  JOIN npm_packages n ON n.package_id = p.id
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint
   AND p.id > sqlc.arg(after)::bigint
 ORDER BY p.id
 LIMIT sqlc.arg(row_limit)::int;

-- name: NPMReindexVersions :many
-- The live versions of a package (neither trashed nor tombstoned), in publish order: what the reindex compares of each (the columns a
-- publish read from the tarball, the SHA-256 of the README rather than its text, and the server's members of the stored manifest as
-- text, empty where absent) and the blob of its tarball, the lead item; a version whose tarball item is gone has no blob (an empty
-- digest and size 0).
SELECT pv.id AS version_id,
       pv.version,
       nv.integrity,
       nv.file_count::bigint AS file_count,
       nv.unpacked_size,
       nv.has_install_script,
       nv.has_shrinkwrap,
       sha256(convert_to(COALESCE(nv.readme, ''), 'UTF8'))::bytea AS readme_sha256,
       COALESCE(nv.readme_filename, '')::text AS readme_filename,
       COALESCE(nv.manifest #>> '{dist,fileCount}', '')::text AS manifest_file_count,
       COALESCE(nv.manifest #>> '{dist,unpackedSize}', '')::text AS manifest_unpacked_size,
       COALESCE(nv.manifest ->> 'hasInstallScript', '')::text AS manifest_install_script,
       COALESCE(nv.manifest ->> '_hasShrinkwrap', '')::text AS manifest_shrinkwrap,
       COALESCE(i.blob_sha256, ''::bytea)::bytea AS sha256,
       COALESCE(i.size, 0)::bigint AS size
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN npm_versions nv ON nv.version_id = pv.id
  LEFT JOIN items i ON i.id = pv.lead_item_id AND i.trashed_at IS NULL
 WHERE pv.package_id = sqlc.arg(package_id)::bigint
   AND pv.trashed_at IS NULL
   AND NOT EXISTS (SELECT 1 FROM npm_tombstones t WHERE t.repo_id = p.repo_id AND t.name = p.name AND t.version = pv.version)
 ORDER BY pv.id;

-- name: NPMReindexLockPackage :many
-- Locks the generic row of a package, as the core writer of a publish does first, so the reindex's writes serialize with its writes
-- (R-NPM-007 step 5). No row: the package is gone.
SELECT p.id
  FROM packages p
 WHERE p.id = sqlc.arg(package_id)::bigint
   FOR UPDATE;

-- name: NPMReindexWriteVersion :execrows
-- Writes what the tarball of a version says, as a publish wrote it (R-NPM-007 step 5): the columns, and the server's members of the
-- stored manifest that npm's clients read (dist.fileCount, dist.unpackedSize, hasInstallScript only while true, _hasShrinkwrap always;
-- manifest.Stored). The README's text is written only with set_readme; the integrity is never written: a version whose integrity is no
-- longer the one its tarball was read under writes nothing.
UPDATE npm_versions nv
   SET file_count         = sqlc.arg(file_count)::integer,
       unpacked_size      = sqlc.arg(unpacked_size)::bigint,
       has_install_script = sqlc.arg(has_install_script)::boolean,
       has_shrinkwrap     = sqlc.arg(has_shrinkwrap)::boolean,
       readme             = CASE WHEN sqlc.arg(set_readme)::boolean THEN NULLIF(sqlc.arg(readme)::text, '') ELSE nv.readme END,
       readme_filename    = NULLIF(sqlc.arg(readme_filename)::text, ''),
       manifest           = (CASE WHEN sqlc.arg(has_install_script)::boolean THEN nv.manifest || '{"hasInstallScript": true}'::jsonb
                                  ELSE nv.manifest - 'hasInstallScript' END)
                            || jsonb_build_object(
                                   '_hasShrinkwrap', sqlc.arg(has_shrinkwrap)::boolean,
                                   'dist', (CASE WHEN jsonb_typeof(nv.manifest -> 'dist') = 'object' THEN nv.manifest -> 'dist'
                                                 ELSE '{}'::jsonb END)
                                           || jsonb_build_object('fileCount', sqlc.arg(file_count)::integer,
                                                                 'unpackedSize', sqlc.arg(unpacked_size)::bigint))
 WHERE nv.version_id = sqlc.arg(version_id)::bigint
   AND nv.integrity = sqlc.arg(integrity)::text;

-- name: NPMReindexRaise :many
-- Raises the revision of the packages whose rows a step changed (R-ARCH-009), so no rendition cached under the old revision is served
-- again (R-ARCH-012), and moves their modified time forward as a write of the tags does (R-NPM-012). Answers the names raised.
WITH touched AS (
    UPDATE npm_packages
       SET modified_at = greatest(modified_at + interval '1 millisecond', clock_timestamp())
     WHERE package_id = ANY (sqlc.arg(package_ids)::bigint[])
)
UPDATE packages
   SET rev_seq = rev_seq + 1
 WHERE id = ANY (sqlc.arg(package_ids)::bigint[])
RETURNING name;
