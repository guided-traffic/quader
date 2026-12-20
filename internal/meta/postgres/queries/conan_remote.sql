-- The statements of the Conan data port a remote needs beyond a local's (internal/formatdata/conan/remote.go; formats/conan.md R-CONAN-017,
-- R-CONAN-018): the upstream's documents it stores, the manifest its files are held to, and the files a version holds.

-- name: ConanStoredDocument :one
-- The upstream's document a remote stores at path: the blob of the stored metadata entry and its size. No row: none is stored.
SELECT e.blob_sha256, b.size
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata';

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
