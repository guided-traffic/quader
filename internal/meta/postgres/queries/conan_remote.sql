-- The statements of the Conan data port a remote needs beyond a local's (internal/formatdata/conan/remote.go; formats/conan.md R-CONAN-017,
-- R-CONAN-018): the upstream's documents it stores, the manifest its files are held to, the files a version holds, and the marks of the
-- revisions its upstream no longer lists (R-REPO-079).

-- name: ConanStoredDocument :one
-- The upstream's document a remote stores at path: the blob of the stored metadata entry and its size. No row: none is stored.
SELECT e.blob_sha256, b.size
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata';

-- name: ConanHoldRemoteDocument :one
-- The blob of the document a remote stores at path, its row held for the fill of a file before the package's row is locked: a fill of the
-- document waits until the caller's transaction ended and then finds the version (architecture.md Q-ARCH-150140). It joins nothing: after a
-- wait the row is read anew and a joined blob would not be.
SELECT e.blob_sha256
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata'
   FOR SHARE OF e;

-- name: ConanStoredMetadata :many
-- The paths of the metadata/ files a remote stores of the revisions of a version, whose stored paths lie from lo to below hi: documents
-- by their own path, where the JSON answers have the client's.
SELECT e.path
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path >= sqlc.arg(lo)::text AND e.path < sqlc.arg(hi)::text
   AND e.variant = '' AND e.kind = 'metadata'
 ORDER BY e.path;

-- name: ConanStoredFile :one
-- The live file a repository holds at path: its blob and its size. No row: none is stored.
SELECT i.blob_sha256, i.size::bigint AS size
  FROM items i
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.path = sqlc.arg(path)::text AND i.kind = 'file' AND i.trashed_at IS NULL;

-- name: ConanVersionFiles :many
-- The live files of every revision of a version, recipe and package revisions, by their stored path.
SELECT f.item_id, f.path, i.path AS stored, i.blob_sha256, i.size::bigint AS size
FROM conan_revisions r
JOIN conan_files f ON f.revision_id = r.id
JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL AND i.kind = 'file'
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.version = sqlc.arg(version)::text
ORDER BY i.path;

-- name: ConanUpstreamMark :execrows
-- Marks the revisions of one level of a version that its upstream no longer lists (repositories-and-proxy.md R-REPO-079, formats/conan.md
-- Q-CONAN-79): the recipe revisions (package_id ''), or the package revisions of the binary package_id of the recipe revision rrev; with
-- rrev of a recipe revision or prev of a package revision only that one. listed are the revisions a document of the level names, which
-- get no mark. A mark keeps the time it was first set.
UPDATE conan_revisions
   SET upstream_gone_at = clock_timestamp()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
   AND package_id = sqlc.arg(package_id)::text AND upstream_gone_at IS NULL
   AND (sqlc.arg(rrev)::text = '' OR rrev = sqlc.arg(rrev)::text)
   AND (sqlc.arg(prev)::text = '' OR prev = sqlc.arg(prev)::text)
   AND NOT ((CASE WHEN package_id = '' THEN rrev ELSE prev END) = ANY (sqlc.arg(listed)::text[]));

-- name: ConanUpstreamClear :execrows
-- Clears the mark of the revisions of one level, as ConanUpstreamMark names it, that a document of the upstream names again.
UPDATE conan_revisions
   SET upstream_gone_at = NULL
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
   AND package_id = sqlc.arg(package_id)::text AND upstream_gone_at IS NOT NULL
   AND (sqlc.arg(rrev)::text = '' OR rrev = sqlc.arg(rrev)::text)
   AND (CASE WHEN package_id = '' THEN rrev ELSE prev END) = ANY (sqlc.arg(listed)::text[]);
